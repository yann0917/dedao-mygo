package main

// 界面按 Minimalism & Swiss 风格做：高对比的近黑文字、浅细的分割线、
// 靠留白分组，不用大圆角，也不把什么都做成按钮。
// dedao 是阅读产品，字阶与间距按阅读尺度定：
// 页题 20/600、区块题 17/600、正文 15/400、次级 13、脚注 12，
// 字重只用 400 / 500 / 600 三档。
//
// 颜色主体跟随系统主题（浅色/深色），只有得到品牌的朱砂红做强调
// （主按钮、选中短线、进度），平台色不铺开用。

import (
	"github.com/egoist/mygo/ui"
)

// 间距刻度：3 / 6 / 10 / 16 / 20 / 28 / 36。
// 字阶升到正文 15 后，间距同步放宽一档（字大距小曾整体发挤）。
const (
	spaceXXS = 3
	spaceXS  = 6
	spaceSM  = 10
	spaceMD  = 16
	spaceLG  = 20
	spaceXL  = 28
	space2XL = 36
)

// 字号刻度（阅读产品）。全局主题字号对齐到正文：
// 只允许对齐或高于 mygo 默认（14），压小会把原生控件一起缩小。
const (
	fontMicro   = 12
	fontCaption = 13
	fontBody    = 15
	fontTitle   = 17
	fontHeading = 20
)

// 字重。
const (
	weightRegular  = 400
	weightMedium   = 500
	weightSemibold = 600
)

// 图标尺寸，定死了不随手写。
const (
	iconSM = 14
	iconMD = 16
	iconLG = 20
)

// 得到品牌色（朱砂）：只用在主按钮、选中指示、进度这些强调位。
const dedaoAccent = "#b5543b"

// themeOf 按用户的显示模式取基础主题：跟随系统用窗口当前主题，
// 指定浅色/深色则用 mygo 内置对应外观（调色板在 applyTheme 里统一覆盖）。
func (a *app) themeOf(c *ui.Context) *ui.Theme {
	switch a.prefs.ThemeMode {
	case "light":
		return ui.LightTheme()
	case "dark":
		return ui.DarkTheme()
	default:
		t := *c.Theme()
		return &t
	}
}

// applyTheme 在 view 根部套用主题。显示模式跟 uiPrefs 走：
// 跟随系统用窗口当前主题，指定浅色/深色则强制对应外观。
// 自绘这半边的 Dark 和调色板一起定死，图标的深浅变体才不跟系统跑偏。
func (a *app) applyTheme(c *ui.Context) {
	t := *a.themeOf(c)
	// 全局字号对齐到正文：原生控件（按钮/侧栏/输入框）与内容同尺寸。
	// 只允许对齐或更高——低于默认（14）会把控件一起压小（曾致整体字小发挤）。
	t.FontSize = fontBody
	// 控件内部的节奏（侧栏条目/按钮/表单行）随字阶放宽（mygo 默认 4）。
	t.Spacing = 5
	t.Radius = 4 // Swiss 风格要利落的角
	if !t.Dark {
		t.Background = ui.Hex("#fafafa")
		t.Surface = ui.Hex("#ffffff")
		t.SurfaceHover = ui.Hex("#f4f4f5")
		t.SurfacePressed = ui.Hex("#e4e4e7")
		t.Border = ui.Hex("#e4e4e7")
		t.Text = ui.Hex("#09090b")
		t.TextMuted = ui.Hex("#52525b")
		t.Accent = ui.Hex(dedaoAccent)
		t.AccentHover = ui.Hex("#a34631")
		t.AccentText = ui.Hex("#ffffff")
	}
	c.SetTheme(&t)
}

// pageHeader 页面标题区：17/600 标题 + 可选 12 灰副标题。
// 高度按内容来（FillHeight 会把整列吃光），调用方自己排对齐。
func pageHeader(c *ui.Context, title, subtitle string) {
	t := c.Theme()
	ui.Row(c).Gap(spaceMD).AlignItems(ui.Baseline).Children(func() {
		ui.Text(c, title).FontSize(fontHeading).FontWeight(weightSemibold).SingleLine()
		if subtitle != "" {
			ui.Text(c, subtitle).FontSize(fontCaption).TextColor(t.TextMuted).SingleLine()
		}
	})
}

// sectionHeader 区块标题：14/600 标题（+ 右侧附加内容）。
// 不放图标不画底色，靠留白和它上面的 hairline 分组。
func sectionHeader(c *ui.Context, icon *ui.SVG, title string, build func()) {
	t := c.Theme()
	ui.Row(c).Gap(spaceMD).AlignItems(ui.Center).Children(func() {
		ui.Text(c, title).FontSize(fontTitle).FontWeight(weightSemibold).Grow(1).SingleLine()
		_ = t
		if build != nil {
			build()
		}
	})
}

// chip 筛选项就是一行字：选中的深色加一条 2px 朱砂短线，不做成一堆小按钮。
// 没选中的地方也留一条同高的空条，切换的时候版面不会跳。
// 返回是否被点击。
func chip(c *ui.Context, label string, selected bool) bool {
	t := c.Theme()
	var text ui.Element
	item := ui.ButtonBase(c).Column().AlignItems(ui.Stretch).Gap(spaceXXS).Padding(spaceXXS, 0)
	item.Children(func() {
		color := t.TextMuted
		weight := weightRegular
		if selected {
			color = t.Text
			weight = weightSemibold
		}
		text = ui.Text(c, label).FontSize(fontBody).FontWeight(weight).TextColor(color).SingleLine()
		if selected {
			ui.Box(c).Height(spaceXXS).Background(t.Accent)
		} else {
			ui.Box(c).Height(spaceXXS)
		}
	})
	if item.Hovered() {
		text.TextColor(t.Text)
	}
	return item.Clicked()
}

// hoverColor 悬停变色的过渡：指过去渐变成 hot，移开渐变回 base。
func hoverColor(e ui.Element, base, hot ui.Color) ui.Color {
	c := base
	if e.Hovered() {
		c = hot
	}
	return e.AnimateColor("hover", c, hoverFade)
}
