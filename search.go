package main

import (
	"strings"

	"dedao-mygo/services"

	"github.com/egoist/mygo/ui"
)

// 搜索页。对应 webui 搜索：热搜 + 输入联想，点联想项跳详情。

type searchState struct {
	query       string
	loadedQuery string
	hot         *services.SearchTot
	hotErr      string

	sugs    []services.SearchSuggestItem
	sugErr  string
	loading bool
}

func (a *app) searchPage(c *ui.Context) {
	s := &a.search
	t := c.Theme()

	ui.Column(c).Fill().Padding(spaceXL, space2XL).Gap(spaceXL).Children(func() {
		ui.SearchField(c, &s.query).Placeholder("搜索课程 / 电子书 / 听书")

		if s.query != "" {
			// 联想结果
			ui.Column(c).Gap(spaceSM).Children(func() {
				switch {
				case s.sugErr != "":
					ui.Text(c, "联想失败："+s.sugErr).FontSize(fontCaption).TextColor(t.TextMuted)
				case s.loading:
					ui.Spinner(c)
				case len(s.sugs) == 0:
					ui.Text(c, "没有匹配的结果").FontSize(fontBody).TextColor(t.TextMuted)
				default:
					for i := range s.sugs {
						it := s.sugs[i]
						ui.Row(c.Key(it.GoodsID)).Gap(spaceMD).AlignItems(ui.Center).Padding(spaceSM, spaceXS).
							OnClick(func() { a.openProduct(it.Type, it.Extra.Enid) }).
							Children(func() {
								cover(c, a, it.Extra.Image, 40, 40, 6)
								ui.Column(c).Gap(spaceXS).Grow(1).Children(func() {
									ui.Text(c, it.Title).FontSize(fontTitle).NoWrap()
									sub := it.Author
									if sub == "" {
										sub = it.Tname
									}
									if sub != "" {
										ui.Text(c, sub).FontSize(fontCaption).TextColor(t.TextMuted).NoWrap()
									}
								})
								if it.Extra.DoubanScore != "" {
									ui.Text(c, "豆瓣 "+it.Extra.DoubanScore).FontSize(fontCaption).TextColor(t.TextMuted)
								}
							})
					}
				}
			})
		} else {
			// 热搜
			ui.Column(c).Gap(spaceMD).Children(func() {
				sectionHeader(c, icon("flame"), "热搜榜", nil)
				switch {
				case s.hotErr != "":
					ui.Text(c, "加载失败："+s.hotErr).FontSize(fontCaption).TextColor(t.TextMuted)
				case s.hot == nil:
					ui.Spinner(c)
				default:
					for gi := range s.hot.RecommendMap {
						g := &s.hot.RecommendMap[gi]
						for i := range g.List {
							it := g.List[i]
							ui.Row(c).Gap(spaceMD).AlignItems(ui.Center).Padding(spaceSM, 0).
								OnClick(func() { s.query = it.Name; a.loadSuggest() }).
								Children(func() {
									ui.Textf(c, "%d", it.Rank).FontSize(fontBody).TextColor(t.TextMuted).Width(22)
									ui.Text(c, it.Name).FontSize(fontTitle).Grow(1).NoWrap()
									if it.IsHot == 1 {
										ui.Text(c, "热").FontSize(fontCaption).TextColor(ui.Hex("#e07a5f"))
									}
								})
						}
					}
				}
			})
		}
	})

	if s.hot == nil && s.hotErr == "" && !s.loading && a.win != nil {
		a.loadHot()
	}
	// 输入变化时重新联想（以已联想的查询串为准，避免每帧重复请求）
	if q := strings.TrimSpace(s.query); q != "" && q != s.loadedQuery && !s.loading && s.sugErr == "" && a.win != nil {
		a.loadSuggest()
	}
}

func (a *app) loadHot() {
	s := &a.search
	s.loading = true
	a.win.Invalidate()
	go func() {
		hot, err := activeService().SearchHot()
		a.win.Update(func() {
			s.loading = false
			if err != nil {
				if a.authBounce(err) {
					return
				}
				s.hotErr = err.Error()
				return
			}
			s.hot = hot
		})
	}()
}

func (a *app) loadSuggest() {
	s := &a.search
	if strings.TrimSpace(s.query) == "" {
		return
	}
	s.loading = true
	a.win.Invalidate()
	q := s.query
	go func() {
		resp, err := activeService().SearchSuggest(q, 10)
		a.win.Update(func() {
			s.loading = false
			s.loadedQuery = q // 失败也记为已查询，避免每帧重试
			if err != nil {
				if a.authBounce(err) {
					return
				}
				s.sugErr = err.Error()
				return
			}
			s.sugErr = ""
			s.sugs = s.sugs[:0]
			if resp != nil {
				for _, g := range resp.List {
					s.sugs = append(s.sugs, g.List...)
				}
			}
		})
	}()
}
