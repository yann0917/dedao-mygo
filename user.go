package main

import (
	"dedao-mygo/config"
	"dedao-mygo/services"

	"github.com/egoist/mygo/ui"
)

// 个人中心。对应 webui 的 UserCenterPage：用户信息 + 会员状态 +
// 多账号切换 / 退出登录。

type userState struct {
	loading  bool
	err      string
	user     *services.User
	ebookVIP *services.EbookVIPInfo
	odobVIP  *services.OdobVipUser
	vipErr   string
}

func (a *app) userPage(c *ui.Context) {
	s := &a.center
	t := c.Theme()

	ui.Column(c).Fill().Padding(spaceXL, space2XL).Gap(spaceLG).Children(func() {
		ui.Text(c, "个人中心").FontSize(fontHeading).FontWeight(weightSemibold)

		switch {
		case s.err != "":
			ui.Column(c).Fill().Center().Gap(spaceMD).Grow(1).Children(func() {
				ui.Text(c, "加载失败").TextColor(t.TextMuted)
				ui.Text(c, s.err).FontSize(fontBody).TextColor(t.TextMuted).MaxWidth(480).TextAlign(ui.Center)
				ui.Button(c, "重试").OnClick(a.loadUserCenter)
			})
		case s.user == nil:
			ui.Column(c).Fill().Center().Grow(1).Children(func() { ui.Spinner(c) })
		default:
			// 用户卡
			ui.Row(c).Gap(spaceXL).AlignItems(ui.Center).Padding(spaceSM, 0).Children(func() {
				cover(c, a, s.user.Avatar, 64, 64, 32)
				ui.Column(c).Gap(6).Grow(1).Children(func() {
					ui.Text(c, s.user.Nickname).FontSize(fontHeading).FontWeight(weightSemibold)
					ui.Textf(c, "连续学习 %d 天 · 今日 %d 分钟",
						s.user.StudySerialDays, (s.user.TodayStudyTime+30)/60).
						FontSize(12).TextColor(t.TextMuted)
				})
			})

			// 会员状态
			ui.Column(c).Gap(spaceSM).Children(func() {
				sectionHeader(c, icon("star"), "会员状态", nil)
				if s.vipErr != "" {
					ui.Text(c, "会员信息加载失败："+s.vipErr).FontSize(fontCaption).TextColor(t.TextMuted)
				} else if s.ebookVIP == nil && s.odobVIP == nil {
					ui.Spinner(c)
				} else {
					ui.Row(c).Gap(spaceMD).Children(func() {
						vipCard(c, "电子书 VIP", s.ebookVIP != nil)
						vipCard(c, "听书 VIP", s.odobVIP != nil)
					})
				}
			})

			// ima 设置
			a.imaSettingsCard(c)

			// 账号
			ui.Column(c).Gap(spaceSM).Children(func() {
				sectionHeader(c, icon("users"), "账号", nil)
				for _, u := range config.Instance.Users {
					uu := u
					active := uu.UIDHazy == config.Instance.ActiveUID
					ui.Row(c).Gap(spaceMD).AlignItems(ui.Center).Padding(spaceMD, spaceLG).Radius(4).
						Children(func() {
							cover(c, a, uu.Avatar, 40, 40, 20)
							ui.Text(c, uu.Name).FontSize(fontTitle).Grow(1)
							if active {
								ui.Text(c, "当前").FontSize(fontCaption).TextColor(t.Accent)
							} else {
								ui.Button(c, "切换").OnClick(func() { a.switchAccount(uu) })
							}
						})
				}
			})

			ui.Button(c, "").OnClick(a.logoutActive).Children(func() {
				ui.Icon(c, icon("log-out")).FontSize(fontBody)
				ui.Text(c, "退出当前账号").SingleLine()
			})
		}
	})

	if !s.loading && s.user == nil && s.err == "" && a.win != nil {
		a.loadUserCenter()
	}
}

func vipCard(c *ui.Context, name string, on bool) {
	t := c.Theme()
	ui.Row(c).Gap(spaceMD).AlignItems(ui.Baseline).Children(func() {
		ui.Text(c, name).FontSize(fontBody)
		if on {
			ui.Text(c, "已开通").FontSize(fontBody).FontWeight(weightMedium).TextColor(t.Accent)
		} else {
			ui.Text(c, "未开通").FontSize(fontBody).TextColor(t.TextMuted)
		}
	})
}

func (a *app) loadUserCenter() {
	s := &a.center
	s.loading = true
	a.win.Invalidate()
	service := activeService()
	go func() {
		user, err := service.User()
		var ebookVIP *services.EbookVIPInfo
		var odobVIP *services.OdobVipUser
		var vipErr string
		if err == nil {
			var e1, e2 error
			ebookVIP, e1 = service.EbookVIPInfo()
			odobVIP, e2 = service.OdobVIPInfo()
			if e1 != nil {
				vipErr = e1.Error()
			}
			if e2 != nil {
				if vipErr != "" {
					vipErr += "; "
				}
				vipErr += e2.Error()
			}
		}
		a.win.Update(func() {
			s.loading = false
			if err != nil {
				if a.authBounce(err) {
					return
				}
				s.err = err.Error()
				return
			}
			s.err = ""
			s.user = user
			s.ebookVIP = ebookVIP
			s.odobVIP = odobVIP
			s.vipErr = vipErr
		})
	}()
}

func (a *app) switchAccount(u *config.Dedao) {
	go func() {
		err := config.Instance.SwitchUser(&u.User)
		var user *services.User
		if err == nil {
			user = currentUser()
		}
		a.win.Update(func() {
			if err != nil {
				if a.authBounce(err) {
					return
				}
				a.center.err = err.Error()
				return
			}
			a.center.user = user
			a.center.ebookVIP = nil
			a.center.odobVIP = nil
			a.center.vipErr = ""
			a.resetPages()
		})
	}()
}

func (a *app) logoutActive() {
	go func() {
		err := config.Instance.LogoutActiveUser()
		a.win.Update(func() {
			if err != nil {
				a.center.err = err.Error()
				return
			}
			a.authed = false
			a.user = nil
			a.login = loginState{} // 回到登录页并重新起会话
			a.resetPages()
		})
	}()
}
