package main

import (
	"dedao-mygo/services"

	"github.com/egoist/mygo/ui"
)

// 排行榜页。对应 webui 的 DedaoLeaderboardPage：榜单分组 → 榜单 → 条目。

type rankState struct {
	loading bool
	err     string

	base     *services.RankSquareBaseInfo
	groupIdx int
	typeIdx  int

	board     *services.RankListData
	boardErr  string
	boardLoad bool

	items        []services.RankItemCard
	rankSelected int
	listState    ui.ListState
}

func (a *app) rankPage(c *ui.Context) {
	s := &a.rank
	t := c.Theme()

	ui.Column(c).Fill().Padding(spaceXL, space2XL).Gap(spaceXL).Children(func() {
		ui.Text(c, "排行榜").FontSize(fontHeading).FontWeight(weightSemibold)

		switch {
		case s.err != "":
			ui.Column(c).Fill().Center().Gap(spaceMD).Grow(1).Children(func() {
				ui.Text(c, "加载失败").TextColor(t.TextMuted)
				ui.Text(c, s.err).FontSize(fontBody).TextColor(t.TextMuted).MaxWidth(480).TextAlign(ui.Center)
				ui.Button(c, "重试").OnClick(a.loadRankBase)
			})
		case s.base == nil:
			skeletonRows(c, 6) // 骨架
		default:
			// 榜单分组（如 课程 / 电子书 / 听书）
			groupNames := make([]string, 0, len(s.base.NavList))
			for _, g := range s.base.NavList {
				groupNames = append(groupNames, g.Name)
			}
			if len(groupNames) > 0 {
				// 横向可滚动，分组过多时也不被裁掉
				ui.ScrollHorizontal(c).Children(func() {
					if ui.Segmented(c, &s.groupIdx, groupNames...).Changed() {
						s.typeIdx = 0
						s.board = nil
						s.boardErr = ""
						s.boardLoad = false
					}
				})
			}
			// 组内榜单切换
			if s.groupIdx < len(s.base.NavList) {
				g := &s.base.NavList[s.groupIdx]
				if len(g.RankTypeList) > 0 {
					names := make([]string, 0, len(g.RankTypeList))
					for _, rt := range g.RankTypeList {
						names = append(names, rt.Title)
					}
					// 榜单名较多时横向滚动；Key 换组后回到起点
					ui.ScrollHorizontal(c).Key(g.Name).Gap(10).Children(func() {
						if ui.Segmented(c, &s.typeIdx, names...).Changed() {
							s.board = nil
							s.boardErr = ""
							s.boardLoad = false
						}
					})
					if s.typeIdx < len(g.RankTypeList) {
						a.rankBoardView(c, g.RankTypeList[s.typeIdx].RankID)
					}
				}
			}
		}
	})

	if !s.loading && s.base == nil && s.err == "" && a.win != nil {
		a.loadRankBase()
	}
}

func (a *app) rankBoardView(c *ui.Context, rankType int) {
	s := &a.rank
	t := c.Theme()

	switch {
	case s.boardErr != "":
		ui.Text(c, "榜单加载失败："+s.boardErr).FontSize(fontBody).TextColor(t.TextMuted)
	case s.board == nil:
		ui.Spinner(c)
	default:
		s.listState.Selected = &s.rankSelected
		s.listState.Key = func(i int) any { return s.items[i].ProductID }
		list := ui.List(c, &s.listState, len(s.items), func(i int) {
			it := &s.items[i]
			ui.Row(c).Padding(spaceSM, spaceXS).Gap(spaceLG).AlignItems(ui.Center).Children(func() {
				ui.Textf(c, "%d", i+1).FontSize(fontTitle).FontWeight(weightSemibold).
					TextColor(rankColor(i)).Width(28).TextAlign(ui.Center)
				cover(c, a, firstNonEmpty(it.IndexImg, it.Logo, it.SquareImg), 44, 44, 6)
				ui.Column(c).Gap(spaceXS).Grow(1).Children(func() {
					ui.Text(c, it.Title).FontSize(fontTitle).NoWrap()
					if it.Author != "" {
						ui.Text(c, it.Author).FontSize(fontCaption).TextColor(t.TextMuted).NoWrap()
					}
				})
				if it.TypeName != "" {
					ui.Text(c, it.TypeName).FontSize(fontCaption).TextColor(t.TextMuted)
				}
			})
		}).Grow(1)
		if list.Changed() {
			s.rankSelected = -1
		}
		list.Children(func() {
			if len(s.items) == 0 {
				ui.Text(c, "暂无榜单数据").TextColor(t.TextMuted).Padding(24)
			}
		})
	}

	if !s.boardLoad && s.board == nil && s.boardErr == "" && a.win != nil {
		a.loadRankBoard(rankType)
	}
}

func rankColor(i int) ui.Color {
	switch i {
	case 0:
		return ui.Hex("#e07a5f")
	case 1:
		return ui.Hex("#b5893b")
	case 2:
		return ui.Hex("#8a8a8a")
	default:
		return ui.Hex("#c0c0c0")
	}
}

func (a *app) loadRankBase() {
	s := &a.rank
	s.loading = true
	a.win.Invalidate()
	go func() {
		base, err := activeService().RankSquareBaseInfo()
		a.win.Update(func() {
			s.loading = false
			if err != nil {
				if a.authBounce(err) {
					return
				}
				s.err = err.Error()
				return
			}
			s.base = base
		})
	}()
}

func (a *app) loadRankBoard(rankType int) {
	s := &a.rank
	s.boardLoad = true
	a.win.Invalidate()
	go func() {
		board, err := activeService().RankListData(rankType)
		a.win.Update(func() {
			s.boardLoad = false
			if err != nil {
				if a.authBounce(err) {
					return
				}
				s.boardErr = err.Error()
				return
			}
			s.board = board
			s.items = nil
			if board != nil {
				for _, b := range board.List {
					s.items = append(s.items, b.List...)
				}
			}
		})
	}()
}
