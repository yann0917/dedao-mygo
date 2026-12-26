package main

import (
	"github.com/egoist/mygo/ui"
)

// 尚未实现的页面状态集中在此，随页面实现逐步迁出到各自文件。

func pageTodo(c *ui.Context, name string) {
	ui.Column(c).Fill().Center().Children(func() {
		ui.Text(c, name).FontSize(fontHeading).FontWeight(weightSemibold)
		ui.Text(c, "建设中").TextColor(c.Theme().TextMuted)
	})
}
