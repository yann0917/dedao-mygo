package main

import (
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"dedao-mygo/config"
	"dedao-mygo/services"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// 扫码登录。与 webui 的 /auth/qrcode 流程一致：
// LoginAccessToken → GetQrcode 展示二维码 → 每 2s CheckLogin 轮询，
// 确认后 ParseCookies + SetUser + Save，视图自动切到主界面。

const (
	loginIdle       = 0 // 未开始（由 loginView 触发）
	loginGenerating = 1 // 二维码生成中
	loginWaiting    = 2 // 等待扫码/确认
	loginExpired    = 4 // 二维码已过期
	loginFailed     = 5 // 生成失败
)

type loginState struct {
	phase     int
	gen       int // 会话代数，轮询协程据此退出
	qr        ui.ImageSource
	token     string
	qrString  string
	errMsg    string
	scannedOK bool // 已确认，正在写入配置
}

func (a *app) loginView(c *ui.Context) {
	s := &a.login
	t := c.Theme()
	ui.Column(c).Fill().Center().Gap(spaceLG).Padding(space2XL).Children(func() {
		ui.Text(c, "得到下载器").FontSize(fontHeading).FontWeight(weightSemibold)
		ui.Text(c, "使用 得到 App 扫码登录").FontSize(fontBody).TextColor(t.TextMuted)

		// 二维码：白底 + 细边（Border）+ 4px 圆角，四个角留白
		qrBox := func(body func()) {
			ui.Column(c).Size(248, 248).Center().Background(t.Surface).
				Border(1, t.Border).Radius(4).Children(body)
		}
		switch {
		case s.phase == loginGenerating:
			qrBox(func() { ui.Spinner(c) })
		case s.qr != nil:
			qrBox(func() { ui.Image(c, s.qr).Size(224, 224) })
		default:
			qrBox(func() {
				if s.phase == loginFailed {
					ui.Text(c, "二维码生成失败").FontSize(fontBody).TextColor(t.TextMuted)
					if s.errMsg != "" {
						ui.Text(c, s.errMsg).FontSize(fontCaption).TextColor(t.TextMuted).MaxWidth(200)
					}
				} else {
					ui.Spinner(c)
				}
			})
		}

		switch {
		case s.phase == loginExpired:
			ui.Text(c, "二维码已过期").FontSize(fontBody).TextColor(t.Danger)
			ui.PrimaryButton(c, "重新生成").OnClick(a.startLogin)
		case s.scannedOK:
			ui.Text(c, "登录成功，正在加载账号信息…").FontSize(fontBody)
		case s.phase == loginWaiting:
			ui.Text(c, "打开 得到 App，扫一扫登录").FontSize(fontCaption).TextColor(t.TextMuted)
		}

		if s.errMsg != "" && s.phase != loginFailed {
			ui.Text(c, s.errMsg).FontSize(fontBody).TextColor(t.Danger).MaxWidth(320).TextAlign(ui.Center)
		}
	})

	// 首帧触发登录会话；win 为 nil（测试环境）时不做任何网络请求。
	if s.phase == loginIdle && a.win != nil {
		a.startLogin()
	}
}

func (a *app) startLogin() {
	s := &a.login
	s.gen++
	gen := s.gen
	s.phase = loginGenerating
	s.errMsg = ""
	s.scannedOK = false
	s.qr = nil

	service := services.NewService(&services.CookieOptions{})
	type qrResult struct {
		token, qrURL, qrString string
		err                    error
	}
	if a.win == nil {
		return
	}
	go func() {
		res := qrResult{}
		res.token, res.err = service.LoginAccessToken()
		if res.err == nil {
			var qr *services.QrCodeResp
			qr, res.err = service.GetQrcode(res.token)
			if res.err == nil && qr != nil {
				res.qrURL = qr.Data.QrCode
				res.qrString = qr.Data.QrCodeString
			}
		}
		a.win.Update(func() {
			if gen != s.gen {
				return
			}
			if res.err != nil {
				s.phase = loginFailed
				s.errMsg = res.err.Error()
				return
			}
			s.token = res.token
			s.qrString = res.qrString
			s.phase = loginWaiting
			a.pollLogin(gen, res.token, res.qrString)
			a.loadQRImage(gen, res.qrURL, res.qrString)
		})
	}()
}

// loadQRImage 用得到返回的二维码图片（data URI 或 URL）；
// 都失败时本地按授权 URL 生成——与 CLI 终端二维码同内容
// （services.QRCodeAuthorizeURL(qrString)，而非裸 qrCodeString）。
func (a *app) loadQRImage(gen int, qrURL, qrString string) {
	go func() {
		var data []byte
		var err error
		switch {
		case strings.HasPrefix(qrURL, "data:"):
			data, err = decodeDataURI(qrURL)
		case strings.HasPrefix(qrURL, "http://"), strings.HasPrefix(qrURL, "https://"):
			data, err = downloadBytes(qrURL)
		}
		if err != nil || len(data) == 0 {
			data, err = localQRCodePNG(services.QRCodeAuthorizeURL(qrString), 448)
		}
		a.win.Update(func() {
			if gen != a.login.gen || err != nil {
				return
			}
			a.login.qr, _ = ui.DecodeImage(data)
		})
	}()
}

// decodeDataURI 解析 data:image/...;base64,xxxx。
func decodeDataURI(uri string) ([]byte, error) {
	const marker = "base64,"
	i := strings.Index(uri, marker)
	if i < 0 {
		return nil, errors.New("unsupported data uri")
	}
	payload := uri[i+len(marker):]
	if b, err := base64.StdEncoding.DecodeString(payload); err == nil {
		return b, nil
	}
	return base64.RawStdEncoding.DecodeString(payload)
}

// pollLogin 每 2 秒查询扫码状态，直到确认、过期或会话换代。
// token/qrString 以参数传入，避免跨协程读状态。
func (a *app) pollLogin(gen int, token, qrString string) {
	service := services.NewService(&services.CookieOptions{})
	go func() {
		failures := 0
		for {
			time.Sleep(2 * time.Second)
			stop := false
			mygo.RunOnMain(func() { stop = gen != a.login.gen })
			if stop {
				return
			}
			check, cookie, err := service.CheckLogin(token, qrString)
			if err != nil {
				failures++
				if failures >= 5 {
					a.win.Update(func() {
						if gen == a.login.gen {
							a.login.errMsg = "网络异常：" + err.Error()
						}
					})
					return
				}
				continue
			}
			if check == nil {
				continue
			}
			switch check.Data.Status {
			case 1: // 已确认，写配置后自动进入主界面
				a.confirmLogin(gen, cookie)
				return
			case 2: // 过期
				a.win.Update(func() {
					if gen == a.login.gen {
						a.login.phase = loginExpired
					}
				})
				return
			}
			failures = 0
		}
	}()
}

func (a *app) confirmLogin(gen int, cookie string) {
	var userConfig config.Dedao
	if err := services.ParseCookies(cookie, &userConfig.CookieOptions); err != nil {
		a.win.Update(func() {
			if gen == a.login.gen {
				a.login.phase = loginFailed
				a.login.errMsg = err.Error()
			}
		})
		return
	}
	userConfig.CookieStr = cookie
	if _, err := config.Instance.SetUser(&userConfig); err != nil {
		a.win.Update(func() {
			if gen == a.login.gen {
				a.login.phase = loginFailed
				a.login.errMsg = err.Error()
			}
		})
		return
	}
	if err := config.Instance.Save(); err != nil {
		a.win.Update(func() {
			if gen == a.login.gen {
				a.login.phase = loginFailed
				a.login.errMsg = err.Error()
			}
		})
		return
	}
	user := currentUser()
	a.win.Update(func() {
		if gen != a.login.gen {
			return
		}
		a.user = user
		a.authed = true
		a.login.scannedOK = true
		a.resetPages()
	})
}

// resetPages 登录态变化后清空各页面缓存，下次进入重新加载。
func (a *app) resetPages() {
	a.purchases = map[string]*purchasedState{}
	a.course = courseDetailState{}
	a.articles = courseArticlesState{}
	a.article = articleState{}
	a.recent = recentState{}
	a.home = homeState{}
	a.search = searchState{}
	a.rank = rankState{}
	a.algo = algoState{}
	a.ebook = ebookState{}
	a.comments = ebookCommentsState{}
	a.reader = readerState{}
	a.audio = audioState{}
	a.group = audioGroupState{}
	a.ai = aiChannelState{}
	a.manage = manageState{}
	a.ima = imaState{}
	a.downMgr = downloadManagerState{}
}
