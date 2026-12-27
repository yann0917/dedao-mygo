package main

import (
	"fmt"
	"strings"

	"dedao-mygo/services"

	"github.com/egoist/mygo/ui"
)

// 分类发现页（webui CategoryPage，/pc/label/v2/algo 接口）：
// 产品类型 + 导航（一级/二级标签）+ 排序 + 产品网格 + 手动「加载更多」。
// 接口坑（与 webui useCategoryExplorer 一致）：
//   - id 恒为 0，去重按 id_out-product_id-name；
//   - 翻页有 1 条重叠，统一在追加时过滤；
//   - request_id 必须随响应回传到下一次请求。

const algoPageSize = 18

type algoState struct {
	loaded  bool
	loading bool // 首次 / 切换筛选
	err     string
	gen     int // 切换筛选的代际号，丢弃迟到旧响应

	filter      *services.AlgoFilterResp
	productType string // product_types 的 option.Value
	sort        string
	navID       string // navigation_id（一级导航 option.Value）
	navName     string // classfc_name（一级导航 option.Name）
	labelID     string // 二级标签 option.Value

	navLabel  string // Select 绑定用：一级导航显示名
	subLabel  string // Select 绑定用：二级标签显示名
	sortLabel string // Select 绑定用：排序显示名

	products []services.AlgoProduct
	keys     map[string]bool
	reqID    string
	page     int
	hasMore  bool
	total    int

	moreLoading bool
}

func (s *algoState) param(page int) services.AlgoFilterParam {
	name := s.navName
	if name == "" {
		name = "全部"
	}
	pt := s.productType
	if pt == "" {
		pt = "66"
	}
	sort := s.sort
	if sort == "" {
		sort = "HOT"
	}
	return services.AlgoFilterParam{
		ClassfcName:  name,
		LabelId:      s.labelID,
		NavType:      0,
		NavigationId: s.navID,
		Page:         page,
		PageSize:     algoPageSize,
		ProductTypes: pt,
		RequestId:    s.reqID,
		SortStrategy: sort,
	}
}

func (a *app) algoPage(c *ui.Context) {
	s := &a.algo
	t := c.Theme()

	ui.Column(c).Fill().Padding(spaceXL, space2XL).Gap(spaceLG).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(spaceMD).Children(func() {
			ui.Text(c, "分类发现").FontSize(fontHeading).FontWeight(weightSemibold).Grow(1)
			if s.loading && len(s.products) > 0 {
				ui.Spinner(c) // 切筛选保留旧列表，头部小转圈
			}
			if s.total > 0 {
				ui.Textf(c, "共 %d 个", s.total).FontSize(fontCaption).TextColor(t.TextMuted)
			}
		})

		if s.err != "" {
			ui.Column(c).Fill().Center().Gap(spaceMD).Grow(1).Children(func() {
				ui.Text(c, "加载失败").TextColor(t.TextMuted)
				ui.Text(c, s.err).FontSize(fontBody).TextColor(t.TextMuted).MaxWidth(480).TextAlign(ui.Center)
				ui.Button(c, "重试").OnClick(func() { a.loadAlgo(true) })
			})
		} else if s.filter == nil && s.loading {
			ui.Column(c).Fill().Center().Grow(1).Children(func() { ui.Spinner(c) })
		} else if s.filter != nil {
			a.algoFilters(c)
			a.algoGrid(c)
		}
	})

	if !s.loaded && !s.loading && s.err == "" && a.win != nil {
		a.loadAlgo(true)
	}
}

// algoFilters 筛选区：类型 / 排序用 Segmented，导航用两级 Select。
func (a *app) algoFilters(c *ui.Context) {
	s := &a.algo
	f := s.filter.Filter

	// 产品类型（66=课程 2=电子书 13=听书）
	if names, values := algoOptionRows(f.ProductTypes.Options); len(names) > 0 {
		idx := indexIn(values, s.productType)
		if idx < 0 {
			idx = 0
		}
		ui.Row(c).Gap(spaceMD).AlignItems(ui.Center).Children(func() {
			ui.Segmented(c, &idx, names...)
		})
		if idx < len(values) && values[idx] != s.productType {
			s.productType = values[idx]
			s.resetNav()
			a.loadAlgo(true)
		}
	}

	// 分类（一级导航 chips，Wrap 自动换行）——选项太多，不用下拉
	navNames, navValues := algoOptionRows(f.Navigations.Options)
	if len(navNames) > 0 {
		if s.navLabel == "" {
			s.navLabel, s.navID, s.navName = navNames[0], navValues[0], navNames[0]
		}
		ui.Row(c).Wrap().Gap(10).Children(func() {
			for _, o := range f.Navigations.Options {
				if o.Name == "" {
					continue
				}
				if chip(c, o.Name, o.Value == s.navID) {
					s.navID, s.navName, s.navLabel = o.Value, o.Name, o.Name
					s.labelID, s.subLabel = "", ""
					a.loadAlgo(true)
				}
			}
		})
		// 标签（二级）chips，随一级导航变化
		if subs := subOptionsOf(f.Navigations.Options, s.navID); len(subs) > 0 {
			if s.subLabel == "" {
				s.subLabel, s.labelID = subs[0].Name, subs[0].Value
			}
			ui.Row(c).Wrap().Gap(10).Children(func() {
				for _, o := range subs {
					if chip(c, o.Name, o.Value == s.labelID) {
						s.labelID, s.subLabel = o.Value, o.Name
						a.loadAlgo(true)
					}
				}
			})
		}
	}

	// 排序（一般只有最热/最新，用 Segmented）
	if names, values := algoOptionRows(f.SortStrategy.Options); len(names) > 0 {
		if s.sortLabel == "" {
			s.sortLabel, s.sort = names[0], values[0]
		}
		idx := indexIn(values, s.sort)
		if idx < 0 {
			idx = 0
		}
		ui.Row(c).Children(func() { // Row 内 natural 宽度，避免被拉伸全宽
			ui.Segmented(c, &idx, names...)
		})
		if idx < len(values) && values[idx] != s.sort {
			s.sortLabel, s.sort = names[idx], values[idx]
			a.loadAlgo(true)
		}
	}
}

// algoGrid 产品网格：两列卡片，虚拟化（GridView）。
func (a *app) algoGrid(c *ui.Context) {
	s := &a.algo
	t := c.Theme()

	if s.loading && len(s.products) == 0 {
		skeletonCards(c, 4, 2, 64) // 骨架：与产品卡同构
	} else if len(s.products) == 0 {
		ui.Column(c).Fill().Center().Grow(1).Children(func() {
			ui.Text(c, "这个分类下还没有内容").TextColor(t.TextMuted)
		})
	} else {
		// 两列卡片：List 行内两张 Grow 均分的卡片，宽度由容器决定，
		// 不会像 GridView 定宽瓦片那样挤压重叠。
		cols := 2
		rows := (len(s.products) + cols - 1) / cols
		ui.List(c, nil, rows, func(r int) {
			ui.Row(c).Gap(spaceMD).Padding(2).Children(func() {
				for k := r * cols; k < r*cols+cols; k++ {
					if k < len(s.products) {
						a.algoCard(c, &s.products[k])
					} else {
						ui.Box(c).Grow(1) // 奇数末行补位，保持两列对齐
					}
				}
			})
		}).Grow(1)

		// 手动加载更多（webui 教训：懒加载自动追加分页在此页不可靠）
		ui.Row(c).Center().Padding(6).Children(func() {
			switch {
			case s.moreLoading:
				ui.Spinner(c)
			case s.hasMore:
				ui.Button(c, "加载更多").OnClick(func() { a.loadAlgo(false) })
			default:
				ui.Text(c, "已经到底了").FontSize(fontCaption).TextColor(t.TextMuted)
			}
		})
	}
}

func (a *app) algoCard(c *ui.Context, item *services.AlgoProduct) {
	t := c.Theme()
	ui.Box(c.Key(item.IdOut)).Grow(1).Padding(12, 0, 12, 0).
		OnClick(func() { a.openAlgoProduct(item) }).
		Children(func() {
			ui.Row(c).Gap(spaceMD).AlignItems(ui.Center).Children(func() {
				cover(c, a, firstNonEmpty(item.IndexImg, item.HorizontalImage), 64, 64, 8)
				ui.Column(c).Gap(spaceXS).Grow(1).Children(func() {
					ui.Row(c).Gap(spaceSM).AlignItems(ui.Center).Children(func() {
						ui.Text(c, item.Name).FontSize(fontTitle).Grow(1).NoWrap()
						ui.Text(c, itemTypeLabel(item.ItemType)).FontSize(fontCaption).TextColor(t.TextMuted)
					})
					if item.Intro != "" {
						ui.Text(c, item.Intro).FontSize(fontCaption).TextColor(t.TextMuted).MaxLines(1)
					}
					ui.Row(c).Gap(spaceMD).AlignItems(ui.Center).Children(func() {
						if item.LearnUserCount > 0 {
							ui.Textf(c, "%d 人在学", item.LearnUserCount).FontSize(fontCaption).TextColor(t.TextMuted)
						}
						if item.IsBuy != 0 {
							ui.Text(c, "已购").FontSize(fontCaption).TextColor(ui.Hex("#4a9d6e"))
						}
						// 上游偶发脏数据（如 PriceDesc="讲"），只显示像价格的内容
						price := item.PriceDesc
						if strings.ContainsAny(price, "0123456789¥￥免") {
							ui.Text(c, price).FontSize(fontCaption).TextColor(t.TextMuted)
						}
					})
				})
			})
		})
}

// openAlgoProduct 按 item_type 路由（与 webui CategoryPage 一致）：
// 66=课程 2=电子书 13=听书（13 也是名家讲书合集的类型，先统一走听书详情）。
func (a *app) openAlgoProduct(item *services.AlgoProduct) {
	if item.IdOut == "" {
		return
	}
	switch {
	case item.ItemType == 66:
		a.router.Push("/course/" + item.IdOut)
	case item.ItemType == 2:
		a.router.Push("/product/" + item.IdOut + "?type=2")
	case item.ItemType == 13:
		a.router.Push("/audio/" + item.IdOut)
	default:
		a.router.Push("/product/" + item.IdOut + "?type=4")
	}
}

func itemTypeLabel(t int) string {
	switch t {
	case 66:
		return "课程"
	case 2:
		return "电子书"
	case 13:
		return "听书"
	default:
		return "内容"
	}
}

// algoOptionRows 拆出选项的名称与值（过滤隐藏项）。
func algoOptionRows(opts []services.Option) (names, values []string) {
	for _, o := range opts {
		if o.Name == "" {
			continue
		}
		names = append(names, o.Name)
		values = append(values, o.Value)
	}
	return
}

func subOptionsOf(opts []services.Option, value string) []services.Option {
	for _, o := range opts {
		if o.Value == value {
			return o.SubOptions
		}
	}
	return nil
}

// navValues 收集导航选项的 value 列表。
func navValues(f *services.AlgoFilterResp) []string {
	var out []string
	for _, o := range f.Filter.Navigations.Options {
		out = append(out, o.Value)
	}
	return out
}

func indexIn(values []string, v string) int {
	for i, s := range values {
		if s == v {
			return i
		}
	}
	return -1
}

func (s *algoState) resetNav() {
	s.navID = ""
	s.navName = ""
	s.labelID = ""
	s.navLabel = ""
	s.subLabel = ""
}

// loadAlgo 拉取筛选与产品。reset=true 时从第 0 页重载并刷新筛选，
// 否则用 page+1 与最新 request_id 追加（webui 同款）。
func (a *app) loadAlgo(reset bool) {
	s := &a.algo
	if reset {
		s.gen++
		s.loading = true
		s.err = ""
	} else {
		if s.moreLoading {
			return
		}
		s.moreLoading = true
	}
	if a.win != nil {
		a.win.Invalidate()
	}

	page := 0
	if !reset {
		page = s.page + 1
	}
	param := s.param(page)
	gen := s.gen
	service := activeService()
	prevFilter := s.filter

	go func() {
		var (
			filter *services.AlgoFilterResp
			resp   *services.AlgoProductResp
			ferr   string
		)
		if reset {
			var e error
			filter, e = service.AlgoFilter(param)
			if e != nil {
				ferr = e.Error()
			}
		} else {
			filter = prevFilter
		}
		if ferr == "" {
			var e error
			resp, e = service.AlgoProduct(param)
			if e != nil {
				ferr = e.Error()
			}
		}
		a.win.Update(func() {
			if reset {
				s.loading = false
				if gen != s.gen {
					return
				}
				if ferr != "" {
					if a.authBounceMsg(ferr) {
						return
					}
					s.err = ferr
					return
				}
				s.filter = filter
				s.products = nil
				s.keys = map[string]bool{}
				s.page = 0
				// 首页跳转带的是向日葵 label 的 enid（两套体系 enid 不同）：
				// filter 落地后按名字在导航里映射出 algo 侧的 enid，chip 才能正确高亮
				if s.navID != "" && indexIn(navValues(filter), s.navID) < 0 {
					for _, o := range filter.Filter.Navigations.Options {
						if o.Name == s.navName {
							s.navID = o.Value
							break
						}
					}
				}
			} else {
				s.moreLoading = false
			}
			if ferr != "" {
				if a.authBounceMsg(ferr) {
					return
				}
				s.err = ferr
				return
			}
			s.err = ""
			if resp != nil {
				for i := range resp.ProductList {
					it := resp.ProductList[i]
					key := it.IdOut + "-" + fmt.Sprint(it.ProductId) + "-" + it.Name
					if s.keys[key] {
						continue // 翻页 1 条重叠 + 同页重复，统一去重
					}
					s.keys[key] = true
					s.products = append(s.products, it)
				}
				s.total = resp.Total
				s.hasMore = resp.IsMore != 0
				s.reqID = resp.RequestId
				if !reset {
					s.page = page
				}
			}
			s.loaded = true
		})
	}()
}
