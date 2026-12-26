package main

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// 共享小组件：分割线、图标按钮、空态、进度条、模态框。
// 只补 mygo 原生控件没有的缝，能用原生控件的地方一律用原生。

// hoverFade 悬停变色的时长。
var hoverFade = ui.Animation{Duration: 150 * time.Millisecond}

// hairline 一条 1px 分割线（Swiss 的分组靠它，不靠卡片底色）。
func hairline(c *ui.Context) {
	ui.Divider(c).Background(c.Theme().Border)
}

// iconButton 只有图标的按钮：无边框无底色，平时灰的，指过去渐变成深色。
// tip 用于可访问性名称；action 为 nil 时灰着不可点。
func iconButton(c *ui.Context, iconName, tip string, action func()) {
	t := c.Theme()
	var ic ui.Element
	btn := ui.ButtonBase(c).Padding(spaceXS).Label(tip)
	btn.Children(func() {
		ic = ui.Icon(c, icon(iconName)).FontSize(iconSM)
	})
	if action == nil {
		ic.TextColor(t.TextMuted)
		return
	}
	ic.TextColor(hoverColor(btn, t.TextMuted, t.Text))
	if btn.Clicked() {
		action()
	}
}

// textButton 文字按钮：无边框，灰字，指过去变深。次级操作用，别滥用。
func textButton(c *ui.Context, label string, action func()) {
	t := c.Theme()
	btn := ui.ButtonBase(c).Padding(spaceXS, spaceSM)
	btn.Children(func() {
		ui.Text(c, label).FontSize(fontBody).TextColor(hoverColor(btn, t.TextMuted, t.Text)).SingleLine()
	})
	if action != nil && btn.Clicked() {
		action()
	}
}

// emptyState 空态：灰图标 + 一行说明（+ 可选的操作按钮）。
func emptyState(c *ui.Context, iconName, title, hint string, action func()) {
	t := c.Theme()
	ui.Column(c).Fill().Center().Gap(spaceSM).Grow(1).Children(func() {
		if iconName != "" {
			ui.Icon(c, icon(iconName)).FontSize(28).TextColor(t.Border)
		}
		ui.Text(c, title).FontSize(fontBody).FontWeight(weightMedium)
		if hint != "" {
			ui.Text(c, hint).FontSize(fontCaption).TextColor(t.TextMuted)
		}
		if action != nil {
			action()
		}
	})
}

// statBlock 一组「标签 值」小字对（12 灰 + 13 正），横排用。
func statBlock(c *ui.Context, label, value string) {
	t := c.Theme()
	ui.Row(c).Gap(spaceXS).AlignItems(ui.Baseline).Children(func() {
		ui.Text(c, label).FontSize(fontCaption).TextColor(t.TextMuted)
		if value != "" {
			ui.Text(c, value).FontSize(fontBody).FontWeight(weightMedium)
		}
	})
}

// progressBar 平滑增长的细进度条：百分比一跳一跳地报上来，
// 弹簧把它追成连续的爬升。pct 0~1；<0 表示未知进度（只显示轨道）。
func progressBar(c *ui.Context, pct float64) {
	t := c.Theme()
	track := ui.Row(c).FillWidth().Height(t.Space(1.5)).Radius(t.Space(0.75)).
		Background(t.Border).Clip().AlignItems(ui.Stretch)
	p := track.AnimateTo("进度", float32(pct), ui.Smooth)
	if p < 0 {
		p = 0
	}
	track.Children(func() {
		ui.Box(c).Background(t.Accent).Grow(p)
	})
}

// appModal 应用级模态框：40% 黑底 + 浮起的面板（浅色背景、深阴影、小圆角）。
func appModal(c *ui.Context, open *bool, body func()) {
	t := c.Theme()
	ui.DialogBase(c, open, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.4))
		panel.Background(t.Background).Radius(t.Radius+4).
			Shadow(0, 10, 30, 0, ui.RGBA(0, 0, 0, 0.3))
		body()
	})
}
