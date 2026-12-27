package main

import (
	"fmt"
	"net/url"
	"strconv"
	"time"

	"dedao-mygo/services"

	"github.com/egoist/mygo/ui"
)

// 电子书详情页（/ebook/{enid}）。对应 webui 的 EbookDetailPage：
// 详情 + 下载（HTML/PDF/EPUB）+ 阅读 + 书评 + 书架操作 + 笔记预览。
// 下载走 app.EBookDownload（get_pages 单栏版式，2026-12-26 实测安全）。

type ebookState struct {
	title   string // 路由 ?title=（列表跳转带过来的书名）
	enid    string
	loading bool
	err     string
	detail  *services.EbookDetail

	notes     *services.EbookNoteListResponse
	notesErr  string
	notesLoad bool

	shelfBusy bool
	msg       string
}

func (a *app) ebookPage(c *ui.Context, enid string) {
	a.ebookPageTitle(c, enid, "")
}

// ebookPageTitle 带页面标题的入口（列表页跳转用 ?title= 传书名）。
func (a *app) ebookPageTitle(c *ui.Context, enid, title string) {
	s := &a.ebook
	if title != "" && s.title != title {
		s.title = title
	}
	t := c.Theme()

	switch {
	case s.err != "":
		ui.Column(c).Fill().Center().Gap(spaceMD).Children(func() {
			ui.Text(c, "加载失败").TextColor(t.TextMuted)
			ui.Text(c, s.err).FontSize(fontBody).TextColor(t.TextMuted).MaxWidth(480).TextAlign(ui.Center)
			ui.Button(c, "重试").OnClick(func() { a.loadEbook(enid) })
		})
	case s.detail == nil && s.loading:
		ui.Column(c).Fill().Padding(spaceXL, space2XL).Gap(spaceLG).Children(func() {
			skeletonHeader(c)
			skeletonRows(c, 4)
		})
	case s.detail != nil:
		d := s.detail
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Fill().Gap(20).Padding(spaceXL, space2XL, space2XL, space2XL).Children(func() {
				// 头部：封面 + 信息 + 操作
				ui.Row(c).Gap(20).AlignItems(ui.Stretch).Children(func() {
					cover(c, a, d.Cover, 132, 176, 8)
					ui.Column(c).Gap(spaceSM).Grow(1).Children(func() {
						ui.Row(c).Gap(spaceSM).AlignItems(ui.Center).Children(func() {
							ui.Text(c, d.Title).FontSize(fontHeading).FontWeight(weightSemibold).Grow(1)
							if d.IsVipBook == 1 {
								ebookBadge(c, "会员可读", t)
							}
						})
						if d.BookAuthor != "" {
							ui.Text(c, d.BookAuthor).FontSize(fontBody).TextColor(t.TextMuted)
						}
						meta := ""
						if d.Press.Name != "" {
							meta = d.Press.Name
						}
						if d.ClassifyName != "" {
							if meta != "" {
								meta += " · "
							}
							meta += d.ClassifyName
						}
						if d.PublishTime != "" {
							if meta != "" {
								meta += " · "
							}
							meta += d.PublishTime
						}
						if meta != "" {
							ui.Text(c, meta).FontSize(fontCaption).TextColor(t.TextMuted).NoWrap()
						}
						if s.msg != "" {
							ui.Text(c, s.msg).FontSize(fontCaption).TextColor(t.Accent)
						}
						// 操作：阅读 / 书架 / 书评
						ui.Row(c).Gap(10).Padding(spaceSM, 0).Children(func() {
							ui.PrimaryButton(c, "阅读").OnClick(func() {
								a.router.Push("/ebook/" + enid + "/read?title=" + url.QueryEscape(d.Title))
							})
							if d.IsOnBookshelf {
								ui.Button(c, "移出书架").Disabled(s.shelfBusy).OnClick(func() {
									a.ebookShelf(enid, false)
								})
							} else {
								ui.Button(c, "加入书架").Disabled(s.shelfBusy).OnClick(func() {
									a.ebookShelf(enid, true)
								})
							}
							ui.Button(c, "书评").OnClick(func() {
								a.router.Push("/ebook/" + enid + "/comments?title=" + url.QueryEscape(d.Title))
							})
						})
					})
				})

				// 统计卡：章节数 / 评分 / 试读 / 笔记
				ui.Row(c).Gap(spaceMD).Children(func() {
					ebookStatCard(c, "章节数", fmt.Sprint(d.Count))
					score := d.ProductScore
					if score == "" {
						score = d.DoubanScore
					}
					ebookStatCard(c, "评分", score)
					if d.CanTrialRead {
						ebookStatCard(c, "试读", d.TrialReadProportion)
					} else {
						ebookStatCard(c, "试读", "不支持")
					}
					noteCount := ""
					if s.notes != nil {
						noteCount = fmt.Sprint(len(s.notes.List))
					}
					ebookStatCard(c, "笔记", noteCount)
				})

				// 下载
				ui.Column(c).Gap(10).Children(func() {
					sectionHeader(c, icon("download"), "下载", nil)
					ui.Row(c).Gap(10).Children(func() {
						ui.Button(c, "下载 HTML").OnClick(func() { a.startEbookDownload(enid, d.Title, 1) })
						ui.Button(c, "下载 PDF").OnClick(func() { a.startEbookDownload(enid, d.Title, 2) })
						ui.Button(c, "下载 EPUB").OnClick(func() { a.startEbookDownload(enid, d.Title, 3) })
					})
					ui.Text(c, "整本下载耗时较长，进度在「下载管理」查看").FontSize(fontCaption).TextColor(t.TextMuted)
				})

				if d.BookIntro != "" {
					ui.Column(c).Gap(spaceSM).Children(func() {
						sectionHeader(c, icon("file-text"), "简介", nil)
						ui.Text(c, d.BookIntro).FontSize(fontBody).MaxLines(10)
					})
				}

				if d.Press.Brief != "" {
					ui.Column(c).Gap(spaceSM).Children(func() {
						sectionHeader(c, icon("library"), "出版社简介", nil)
						ui.Text(c, d.Press.Brief).FontSize(fontBody).MaxLines(6)
					})
				}

				// 目录（按层级缩进，滚动展示）
				if len(d.CatalogList) > 0 {
					ui.Column(c).Gap(spaceSM).Children(func() {
						sectionHeader(c, icon("list"), "目录", nil)
						ui.Column(c).Gap(spaceXXS).Children(func() {
							for i, cat := range d.CatalogList {
								ii, cc := i, cat
								_ = ii
								indent := float32(0)
								if cc.Level > 0 {
									indent = float32(min(cc.Level, 6)) * 18
								}
								ui.Row(c).Padding(4, 10).Radius(4).Children(func() {
									ui.Box(c).Width(indent)
									ui.Text(c, cc.Text).FontSize(fontBody)
								})
							}
						})
					})
				}

				// 笔记预览（前 6 条）
				a.ebookNotesSection(c, d)
			})
		})
	}

	if s.enid != enid && !s.loading && a.win != nil {
		s.title = ""
		a.loadEbook(enid)
	} else if s.notes == nil && !s.notesLoad && s.notesErr == "" && s.detail != nil && a.win != nil {
		a.loadEbookNotes(enid)
	}
}

func ebookBadge(c *ui.Context, text string, t *ui.Theme) {
	ui.Text(c, text).FontSize(fontMicro).FontWeight(weightMedium).TextColor(t.Accent).NoWrap()
}

func ebookStatCard(c *ui.Context, name, value string) {
	if value == "" {
		value = "—"
	}
	statBlock(c, name, value)
}

// ebookNotesSection 笔记预览：前 6 条（webui EbookDetailPage 同款）。
func (a *app) ebookNotesSection(c *ui.Context, d *services.EbookDetail) {
	s := &a.ebook
	t := c.Theme()
	ui.Column(c).Gap(spaceSM).Children(func() {
		sectionHeader(c, icon("pen-line"), "热门笔记", nil)
		switch {
		case s.notesErr != "":
			ui.Text(c, "笔记加载失败："+s.notesErr).FontSize(fontCaption).TextColor(t.TextMuted)
		case s.notes == nil:
			skeletonRows(c, 2)
		case len(s.notes.List) == 0:
			ui.Text(c, "还没有笔记").FontSize(fontCaption).TextColor(t.TextMuted)
		default:
			n := len(s.notes.List)
			if n > 6 {
				n = 6
			}
			for _, note := range s.notes.List[:n] {
				ui.Column(c).Gap(6).Padding(spaceSM, 0).Children(func() {
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						cover(c, a, note.NotesOwner.Avatar, 28, 28, 14)
						ui.Text(c, note.NotesOwner.Name).FontSize(fontBody).Grow(1).NoWrap()
						if note.CreateTime > 0 {
							ui.Text(c, time.Unix(note.CreateTime, 0).Format("2006-01-02")).
								FontSize(11).TextColor(t.TextMuted)
						}
					})
					ui.Text(c, ebookNoteText(note)).FontSize(fontBody).MaxLines(3)
				})
			}
		}
	})
}

// ebookNoteText 笔记正文择优（webui note || content || note_line）。
func ebookNoteText(note services.EbookNote) string {
	for _, v := range []string{note.Note, note.Content, note.NoteLine} {
		if v != "" {
			return v
		}
	}
	return "暂无笔记内容"
}

func (a *app) ebookShelf(enid string, add bool) {
	s := &a.ebook
	if s.shelfBusy || s.detail == nil {
		return
	}
	s.shelfBusy = true
	a.win.Invalidate()
	ids := []string{strconv.Itoa(s.detail.ID)}
	go func() {
		var err error
		if add {
			_, err = activeService().EbookShelfAdd(ids)
		} else {
			_, err = activeService().EbookShelfRemove(ids)
		}
		a.win.Update(func() {
			s.shelfBusy = false
			if err != nil {
				s.msg = "操作失败：" + err.Error()
				return
			}
			s.detail.IsOnBookshelf = add
			if add {
				s.msg = "已加入书架"
			} else {
				s.msg = "已移出书架"
			}
		})
	}()
}

func (a *app) loadEbook(enid string) {
	s := &a.ebook
	s.enid = enid
	s.loading = true
	s.detail = nil
	s.err = ""
	s.msg = ""
	s.notes = nil
	s.notesLoad = false
	s.notesErr = ""
	a.win.Invalidate()
	go func() {
		detail, err := activeService().EbookDetail(enid)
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
		})
	}()
}

// loadEbookNotes 拉取书的热门笔记（书评页之外的轻量预览）。
func (a *app) loadEbookNotes(enid string) {
	s := &a.ebook
	s.notesLoad = true
	if a.win != nil {
		a.win.Invalidate()
	}
	service := activeService()
	go func() {
		notes, err := service.EbookNoteList(enid)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			s.notesLoad = false
			if err != nil {
				if a.authBounce(err) {
					return
				}
				s.notesErr = err.Error()
				return
			}
			s.notes = notes
		})
	}()
}

// productPage 通用产品详情路由：type=2 电子书，type=4 锦囊暂未接入。
func (a *app) productPage(c *ui.Context, r *ui.Route) {
	if r.Query("type") == "2" {
		a.ebookPageTitle(c, r.Param("enid"), r.Query("title"))
		return
	}
	pageTodo(c, "该类型详情暂未接入")
}
