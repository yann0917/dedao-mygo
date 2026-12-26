package main

// 全局音频播放器。对应 webui 的 GlobalAudioPlayer / AudioPlayerProvider：
// 播放队列、播放/暂停、上下曲、进度拖动、倍速。
//
// 音频源：得到返回的 MP3PlayURL 实为 AES-128 加密的 HLS（m3u8 + TS）。
// 纯 Go 解码器不支持 HLS，原生 audio.Decoder 管线实测节奏异常；与
// dedao-gui 同解：交给系统 WebView（WKWebView = Safari 引擎，原生支持
// HLS + AES-128，dedao-gui 的 Video.js 即此引擎）。这里用一个不进 view
// 的隐藏 WebView 跑 <audio> 作引擎，原生迷你条通过 Page.Eval 驱动并轮询
// 状态。

import (
	"encoding/json"
	"fmt"
	"time"

	"dedao-mygo/services"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var speedSteps = []float64{1.0, 1.25, 1.5, 2.0}

// playerTrack 一条可播放音频。
type playerTrack struct {
	Title    string
	Sub      string
	CoverURL string
	M3U8     string // 得到的 HLS 地址（AES-128，WebView 原生支持）
}

// playerState 应用级播放器状态，一次播一条。
type playerState struct {
	queue    []playerTrack
	idx      int
	playing  bool
	position time.Duration
	duration time.Duration
	speed    float64
	err      string

	page        *mygo.Page // 隐藏 WebView 的页面（audio 引擎）
	gen         int        // 引擎会话代号，丢弃迟到状态
	pendingSeek time.Duration
	seekTimer   *time.Timer
}

const playerHTML = `<!doctype html><html><body>
<audio id="a" preload="auto"></audio>
<script>
  const a = document.getElementById('a');
  a.addEventListener('error', () => {
    window.__err = a.error ? a.error.code : 1;
  });
</script>
</body></html>`

// initPlayerEngine 在窗口就绪后创建隐藏的音频引擎 WebView。
// 不进 view 的 WebView 保持隐藏但存活（web-view 文档明确行为）。
func (a *app) initPlayerEngine() {
	if a.win == nil {
		return
	}
	wv, err := a.win.NewWebView(mygo.WebViewOptions{URL: "about:blank"})
	if err != nil {
		fmt.Println("player engine:", err)
		return
	}
	a.player.page = wv.Page()
	a.player.page.LoadHTML(playerHTML, "")
}

// evalf 在引擎页面执行 JS（Page.Eval 内部自行派发，任何线程可调）。
func (a *app) evalf(format string, args ...any) (any, error) {
	s := &a.player
	if s.page == nil {
		return nil, fmt.Errorf("播放器引擎未就绪")
	}
	return s.page.Eval(fmt.Sprintf(format, args...))
}

// playerPlay 设置队列并从 start 开始播放。
func (a *app) playerPlay(queue []playerTrack, start int) {
	if len(queue) == 0 {
		return
	}
	if start < 0 || start >= len(queue) {
		start = 0
	}
	s := &a.player
	s.queue = queue
	s.idx = start
	a.playerPlayCurrent()
}

func (a *app) playerPlayCurrent() {
	s := &a.player
	if len(s.queue) == 0 {
		return
	}
	track := s.queue[s.idx]
	s.gen++
	s.err = ""
	s.position = 0
	s.duration = 0
	s.playing = false
	if a.win != nil {
		a.win.Invalidate()
	}
	speed := s.speed
	if speed == 0 {
		speed = 1.0
	}
	_, err := a.evalf(`(function(){
		const a = document.getElementById('a');
		window.__err = 0;
		a.src = %q;
		a.playbackRate = %g;
		a.play();
		return true;
	})()`, track.M3U8, speed)
	if err != nil {
		s.err = err.Error()
	}
}

func (a *app) playerToggle() {
	s := &a.player
	if len(s.queue) == 0 {
		return
	}
	if s.err != "" {
		// 出错后重试当前曲目
		a.playerPlayCurrent()
		return
	}
	_, _ = a.evalf(`(function(){
		const a = document.getElementById('a');
		if (a.paused) { a.play(); } else { a.pause(); }
		return !a.paused;
	})()`)
}

func (a *app) playerNext() {
	s := &a.player
	if s.idx+1 < len(s.queue) {
		s.idx++
		a.playerPlayCurrent()
		return
	}
	a.playerStop() // 队列播完
}

func (a *app) playerPrev() {
	s := &a.player
	if s.idx > 0 {
		s.idx--
		a.playerPlayCurrent()
	}
}

// playerSeek 拖动进度：250ms 防抖后定位。
func (a *app) playerSeek(t time.Duration) {
	s := &a.player
	if len(s.queue) == 0 {
		return
	}
	s.pendingSeek = t
	if s.seekTimer != nil {
		s.seekTimer.Stop()
	}
	s.seekTimer = time.AfterFunc(250*time.Millisecond, func() {
		target := s.pendingSeek
		_, _ = a.evalf(`document.getElementById('a').currentTime = %g;`, target.Seconds())
		s.position = target
		if a.win != nil {
			a.win.Invalidate()
		}
	})
}

func (a *app) playerCycleSpeed() {
	s := &a.player
	cur := s.speed
	if cur == 0 {
		cur = 1.0
	}
	next := speedSteps[0]
	for i, v := range speedSteps {
		if v == cur && i+1 < len(speedSteps) {
			next = speedSteps[i+1]
			break
		}
	}
	s.speed = next
	_, _ = a.evalf(`document.getElementById('a').playbackRate = %g;`, next)
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *app) playerStop() {
	s := &a.player
	s.gen++
	_, _ = a.evalf(`(function(){ const a = document.getElementById('a'); a.pause(); a.removeAttribute('src'); a.load(); return true; })()`)
	s.queue = nil
	s.idx = 0
	s.playing = false
	s.position = 0
	s.duration = 0
	s.err = ""
	if a.win != nil {
		a.win.Invalidate()
	}
}

// startPlayerTicker 每 250ms 轮询引擎状态（位置/时长/播放中/结束）。
func (a *app) startPlayerTicker() {
	if a.win == nil {
		return
	}
	go func() {
		t := time.NewTicker(250 * time.Millisecond)
		defer t.Stop()
		for range t.C {
			a.playerPoll()
		}
	}()
}

func (a *app) playerPoll() {
	s := &a.player
	if len(s.queue) == 0 || s.idx >= len(s.queue) {
		return
	}
	gen := s.gen
	v, err := a.evalf(`(function(){
		const a = document.getElementById('a');
		return JSON.stringify({
			t: a.currentTime || 0,
			d: (isFinite(a.duration) ? a.duration : 0) || 0,
			p: !a.paused && !a.ended,
			e: !!a.ended,
			err: window.__err || 0
		});
	})()`)
	if err != nil || v == nil {
		return
	}
	raw, _ := v.(string)
	var st struct {
		T   float64 `json:"t"`
		D   float64 `json:"d"`
		P   bool    `json:"p"`
		E   bool    `json:"e"`
		Err int     `json:"err"`
	}
	if json.Unmarshal([]byte(raw), &st) != nil {
		return
	}

	pos := time.Duration(st.T * float64(time.Second))
	dur := time.Duration(st.D * float64(time.Second))
	playing := st.P
	changed := pos != s.position || dur != s.duration || playing != s.playing
	s.position, s.duration, s.playing = pos, dur, playing

	switch {
	case st.Err != 0:
		if s.err == "" {
			s.err = mediaErrText(st.Err)
			if a.win != nil {
				a.win.Invalidate()
			}
		}
	case st.E && !playing:
		if gen == s.gen {
			s.playing = false
			a.playerNext() // 播完自动下一曲（起播换代防重入）
		}
	case changed:
		if a.win != nil {
			a.win.Invalidate()
		}
	}
}

func mediaErrText(code int) string {
	switch code {
	case 1:
		return "播放中止"
	case 2:
		return "网络错误"
	case 3:
		return "解码失败"
	case 4:
		return "格式不支持或无播放权限"
	default:
		return "播放错误"
	}
}

// ---------- 迷你播放条 ----------

func fmtDur(d time.Duration) string {
	sec := int64(d / time.Second) // 注意：int(d) 是纳秒，必须先除 time.Second
	m := sec / 60
	sec %= 60
	return fmt.Sprintf("%02d:%02d", m, sec)
}

// playerBar 主界面底部的迷你播放条（无队列时不渲染）。
func (a *app) playerBar(c *ui.Context) {
	s := &a.player
	if len(s.queue) == 0 || s.idx >= len(s.queue) {
		return
	}
	t := c.Theme()
	track := s.queue[s.idx]

	// 56 高的单行播放条：封面 + 标题 + 控制，顶部一条细线；
	// 进度直接画在细线的位置（Progress-line），不单独占一行。
	ui.Column(c).Children(func() {
		// 进度线（细，贴着分隔线）
		if s.duration > 0 {
			at := float32(0)
			if dur := s.duration.Seconds(); dur > 0 {
				at = float32(s.position.Seconds() / dur)
			}
			ui.Row(c).FillWidth().Height(t.Space(1)).AlignItems(ui.Stretch).Children(func() {
				ui.Box(c).Grow(at).Background(t.Accent)
				ui.Box(c).Grow(1 - at).Background(t.Border)
			})
		} else {
			hairline(c)
		}
		ui.Row(c).FillWidth().Height(56).PaddingX(spaceXL).Gap(spaceMD).AlignItems(ui.Center).Children(func() {
			cover(c, a, track.CoverURL, 40, 40, 4)
			ui.Column(c).Gap(1).Width(200).Children(func() {
				ui.Text(c, track.Title).FontSize(fontBody).FontWeight(weightMedium).NoWrap()
				if track.Sub != "" {
					ui.Text(c, track.Sub).FontSize(fontMicro).TextColor(t.TextMuted).NoWrap()
				}
			})
			ui.Box(c).Grow(1)
			iconButton(c, "skip-back", "上一首", a.playerPrev)
			// 播放/暂停：唯一的强调位
			play := ui.ButtonBase(c).Padding(spaceSM).Label("播放/暂停")
			play.Children(func() {
				name := "play-circle"
				if s.playing {
					name = "pause"
				}
				ic := ui.Icon(c, icon(name)).FontSize(iconLG)
				ic.TextColor(hoverColor(play, t.Accent, t.AccentHover))
			})
			if play.Clicked() {
				a.playerToggle()
			}
			iconButton(c, "skip-forward", "下一首", a.playerNext)
			textButton(c, speedLabel(s.speed), a.playerCycleSpeed)
			if s.err != "" {
				ui.Text(c, s.err).FontSize(fontMicro).TextColor(t.Danger).MaxWidth(240)
			}
			// 拖动进度：隐藏的滑条盖在进度线上（命中区域）
			if s.duration > 0 {
				pos := s.position.Seconds()
				dur := s.duration.Seconds()
				sb := ui.SliderBase(c, &pos, 0, dur).Height(56).Grow(1).Opacity(0.0)
				_ = sb
				if sb.Changed() {
					a.playerSeek(time.Duration(pos * float64(time.Second)))
				}
			}
			iconButton(c, "x", "关闭播放器", a.playerStop)
		})
	})
}

func speedLabel(v float64) string {
	if v == 0 {
		v = 1.0
	}
	return fmt.Sprintf("%g×", v)
}

// ---------- 播放入口 ----------

// playOdob 从听书详情（Audio）起播单曲。
func (a *app) playOdob(detail *services.Audio) {
	if detail == nil || detail.MP3PlayURL == "" {
		a.player.err = "没有可播放的音频（可能无播放权限）"
		if a.win != nil {
			a.win.Invalidate()
		}
		return
	}
	a.playerPlay([]playerTrack{{
		Title:    detail.Title,
		Sub:      detail.ShareTitle,
		CoverURL: firstNonEmpty(detail.IndexImg, detail.Icon),
		M3U8:     detail.MP3PlayURL,
	}}, 0)
}

// playOdobByEnid 按 enid 解析听书并播放（学习记录行、听书详情页共用）。
func (a *app) playOdobByEnid(enid string) {
	if a.win == nil || enid == "" {
		return
	}
	go func() {
		detail, err := activeService().AudioDetailAlias(enid)
		a.win.Update(func() {
			if err != nil {
				a.player.err = err.Error()
				a.win.Invalidate()
				return
			}
			a.playOdob(detail)
		})
	}()
}
