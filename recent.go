package main

import (
	"fmt"
	"regexp"
	"sort"
	"time"

	"dedao-mygo/services"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
)

// 学习记录页。对应 webui 的 StudyRecordPage：明细列表（游标翻页）+
// 近 30 天统计（类型分布 / 每日 / 时段）。统计聚合逻辑与
// dedao-dl web/api/recent.go 的 getRecentStats 同构。

const (
	recentWindowDays = 30
	recentMaxRecords = 500
	recentDailyDays  = 14
	recentPageSize   = 20
)

type recentState struct {
	tab     int // 0 明细 1 统计
	loaded  bool
	loading bool
	err     string

	list      []services.RecentItem
	hasMore   bool
	listState ui.ListState

	stats     *recentStats
	statsLoad bool
	statsErr  string
}

type recentNameCount struct {
	Name  string
	Count int
}

type recentDayCount struct {
	Date  string
	Count int
}

type recentHourCount struct {
	Hour  int
	Count int
}

type recentStats struct {
	Total      int
	ActiveDays int
	FinishRate int
	TopType    string
	Truncated  bool
	Types      []recentNameCount
	Daily      []recentDayCount
	Hours      []recentHourCount
}

var hlTags = regexp.MustCompile(`<[^>]+>`)

// stripHL 剥掉上游内嵌的高亮标签（<hl>/<h1> 等）。
func stripHL(s string) string {
	if s == "" {
		return ""
	}
	return hlTags.ReplaceAllString(s, "")
}

// 统计图表用色：分类数据用异色区分（不搞单色深浅）。
var typePalette = []ui.Color{
	ui.Hex("#e07a5f"), ui.Hex("#3d7dd8"), ui.Hex("#4a9d6e"), ui.Hex("#b5893b"),
	ui.Hex("#8e6bbf"), ui.Hex("#d94f70"), ui.Hex("#4fa3a5"), ui.Hex("#8a8a8a"),
}

func (a *app) recentPage(c *ui.Context) {
	s := &a.recent

	ui.Column(c).Fill().Padding(spaceXL, space2XL).Gap(spaceLG).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(spaceLG).Children(func() {
			ui.Row(c).Grow(1).Children(func() {
				pageHeader(c, "学习记录", "")
			})
			ui.Segmented(c, &s.tab, "明细", "统计")
		})

		if s.tab == 0 {
			a.recentListView(c)
		} else {
			a.recentStatsView(c)
		}
	})

	if !s.loaded && !s.loading && s.err == "" && a.win != nil {
		a.loadRecent(false)
	}
	if !s.statsLoad && s.statsErr == "" && a.win != nil {
		a.loadRecentStats()
	}
}

// ---------- 明细 ----------

func (a *app) recentListView(c *ui.Context) {
	s := &a.recent
	t := c.Theme()

	switch {
	case s.err != "" && len(s.list) == 0:
		ui.Column(c).Fill().Center().Gap(spaceMD).Grow(1).Children(func() {
			ui.Text(c, "加载失败").TextColor(t.TextMuted)
			ui.Text(c, s.err).FontSize(fontBody).TextColor(t.TextMuted).MaxWidth(480).TextAlign(ui.Center)
			ui.Button(c, "重试").OnClick(func() { a.loadRecent(false) })
		})
	case len(s.list) == 0 && s.loading:
		skeletonRows(c, 7) // 骨架：与明细行同构
	default:
		s.listState.Key = func(i int) any { return s.list[i].Timestamp }
		list := ui.List(c, &s.listState, len(s.list), func(i int) {
			it := s.list[i]
			ui.Row(c).Padding(8, 2).Gap(spaceLG).AlignItems(ui.Center).Children(func() {
				cover(c, a, firstNonEmpty(it.SquareImg, it.IndexImg), 44, 44, 6)
				ui.Column(c).Gap(spaceXS).Grow(1).Children(func() {
					ui.Text(c, stripHL(it.Title)).FontSize(fontTitle).NoWrap()
					last := stripHL(it.LastInfo)
					if last == "" {
						last = stripHL(it.ProgressIntro.Intro)
					}
					if last != "" {
						ui.Text(c, last).FontSize(fontCaption).TextColor(t.TextMuted).NoWrap()
					}
				})
				ui.Column(c).Gap(spaceXS).AlignItems(ui.End).Children(func() {
					ui.Row(c).Gap(spaceSM).AlignItems(ui.Center).Children(func() {
						if it.TypeName == "听书" && it.ProductIDHazy != "" {
							enid := it.ProductIDHazy
							ui.Button(c, "").OnClick(func() { a.playOdobByEnid(enid) }).Children(func() {
								ui.Icon(c, icon("play-circle")).FontSize(fontBody)
							})
						}
						ui.Text(c, it.TypeName).FontSize(fontCaption).TextColor(t.TextMuted)
					})
					ui.Text(c, time.UnixMilli(it.Timestamp).Format("01-02 15:04")).FontSize(fontCaption).TextColor(t.TextMuted)
				})
			})
		}).Grow(1).Gap(spaceXS)
		list.Children(func() {
			if len(s.list) == 0 && !s.loading {
				ui.Text(c, "还没有学习记录").TextColor(t.TextMuted).Padding(24)
			}
		})

		if s.hasMore || s.loading {
			ui.Row(c).Center().Padding(4).Children(func() {
				if s.loading {
					ui.Spinner(c)
				} else if ui.Button(c, "加载更多").Clicked() {
					a.loadRecent(true)
				}
			})
		}
	}
}

// loadRecent 拉取明细。more=true 追加下一页（游标 = 末条 timestamp）。
func (a *app) loadRecent(more bool) {
	s := &a.recent
	if s.loading {
		return
	}
	s.loading = true
	a.win.Invalidate()

	maxID := int64(0)
	if more && len(s.list) > 0 {
		maxID = s.list[len(s.list)-1].Timestamp
	}
	uidHazy := ""
	if a.user != nil {
		uidHazy = a.user.UIDHazy
	}

	go func() {
		// 主线程禁止同步网络调用（卡死根因）；uidHazy 取内存中的 a.user
		resp, err := activeService().Recent(services.RecentRequest{
			FilterProductType: true,
			MaxID:             maxID,
			PageSize:          recentPageSize,
			UIDHazy:           uidHazy,
		})
		a.win.Update(func() {
			s.loading = false
			if err != nil {
				if a.authBounce(err) {
					return
				}
				s.err = err.Error()
				return
			}
			s.err = ""
			if resp != nil {
				if more {
					s.list = append(s.list, resp.List...)
				} else {
					s.list = resp.List
				}
				s.hasMore = resp.HasMore
			}
			s.loaded = true
		})
	}()
}

// ---------- 统计 ----------

func (a *app) recentStatsView(c *ui.Context) {
	s := &a.recent
	t := c.Theme()

	if s.statsErr != "" {
		ui.Column(c).Fill().Center().Gap(spaceMD).Grow(1).Children(func() {
			ui.Text(c, "统计加载失败").TextColor(t.TextMuted)
			ui.Text(c, s.statsErr).FontSize(fontBody).TextColor(t.TextMuted).MaxWidth(480).TextAlign(ui.Center)
			ui.Button(c, "重试").OnClick(a.loadRecentStats)
		})
		return
	}
	if s.stats == nil {
		// 骨架：概览卡 + 条形图占位
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Fill().Gap(20).Padding(2).Children(func() {
				skeletonStatCards(c, 4)
				skeletonRows(c, 5)
			})
		})
		return
	}
	st := s.stats

	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Fill().Gap(20).Padding(2, 2, 24, 2).Children(func() {
			// 概览卡片
			ui.Row(c).Gap(spaceMD).Children(func() {
				statCard(c, fmt.Sprint(st.Total), "近 30 天记录").Grow(1)
				statCard(c, fmt.Sprint(st.ActiveDays), "活跃天数").Grow(1)
				statCard(c, fmt.Sprintf("%d%%", st.FinishRate), "完成率").Grow(1)
				if st.TopType != "" {
					statCard(c, st.TopType, "最常学").Grow(1)
				}
			})
			if st.Truncated {
				ui.Text(c, "记录较多，统计按最近 500 条聚合").FontSize(fontCaption).TextColor(t.TextMuted)
			}

			if len(st.Types) > 0 {
				sectionHeader(c, icon("bar-chart-3"), "类型分布", nil)
				a.typeBars(c, st.Types)
			}
			if len(st.Daily) > 0 {
				sectionHeader(c, icon("bar-chart-3"), "近 14 天每日记录", nil)
				a.dailyBars(c, st.Daily)
			}
			if len(st.Hours) > 0 {
				sectionHeader(c, icon("history"), "学习时段", nil)
				a.hourBars(c, st.Hours)
			}
		})
	})
}

// statCard 概览数字：大号数值 + 灰标签，无底色（Swiss 靠留白分组）。
func statCard(c *ui.Context, value, label string) ui.Element {
	t := c.Theme()
	return ui.Column(c).Gap(spaceXXS).Children(func() {
		ui.Text(c, value).FontSize(fontHeading).FontWeight(weightSemibold)
		ui.Text(c, label).FontSize(fontCaption).TextColor(t.TextMuted)
	})
}

// smallAxes 统一的小号坐标轴文字。
func smallAxes(c *ui.Context, t *ui.Theme) func(chart.Side, chart.Tick) {
	return func(_ chart.Side, tick chart.Tick) {
		ui.Text(c, tick.Label).NoWrap().FontSize(fontCaption).TextColor(t.TextMuted)
	}
}

// typeBars 类型分布：横向条 + 末端标数，异色分段。
func (a *app) typeBars(c *ui.Context, types []recentNameCount) {
	t := c.Theme()
	// 横向条从下往上画：倒序输入让数量大的类型显示在顶部
	rev := make([]recentNameCount, len(types))
	for i, tp := range types {
		rev[len(types)-1-i] = tp
	}
	types = rev
	names := make([]string, len(types))
	maxV := 1
	for i, tp := range types {
		names[i] = tp.Name
		if tp.Count > maxV {
			maxV = tp.Count
		}
	}
	x := chart.NewLinear(0, float64(maxV)*1.12).Nice(4)
	y := chart.NewBand(names...).Padding(0.3, 0.15)
	chart.Plot(c, chart.Axes{Left: y.Ticks(), Bottom: x.Ticks(4), Label: smallAxes(c, t)}, func(area ui.Element) {
		for i, tp := range types {
			chart.Rect(c, x.Span(0, float64(tp.Count)), y.Band(i)).
				Background(typePalette[i%len(typePalette)]).
				Tooltip(fmt.Sprintf("%s：%d 条", tp.Name, tp.Count))
			chart.Anchor(c, x.At(float64(tp.Count)), y.At(i), ui.Start, ui.Center, func() {
				ui.Textf(c, "%d", tp.Count).NoWrap().FontSize(fontCaption).TextColor(t.TextMuted)
			})
		}
	}).Height(float32(len(types))*26 + 8).Gap(spaceSM)
}

// dailyBars 近 14 天：竖向条 + 日期轴。
func (a *app) dailyBars(c *ui.Context, days []recentDayCount) {
	t := c.Theme()
	labels := make([]string, len(days))
	maxV := 1
	for i, d := range days {
		labels[i] = d.Date
		if d.Count > maxV {
			maxV = d.Count
		}
	}
	x := chart.NewBand(labels...).Padding(0.3, 0.15)
	y := chart.NewLinear(0, float64(maxV)).Nice(4)
	chart.Plot(c, chart.Axes{Left: y.Ticks(4), Bottom: x.Ticks(), Label: smallAxes(c, t)}, func(area ui.Element) {
		area.Draw(func(p *ui.Painter, r ui.Rect) {
			for _, tick := range y.Ticks(4) {
				p.Line(r.X, chart.Y(r, tick.At), r.X+r.W, chart.Y(r, tick.At), 1, t.Border)
			}
		})
		for i, d := range days {
			if d.Count == 0 {
				continue
			}
			chart.Rect(c, x.Band(i), y.Span(0, float64(d.Count))).
				Background(typePalette[1]).Radius(3).
				Tooltip(fmt.Sprintf("%s：%d 条", d.Date, d.Count))
			chart.Anchor(c, x.At(i), y.At(float64(d.Count)), ui.Center, ui.End, func() {
				ui.Textf(c, "%d", d.Count).NoWrap().FontSize(fontCaption).TextColor(t.TextMuted)
			})
		}
	}).Height(150).Gap(spaceSM)
}

// hourBars 学习时段：仅非 0 小时，横向条。
func (a *app) hourBars(c *ui.Context, hours []recentHourCount) {
	t := c.Theme()
	rev := make([]recentHourCount, len(hours))
	for i, h := range hours {
		rev[len(hours)-1-i] = h
	}
	hours = rev
	labels := make([]string, len(hours))
	maxV := 1
	for i, h := range hours {
		labels[i] = fmt.Sprintf("%d时", h.Hour)
		if h.Count > maxV {
			maxV = h.Count
		}
	}
	x := chart.NewLinear(0, float64(maxV)*1.12).Nice(4)
	y := chart.NewBand(labels...).Padding(0.3, 0.15)
	chart.Plot(c, chart.Axes{Left: y.Ticks(), Bottom: x.Ticks(4), Label: smallAxes(c, t)}, func(area ui.Element) {
		for i, h := range hours {
			chart.Rect(c, x.Span(0, float64(h.Count)), y.Band(i)).
				Background(typePalette[2]).Radius(3).
				Tooltip(fmt.Sprintf("%d 点：%d 条", h.Hour, h.Count))
			chart.Anchor(c, x.At(float64(h.Count)), y.At(i), ui.Start, ui.Center, func() {
				ui.Textf(c, "%d", h.Count).NoWrap().FontSize(fontCaption).TextColor(t.TextMuted)
			})
		}
	}).Height(float32(len(hours))*24 + 8).Gap(spaceSM)
}

// loadRecentStats 翻页拉满 30 天窗口后聚合，算法同 webui getRecentStats。
func (a *app) loadRecentStats() {
	s := &a.recent
	if s.statsLoad {
		return
	}
	s.statsLoad = true
	a.win.Invalidate()

	uidHazy := ""
	if a.user != nil {
		uidHazy = a.user.UIDHazy
	}

	go func() {
		if uidHazy == "" {
			// 兜底：协程内拉取（绝不能在主线程同步发网络请求）
			if u := currentUser(); u != nil {
				uidHazy = u.UIDHazy
			}
		}
		st, err := aggregateRecentStats(activeService(), uidHazy)
		a.win.Update(func() {
			s.statsLoad = false
			if err != nil {
				if a.authBounce(err) {
					return
				}
				s.statsErr = err.Error()
				return
			}
			s.statsErr = ""
			s.stats = st
		})
	}()
}

func aggregateRecentStats(service *services.Service, uidHazy string) (*recentStats, error) {
	now := time.Now()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	cutoff := todayStart.AddDate(0, 0, -(recentWindowDays - 1))
	byType := map[string]int{}
	dayTypes := map[string]map[string]int{}
	hourTypes := [24]map[string]int{}
	activeDays := map[string]bool{}
	finished := 0

	maxID := int64(0)
	truncated := false
	collected := 0
	for {
		resp, err := service.Recent(services.RecentRequest{
			FilterProductType: true,
			MaxID:             maxID,
			PageSize:          100,
			UIDHazy:           uidHazy,
		})
		if err != nil {
			return nil, err
		}
		if resp == nil || len(resp.List) == 0 {
			break
		}

		oldest := time.Now()
		for _, it := range resp.List {
			if it.Timestamp <= 0 {
				continue
			}
			ts := time.UnixMilli(it.Timestamp)
			if ts.Before(oldest) {
				oldest = ts
			}
			if ts.Before(cutoff) {
				continue
			}
			collected++
			if it.ProgressIntro.IsFinish == 1 {
				finished++
			}
			typeName := it.TypeName
			if typeName == "" {
				typeName = "其他"
			}
			byType[typeName]++
			day := ts.Format("01-02")
			if dayTypes[day] == nil {
				dayTypes[day] = map[string]int{}
			}
			dayTypes[day][typeName]++
			if hourTypes[ts.Hour()] == nil {
				hourTypes[ts.Hour()] = map[string]int{}
			}
			hourTypes[ts.Hour()][typeName]++
			activeDays[day] = true
		}

		if collected >= recentMaxRecords {
			truncated = resp.HasMore && !oldest.Before(cutoff)
			break
		}
		if !resp.HasMore || oldest.Before(cutoff) {
			break
		}
		maxID = resp.List[len(resp.List)-1].Timestamp
		if maxID <= 0 {
			break
		}
	}

	types := make([]recentNameCount, 0, len(byType))
	topType := ""
	for name, count := range byType {
		types = append(types, recentNameCount{Name: name, Count: count})
		if count > byType[topType] {
			topType = name
		}
	}
	sort.Slice(types, func(i, j int) bool {
		if types[i].Count != types[j].Count {
			return types[i].Count > types[j].Count
		}
		return types[i].Name < types[j].Name
	})

	daily := make([]recentDayCount, 0, recentDailyDays)
	for i := recentDailyDays - 1; i >= 0; i-- {
		day := now.AddDate(0, 0, -i).Format("01-02")
		total := 0
		for _, count := range dayTypes[day] {
			total += count
		}
		daily = append(daily, recentDayCount{Date: day, Count: total})
	}

	hours := make([]recentHourCount, 0, 24)
	for h := 0; h < 24; h++ {
		total := 0
		for _, count := range hourTypes[h] {
			total += count
		}
		if total > 0 {
			hours = append(hours, recentHourCount{Hour: h, Count: total})
		}
	}

	finishRate := 0
	if collected > 0 {
		finishRate = finished * 100 / collected
	}

	return &recentStats{
		Total:      collected,
		ActiveDays: len(activeDays),
		FinishRate: finishRate,
		TopType:    topType,
		Truncated:  truncated,
		Types:      types,
		Daily:      daily,
		Hours:      hours,
	}, nil
}
