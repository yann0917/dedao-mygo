package main

// 骨架屏：加载中的布局占位（灰色块），尺寸与真实内容一致，避免加载完成跳变。
// 颜色用主题的 Surface/Border，亮暗色自动跟随。

import (
	"github.com/egoist/mygo/ui"
)

// bar 画一个圆角灰条。
func bar(c *ui.Context, w, h float32) {
	t := c.Theme()
	ui.Box(c).Size(w, h).Radius(4).Background(t.Border).Children(func() {})
}

// skeletonRows 列表骨架：n 行「小方块 + 两行文字条」，用于学习记录/榜单等。
func skeletonRows(c *ui.Context, n int) {
	t := c.Theme()
	for i := 0; i < n; i++ {
		ui.Row(c).Padding(spaceMD, spaceXS).Gap(spaceMD).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(56, 56).Radius(4).Background(t.Surface)
			ui.Column(c).Gap(6).Grow(1).Children(func() {
				bar(c, 220, 13)
				bar(c, 140, 11)
			})
		})
	}
}

// skeletonCards 书架骨架：cols 列大封面卡（封面块 + 标题条），课程/电子书同构。
func skeletonCards(c *ui.Context, cols, rows int, coverH float32) {
	t := c.Theme()
	for r := 0; r < rows; r++ {
		ui.Row(c).Gap(spaceMD).Padding(2).AlignItems(ui.Stretch).Children(func() {
			for k := 0; k < cols; k++ {
				ui.Column(c).Grow(1).Radius(4).Background(t.Surface).Children(func() {
					ui.Box(c).Height(coverH).Radius(4).Background(t.Border).Children(func() {})
					ui.Column(c).Padding(spaceMD, spaceLG, spaceMD, spaceLG).Gap(6).Children(func() {
						bar(c, 150, 13)
						bar(c, 100, 11)
					})
				})
			}
		})
	}
}

// skeletonStatCards 概览卡骨架：n 张数值卡。
func skeletonStatCards(c *ui.Context, n int) {
	t := c.Theme()
	ui.Row(c).Gap(spaceMD).Children(func() {
		for i := 0; i < n; i++ {
			ui.Column(c).Gap(6).Padding(16, 18).Radius(4).Background(t.Surface).Grow(1).Children(func() {
				bar(c, 60, 17)
				bar(c, 80, 11)
			})
		}
	})
}

// skeletonHeader 课程详情头部骨架：封面块 + 文字条。
func skeletonHeader(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Gap(spaceLG).Children(func() {
		ui.Box(c).Size(84, 112).Radius(4).Background(t.Surface)
		ui.Column(c).Gap(spaceSM).Grow(1).Padding(spaceSM, 0).Children(func() {
			bar(c, 240, 18)
			bar(c, 180, 12)
			bar(c, 120, 12)
		})
	})
}
