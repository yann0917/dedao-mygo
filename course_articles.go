package main

import (
	"time"

	"dedao-mygo/services"

	"github.com/egoist/mygo/ui"
)

// 课程文章列表（/course/{enid}/articles）。对应 webui 的 CourseArticleListPage：
// 游标分页（max_id）+ 正序/倒序切换 + 单篇播放 / 查看文章 / 单篇下载。

const courseArticlesPageSize = 30

type courseArticlesState struct {
	title     string // 课程名（路由 ?title=）
	classEnid string

	loading     bool
	loadingMore bool
	err         string
	gen         int

	items   []services.ArticleIntro
	maxID   int // 游标：已加载最后一篇的 ID
	hasMore bool
	reverse bool // true=从最早开始（倒序）
}

func (a *app) courseArticlesPage(c *ui.Context, r *ui.Route) {
	s := &a.articles
	enid := r.Param("enid")
	if title := r.Query("title"); title != "" {
		s.title = title
	}
	if s.classEnid != enid {
		*s = courseArticlesState{title: s.title, classEnid: enid}
	}
	t := c.Theme()

	switch {
	case s.err != "":
		ui.Column(c).Fill().Padding(spaceLG, space2XL).Gap(spaceMD).Children(func() {
			ui.Text(c, "加载失败").TextColor(t.TextMuted)
			ui.Text(c, s.err).FontSize(fontBody).TextColor(t.TextMuted).MaxWidth(480).TextAlign(ui.Center)
			ui.Button(c, "重试").OnClick(func() { a.loadCourseArticles(true, false) })
		})
	default:
		ui.Column(c).Fill().Padding(spaceLG, space2XL).Gap(spaceMD).Children(func() {
			// 头部：标题 + 操作
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				name := s.title
				if name == "" {
					name = "课程文章"
				}
				ui.Text(c, name).FontSize(fontHeading).FontWeight(weightSemibold).Grow(1).NoWrap()
				if s.loading && len(s.items) > 0 {
					ui.Spinner(c)
				}
				sortName := "最早在前"
				if s.reverse {
					sortName = "最新在前"
				}
				ui.Button(c, sortName).OnClick(func() {
					s.reverse = !s.reverse
					a.loadCourseArticles(true, false)
				})
				ui.PrimaryButton(c, "播放全部").OnClick(func() { a.playCourseArticles() })
				ui.Button(c, "发送到 ima").OnClick(func() {
					a.openImaDialog("course", s.classEnid, courseArticlesTitle(s), 1)
				})
				ui.Button(c, "课程详情").OnClick(func() {
					a.router.Push("/course/" + s.classEnid)
				})
			})

			// 文章列表（纯滚动 Column，手动分页）
			ui.Scroll(c).Grow(1).Children(func() {
				ui.Column(c).Fill().Gap(spaceSM).Padding(12, 0, 24, 0).Children(func() {
					for i := range s.items {
						it := &s.items[i]
						a.courseArticleRow(c, s, i, it)
						hairline(c)
					}
					if len(s.items) == 0 && !s.loading {
						ui.Text(c, "暂无更新内容").TextColor(t.TextMuted).Padding(24)
					}
					if s.hasMore {
						ui.Row(c).Center().Padding(8).Children(func() {
							if s.loadingMore {
								ui.Spinner(c)
							} else {
								ui.Button(c, "加载更多").OnClick(func() { a.loadCourseArticles(false, true) })
							}
						})
					} else if len(s.items) > 0 {
						ui.Text(c, "已经到底了").FontSize(fontCaption).TextColor(t.TextMuted).
							TextAlign(ui.Center).Padding(10)
					}
				})
			})

			// 首屏 kick
			if !s.loading && len(s.items) == 0 && s.err == "" && a.win != nil {
				a.loadCourseArticles(true, false)
			}
		})
	}
}

// courseArticleRow 单篇文章行：序号 + 形态 + 标题 + 徽标 + 操作。
func (a *app) courseArticleRow(c *ui.Context, s *courseArticlesState, i int, it *services.ArticleIntro) {
	t := c.Theme()
	kind := articleKind(&it.ArticleBase)
	ui.Box(c.Key(it.Enid)).Children(func() {
		ui.Row(c).Padding(spaceMD, spaceLG).Gap(spaceMD).AlignItems(ui.Center).Children(func() {
			// 序号
			ui.Textf(c, "%d", i+1).FontSize(fontBody).TextColor(t.TextMuted).Width(26).TextAlign(ui.Center)
			kindIcon(c, kind)
			ui.Column(c).Gap(spaceXS).Grow(1).Children(func() {
				ui.Row(c).Gap(spaceSM).AlignItems(ui.Center).Children(func() {
					ui.Text(c, it.Title).FontSize(fontTitle).Grow(1).NoWrap()
					if it.IsRead {
						courseBadge(c, "已读", t)
					}
					if it.IsFreeTry {
						courseBadge(c, "试读", t)
					}
				})
				ui.Row(c).Gap(spaceMD).AlignItems(ui.Center).Children(func() {
					if it.PublishTime > 0 {
						ui.Text(c, time.Unix(int64(it.PublishTime), 0).Format("2006-01-02")).
							FontSize(12).TextColor(t.TextMuted)
					}
					if it.CurLearnCount > 0 {
						ui.Textf(c, "%d 人学过", it.CurLearnCount).FontSize(fontCaption).TextColor(t.TextMuted)
					}
				})
			})
			// 操作
			ui.Row(c).Gap(spaceSM).Children(func() {
				if kind == "audio" {
					idx := i
					ui.Button(c, "播放").OnClick(func() { a.playCourseArticleAt(idx) })
				}
				ui.Button(c, "文章").OnClick(func() {
					a.router.Push("/article/" + it.Enid + "?class=" + s.classEnid)
				})
				aid2, title2 := it.ID, it.Title
				ui.Button(c, "发送").OnClick(func() {
					_ = aid2
					a.openImaDialog("article", it.Enid, title2, 1)
				})
				aid, title := it.ID, it.Title
				ui.MenuButton(c, "下载", func(m *ui.Menu) {
					if m.Item("音频").Chosen() {
						a.startCourseDownload(s.classEnid, title, 1, false, aid)
					}
					if m.Item("PDF").Chosen() {
						a.startCourseDownload(s.classEnid, title, 2, false, aid)
					}
					if m.Item("MD").Chosen() {
						a.startCourseDownload(s.classEnid, title, 3, false, aid)
					}
				})
			})
		})
	})
}

func courseBadge(c *ui.Context, text string, t *ui.Theme) {
	ui.Text(c, text).FontSize(fontMicro).FontWeight(weightMedium).TextColor(t.TextMuted).NoWrap()
}

// playCourseArticles 播放全部音频文章（整表为队列）。
func (a *app) playCourseArticles() { a.playCourseArticleAt(0) }

// playCourseArticleAt 从第 idx 篇起播：把全部含音频的文章组成队列。
func (a *app) playCourseArticleAt(idx int) {
	s := &a.articles
	var tracks []playerTrack
	start := -1
	for i := range s.items {
		it := &s.items[i]
		if articleKind(&it.ArticleBase) != "audio" {
			continue
		}
		m3u8 := ""
		if it.Audio != nil {
			m3u8 = it.Audio.MP3PlayURL
		}
		if m3u8 == "" && len(it.AudioAliasIds) == 0 {
			continue
		}
		if i == idx {
			start = len(tracks)
		}
		tracks = append(tracks, playerTrack{
			Title:    it.Title,
			Sub:      courseArticlesTitle(s),
			CoverURL: firstNonEmpty(it.Logo, ""),
			M3U8:     m3u8,
		})
	}
	if len(tracks) == 0 {
		a.player.err = "这个课程没有可播放的音频"
		if a.win != nil {
			a.win.Invalidate()
		}
		return
	}
	if start < 0 {
		start = 0
	}
	a.playerPlay(tracks, start)
}

func courseArticlesTitle(s *courseArticlesState) string {
	if s.title != "" {
		return s.title
	}
	return "课程音频"
}

// loadCourseArticles 游标分页拉取文章。reset=true 重头加载（含正序切换），
// append=true 用 max_id 续拉。协程前快照参数。
func (a *app) loadCourseArticles(reset, more bool) {
	s := &a.articles
	if more && (s.loadingMore || s.loading) {
		return
	}
	if reset {
		s.gen++
		s.loading = true
		s.err = ""
	} else {
		s.loadingMore = true
	}
	if a.win != nil {
		a.win.Invalidate()
	}

	enid := s.classEnid
	reverse := s.reverse
	maxID := 0
	if more && len(s.items) > 0 {
		maxID = s.items[len(s.items)-1].ID
	}
	gen := s.gen
	service := activeService()

	go func() {
		list, err := service.ArticleListWithOptions(enid, "", courseArticlesPageSize, maxID, reverse)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if reset {
				s.loading = false
				if gen != s.gen {
					return
				}
				if err != nil {
					if a.authBounce(err) {
						return
					}
					s.err = err.Error()
					return
				}
				s.items = nil
			} else {
				s.loadingMore = false
				if gen != s.gen {
					return
				}
				if err != nil {
					if a.authBounce(err) {
						return
					}
					s.err = err.Error()
					return
				}
			}
			if list != nil {
				s.items = append(s.items, list.List...)
				if len(list.List) > 0 {
					s.maxID = list.List[len(list.List)-1].ID
				}
				// 返回少于请求数即到底（游标分页无 has_more 字段）
				s.hasMore = len(list.List) >= courseArticlesPageSize
			} else {
				s.hasMore = false
			}
		})
	}()
}
