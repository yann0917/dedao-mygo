package main

import (
	"fmt"
	"strings"
	"time"

	"dedao-mygo/services"

	"github.com/egoist/mygo/ui"
)

// fetchLabelContentRetry 拉取 label/content：服务端对连续请求软拒（104000），
// 间隔 700ms 重试，最多 3 次。page_size 对齐官网用 6。
func fetchLabelContentRetry(service *services.Service, enid string, nType, page, size int) (*services.SunflowerContent, string) {
	for attempt := 0; ; attempt++ {
		cont, errStr := catch(service.SunflowerLabelContent(enid, nType, page, size))
		if errStr == "" || !strings.Contains(errStr, "104000") || attempt >= 2 {
			return cont, errStr
		}
		time.Sleep(700 * time.Millisecond)
	}
}

// labelCacheEntry 分类内容缓存条目（TTL 内 chip 切换零请求，与官网秒切一致）。
type labelCacheEntry struct {
	cont *services.SunflowerContent
	at   time.Time
}

const labelCacheTTL = 5 * time.Minute

// 首页。对应 webui 的 HomePage：用户卡片 + 免费专区 + 课程/电子书推荐
// （向日葵 label 分区）。

type homeState struct {
	loaded          bool
	loading         bool
	err             string
	gen             int  // 换代号：loadHome 与 chip 的 loadLabelContent 共用，谁后发起谁生效
	switchingCourse bool // 切 label 中（保留旧内容 + 头部 spinner）
	switchingEbook  bool

	freeRes *services.SunflowerResourceList
	freeErr string

	courseLabels *services.SunflowerLabelList
	courseCont   *services.SunflowerContent
	courseErr    string
	courseLabel  int

	ebookLabels *services.SunflowerLabelList
	ebookCont   *services.SunflowerContent
	ebookErr    string
	ebookLabel  int
}

func (a *app) homePage(c *ui.Context) {
	s := &a.home
	t := c.Theme()

	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Fill().Gap(spaceXL).Padding(spaceXL, space2XL, space2XL, space2XL).Children(func() {
			// 用户卡片
			if a.user != nil {
				ui.Row(c).Gap(spaceLG).AlignItems(ui.Center).Children(func() {
					cover(c, a, a.user.Avatar, 46, 46, 23)
					ui.Column(c).Gap(spaceXS).Children(func() {
						ui.Text(c, a.user.Nickname).FontSize(fontHeading).FontWeight(weightSemibold)
						ui.Textf(c, "连续学习 %d 天 · 今日 %d 分钟",
							a.user.StudySerialDays, (a.user.TodayStudyTime+30)/60).
							FontSize(12).TextColor(t.TextMuted)
					})
				})
			}

			a.freeSection(c)
			a.labelSection(c, homeSectionCourse)
			a.labelSection(c, homeSectionEbook)
		})
	})

	// 失败（含 WAF/网络错误）时下次进入页面自动重试
	if (!s.loaded || s.courseErr != "" && s.courseCont == nil) && !s.loading && a.win != nil {
		a.loadHome()
	}
}

func (a *app) freeSection(c *ui.Context) {
	s := &a.home
	t := c.Theme()
	ui.Column(c).Gap(spaceMD).Children(func() {
		sectionHeader(c, icon("gift"), "免费专区", nil)
		switch {
		case s.freeErr != "":
			ui.Text(c, "免费专区加载失败："+s.freeErr).FontSize(fontCaption).TextColor(t.TextMuted)
		case s.freeRes == nil:
			skeletonRows(c, 3) // 骨架
		default:
			for i := range s.freeRes.List {
				r := &s.freeRes.List[i]
				ui.Row(c.Key(r.Enid)).Gap(spaceLG).AlignItems(ui.Center).Padding(spaceSM, 0).OnClick(func() {
					a.openProduct(r.ProductType, r.Enid)
				}).Children(func() {
					cover(c, a, r.Logo, 44, 44, 6)
					ui.Column(c).Gap(spaceXS).Grow(1).Children(func() {
						ui.Text(c, r.Name).FontSize(fontTitle).NoWrap()
						if r.Intro != "" {
							ui.Text(c, r.Intro).FontSize(fontCaption).TextColor(t.TextMuted).MaxLines(1)
						}
					})
					if r.Score > 0 {
						ui.Textf(c, "%.1f", r.Score).FontSize(fontCaption).TextColor(t.TextMuted)
					}
				})
			}
		}
	})
}

type homeSection int

const (
	homeSectionCourse homeSection = iota
	homeSectionEbook
)

// labelSection 课程/电子书推荐：label 横滑 chips + 产品卡两列。
func (a *app) labelSection(c *ui.Context, sec homeSection) {
	s := &a.home
	t := c.Theme()

	var labels *services.SunflowerLabelList
	var cont *services.SunflowerContent
	var errStr string
	title := ""
	var secIcon *ui.SVG
	sel := &s.courseLabel
	nType := 4
	switch sec {
	case homeSectionCourse:
		labels, cont, errStr, title = s.courseLabels, s.courseCont, s.courseErr, "课程推荐"
		nType, secIcon = 4, icon("library")
	case homeSectionEbook:
		labels, cont, errStr, title = s.ebookLabels, s.ebookCont, s.ebookErr, "电子书推荐"
		sel, secIcon, nType = &s.ebookLabel, icon("book-open"), 2
	}

	ui.Column(c).Gap(spaceMD).Children(func() {
		sectionHeader(c, secIcon, title, func() {
			if (sec == homeSectionCourse && s.switchingCourse) || (sec == homeSectionEbook && s.switchingEbook) {
				ui.Spinner(c)
			}
			if cont != nil && cont.IsMore != 0 {
				ui.Text(c, "更多 ›").FontSize(fontCaption).TextColor(t.TextMuted)
			}
		})

		switch {
		case errStr != "":
			ui.Text(c, "加载失败："+errStr).FontSize(fontCaption).TextColor(t.TextMuted)
		case cont == nil:
			skeletonCards(c, 4, 1, 94) // 骨架：与卡片同构
		default:
			// label chips 放区块头右侧（webui 同款）
			if labels != nil && len(labels.List) > 0 {
				ui.Row(c).Wrap().Gap(spaceSM).Children(func() {
					for i, nav := range labels.List {
						ii := i
						if chip(c, nav.Name, ii == *sel) {
							*sel = ii
							if sec == homeSectionCourse {
								s.switchingCourse = true
							} else {
								s.switchingEbook = true
							}
							a.loadLabelContent(sec, nav.Enid, nType)
						}
					}
				})
			}
			// 大封面卡片网格（课程横图 4 列 / 电子书竖图 5 列）
			cols := 4
			if sec == homeSectionEbook {
				cols = 5
			}
			a.shelfGrid(c, cont, cols, sec == homeSectionEbook)

			// 底部「查看更多」→ 分类发现（带当前 label 参数）
			more := "查看更多精选课程"
			if sec == homeSectionEbook {
				more = "查看更多电子书"
			}
			if labels != nil && *sel < len(labels.List) && labels.List[*sel].Name != "" {
				more = "查看更多" + labels.List[*sel].Name
			}
			ui.Row(c).Center().Padding(4).Children(func() {
				ui.Button(c, more).OnClick(func() {
					labelEnid := ""
					navType := nType
					if labels != nil && *sel < len(labels.List) {
						labelEnid = labels.List[*sel].Enid
						if labels.List[*sel].NavType != 0 {
							navType = labels.List[*sel].NavType
						}
					}
					navName := "课程"
					if labels != nil && *sel < len(labels.List) {
						navName = labels.List[*sel].Name
					}
					a.gotoAlgoFiltered(navName, labelEnid, navType, nType)
				})
			})
		}
	})
}

// shelfGrid 大封面卡片网格：虚拟化 List 行内等分卡（与 algo 页同款，不会重叠）。
// course=true 显示横图 16:10 + 简介；false 显示竖图 3:4 + 作者。
func (a *app) shelfGrid(c *ui.Context, cont *services.SunflowerContent, cols int, ebook bool) {
	t := c.Theme()
	items := cont.ProductList
	colsN := float32(cols)
	// 书架每区只有 4/10 项：用普通 Column/Row 布局。
	// 不能用虚拟化 ui.List——它在 Scroll 内无固定高度时"按行撑开"依赖
	// 先构建行测量，行又只在可见时构建，死锁成 0 高度（卡片全部消失）。
	for r := 0; r*cols < len(items); r++ {
		start := r * cols
		ui.Row(c).Gap(spaceMD).Padding(2).AlignItems(ui.Stretch).Children(func() {
			for k := start; k < start+cols; k++ {
				if k >= len(items) {
					ui.Box(c).Grow(1) // 末行补位保持对齐
					continue
				}
				p := &items[k]
				ui.Box(c.Key(p.ProductEnid)).Grow(1).
					OnClick(func() { a.openProduct(p.ProductType, p.ProductEnid) }).
					Children(func() {
						ui.Column(c).Children(func() {
							// 封面：占满卡片宽度（课程横图 16:10、电子书竖图 3:4）
							ch := float32(94)
							if ebook {
								ch = 146
							}
							imgURL := normalizeURL(firstNonEmpty(p.HorizontalImage, p.IndexImage))
							if src := a.image(imgURL); src != nil {
								ui.Box(c).Height(ch).Radius(4).Children(func() {
									ui.Image(c, src).MaxWidthPercent(100).Height(ch).Fit(ui.Cover).Radius(4)
								})
							} else {
								ui.Box(c).Height(ch).Radius(4).Background(t.SurfaceHover)
								if imgURL != "" {
									a.fetchImage(imgURL) // 首次触发后台加载
								}
							}
							ui.Column(c).Padding(spaceMD, spaceLG, spaceMD, spaceLG).Gap(spaceXS).Children(func() {
								ui.Text(c, p.Title).FontSize(fontBody).MaxLines(2)
								if ebook {
									if len(p.AuthorList) > 0 {
										ui.Text(c, strings.Join(p.AuthorList, " / ")).FontSize(fontMicro).TextColor(t.TextMuted).MaxLines(1)
									}
									if p.Score != "" {
										ui.Text(c, "评分 "+p.Score).FontSize(fontMicro).TextColor(t.TextMuted)
									}
								} else {
									if p.Intro != "" {
										ui.Text(c, p.Intro).FontSize(fontMicro).TextColor(t.TextMuted).MaxLines(2)
									}
									if p.LearnUserCount > 0 {
										ui.Textf(c, "%d 人加入", p.LearnUserCount).FontSize(fontMicro).TextColor(t.TextMuted)
									}
								}
							})
						})
					})
			}
		})
	}
	_ = colsN
}

// openProduct 按产品类型跳详情：66=课程，其余详情页待接入。
func (a *app) openProduct(productType int, enid string) {
	if enid == "" {
		return
	}
	switch productType {
	case 66:
		a.router.Push("/course/" + enid)
	default:
		a.router.Push("/product/" + enid + "?type=" + fmt.Sprint(productType))
	}
}

// gotoAlgoFiltered 跳转分类发现页并按 label 预筛选（webui 首页「查看更多」同款）。
func (a *app) gotoAlgoFiltered(navName, labelEnid string, navType, nType int) {
	pt := "66"
	if nType == 2 {
		pt = "2"
	}
	s := &a.algo
	s.resetNav()
	s.productType = pt
	s.navID = labelEnid
	s.navName = navName
	s.navLabel = navName
	s.labelID = ""
	s.subLabel = ""
	s.filter = nil // 触发 algoPage 重新 bootstrap
	s.loaded = false
	s.err = ""
	a.router.Push("/algo")
}

func (a *app) loadHome() {
	s := &a.home
	s.gen++ // 作废期间用户 chip 点击的 loadLabelContent 结果（启动窗口期点分类会被本请求整体覆盖）
	gen := s.gen
	s.loading = true
	a.win.Invalidate()

	service := activeService()
	go func() {
		res := homeState{loaded: true}
		res.freeRes, res.freeErr = catch(service.SunflowerResourceList())
		courseLabels, courseErr := catch(service.SunflowerLabelList(4))
		res.courseLabels, res.courseErr = courseLabels, courseErr
		if courseErr == "" && len(courseLabels.List) > 0 {
			res.courseCont, res.courseErr = fetchLabelContentRetry(service, courseLabels.List[0].Enid, 4, 0, 6)
		}
		ebookLabels, ebookErr := catch(service.SunflowerLabelList(2))
		res.ebookLabels, res.ebookErr = ebookLabels, ebookErr
		if ebookErr == "" && len(ebookLabels.List) > 0 {
			res.ebookCont, res.ebookErr = fetchLabelContentRetry(service, ebookLabels.List[0].Enid, 2, 0, 6)
		}

		a.win.Update(func() {
			if gen != s.gen {
				return // 期间用户点了 chip（loadLabelContent 已换代），整体丢弃
			}
			if a.authBounceMsg(res.freeErr) || a.authBounceMsg(res.courseErr) || a.authBounceMsg(res.ebookErr) {
				return
			}
			s.switchingCourse, s.switchingEbook = false, false
			s.loading = false
			s.loaded = true
			s.freeRes, s.freeErr = res.freeRes, res.freeErr
			s.courseLabels, s.courseCont, s.courseErr = res.courseLabels, res.courseCont, res.courseErr
			s.ebookLabels, s.ebookCont, s.ebookErr = res.ebookLabels, res.ebookCont, res.ebookErr
		})
	}()
}

func (a *app) loadLabelContent(sec homeSection, enid string, nType int) {
	s := &a.home
	s.gen++
	gen := s.gen
	// 缓存命中（5 分钟内切过的分类）：零请求，立即回填
	key := fmt.Sprintf("%d|%s", nType, enid)
	if e, ok := a.labelCache[key]; ok && time.Since(e.at) < labelCacheTTL && e.cont != nil {
		a.win.Update(func() {
			if gen != s.gen {
				return
			}
			if sec == homeSectionCourse {
				s.courseCont, s.courseErr, s.switchingCourse = e.cont, "", false
			} else {
				s.ebookCont, s.ebookErr, s.switchingEbook = e.cont, "", false
			}
		})
		return
	}
	service := activeService()
	go func() {
		cont, contErr := fetchLabelContentRetry(service, enid, nType, 0, 6)
		a.win.Update(func() {
			if gen != s.gen {
				return // 迟到的旧 chip 响应，丢弃（快速切分类防串数据）
			}
			if a.authBounceMsg(contErr) {
				return
			}
			if sec == homeSectionCourse {
				s.courseCont, s.courseErr, s.switchingCourse = cont, contErr, false
			} else {
				s.ebookCont, s.ebookErr, s.switchingEbook = cont, contErr, false
			}
			// 成功结果写缓存（官网秒切的来源）
			if contErr == "" && cont != nil && len(cont.ProductList) > 0 {
				a.labelCache[key] = labelCacheEntry{cont: cont, at: time.Now()}
			}
		})
	}()
}

// catch 把 (value, error) 收敛成 (value, errString) 的小工具。
func catch[T any](v T, err error) (T, string) {
	if err != nil {
		return v, err.Error()
	}
	return v, ""
}
