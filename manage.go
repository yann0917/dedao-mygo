package main

import (
	"fmt"

	"dedao-mygo/services"

	"github.com/egoist/mygo/ui"
)

// 已购管理（/purchased/manage）。对应 webui 的 PurchasedManagePage：
// 课程/听书/电子书/锦囊四张表合成一页：二级筛选 + 分页 + 状态列 +
// 逐条操作（详情/分组/播放/文稿/下载）。与已购列表页共用下载入口。

const (
	manageDefaultSize = 20
	manageTabCourse   = 0
	manageTabEbook    = 1
	manageTabAudio    = 2
	manageTabCompass  = 3
)

var manageTabCats = []string{services.CateCourse, services.CateEbook, services.CateAudioBook, services.CateAce}

type manageTabState struct {
	loaded       bool
	loading      bool
	err          string
	gen          int
	filterLoaded bool
	filters      []services.NavbarChild
	filter       string

	page      int
	size      int
	total     int
	items     []services.Course
	groupMode bool
	groupID   int
	groupName string
}

type manageState struct {
	tab  int
	tabs [4]manageTabState
}

func (a *app) managePage(c *ui.Context) {
	s := &a.manage
	t := c.Theme()
	ts := &s.tabs[s.tab]

	ui.Column(c).Fill().Padding(spaceLG, space2XL).Gap(spaceMD).Children(func() {
		ui.Row(c).Gap(spaceMD).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "已购管理").FontSize(fontHeading).FontWeight(weightSemibold).Grow(1)
			if ts.loading {
				ui.Spinner(c)
			}
			if ts.total > 0 && !ts.groupMode {
				ui.Textf(c, "共 %d 项", ts.total).FontSize(fontCaption).TextColor(t.TextMuted)
			}
		})

		// 四分类 tab
		ui.Row(c).Children(func() {
			idx := s.tab
			if ui.Segmented(c, &idx, "课程", "电子书", "听书", "锦囊").Changed() && idx != s.tab {
				s.tab = idx
				nt := &s.tabs[s.tab]
				if !nt.loaded && !nt.loading && a.win != nil {
					a.loadManage(s.tab, true)
				}
			}
		})

		// 筛选 / 分组条
		if ts.groupMode {
			ui.Row(c).Gap(spaceMD).AlignItems(ui.Center).Children(func() {
				ui.Button(c, "返回全部").OnClick(func() {
					ts.groupMode = false
					ts.groupID = 0
					ts.groupName = ""
					a.loadManage(s.tab, true)
				})
				if ts.groupName != "" {
					ui.Text(c, ts.groupName).FontSize(fontTitle).TextColor(t.TextMuted).Grow(1)
				}
			})
		} else if len(ts.filters) > 0 {
			ui.Row(c).Wrap().Gap(spaceSM).Children(func() {
				for _, f := range ts.filters {
					label := f.Name
					if f.ShowCount && f.Count > 0 {
						label = fmt.Sprintf("%s (%d)", f.Name, f.Count)
					}
					if chip(c, label, ts.filter == f.Filter) {
						if f.Filter != ts.filter {
							ts.filter = f.Filter
							a.loadManage(s.tab, true)
						}
					}
				}
			})
		}

		switch {
		case ts.err != "":
			ui.Column(c).Fill().Center().Gap(spaceMD).Grow(1).Children(func() {
				ui.Text(c, "加载失败").TextColor(t.TextMuted)
				ui.Text(c, ts.err).FontSize(fontBody).TextColor(t.TextMuted).MaxWidth(480).TextAlign(ui.Center)
				ui.Button(c, "重试").OnClick(func() { a.loadManage(s.tab, true) })
			})
		case ts.items == nil && ts.loading:
			ui.Column(c).Fill().Center().Grow(1).Children(func() { ui.Spinner(c) })
		case len(ts.items) == 0:
			ui.Column(c).Fill().Center().Gap(spaceSM).Grow(1).Children(func() {
				ui.Text(c, "这个分类下还没有内容").FontSize(fontBody)
			})
		default:
			a.manageTable(c, s, ts)
			a.managePager(c, s, ts)
		}
	})

	if !ts.loaded && !ts.loading && ts.err == "" && a.win != nil {
		a.loadManage(s.tab, true)
	}
}

// manageTable 条目表：虚拟化 List 直接放在页面列下（不嵌 Scroll）。
func (a *app) manageTable(c *ui.Context, s *manageState, ts *manageTabState) {
	t := c.Theme()
	cat := manageTabCats[s.tab]
	cfg := purchasedCats[cat]

	ui.List(c, nil, len(ts.items), func(i int) {
		it := &ts.items[i]
		ui.Row(c.Key(manageItemKey(it))).Padding(spaceMD, spaceXS).Gap(spaceMD).AlignItems(ui.Center).Children(func() {
			// 内容列
			cover(c, a, it.Icon, 52, 52, 6)
			ui.Column(c).Gap(spaceXS).Grow(1).Children(func() {
				ui.Row(c).Gap(spaceSM).AlignItems(ui.Center).Children(func() {
					ui.Text(c, purchasedTitle(it)).FontSize(fontTitle).Grow(1).NoWrap()
					purchasedBadge(c, cfg.itemLabel, it, t)
					if it.Type == 1013 {
						ui.Text(c, "合集").FontSize(fontMicro).FontWeight(weightMedium).
							TextColor(t.TextMuted).NoWrap()
					}
				})
				if it.Author != "" {
					ui.Text(c, it.Author).FontSize(fontCaption).TextColor(t.TextMuted).NoWrap()
				}
			})
			// 状态列
			ui.Column(c).Width(140).Gap(spaceXS).Children(func() {
				switch {
				case it.IsGroup:
					ui.Textf(c, "%d 项内容", it.CourseNum).FontSize(fontCaption).TextColor(t.TextMuted)
				case it.Progress > 0:
					ui.Progress(c, float64(it.Progress)/100)
					ui.Textf(c, "已学 %d%%", it.Progress).FontSize(fontCaption).TextColor(t.TextMuted)
				case cat == services.CateCourse && it.IsFinished == 1:
					ui.Text(c, "已学完").FontSize(fontCaption).TextColor(ui.Hex("#4a9d6e"))
				default:
					ui.Text(c, "未开始").FontSize(fontCaption).TextColor(t.TextMuted)
				}
			})
			// 操作列
			ui.Row(c).Gap(spaceSM).Children(func() {
				a.manageActions(c, cat, ts, it)
			})
		})
	}).Grow(1)
}

// manageActions 逐条操作（锦囊仅展示）。
func (a *app) manageActions(c *ui.Context, cat string, ts *manageTabState, it *services.Course) {
	title := purchasedTitle(it)
	enid := it.Enid
	open := func() { a.openPurchasedItem(cat, it) }

	if cat == services.CateAce {
		return
	}
	if it.IsGroup {
		ui.Button(c, "进入分组").OnClick(func() { open() })
		return
	}
	switch cat {
	case services.CateCourse:
		ui.Button(c, "详情").OnClick(open)
		ui.MenuButton(c, "下载", func(m *ui.Menu) {
			if m.Item("音频").Chosen() {
				a.startCourseDownload(enid, title, 1, true, 0)
			}
			if m.Item("PDF").Chosen() {
				a.startCourseDownload(enid, title, 2, true, 0)
			}
			if m.Item("MD").Chosen() {
				a.startCourseDownload(enid, title, 3, true, 0)
			}
		})
	case services.CateEbook:
		ui.PrimaryButton(c, "阅读").OnClick(func() {
			a.router.Push("/ebook/" + enid + "/read?title=" + purchasedTitle(it))
		})
		ui.Button(c, "详情").OnClick(open)
	case services.CateAudioBook:
		if it.Type == 1013 {
			ui.Button(c, "查看合集").OnClick(func() {
				a.router.Push("/audio-group/" + enid)
			})
			return
		}
		ui.Button(c, "播放").OnClick(func() { a.playOdobByEnid(enid) })
		if it.AudioDetail != nil && it.AudioDetail.AliasID != "" {
			alias := it.AudioDetail.AliasID
			ui.Button(c, "文稿").OnClick(func() {
				a.router.Push("/article/" + alias + "?type=2")
			})
		}
	}
}

// managePager 分页条：页大小 + 上一页/下一页 + 页码。
func (a *app) managePager(c *ui.Context, s *manageState, ts *manageTabState) {
	t := c.Theme()
	if ts.total <= 0 {
		return
	}
	totalPages := (ts.total + ts.size - 1) / ts.size
	if totalPages <= 1 && ts.size == manageDefaultSize {
		return
	}
	ui.Row(c).Gap(spaceMD).AlignItems(ui.Center).Center().Children(func() {
		ui.Text(c, "每页").FontSize(fontCaption).TextColor(t.TextMuted)
		idx := 0
		switch ts.size {
		case 10:
			idx = 0
		case 50:
			idx = 2
		default:
			idx = 1
		}
		if ui.Segmented(c, &idx, "10", "20", "50").Changed() {
			sizes := []int{10, 20, 50}
			if sizes[idx] != ts.size {
				ts.size = sizes[idx]
				a.loadManage(s.tab, true)
			}
		}
		ui.Box(c).Width(16)
		ui.Button(c, "上一页").Disabled(ts.page <= 1).OnClick(func() {
			if ts.page > 1 {
				ts.page--
				a.loadManage(s.tab, true)
			}
		})
		ui.Textf(c, "第 %d / %d 页", ts.page, totalPages).FontSize(fontBody)
		ui.Button(c, "下一页").Disabled(ts.page >= totalPages).OnClick(func() {
			if ts.page < totalPages {
				ts.page++
				a.loadManage(s.tab, true)
			}
		})
	})
}

func manageItemKey(it *services.Course) string {
	if it.Enid != "" {
		return it.Enid
	}
	return fmt.Sprint(it.ID)
}

// loadManage 拉取当前 tab 的列表与筛选。page/size/filter/group 以参数快照进协程。
func (a *app) loadManage(tab int, reset bool) {
	if a.win == nil {
		return
	}
	s := &a.manage
	ts := &s.tabs[tab]
	cat := manageTabCats[tab]
	if reset {
		ts.gen++
		ts.loading = true
		ts.err = ""
	}
	if a.win != nil {
		a.win.Invalidate()
	}

	needFilters := reset && !ts.filterLoaded
	filter := ts.filter
	if filter == "" {
		filter = services.CatAll
	}
	size := ts.size
	if size == 0 {
		size = manageDefaultSize
	}
	page := ts.page
	if page == 0 {
		page = 1
	}
	groupID := 0
	if ts.groupMode {
		groupID = ts.groupID
	}
	gen := ts.gen
	service := activeService()

	go func() {
		var (
			filters []services.NavbarChild
			list    *services.CourseList
			err     error
		)
		if needFilters {
			var nav *services.NavbarData
			nav, err = service.GetNavbar()
			if err == nil && nav != nil {
				for _, item := range nav.List {
					if item.Category == cat {
						filters = ensureAllFilter(item.Children)
						break
					}
				}
			}
			if err != nil {
				err = nil // 筛选取不到不阻塞列表
			}
		}
		if err == nil {
			if groupID > 0 {
				list, err = service.CourseGroupListWithFilter(cat, "study", filter, groupID, page, size)
			} else {
				list, err = service.CourseListWithFilter(cat, "study", filter, page, size)
			}
		}
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if tab != s.tab {
				return // 已切走，丢弃
			}
			tts := &s.tabs[tab]
			tts.loading = false
			if gen != tts.gen {
				return
			}
			if err != nil {
				tts.err = err.Error()
				return
			}
			tts.filterLoaded = tts.filterLoaded || filters != nil
			if filters != nil {
				tts.filters = filters
			}
			tts.items = nil
			if list != nil {
				tts.items = list.List
				tts.total = list.Total
			} else {
				tts.total = 0
			}
			tts.page = page
			tts.size = size
			tts.loaded = true
			tts.err = ""
		})
	}()
}
