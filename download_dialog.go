package main

import (
	"github.com/egoist/mygo/ui"
)

// 下载弹窗的格式项，与各 start*Download 的 DownloadType（1 基）一一对应。
var downloadFormats = map[string][]string{
	"course": {"MP3 音频", "文稿 PDF", "文稿 Markdown"},
	"audio":  {"MP3 音频", "文稿 PDF", "文稿 Markdown"},
	"ebook":  {"HTML", "PDF", "EPUB"},
}

// downloadDialogState 统一的下载弹窗：详情页只留一个「下载」按钮，
// 格式/选项收进弹窗（列表页是 MenuButton 菜单，页面不再平铺格式控件）。
type downloadDialogState struct {
	open   bool
	kind   string // course / audio / ebook
	enid   string
	title  string
	format int  // 0 基，开始下载时 +1 传给 starter
	merge  bool // course：合并音频
}

// openDownloadDialog 打开下载弹窗并按内容类型复位默认项。
func (a *app) openDownloadDialog(kind, enid, title string) {
	s := &a.dlDlg
	s.open = true
	s.kind = kind
	s.enid = enid
	s.title = title
	s.format = 0
	s.merge = kind == "course" // 与已购列表菜单的默认（合并）一致
}

// downloadModal 下载弹窗，挂在 shellView（与 ima / 更新弹窗同层）。
func (a *app) downloadModal(c *ui.Context) {
	s := &a.dlDlg
	if !s.open {
		return
	}
	t := c.Theme()
	appModal(c, &s.open, func() {
		ui.Column(c).Width(420).Padding(spaceXL).Gap(spaceMD).Children(func() {
			ui.Text(c, "下载").FontSize(fontHeading).FontWeight(weightSemibold)
			if s.title != "" {
				ui.Text(c, s.title).FontSize(fontBody).TextColor(t.TextMuted).NoWrap()
			}
			hairline(c)
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "格式").Width(48).TextColor(t.TextMuted)
				ui.Segmented(c, &s.format, downloadFormats[s.kind]...)
			})
			if s.kind == "course" {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "选项").Width(48).TextColor(t.TextMuted)
					ui.Checkbox(c, &s.merge, "合并音频")
				})
			}
			ui.Text(c, "整本下载耗时较长，进度在「下载管理」查看").
				FontSize(fontCaption).TextColor(t.TextMuted)
			ui.Row(c).Gap(spaceSM).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Grow(1)
				ui.Button(c, "取消").OnClick(func() { s.open = false })
				ui.PrimaryButton(c, "开始下载").OnClick(func() {
					s.open = false
					switch s.kind {
					case "course":
						a.startCourseDownload(s.enid, s.title, s.format+1, s.merge, 0)
					case "audio":
						a.startOdobDownload(s.enid, s.title, s.format+1)
					case "ebook":
						a.startEbookDownload(s.enid, s.title, s.format+1)
					}
				})
			})
		})
	})
}
