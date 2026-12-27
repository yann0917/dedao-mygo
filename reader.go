package main

import (
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"dedao-mygo/services"
	"dedao-mygo/utils"

	"github.com/egoist/mygo/ui"
)

var stdBase64 = base64.StdEncoding

// 电子书阅读器（/ebook/{enid}/read）。对应 webui 的 EbookReaderPage：
// 浏览器宽高 + 排版设置穿透 get_pages 按版式分页，返回的整屏 SVG 直接渲染。
// 按批加载（每批一次 get_pages 请求），分片缓存按版式+页序分键，回看零请求；
// 阅读器路径请求经 services 全局限流器（2026-12-26 实测该形态未触发风控）。

const (
	readerPageSize    = 20
	readerMinDim      = 200
	readerMaxDim      = 8000
	readerMinFontSize = 12
	readerMaxFontSize = 28
)

// 阅读器可选字体：白名单防注入，来源是页面 SVG @font-face 出现过的字体族
var readerFontFamilies = map[string]bool{
	"pingfang":       true,
	"FZKai-Z03":      true,
	"FZFangSong-Z02": true,
	"DeDaoJinKai":    true,
}

// readerSettings 阅读器排版设置（持久化在 ui.json）。
type readerSettings struct {
	FontSize   int     `json:"fontSize"`   // px，12-28
	LineHeight float64 `json:"lineHeight"` // em，1.2-3
	FontFamily string  `json:"fontFamily"` // pingfang / FZKai-Z03 / FZFangSong-Z02 / DeDaoJinKai
	Theme      string  `json:"theme"`      // white / green / paper / night
	PageMode   string  `json:"pageMode"`   // scroll / paged
}

func defaultReaderSettings() readerSettings {
	return readerSettings{FontSize: 16, LineHeight: 2, FontFamily: "pingfang", Theme: "white", PageMode: "scroll"}
}

// ---------- read token 进程内缓存（1 小时） ----------

var (
	readerTokenMutex sync.Mutex
	readerTokens     = map[string]readerTokenEntry{}
)

type readerTokenEntry struct {
	token    string
	expireAt time.Time
}

func getReaderToken(service *services.Service, enid string) (string, error) {
	readerTokenMutex.Lock()
	if entry, found := readerTokens[enid]; found && time.Now().Before(entry.expireAt) {
		readerTokenMutex.Unlock()
		return entry.token, nil
	}
	readerTokenMutex.Unlock()

	t, err := service.EbookReadToken(enid)
	if err != nil {
		return "", err
	}

	readerTokenMutex.Lock()
	readerTokens[enid] = readerTokenEntry{token: t.Token, expireAt: time.Now().Add(time.Hour)}
	readerTokenMutex.Unlock()
	return t.Token, nil
}

func invalidateReaderToken(enid string) {
	readerTokenMutex.Lock()
	delete(readerTokens, enid)
	readerTokenMutex.Unlock()
}

// decryptEbookPage 解密 get_pages 返回的单页 SVG（AES-128-CBC + PKCS7），
// 与 dedao-dl web/api/ebook_reader.go 同款密钥。
func decryptEbookPage(contents string) string {
	ciphertext, err := base64Decode(contents)
	if err != nil || len(ciphertext) == 0 || len(ciphertext)%16 != 0 {
		return ""
	}
	key := []byte("3e4r06tjkpjcevlbslr3d96gdb5ahbmo")
	iv := []byte("6fd89a1b3a7f48fb")
	plaintext, err := utils.AES128Decrypt(ciphertext, key, iv)
	if err != nil {
		return ""
	}
	return string(plaintext)
}

// ---------- 页面几何与夜间配色 ----------

var (
	// 页面 SVG 根标签的 width/height 只是请求布局的回显，内容实际占位可能小于画布
	// （最后一页尤甚）。只统计 text/image 的几何属性（装饰性 rect 会横跨整画布），
	// 据此设置渲染尺寸，既不裁内容也不留大片空白。
	svgElementRe  = regexp.MustCompile(`<(text|image)\b[^>]*>`)
	svgGeomAttrRe = regexp.MustCompile(`\b(x|y|width|height)="(-?[0-9.]+)"`)
	svgRGBFillRe  = regexp.MustCompile(`rgb\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)\s*\)`)
)

// svgPageBounds 计算单页 SVG 内容包围盒（宽高），带少量右边距/下边距。
func svgPageBounds(svg string) (float64, float64) {
	var maxX, maxY float64
	for _, el := range svgElementRe.FindAllString(svg, -1) {
		var x, y, w, h float64
		for _, attr := range svgGeomAttrRe.FindAllStringSubmatch(el, -1) {
			v, err := strconv.ParseFloat(attr[2], 64)
			if err != nil {
				continue
			}
			switch attr[1] {
			case "x":
				x = v
			case "y":
				y = v
			case "width":
				w = v
			case "height":
				h = v
			}
		}
		if x+w > maxX {
			maxX = x + w
		}
		if y+h > maxY {
			maxY = y + h
		}
	}
	if maxX <= 0 || maxY <= 0 {
		return 600, 120 // 空页/异常页给一个最小可读比例
	}
	return maxX + 20, maxY + 30
}

// svgNightRecolor 夜间主题：深色文字反色成暖灰。只动 rgb() 填充
// （dedao 页面的 text 全部用 rgb 填充，hex 兜底同样处理）。
func svgNightRecolor(svg string) string {
	out := svgRGBFillRe.ReplaceAllStringFunc(svg, func(s string) string {
		m := svgRGBFillRe.FindStringSubmatch(s)
		if m == nil {
			return s
		}
		r, _ := strconv.Atoi(m[1])
		g, _ := strconv.Atoi(m[2])
		b, _ := strconv.Atoi(m[3])
		inv := func(v int) int {
			n := 235 - v*6/5 // 0→235，120→191，255→29（白字也压暗，页面里极少）
			if n < 30 {
				n = 30
			}
			if n > 245 {
				n = 245
			}
			return n
		}
		return fmt.Sprintf("rgb(%d, %d, %d)", inv(r), inv(g), inv(b))
	})
	return out
}

// ---------- 页面数据 ----------

// readerPageData 一页：原始 SVG + 包围盒。解析结果按主题缓存，
// 切主题后惰性重解析。
type readerPageData struct {
	svg         string
	width       float64
	height      float64
	parsed      *ui.SVG
	parsedTheme string
}

func newReaderPageData(svg string) *readerPageData {
	w, h := svgPageBounds(svg)
	return &readerPageData{svg: svg, width: w, height: h}
}

// source 返回可渲染的 SVG（夜间主题做文字反色），带每页解析缓存。
func (p *readerPageData) source(theme string) *ui.SVG {
	if p.parsed != nil && p.parsedTheme == theme {
		return p.parsed
	}
	text := p.svg
	if theme == "night" {
		text = svgNightRecolor(text)
	}
	p.parsed, _ = ui.ParseSVG([]byte(text))
	p.parsedTheme = theme
	return p.parsed
}

// readerBatch 一次 get_pages 请求的返回。
type readerBatch struct {
	start int
	pages []*readerPageData
	isEnd bool
}

type readerChapter struct {
	id    string
	title string
}

// readerState 阅读器状态（会话内；排版设置持久化在 app.prefs.Reader）。
type readerState struct {
	title string // 书名（路由 ?title= 或详情接口）
	enid  string

	loadingInfo bool
	err         string // 整书级错误（token/目录）

	chapters []readerChapter
	chapIdx  int

	batches      []*readerBatch
	allPages     []*readerPageData // 当前章展平的页
	batchLoading bool
	batchErr     string

	page   int // 翻页模式游标（当前章内）
	scroll ui.ScrollState

	W, H         float32 // 版式尺寸快照（会话内固定，窗口 resize 重进生效）
	layoutInit   bool
	settingsOpen bool
}

// layout 按当前设置与窗口快照生成请求版式。
func (s *readerState) layout(r readerSettings) services.EbookPageLayout {
	fs := r.FontSize
	if fs < readerMinFontSize {
		fs = readerMinFontSize
	}
	if fs > readerMaxFontSize {
		fs = readerMaxFontSize
	}
	lh := r.LineHeight
	if lh < 1.2 {
		lh = 1.2
	}
	if lh > 3 {
		lh = 3
	}
	ff := r.FontFamily
	if !readerFontFamilies[ff] {
		ff = "pingfang"
	}
	w, h := int(s.W), int(s.H)
	if w < readerMinDim {
		w = 1000
	}
	if h < readerMinDim {
		h = 900
	}
	if w > readerMaxDim {
		w = readerMaxDim
	}
	if h > readerMaxDim {
		h = readerMaxDim
	}
	return services.EbookPageLayout{
		Width:      w,
		Height:     h,
		FontSize:   fs,
		LineHeight: lh,
		FontFamily: ff,
	}
}

func readerThemeBg(theme string) ui.Color {
	switch theme {
	case "green":
		return ui.Hex("#cce8cf")
	case "paper":
		return ui.Hex("#f3e9d2")
	case "night":
		return ui.Hex("#16171a")
	default:
		return ui.Hex("#ffffff")
	}
}

func readerThemeName(theme string) string {
	switch theme {
	case "green":
		return "护眼"
	case "paper":
		return "羊皮纸"
	case "night":
		return "夜间"
	default:
		return "白色"
	}
}

// ---------- 页面 ----------

func (a *app) readerPage(c *ui.Context, r *ui.Route) {
	s := &a.reader
	enid := r.Param("enid")
	if title := r.Query("title"); title != "" {
		s.title = title
	}
	t := c.Theme()
	prefs := a.prefs.Reader

	// 尺寸快照：会话内固定（resize 重进生效，webui 同款）
	if !s.layoutInit {
		w, h := c.Size()
		rw := w - 88  // 侧栏 + 内边距
		rh := h - 210 // 工具栏 + 播放条 + 内边距
		if rw < readerMinDim {
			rw = readerMinDim
		}
		if rh < readerMinDim {
			rh = readerMinDim
		}
		if rw > readerMaxDim {
			rw = readerMaxDim
		}
		if rh > readerMaxDim {
			rh = readerMaxDim
		}
		s.W, s.H = rw, rh
		s.layoutInit = true
	}

	// 换书：整页状态重置并重新加载
	if s.enid != enid {
		s.enid = enid
		s.err, s.loadingInfo = "", false
		s.chapters, s.chapIdx = nil, 0
		s.batches, s.allPages = nil, nil
		s.batchLoading, s.batchErr = false, ""
		s.page = 0
		a.loadReaderInfo(enid)
	}

	// 布局：顶部工具栏 + 内容
	ui.Column(c).Fill().Padding(spaceLG, spaceXL, spaceMD, spaceXL).Gap(10).Children(func() {
		a.readerToolbar(c, s, &prefs)
		if s.settingsOpen {
			a.readerSettingsPanel(c, s)
		}
		switch {
		case s.err != "":
			ui.Column(c).Fill().Center().Gap(spaceMD).Grow(1).Children(func() {
				ui.Text(c, "加载失败").TextColor(t.TextMuted)
				ui.Text(c, s.err).FontSize(fontBody).TextColor(t.TextMuted).MaxWidth(480).TextAlign(ui.Center)
				ui.Button(c, "重试").OnClick(func() { a.loadReaderInfo(s.enid) })
			})
		case len(s.chapters) == 0:
			ui.Column(c).Fill().Center().Grow(1).Children(func() { ui.Spinner(c) })
		default:
			a.readerContent(c, s)
		}
	})
}

// readerToolbar 工具栏：返回 / 书名·章节 / 章节切换 / 设置。
func (a *app) readerToolbar(c *ui.Context, s *readerState, prefs *readerSettings) {
	t := c.Theme()
	chapTitle := ""
	if s.chapIdx < len(s.chapters) {
		chapTitle = s.chapters[s.chapIdx].title
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Button(c, "").OnClick(func() { a.router.Back() }).Children(func() {
			ui.Icon(c, icon("arrow-left")).FontSize(fontTitle)
		})
		ui.Column(c).Gap(1).Grow(1).Children(func() {
			name := s.title
			if name == "" {
				name = "电子书"
			}
			ui.Text(c, name).FontSize(fontBody).FontWeight(weightSemibold).NoWrap()
			ui.Text(c, chapTitle).FontSize(fontCaption).TextColor(t.TextMuted).NoWrap()
		})
		ui.MenuButton(c, "章节", func(m *ui.Menu) {
			for i, ch := range s.chapters {
				if m.Item(ch.title).Checked(i == s.chapIdx).Chosen() {
					a.readerGotoChapter(s, i)
				}
			}
		})
		ui.Button(c, "").OnClick(func() { s.settingsOpen = !s.settingsOpen }).Children(func() {
			ui.Icon(c, icon("settings")).FontSize(fontTitle)
		})
	})
}

// readerSettingsPanel 排版设置：字号 / 行距 / 字体 / 主题 / 翻页方式。
// 版式类改动（字号/行距/字体）清空当前章重新分页；主题/模式零请求。
func (a *app) readerSettingsPanel(c *ui.Context, s *readerState) {
	t := c.Theme()
	prefs := &a.prefs.Reader
	layoutChanged := false

	ui.Column(c).Gap(spaceSM).Padding(spaceSM, 0).Children(func() {
		ui.Row(c).Gap(spaceMD).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "字号").FontSize(fontBody).TextColor(t.TextMuted).Width(56)
			ui.Button(c, "A−").OnClick(func() {
				if prefs.FontSize > readerMinFontSize {
					prefs.FontSize--
					layoutChanged = true
				}
			})
			ui.Textf(c, "%d", prefs.FontSize).FontSize(fontTitle).Width(28).TextAlign(ui.Center)
			ui.Button(c, "A+").OnClick(func() {
				if prefs.FontSize < readerMaxFontSize {
					prefs.FontSize++
					layoutChanged = true
				}
			})
			ui.Box(c).Width(16)
			ui.Text(c, "行距").FontSize(fontBody).TextColor(t.TextMuted).Width(56)
			ui.Button(c, "−").OnClick(func() {
				if prefs.LineHeight > 1.25 {
					prefs.LineHeight -= 0.1
					layoutChanged = true
				}
			})
			ui.Textf(c, "%.1f", prefs.LineHeight).FontSize(fontTitle).Width(32).TextAlign(ui.Center)
			ui.Button(c, "+").OnClick(func() {
				if prefs.LineHeight < 2.95 {
					prefs.LineHeight += 0.1
					layoutChanged = true
				}
			})
		})

		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "字体").FontSize(fontBody).TextColor(t.TextMuted).Width(56)
			for _, f := range []string{"pingfang", "FZKai-Z03", "FZFangSong-Z02", "DeDaoJinKai"} {
				if chip(c, readerFontLabel(f), prefs.FontFamily == f) {
					if prefs.FontFamily != f {
						prefs.FontFamily = f
						layoutChanged = true
					}
				}
			}
		})

		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "主题").FontSize(fontBody).TextColor(t.TextMuted).Width(56)
			for _, th := range []string{"white", "green", "paper", "night"} {
				if chip(c, readerThemeName(th), prefs.Theme == th) {
					prefs.Theme = th
				}
			}
			ui.Box(c).Width(16)
			ui.Text(c, "翻页").FontSize(fontBody).TextColor(t.TextMuted).Width(56)
			for _, m := range []string{"scroll", "paged"} {
				label := "上下滚动"
				if m == "paged" {
					label = "左右翻页"
				}
				if chip(c, label, prefs.PageMode == m) {
					prefs.PageMode = m
				}
			}
		})
	})

	if layoutChanged {
		a.savePrefs()
		s.batches, s.allPages = nil, nil
		s.batchErr = ""
		s.page = 0
		a.readerLoadBatch(s.enid, s.currentChapterID(), 0)
	} else {
		a.savePrefs()
	}
}

func readerFontLabel(f string) string {
	switch f {
	case "pingfang":
		return "苹方"
	case "FZKai-Z03":
		return "楷体"
	case "FZFangSong-Z02":
		return "仿宋"
	default:
		return "金楷"
	}
}

func (s *readerState) currentChapterID() string {
	if s.chapIdx < 0 || s.chapIdx >= len(s.chapters) {
		return ""
	}
	return s.chapters[s.chapIdx].id
}

// readerGotoChapter 切章：清空当前章数据并从头加载。
func (a *app) readerGotoChapter(s *readerState, idx int) {
	if idx < 0 || idx >= len(s.chapters) || idx == s.chapIdx {
		return
	}
	s.chapIdx = idx
	s.batches, s.allPages = nil, nil
	s.batchErr = ""
	s.page = 0
	a.readerLoadBatch(s.enid, s.currentChapterID(), 0)
}

// readerContent 按模式渲染当前章。
func (a *app) readerContent(c *ui.Context, s *readerState) {
	t := c.Theme()
	prefs := a.prefs.Reader

	switch {
	case s.batchErr != "":
		ui.Column(c).Fill().Center().Gap(spaceMD).Grow(1).Children(func() {
			ui.Text(c, "章节加载失败："+s.batchErr).FontSize(fontBody).TextColor(t.TextMuted).MaxWidth(480).TextAlign(ui.Center)
			ui.Button(c, "重试").OnClick(func() {
				s.batchErr = ""
				a.readerLoadBatch(s.enid, s.currentChapterID(), s.nextBatchStart())
			})
		})
		return
	case len(s.allPages) == 0 && s.batchLoading:
		ui.Column(c).Fill().Center().Gap(10).Grow(1).Children(func() {
			ui.Spinner(c)
			ui.Text(c, "正在按当前版式分页…").FontSize(fontBody).TextColor(t.TextMuted)
		})
		return
	case len(s.allPages) == 0:
		ui.Column(c).Fill().Center().Grow(1).Children(func() {
			ui.Text(c, "本章没有可读内容").FontSize(fontBody).TextColor(t.TextMuted)
		})
		return
	}

	ui.Box(c).Grow(1).Radius(4).Background(readerThemeBg(prefs.Theme)).Children(func() {
		if prefs.PageMode == "paged" {
			a.readerPagedView(c, s)
		} else {
			a.readerScrollView(c, s)
		}
	})
}

// readerScrollView 滚动模式：顺序渲染整章已加载页，接近末尾自动取下一批。
func (a *app) readerScrollView(c *ui.Context, s *readerState) {
	prefs := a.prefs.Reader
	w := s.W
	ui.Scroll(c).Fill().TrackScroll(&s.scroll).Children(func() {
		ui.Column(c).Fill().Padding(12, 16, 24, 16).Children(func() {
			for _, p := range s.allPages {
				ph := float32(float64(w) * p.height / p.width)
				src := p.source(prefs.Theme)
				if src == nil {
					ui.Box(c).Width(w).Height(ph)
					continue
				}
				ui.Image(c, src).Size(w, ph)
			}
			// 章末导航
			if s.chapterFinished() {
				ui.Row(c).Center().Gap(spaceMD).Padding(16).Children(func() {
					if s.chapIdx > 0 {
						ui.Button(c, "上一章").OnClick(func() { a.readerGotoChapter(s, s.chapIdx-1) })
					}
					if s.chapIdx+1 < len(s.chapters) {
						ui.PrimaryButton(c, "下一章").OnClick(func() { a.readerGotoChapter(s, s.chapIdx+1) })
					} else {
						ui.Text(c, "已经到最后一章了").FontSize(fontBody).TextColor(c.Theme().TextMuted)
					}
				})
			} else if s.batchLoading {
				ui.Row(c).Center().Padding(spaceMD).Children(func() { ui.Spinner(c) })
			}
		})
	})

	// 接近末尾预取下一批（immediate 模式每帧读到最新滚动位置）
	if s.chapterFinished() || s.batchLoading {
		return
	}
	nearEnd := s.scroll.MaxY > 0 && s.scroll.Y >= s.scroll.MaxY*3/4
	if nearEnd || len(s.allPages) == 0 {
		a.readerLoadBatch(s.enid, s.currentChapterID(), s.nextBatchStart())
	}
}

// readerPagedView 翻页模式：单页居中 + 前后翻页（按钮 + ←/→ 键）。
func (a *app) readerPagedView(c *ui.Context, s *readerState) {
	prefs := a.prefs.Reader
	t := c.Theme()

	c.OnShortcut(0, ui.KeyLeft, func() { a.readerTurnPage(s, -1) })
	c.OnShortcut(0, ui.KeyRight, func() { a.readerTurnPage(s, 1) })

	if s.page >= len(s.allPages) {
		s.page = len(s.allPages) - 1
	}
	if s.page < 0 {
		s.page = 0
	}
	p := s.allPages[s.page]
	src := p.source(prefs.Theme)

	scale := float64(1)
	if p.width > 0 {
		sw := float64(s.W) / p.width
		sh := float64(s.H) / p.height
		scale = sw
		if sh < scale {
			scale = sh
		}
	}
	pw := float32(float64(p.width) * scale)
	ph := float32(float64(p.height) * scale)

	ui.Column(c).Fill().Center().Children(func() {
		if src != nil {
			ui.Image(c, src).Size(pw, ph)
		}
		// 页码与翻页
		ui.Row(c).Gap(spaceMD).AlignItems(ui.Center).Padding(10).Children(func() {
			ui.Button(c, "‹ 上一页").Disabled(s.page == 0).OnClick(func() { a.readerTurnPage(s, -1) })
			ui.Textf(c, "%d / %d", s.page+1, len(s.allPages)).FontSize(fontCaption).TextColor(t.TextMuted)
			if s.page+1 < len(s.allPages) {
				ui.Button(c, "下一页 ›").OnClick(func() { a.readerTurnPage(s, 1) })
			} else if !s.chapterFinished() {
				ui.Spinner(c)
			} else if s.chapIdx+1 < len(s.chapters) {
				ui.PrimaryButton(c, "下一章 ›").OnClick(func() { a.readerGotoChapter(s, s.chapIdx+1) })
			}
		})
	})

	// 翻到已加载末尾 3 页内预取下一批
	if !s.chapterFinished() && !s.batchLoading && s.page+3 >= len(s.allPages) {
		a.readerLoadBatch(s.enid, s.currentChapterID(), s.nextBatchStart())
	}
}

// readerTurnPage 翻页；越过本章末尾自动进下一章（webui 章末自动进下一章同款）。
func (a *app) readerTurnPage(s *readerState, dir int) {
	next := s.page + dir
	if next >= 0 && next < len(s.allPages) {
		s.page = next
		return
	}
	if dir > 0 && s.chapterFinished() && s.chapIdx+1 < len(s.chapters) {
		a.readerGotoChapter(s, s.chapIdx+1)
	}
}

// chapterFinished 当前章是否已完整加载。
func (s *readerState) chapterFinished() bool {
	return len(s.batches) > 0 && s.batches[len(s.batches)-1].isEnd
}

// nextBatchStart 下一批的页序号：上一批返回几页就从几页之后开始
// （服务端单次可能少于请求数，按实际页数推进避免跳页）。
func (s *readerState) nextBatchStart() int {
	if len(s.batches) == 0 {
		return 0
	}
	last := s.batches[len(s.batches)-1]
	if len(last.pages) == 0 {
		return last.start + readerPageSize
	}
	return last.start + len(last.pages)
}

// ---------- 数据 ----------

// loadReaderInfo 拉取 read token 与目录，成功后加载第一章。
func (a *app) loadReaderInfo(enid string) {
	if a.win == nil {
		return // Tester 无窗口环境不发请求
	}
	s := &a.reader
	s.loadingInfo = true
	s.err = ""
	a.win.Invalidate()
	service := activeService()
	go func() {
		token, err := getReaderToken(service, enid)
		var chapters []readerChapter
		if err == nil {
			info, e := service.EbookInfo(token)
			if e != nil {
				err = e
			} else if info != nil {
				// Toc 同一章可能有多个小节（href 带 #frag），取首个标题
				titleByChapter := map[string]string{}
				for _, toc := range info.BookInfo.Toc {
					href := toc.Href
					if i := strings.Index(href, "#"); i >= 0 {
						href = href[:i]
					}
					if href == "" {
						continue
					}
					if _, found := titleByChapter[href]; !found {
						titleByChapter[href] = toc.Text
					}
				}
				for _, order := range info.BookInfo.Orders {
					chapters = append(chapters, readerChapter{
						id:    order.ChapterID,
						title: titleByChapter[order.ChapterID],
					})
				}
			}
		}
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			s.loadingInfo = false
			if err != nil {
				if a.authBounce(err) {
					return
				}
				s.err = err.Error()
				return
			}
			s.chapters = chapters
			if len(chapters) > 0 {
				a.readerLoadBatch(enid, chapters[0].id, 0)
			}
		})
	}()
}

// readerLoadBatch 取一章的一批页：先查分片缓存（命中零请求），
// 未命中走 get_pages；业务错误多半是 token 失效，清缓存下次重取。
// 已在加载中或同起点批次存在时直接返回，防每帧重发。
func (a *app) readerLoadBatch(enid, chapterID string, index int) {
	if a.win == nil {
		return // Tester 无窗口环境不发请求
	}
	s := &a.reader
	if chapterID == "" || s.batchLoading {
		return
	}
	for _, b := range s.batches {
		if b.start == index {
			return
		}
	}
	s.batchLoading = true
	if a.win != nil {
		a.win.Invalidate()
	}
	layout := s.layout(a.prefs.Reader)
	service := activeService()

	go func() {
		var (
			pages []*readerPageData
			isEnd bool
			err   error
		)
		if chunk, found := services.LoadReaderChunk(enid, chapterID, index, readerPageSize, layout); found {
			isEnd = chunk.IsEnd
			for _, svg := range chunk.Pages {
				pages = append(pages, newReaderPageData(svg))
			}
		} else {
			token, terr := getReaderToken(service, enid)
			if terr != nil {
				err = terr
			} else {
				list, perr := service.EbookPagesSized(chapterID, token, index, readerPageSize, 0, layout)
				if perr != nil {
					var be *services.BusinessError
					if errors.As(perr, &be) {
						invalidateReaderToken(enid)
					}
					err = perr
				} else if list != nil {
					isEnd = list.IsEnd
					for _, item := range list.Pages {
						svg := decryptEbookPage(item.Svg)
						if svg == "" {
							continue
						}
						pages = append(pages, newReaderPageData(svg))
					}
				}
				if err == nil {
					svgs := make([]string, 0, len(pages))
					for _, p := range pages {
						svgs = append(svgs, p.svg)
					}
					if serr := services.SaveReaderChunk(enid, chapterID, index, readerPageSize, layout, &services.ReaderChunk{
						Pages: svgs,
						IsEnd: isEnd,
					}); serr != nil {
						println("警告: 无法缓存章节分片 " + chapterID + ": " + serr.Error())
					}
				}
			}
		}
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			s.batchLoading = false
			if err != nil {
				if a.authBounce(err) {
					return
				}
				s.batchErr = err.Error()
				return
			}
			if len(pages) == 0 && !isEnd {
				// 服务端返回空且未结束：按页序推进避免死循环
				pages = nil
			}
			s.batches = append(s.batches, &readerBatch{start: index, pages: pages, isEnd: isEnd})
			s.allPages = append(s.allPages, pages...)
			// 首批若为空且已结束，说明本章无内容
		})
	}()
}

// base64Decode 便于 decryptEbookPage 复用 std 编码（独立小函数便于测试）。
func base64Decode(s string) ([]byte, error) {
	return stdBase64.DecodeString(strings.TrimSpace(s))
}
