package main

import (
	"fmt"
	"net/url"

	"dedao-mygo/services"

	"github.com/egoist/mygo/ui"
)

// 已购列表。对应 webui 的 PurchasedCollectionPage + 四个分类页面：
// 课程（bauhinia）/ 电子书（ebook）/ 听书（odob）/ 锦囊（compass）
// 共用同一套布局，category 决定接口参数、筛选与条目操作；
// 各分类独立状态（对齐 webui 的四个路由），卡片/列表视图按分类记忆。

const purchasedPageSize = 20

type purchasedCat struct {
	title     string // 页面标题
	itemLabel string // 条目类型角标
	empty     string // 空态主文案
}

var purchasedCats = map[string]purchasedCat{
	services.CateCourse:    {"已购课程", "课程", "当前没有可展示的已购课程"},
	services.CateEbook:     {"已购电子书", "电子书", "当前没有可展示的已购电子书"},
	services.CateAudioBook: {"已购听书", "听书", "当前没有可展示的已购听书"},
	services.CateAce:       {"已购锦囊", "锦囊", "当前没有可展示的已购锦囊"},
}

type purchasedState struct {
	loaded      bool
	loading     bool
	loadingMore bool
	err         string
	gen         int // 筛选/分组切换的代际号，丢弃迟到旧响应

	filterLoaded bool
	filters      []services.NavbarChild // 二级筛选（含注入的「全部」）
	filter       string                 // 当前筛选，"all" 或 navbar child

	total int
	page  int
	items []services.Course
	keys  map[string]bool // 追加分页去重

	groupActive bool
	groupID     int
	groupTitle  string
}

func (a *app) purchasedStateFor(cat string) *purchasedState {
	s := a.purchases[cat]
	if s == nil {
		s = &purchasedState{filter: services.CatAll, keys: map[string]bool{}}
		a.purchases[cat] = s
	}
	return s
}

func (a *app) purchasedPage(c *ui.Context, cat string) {
	s := a.purchasedStateFor(cat)
	cfg := purchasedCats[cat]
	t := c.Theme()
	listView := a.prefs.ListViews[cat]

	total := s.total
	if s.groupActive {
		total = len(s.items)
	}
	sub := ""
	if total > 0 && !s.groupActive {
		sub = fmt.Sprintf("共 %d 项", total)
	}

	ui.Column(c).Fill().Padding(spaceXL, space2XL).Gap(spaceMD).Children(func() {
		// 标题行：标题 + 加载小转圈 + 数量 + 视图切换
		ui.Row(c).Gap(spaceMD).AlignItems(ui.Center).Children(func() {
			ui.Text(c, cfg.title).FontSize(fontHeading).FontWeight(weightSemibold).Grow(1)
			if s.loading && len(s.items) > 0 {
				ui.Spinner(c)
			}
			if sub != "" {
				ui.Text(c, sub).FontSize(fontCaption).TextColor(t.TextMuted)
			}
			viewName := "切换列表"
			if listView {
				viewName = "切换卡片"
			}
			ui.Button(c, viewName).OnClick(func() {
				a.setListView(cat, !a.prefs.ListViews[cat])
			})
		})

		// 分组模式条 / 二级筛选 chips
		if s.groupActive {
			ui.Row(c).Gap(spaceMD).AlignItems(ui.Center).Children(func() {
				ui.Button(c, "返回全部").OnClick(func() {
					s.groupActive = false
					s.groupID = 0
					s.groupTitle = ""
					a.loadPurchased(cat, true)
				})
				if s.groupTitle != "" {
					ui.Text(c, s.groupTitle).FontSize(fontTitle).TextColor(t.TextMuted).Grow(1)
				}
			})
		} else if len(s.filters) > 0 {
			ui.Row(c).Wrap().Gap(spaceSM).Children(func() {
				for _, f := range s.filters {
					label := f.Name
					if f.ShowCount && f.Count > 0 {
						label = fmt.Sprintf("%s (%d)", f.Name, f.Count)
					}
					if chip(c, label, s.filter == f.Filter) {
						if f.Filter != s.filter {
							s.filter = f.Filter
							a.loadPurchased(cat, true)
						}
					}
				}
			})
		}

		switch {
		case s.err != "":
			ui.Column(c).Fill().Center().Gap(spaceMD).Grow(1).Children(func() {
				ui.Text(c, "加载失败").TextColor(t.TextMuted)
				ui.Text(c, s.err).FontSize(fontBody).TextColor(t.TextMuted).MaxWidth(480).TextAlign(ui.Center)
				ui.Button(c, "重试").OnClick(func() { a.loadPurchased(cat, true) })
			})
		case s.items == nil && (s.loading || !s.loaded):
			skeletonCards(c, 4, 2, 150)
		default:
			ui.Scroll(c).Grow(1).Children(func() {
				ui.Column(c).Fill().Gap(spaceMD).Padding(0, 0, 24, 0).Children(func() {
					if listView {
						a.purchasedRows(c, cat, s, cfg)
					} else {
						a.purchasedCardGrid(c, cat, s, cfg)
					}
					if len(s.items) == 0 {
						ui.Column(c).Fill().Center().Gap(spaceSM).Padding(40).Children(func() {
							ui.Text(c, cfg.empty).FontSize(fontBody)
							if cat == services.CateAce {
								ui.Text(c, "锦囊在应用内仅作展示").FontSize(fontBody).TextColor(t.TextMuted)
							}
						})
					}
					// 手动加载更多（webui 同款）
					if !s.groupActive && s.items != nil && len(s.items) < s.total {
						ui.Row(c).Center().Padding(8).Children(func() {
							if s.loadingMore {
								ui.Spinner(c)
							} else {
								ui.Button(c, "加载更多").OnClick(func() { a.loadPurchased(cat, false) })
							}
						})
					}
				})
			})
		}
	})

	if !s.loaded && !s.loading && s.err == "" && a.win != nil {
		a.loadPurchased(cat, true)
	}
}

// ---------- 卡片视图 ----------

// purchasedCardGrid 卡片网格：每行 3 张等宽卡，封面在上、内容在下。
// 锦囊条目不可点（webui isItemInteractive=false）。
func (a *app) purchasedCardGrid(c *ui.Context, cat string, s *purchasedState, cfg purchasedCat) {
	t := c.Theme()
	cols := 3
	ebook := cat == services.CateEbook
	coverH := float32(150)
	if ebook {
		coverH = 190 // 竖版 3:4 封面更高
	}
	for r := 0; r*cols < len(s.items); r++ {
		start := r * cols
		ui.Row(c).Gap(spaceMD).Padding(2).AlignItems(ui.Stretch).Children(func() {
			for k := start; k < start+cols; k++ {
				if k >= len(s.items) {
					ui.Box(c).Grow(1)
					continue
				}
				it := &s.items[k]
				interactive := cat != services.CateAce
				card := ui.Box(c.Key(purchasedItemKey(it))).Grow(1)
				if interactive {
					card = card.OnClick(func() { a.openPurchasedItem(cat, it) })
				}
				card.Children(func() {
					ui.Column(c).Children(func() {
						purchasedCover(c, a, it, 0, coverH, 8, ebook)
						ui.Column(c).Padding(spaceMD, spaceLG, spaceMD, spaceLG).Gap(6).Children(func() {
							purchasedBadge(c, cfg.itemLabel, it, t)
							ui.Text(c, purchasedTitle(it)).FontSize(fontTitle).MaxLines(2)
							if intro := purchasedIntro(it); intro != "" {
								ui.Text(c, intro).FontSize(fontCaption).TextColor(t.TextMuted).MaxLines(2)
							}
							purchasedMetaRow(c, cat, it, t)
							if p := it.Progress; p > 0 && !it.IsGroup {
								ui.Progress(c, float64(p)/100)
							}
							if interactive {
								ui.Row(c).Gap(spaceSM).Padding(4, 0, 0, 0).Children(func() {
									a.purchasedActions(c, cat, it)
								})
							}
						})
					})
				})
			}
		})
	}
}

// purchasedRows 列表视图：封面在左、内容在中、操作在下。
func (a *app) purchasedRows(c *ui.Context, cat string, s *purchasedState, cfg purchasedCat) {
	t := c.Theme()
	ebook := cat == services.CateEbook
	coverW, coverH := float32(96), float32(96)
	if ebook {
		coverW, coverH = 78, 104
	}
	for i := range s.items {
		it := &s.items[i]
		interactive := cat != services.CateAce
		row := ui.Box(c.Key(purchasedItemKey(it)))
		if interactive {
			row = row.OnClick(func() { a.openPurchasedItem(cat, it) })
		}
		row.Children(func() {
			ui.Row(c).Padding(spaceMD).Gap(spaceMD).AlignItems(ui.Center).Children(func() {
				purchasedCover(c, a, it, coverW, coverH, 8, ebook)
				ui.Column(c).Gap(6).Grow(1).Children(func() {
					ui.Row(c).Gap(spaceSM).AlignItems(ui.Center).Children(func() {
						purchasedBadge(c, cfg.itemLabel, it, t)
						ui.Text(c, purchasedTitle(it)).FontSize(fontBody).Grow(1).NoWrap()
					})
					if intro := purchasedIntro(it); intro != "" {
						ui.Text(c, intro).FontSize(fontCaption).TextColor(t.TextMuted).MaxLines(2)
					}
					purchasedMetaRow(c, cat, it, t)
					if p := it.Progress; p > 0 && !it.IsGroup {
						ui.Progress(c, float64(p)/100)
					}
					if interactive {
						ui.Row(c).Gap(spaceSM).Padding(2, 0, 0, 0).Children(func() {
							a.purchasedActions(c, cat, it)
						})
					}
				})
			})
			hairline(c)
		})
	}
}

// ---------- 条目元素 ----------

// purchasedCover 条目封面：ebook 用 object-contain（带内边距，封面完整显示），
// 其余用 object-cover 裁切；w=0 表示占满卡片宽。
func purchasedCover(c *ui.Context, a *app, it *services.Course, w, h, radius float32, contain bool) {
	url := normalizeURL(it.Icon)
	inner := func() {
		if src := a.image(url); src != nil {
			img := ui.Image(c, src).Height(h).Fit(ui.Cover).Radius(radius)
			if w > 0 {
				img.Size(w, h)
			} else {
				img.MaxWidthPercent(100)
			}
			if contain {
				img.Fit(ui.Contain)
			}
			return
		}
		box := ui.Box(c).Height(h).Radius(radius).Background(c.Theme().SurfaceHover)
		if w > 0 {
			box.Size(w, h)
		}
	}
	if contain && w > 0 {
		// 电子书封面留白居中（webui aspect-3/4 p-3 object-contain）
		ui.Box(c).Size(w, h).Padding(8).Center().Children(inner)
		return
	}
	inner()
}

// purchasedBadge 类型角标：内容分组 / 类型名。
func purchasedBadge(c *ui.Context, label string, it *services.Course, t *ui.Theme) {
	text := label
	if it.IsGroup {
		text = "内容分组"
	}
	ui.Text(c, text).FontSize(fontMicro).FontWeight(weightMedium).TextColor(t.TextMuted).NoWrap()
}

func purchasedTitle(it *services.Course) string {
	if it.Title != "" {
		return it.Title
	}
	return "未命名内容"
}

func purchasedIntro(it *services.Course) string {
	if it.Intro != "" {
		return it.Intro
	}
	return it.ProductIntro
}

// purchasedMetaRow 主/次 meta 行：按分类取 webui 对应字段。
func purchasedMetaRow(c *ui.Context, cat string, it *services.Course, t *ui.Theme) {
	if it.IsGroup {
		// 分组：显示包含条数，不显示课程进度
		ui.Textf(c, "%d 项内容", it.CourseNum).FontSize(fontCaption).TextColor(t.TextMuted).NoWrap()
		return
	}
	var primary, secondary string
	switch cat {
	case services.CateCourse:
		primary = fmt.Sprintf("已更 %d/%d", it.PublishNum, it.CourseNum)
		secondary = fmt.Sprintf("%d%%", it.Progress)
	case services.CateEbook:
		primary = it.Author
		if it.Price != "" {
			secondary = "¥" + it.Price
		}
	case services.CateAudioBook:
		if it.Duration > 0 {
			primary = fmt.Sprintf("%d 分钟", (it.Duration+30)/60)
		}
	case services.CateAce:
		primary = it.Author
	}
	if primary == "" && secondary == "" {
		return
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		if primary != "" {
			ui.Text(c, primary).FontSize(fontCaption).TextColor(t.TextMuted).NoWrap()
		}
		if secondary != "" {
			ui.Text(c, secondary).FontSize(fontCaption).TextColor(t.TextMuted).NoWrap()
		}
	})
}

// purchasedActions 条目操作按钮（webui renderActions 对应）。
func (a *app) purchasedActions(c *ui.Context, cat string, it *services.Course) {
	title := purchasedTitle(it)
	enid := it.Enid
	switch cat {
	case services.CateCourse:
		ui.Button(c, "详情").OnClick(func() { a.openPurchasedItem(cat, it) })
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
		if it.IsGroup {
			ui.Button(c, "进入分组").OnClick(func() { a.openPurchasedItem(cat, it) })
			return
		}
		ui.PrimaryButton(c, "阅读").OnClick(func() {
			a.router.Push("/ebook/" + enid + "/read?title=" + url.QueryEscape(title))
		})
		ui.Button(c, "详情").OnClick(func() { a.router.Push("/ebook/" + enid + "?title=" + url.QueryEscape(title)) })
		ui.Button(c, "书评").OnClick(func() {
			a.router.Push("/ebook/" + enid + "/comments?title=" + url.QueryEscape(title))
		})
	case services.CateAudioBook:
		if it.IsGroup || it.Type == 1013 {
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

// openPurchasedItem 点条目主体打开：分组进入分组模式，其余按分类路由。
func (a *app) openPurchasedItem(cat string, it *services.Course) {
	if it.IsGroup {
		s := a.purchasedStateFor(cat)
		gid := it.GroupID
		if gid == 0 {
			gid = it.ID
		}
		if gid == 0 {
			return
		}
		s.groupActive = true
		s.groupID = gid
		s.groupTitle = purchasedTitle(it)
		a.loadPurchased(cat, true)
		return
	}
	switch cat {
	case services.CateCourse:
		if it.Enid != "" {
			a.router.Push("/course/" + it.Enid)
		}
	case services.CateEbook:
		if it.Enid != "" {
			a.router.Push("/ebook/" + it.Enid + "?title=" + url.QueryEscape(purchasedTitle(it)))
		}
	case services.CateAudioBook:
		if it.Enid == "" {
			return
		}
		if it.Type == 1013 {
			a.router.Push("/audio-group/" + it.Enid)
			return
		}
		a.router.Push("/audio/" + it.Enid)
	}
	// 锦囊：仅展示
}

func purchasedItemKey(it *services.Course) string {
	if it.Enid != "" {
		return it.Enid
	}
	return fmt.Sprint(it.ID)
}

// ---------- 数据 ----------

// loadPurchased 拉取已购列表与二级筛选。reset=true 回第一页并刷新筛选/分组；
// false 追加下一页。协程前快照全部参数。
func (a *app) loadPurchased(cat string, reset bool) {
	s := a.purchasedStateFor(cat)
	if reset {
		s.gen++
		s.loading = true
		s.err = ""
	} else {
		if s.loadingMore {
			return
		}
		s.loadingMore = true
	}
	if a.win != nil {
		a.win.Invalidate()
	}

	needFilters := reset && !s.filterLoaded
	filter := s.filter
	groupID := 0
	if s.groupActive {
		groupID = s.groupID
	}
	page := 1
	if !reset {
		page = s.page + 1
	}
	gen := s.gen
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
			// 筛选取不到不阻塞列表
			if err != nil {
				err = nil
			}
		}
		if err == nil {
			if groupID > 0 {
				list, err = service.CourseGroupListWithFilter(cat, "study", filter, groupID, page, purchasedPageSize)
			} else {
				list, err = service.CourseListWithFilter(cat, "study", filter, page, purchasedPageSize)
			}
		}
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
				s.filterLoaded = s.filterLoaded || filters != nil
				if filters != nil {
					s.filters = filters
				}
				s.items = nil
				s.keys = map[string]bool{}
				s.page = 1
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
				for i := range list.List {
					it := list.List[i]
					key := purchasedItemKey(&it)
					if s.keys[key] {
						continue
					}
					s.keys[key] = true
					s.items = append(s.items, it)
				}
				s.total = list.Total
			}
			s.loaded = true
			s.err = ""
		})
	}()
}

// ensureAllFilter 二级筛选缺「全部」时注入（webui 同款）。
func ensureAllFilter(options []services.NavbarChild) []services.NavbarChild {
	for _, o := range options {
		if o.Filter == services.CatAll {
			return options
		}
	}
	out := make([]services.NavbarChild, 0, len(options)+1)
	out = append(out, services.NavbarChild{Name: "全部", Filter: services.CatAll})
	return append(out, options...)
}
