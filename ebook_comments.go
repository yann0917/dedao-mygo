package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"dedao-mygo/services"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// 电子书书评（/ebook/{enid}/comments）。对应 webui 的 EbookCommentPage：
// 总评论/平均评分 + 书评卡片（笔记 JSON 块转 Markdown 渲染）+ 加载更多。
// 排序口径与 webui 后端一致（默认 like_count）。

const commentPageSize = 15

type ebookCommentsState struct {
	title string // 书名（路由 ?title=）
	enid  string

	loading     bool
	loadingMore bool
	err         string

	page  int
	total int
	items []services.EbookNote
	score string // 平均评分
}

func (a *app) ebookCommentsPage(c *ui.Context, r *ui.Route) {
	s := &a.comments
	enid := r.Param("enid")
	if title := r.Query("title"); title != "" {
		s.title = title
	}
	t := c.Theme()

	switch {
	case s.err != "":
		ui.Column(c).Fill().Gap(spaceMD).Children(func() {
			ui.Text(c, "加载失败").TextColor(t.TextMuted)
			ui.Text(c, s.err).FontSize(fontBody).TextColor(t.TextMuted).MaxWidth(480).TextAlign(ui.Center)
			ui.Button(c, "重试").OnClick(func() { a.loadEbookComments(enid, true) })
		})
	default:
		name := s.title
		if name == "" {
			name = "电子书书评"
		}
		// 页面边距：内容不贴窗口边
		ui.Column(c).Fill().Padding(spaceLG, space2XL).Children(func() {
			// 书评列表：固定 760 阅读列 + 右侧留白（FillWidth 容器上 MaxWidth
			// 不生效，正文曾随窗口拉到 1400+ 宽）。头部（书名/总评论/平均评分）
			// 与卡片同列，右缘对齐同一竖线。
			ui.Scroll(c).Grow(1).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Stretch).Children(func() {
					ui.Column(c).Width(760).Children(func() {
						// 头部：书名 + 总评论 + 平均评分
						ui.Row(c).Gap(spaceMD).AlignItems(ui.Center).Padding(0, 0, spaceMD, 0).Children(func() {
							ui.Text(c, name).FontSize(fontHeading).FontWeight(weightSemibold).Grow(1)
							if s.loading && len(s.items) > 0 {
								ui.Spinner(c)
							}
							if s.total > 0 {
								ui.Textf(c, "总评论 %d", s.total).FontSize(fontCaption).TextColor(t.TextMuted)
							}
							if s.score != "" {
								ui.Text(c, "平均评分 "+s.score).FontSize(fontCaption).TextColor(t.Accent)
							}
						})
						hairline(c)
						for i := range s.items {
							if i > 0 {
								hairline(c)
							}
							a.commentCard(c, &s.items[i])
						}
						if len(s.items) == 0 && !s.loading {
							emptyState(c, "message-square", "当前还没有可展示的电子书书评", "", nil)
						}
						if s.hasMore() {
							ui.Row(c).Center().Padding(spaceLG).Children(func() {
								if s.loadingMore {
									ui.Spinner(c)
								} else {
									ui.Button(c, "加载更多").OnClick(func() {
										a.loadEbookComments(s.enid, false)
									})
								}
							})
						}
					})
					ui.Box(c).Grow(1) // 阅读列右侧的留白
				})
			})
		})
		if !s.loading && len(s.items) == 0 && s.err == "" && a.win != nil {
			a.loadEbookComments(enid, true)
		}
	}

	if s.enid != enid {
		*s = ebookCommentsState{title: s.title, enid: enid}
	}
}

// commentCard 单条书评：作者 / 书名 / 正文（Markdown） / 点赞评论数。
func (a *app) commentCard(c *ui.Context, note *services.EbookNote) {
	t := c.Theme()
	ui.Box(c.Key(fmt.Sprint(note.NoteID))).Children(func() {
		ui.Column(c).Padding(spaceLG, 0).Gap(spaceMD).Children(func() {
			// 头部：头像 + 名字与日期 + 口号（纯文字，不做胶囊）
			ui.Row(c).Gap(spaceSM).AlignItems(ui.Center).Children(func() {
				cover(c, a, note.NotesOwner.Avatar, 32, 32, 16)
				ui.Row(c).Gap(spaceSM).AlignItems(ui.Baseline).Grow(1).Children(func() {
					ui.Text(c, note.NotesOwner.Name).FontSize(fontBody).FontWeight(weightMedium).NoWrap()
					if note.CreateTime > 0 {
						ui.Text(c, time.Unix(note.CreateTime, 0).Format("2006-01-02")).
							FontSize(fontMicro).TextColor(t.TextMuted)
					}
				})
				if note.NotesOwner.Slogan != "" {
					ui.Text(c, note.NotesOwner.Slogan).FontSize(fontMicro).TextColor(t.TextMuted).NoWrap()
				}
			})
			if note.NoteTitle != "" {
				ui.Text(c, note.NoteTitle).FontSize(fontTitle).FontWeight(weightSemibold).MaxLines(2)
			}
			// 正文：书评专用主题（13px / 1.6 行距），不再是 16px 的文章阅读字号
			if body := commentNoteToMarkdown(note.NoteLineStyle); body != "" {
				markdown.View(c, body, &a.commentsMd)
			} else if plain := strings.TrimSpace(note.NoteLine); plain != "" {
				ui.Text(c, plain).FontSize(fontBody)
			}
			ui.Row(c).Gap(spaceMD).Children(func() {
				ui.Textf(c, "点赞 %d", note.NotesCount.LikeCount).FontSize(fontCaption).TextColor(t.TextMuted)
				ui.Textf(c, "评论 %d", note.NotesCount.CommentCount).FontSize(fontCaption).TextColor(t.TextMuted)
			})
		})
	})
}

// commentBlock 笔记正文的 JSON 块（webui renderStyledNote 的输入结构）。
type commentBlock struct {
	Type     string          `json:"type"`
	Ordered  bool            `json:"ordered"`
	Contents json.RawMessage `json:"contents"`
}

// commentRun 文本片段。
type commentRun struct {
	Type string `json:"type"`
	Text struct {
		Content string `json:"content"`
		Bold    bool   `json:"bold"`
	} `json:"text"`
}

// commentNoteToMarkdown 把书评笔记的 JSON 块转成 Markdown
// （paragraph → 段落，list → 有序/无序列表；粗体 → **）。
// 解析失败按原文返回（webui 同款兜底）。
func commentNoteToMarkdown(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var blocks []commentBlock
	if err := json.Unmarshal([]byte(raw), &blocks); err != nil {
		return raw
	}
	var b strings.Builder
	for _, block := range blocks {
		switch block.Type {
		case "paragraph":
			runs := parseCommentRuns(block.Contents, "")
			if runs != "" {
				b.WriteString(runs)
				b.WriteString("\n\n")
			}
		case "list":
			if rows := parseCommentListRows(block.Contents, block.Ordered); rows != "" {
				b.WriteString(rows)
				b.WriteString("\n")
			}
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// parseCommentRuns 拼接行文本；listPrefix 非空时每行加列表前缀。
func parseCommentRuns(raw json.RawMessage, listPrefix string) string {
	var rows [][]commentRun
	if err := json.Unmarshal(raw, &rows); err != nil {
		// contents 也可能是扁平 run 数组
		var runs []commentRun
		if err2 := json.Unmarshal(raw, &runs); err2 != nil {
			return ""
		}
		rows = [][]commentRun{runs}
	}
	var b strings.Builder
	for _, row := range rows {
		if listPrefix != "" {
			b.WriteString(listPrefix)
		}
		for _, run := range row {
			if run.Type != "text" {
				continue
			}
			text := strings.TrimSpace(run.Text.Content)
			if text == "" {
				continue
			}
			if run.Text.Bold {
				b.WriteString("**" + text + "**")
			} else {
				b.WriteString(text)
			}
		}
		b.WriteString("\n")
	}
	return b.String()
}

// parseCommentListRows 列表块：有序用 1. 2. 3.，无序用 -。
func parseCommentListRows(raw json.RawMessage, ordered bool) string {
	var rows [][]commentRun
	if err := json.Unmarshal(raw, &rows); err != nil {
		return ""
	}
	var b strings.Builder
	for i, row := range rows {
		prefix := "- "
		if ordered {
			prefix = fmt.Sprintf("%d. ", i+1)
		}
		line := strings.TrimRight(parseCommentRuns(mustJSON(row), ""), "\n")
		if line != "" {
			b.WriteString(prefix + line + "\n")
		}
	}
	return b.String()
}

// mustJSON 把 run 数组重新编码成 json.RawMessage（供 parseCommentRuns 复用）。
func mustJSON(rows []commentRun) json.RawMessage {
	data, err := json.Marshal(rows)
	if err != nil {
		return nil
	}
	return data
}

func (s *ebookCommentsState) hasMore() bool {
	return s.total > 0 && len(s.items) < s.total
}

// loadEbookComments 拉取书评。reset=true 回第一页；否则追加下一页。
func (a *app) loadEbookComments(enid string, reset bool) {
	if a.win == nil {
		return // Tester 无窗口环境不发请求
	}
	s := &a.comments
	if reset {
		s.loading = true
		s.err = ""
	} else {
		if s.loadingMore {
			return
		}
		s.loadingMore = true
	}
	a.win.Invalidate()

	page := 1
	if !reset {
		page = s.page + 1
	}
	service := activeService()
	go func() {
		list, err := service.EbookCommentList(enid, "like_count", page, commentPageSize)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if reset {
				s.loading = false
			} else {
				s.loadingMore = false
			}
			if err != nil {
				if a.authBounce(err) {
					return
				}
				s.err = err.Error()
				return
			}
			if list == nil {
				return
			}
			if reset {
				s.items = nil
				s.score = list.EbookScore.AverageScore
			}
			s.items = append(s.items, list.List...)
			s.total = list.Total
			s.page = page
		})
	}()
}
