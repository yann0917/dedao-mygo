package main

import (
	"strings"
	"time"

	dedaoapp "dedao-mygo/app"
	"dedao-mygo/mdconv"
	"dedao-mygo/services"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// 听书详情页。对应 webui 的 AudioDetailPage：AudioDetailAlias(enid)。
// 播放走隐藏 WebView 引擎，下载走 app.OdobDownload（MP3 / 文稿 PDF / MD），
// 文稿内容经 app.getArticleDetail(aliasID) 拉取后转 Markdown 展示 + 一键复制。

type audioState struct {
	enid    string
	loading bool
	err     string
	detail  *services.Audio

	dlType int // 0 mp3 / 1 pdf / 2 md

	shelfBusy bool

	transcript       string
	transcriptLoad   bool // 已发起加载
	transcriptBusy   bool
	transcriptErr    string
	transcriptCopied bool
}

func (a *app) audioPage(c *ui.Context, enid string) {
	s := &a.audio
	t := c.Theme()

	switch {
	case s.err != "":
		ui.Column(c).Fill().Center().Gap(spaceMD).Children(func() {
			ui.Text(c, "加载失败").TextColor(t.TextMuted)
			ui.Text(c, s.err).FontSize(fontBody).TextColor(t.TextMuted).MaxWidth(480).TextAlign(ui.Center)
			ui.Button(c, "重试").OnClick(func() { a.loadAudio(enid) })
		})
	case s.detail == nil && s.loading:
		ui.Column(c).Fill().Padding(spaceXL, space2XL).Gap(spaceLG).Children(func() {
			skeletonHeader(c)
			skeletonRows(c, 3)
		})
	case s.detail != nil:
		d := s.detail
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Fill().Gap(20).Padding(spaceXL, space2XL, space2XL, space2XL).Children(func() {
				ui.Row(c).Gap(spaceLG).Children(func() {
					cover(c, a, firstNonEmpty(d.IndexImg, d.Icon), 96, 96, 8)
					ui.Column(c).Gap(spaceSM).Grow(1).Children(func() {
						ui.Text(c, d.Title).FontSize(fontHeading).FontWeight(weightSemibold)
						if d.ShareTitle != "" && d.ShareTitle != d.Title {
							ui.Text(c, d.ShareTitle).FontSize(fontBody).TextColor(t.TextMuted).MaxLines(2)
						}
						ui.Row(c).Gap(spaceMD).Children(func() {
							if d.Duration > 0 {
								ui.Textf(c, "时长 %02d:%02d", d.Duration/60, d.Duration%60).FontSize(fontCaption).TextColor(t.TextMuted)
							}
							if d.ReaderName != "" {
								ui.Text(c, "演播 "+d.ReaderName).FontSize(fontCaption).TextColor(t.TextMuted)
							}
							if d.SourceName != "" {
								ui.Text(c, "来源 "+d.SourceName).FontSize(fontCaption).TextColor(t.TextMuted)
							}
							if d.PlayCountTips != "" {
								ui.Text(c, d.PlayCountTips).FontSize(fontCaption).TextColor(t.TextMuted)
							}
							if d.ListenFinished {
								ui.Text(c, "已听完").FontSize(fontCaption).TextColor(ui.Hex("#4a9d6e"))
							} else if d.ListenProgress > 0 {
								ui.Textf(c, "已听 %.0f%%", d.ListenProgress).FontSize(fontCaption).TextColor(t.TextMuted)
							}
						})
						// 徽标：会员 / 可播放
						ui.Row(c).Gap(spaceSM).Children(func() {
							if d.IsVIP {
								audioBadge(c, "会员内容", t)
							}
							if d.HasPlayAuth {
								audioBadge(c, "可播放", t)
							}
						})
						if d.Summary != "" {
							ui.Text(c, d.Summary).FontSize(fontCaption).TextColor(t.TextMuted).MaxLines(3)
						}
					})
				})

				ui.Divider(c)

				a.transcriptSection(c, d)

				// 操作：播放 / 书架 / 文稿
				ui.Row(c).Gap(10).Children(func() {
					ui.PrimaryButton(c, "播放").Disabled(!d.HasPlayAuth).OnClick(func() {
						a.playOdob(d)
					})
					if d.BookShelfStatus == 0 {
						ui.Button(c, "加入书架").Disabled(s.shelfBusy).OnClick(func() {
							a.odobShelf(enid)
						})
					}
					alias := firstNonEmpty(d.AliasID, d.AudioID)
					if alias != "" {
						ui.Button(c, "文稿").OnClick(func() {
							a.router.Push("/article/" + alias + "?type=2")
						})
					}
				})
				if !d.HasPlayAuth {
					tips := firstNonEmpty(d.TrialListenTips, d.UpdateTips)
					if tips != "" {
						ui.Text(c, tips).FontSize(fontCaption).TextColor(t.TextMuted)
					}
				}

				// 下载
				ui.Column(c).Gap(spaceMD).Children(func() {
					sectionHeader(c, icon("download"), "下载", nil)
					ui.Row(c).Gap(spaceMD).AlignItems(ui.Center).Children(func() {
						ui.Segmented(c, &s.dlType, "MP3 音频", "文稿 PDF", "文稿 Markdown")
						ui.PrimaryButton(c, "开始下载").Disabled(!d.HasPlayAuth).OnClick(func() {
							a.startOdobDownload(enid, d.Title, s.dlType+1)
						})
					})
					if !d.HasPlayAuth {
						ui.Text(c, "当前账号没有播放授权，无法下载").FontSize(fontCaption).TextColor(t.TextMuted)
					}
				})
			})
		})
	}

	if s.enid != enid && !s.loading && a.win != nil {
		a.loadAudio(enid)
	}
}

// audioBadge 听书徽标。
func audioBadge(c *ui.Context, text string, t *ui.Theme) {
	ui.Text(c, text).FontSize(fontMicro).FontWeight(weightMedium).TextColor(t.TextMuted).NoWrap()
}

// odobShelf 加入听书书架（接口只有加入，移除走得到端）。
func (a *app) odobShelf(enid string) {
	s := &a.audio
	if s.shelfBusy || s.detail == nil {
		return
	}
	s.shelfBusy = true
	a.win.Invalidate()
	service := activeService()
	go func() {
		_, err := service.OdobShelfAdd([]string{enid})
		a.win.Update(func() {
			s.shelfBusy = false
			if err != nil {
				s.transcriptErr = "" // 不干扰文稿错误位；书架失败仅在按钮态反映
			}
			if err == nil && s.detail != nil {
				s.detail.BookShelfStatus = 1
			}
		})
	}()
}

// transcriptSection 文稿区：拉取 → Markdown 渲染 → 一键复制。
func (a *app) transcriptSection(c *ui.Context, d *services.Audio) {
	s := &a.audio
	t := c.Theme()

	sectionHeader(c, icon("file-text"), "文稿", func() {
		switch {
		case s.transcriptBusy:
			ui.Spinner(c)
		case s.transcript != "":
			label := "一键复制"
			if s.transcriptCopied {
				label = "已复制"
			}
			ui.Button(c, "").OnClick(func() { a.copyTranscript() }).Children(func() {
				ui.Icon(c, icon("library")).FontSize(fontTitle)
				ui.Text(c, label).SingleLine()
			})
		}
	})

	switch {
	case s.transcriptErr != "":
		ui.Column(c).Gap(spaceSM).Children(func() {
			ui.Text(c, "文稿加载失败："+s.transcriptErr).FontSize(fontCaption).TextColor(t.TextMuted)
			ui.Button(c, "重试").OnClick(a.loadTranscript)
		})
	case s.transcriptBusy && s.transcript == "":
		ui.Spinner(c)
	case s.transcript == "":
		ui.Text(c, "这本听书没有文稿").FontSize(fontCaption).TextColor(t.TextMuted)
	default:
		ui.Scroll(c).MaxHeight(420).Children(func() {
			ui.Column(c).MaxWidth(720).Padding(0, 0, 16, 0).Children(func() {
				markdown.View(c, s.transcript, &a.mdOpts)
			})
		})
	}
}

// loadTranscript 按 aliasID 拉取听书文稿并转 Markdown（与下载 PDF 同源）。
func (a *app) loadTranscript() {
	s := &a.audio
	if s.transcriptLoad || s.detail == nil {
		return
	}
	s.transcriptLoad = true
	s.transcriptBusy = true
	s.transcriptErr = ""
	if a.win != nil {
		a.win.Invalidate()
	}
	aliasID := firstNonEmpty(s.detail.AliasID, s.detail.AudioID)
	go func() {
		content, err := dedaoapp.GetArticleDetail(aliasID)
		var md string
		if err == nil {
			md = mdconv.ContentsToMarkdown(content)
			// 得到返回的文稿常以 "---" 结尾，去掉
			md = trimTrailingRule(md)
		}
		a.win.Update(func() {
			s.transcriptBusy = false
			if err != nil {
				if a.authBounce(err) {
					return
				}
				s.transcriptErr = err.Error()
				return
			}
			s.transcript = md
		})
	}()
}

// copyTranscript 文稿全文写入剪贴板，按钮反馈 2 秒。
func (a *app) copyTranscript() {
	s := &a.audio
	if s.transcript == "" {
		return
	}
	if err := mygo.Clipboard.Write(transfer.TextData(s.transcript)); err != nil {
		s.transcriptErr = "复制失败：" + err.Error()
		if a.win != nil {
			a.win.Invalidate()
		}
		return
	}
	s.transcriptCopied = true
	if a.win != nil {
		a.win.Invalidate()
	}
	time.AfterFunc(2*time.Second, func() {
		a.win.Update(func() {
			s.transcriptCopied = false
		})
	})
}

// trimTrailingRule 去掉末尾的 "---" 分隔线与空行。
func trimTrailingRule(md string) string {
	lines := strings.Split(md, "\n")
	for len(lines) > 0 {
		last := strings.TrimSpace(lines[len(lines)-1])
		if last == "" || last == "---" {
			lines = lines[:len(lines)-1]
			continue
		}
		break
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// loadAudio 拉取听书详情；成功后自动加载文稿。
func (a *app) loadAudio(enid string) {
	s := &a.audio
	s.enid = enid
	s.loading = true
	s.detail = nil
	s.err = ""
	s.transcript = ""
	s.transcriptLoad = false
	s.transcriptErr = ""
	s.transcriptCopied = false
	a.win.Invalidate()
	go func() {
		detail, err := activeService().AudioDetailAlias(enid)
		a.win.Update(func() {
			s.loading = false
			if err != nil {
				if a.authBounce(err) {
					return
				}
				s.err = err.Error()
				return
			}
			s.detail = detail
			a.loadTranscript()
		})
	}()
}
