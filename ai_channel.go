package main

import (
	"fmt"

	"dedao-mygo/services"

	"github.com/egoist/mygo/ui"
)

// AI 学习圈（/ai-channel）。对应 webui 的 AIChannelPage：
// 频道头（logo/标题/VIP 状态/加入人数）+ 一级分类 chips + 二级分类列表 +
// 内容卡片网格。内容来自 ChannelInfo / ChannelVipInfo / ChannelHomepage /
// ChannelTopicDetail（频道 ID 固定 1000）。

const aiChannelID = 1000

type aiChannelState struct {
	loading  bool
	info     *services.ChannelInfo
	infoErr  string
	vip      *services.ChannelVipInfo
	vipErr   string
	cats     []services.ChannelHomepageCategory
	catsErr  string
	catIdx   int
	subIdx   int // 二级分类下标
	topics   *services.ChannelTopicCategory
	topicErr string
	gen      int // 切分类的代际号
}

func (a *app) aiChannelPage(c *ui.Context) {
	s := &a.ai
	t := c.Theme()

	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Fill().Gap(spaceLG).Padding(spaceXL, space2XL, space2XL, space2XL).Children(func() {
			// 频道头
			switch {
			case s.infoErr != "":
				ui.Column(c).Gap(spaceSM).Children(func() {
					ui.Text(c, "频道信息加载失败："+s.infoErr).FontSize(fontBody).TextColor(t.TextMuted)
				})
			case s.info == nil:
				skeletonHeader(c)
			default:
				ui.Row(c).Gap(spaceLG).Children(func() {
					cover(c, a, s.info.Logo, 64, 64, 10)
					ui.Column(c).Gap(6).Grow(1).Children(func() {
						ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
							ui.Text(c, s.info.Title).FontSize(fontHeading).FontWeight(weightSemibold).Grow(1)
							if s.info.IsVIP {
								groupBadge(c, "已加入", t)
							}
						})
						if s.info.Description != "" {
							ui.Text(c, s.info.Description).FontSize(fontBody).TextColor(t.TextMuted).MaxLines(2)
						}
						ui.Row(c).Gap(spaceMD).Children(func() {
							if s.info.Statistics.TotalSubscribers > 0 {
								ui.Textf(c, "%d 人加入", s.info.Statistics.TotalSubscribers).
									FontSize(12).TextColor(t.TextMuted)
							}
							a.aiVipStatus(c, t)
						})
					})
				})
			}

			// 一级分类 chips
			if s.catsErr != "" {
				ui.Text(c, "分类加载失败："+s.catsErr).FontSize(fontCaption).TextColor(t.TextMuted)
			} else {
				ui.Row(c).Wrap().Gap(spaceSM).Children(func() {
					for i, cat := range s.cats {
						ii := i
						if chip(c, cat.CategoryName, ii == s.catIdx) {
							if ii != s.catIdx {
								s.catIdx = ii
								s.subIdx = 0
								s.topics = nil
								s.topicErr = ""
								a.loadAITopic()
							}
						}
					}
				})
			}

			// 二级分类 + 内容卡
			if cat := a.aiCurrentCat(); cat != nil {
				ui.Row(c).Fill().Gap(spaceLG).AlignItems(ui.Stretch).Children(func() {
					// 左：二级分类列表
					ui.Column(c).Width(220).Gap(6).Children(func() {
						ui.Text(c, "分类").FontSize(fontBody).FontWeight(weightSemibold).TextColor(t.TextMuted).Padding(2, 4)
						for i := range cat.List {
							ii := i
							sub := &cat.List[ii]
							bg := t.Surface
							if ii == s.subIdx {
								bg = t.Background
							}
							ui.Box(c.Key(fmt.Sprint(sub.ID))).Padding(spaceMD, spaceLG).Radius(4).Background(bg).
								OnClick(func() {
									if ii != s.subIdx {
										s.subIdx = ii
										s.topics = nil
										s.topicErr = ""
										a.loadAITopic()
									}
								}).Children(func() {
								ui.Column(c).Gap(spaceXXS).Children(func() {
									ui.Text(c, sub.Title).FontSize(fontBody).NoWrap()
									meta := ""
									if sub.Intro != "" {
										meta = sub.Intro
									}
									if meta != "" {
										ui.Text(c, meta).FontSize(fontMicro).TextColor(t.TextMuted).MaxLines(1)
									}
									if sub.Length > 0 {
										ui.Textf(c, "%d 个内容", sub.Length).FontSize(fontMicro).TextColor(t.TextMuted)
									}
								})
							})
						}
					})
					// 右：内容网格
					ui.Column(c).Grow(1).Gap(10).Children(func() {
						a.aiTopicContent(c, s, t)
					})
				})
			}
		})
	})

	if !s.loading && s.info == nil && s.infoErr == "" && s.cats == nil && a.win != nil {
		a.loadAIChannel()
	}
}

// aiVipStatus 用户在频道里的 VIP 状态（余 N 天 / 已过期 / 未开通）。
func (a *app) aiVipStatus(c *ui.Context, t *ui.Theme) {
	s := &a.ai
	if s.vipErr != "" {
		return
	}
	if s.vip == nil {
		ui.Spinner(c)
		return
	}
	switch {
	case s.vip.IsVIP:
		ui.Textf(c, "会员余 %d 天", s.vip.SurplusDays).FontSize(fontCaption).TextColor(t.Accent)
	case s.vip.IsExpire:
		ui.Text(c, "会员已过期").FontSize(fontCaption).TextColor(t.TextMuted)
	default:
		ui.Text(c, "未开通会员").FontSize(fontCaption).TextColor(t.TextMuted)
	}
}

func (a *app) aiCurrentCat() *services.ChannelHomepageCategory {
	s := &a.ai
	if s.catIdx < 0 || s.catIdx >= len(s.cats) {
		return nil
	}
	return &s.cats[s.catIdx]
}

// aiTopicContent 右侧内容：优先接口详情，失败回退分类内嵌 items（webui 同口径）。
func (a *app) aiTopicContent(c *ui.Context, s *aiChannelState, t *ui.Theme) {
	cat := a.aiCurrentCat()
	if cat == nil {
		return
	}
	var items []services.ChannelItem
	switch {
	case s.topicErr != "":
		ui.Text(c, "内容加载失败："+s.topicErr).FontSize(fontCaption).TextColor(t.TextMuted)
		return
	case s.topics != nil:
		items = s.topics.Items
	case s.subIdx < len(cat.List):
		// 详情未落地时先展示内嵌 items
		items = cat.List[s.subIdx].Items
	}

	if len(items) == 0 {
		if s.topics == nil {
			ui.Spinner(c)
		} else {
			ui.Text(c, "这个分类下还没有内容").FontSize(fontBody).TextColor(t.TextMuted)
		}
		return
	}

	// 两列横向卡（普通 Row 布局，条目一次到位无需虚拟化）
	cols := 2
	for r := 0; r*cols < len(items); r++ {
		start := r * cols
		ui.Row(c).Gap(spaceMD).AlignItems(ui.Stretch).Children(func() {
			for k := start; k < start+cols; k++ {
				if k >= len(items) {
					ui.Box(c).Grow(1)
					continue
				}
				a.aiItemCard(c, &items[k])
			}
		})
	}
}

func aiDifficultyLabel(level int) string {
	switch level {
	case 1:
		return "入门"
	case 2:
		return "进阶"
	case 3:
		return "高阶"
	}
	return ""
}

func aiProductTypeName(pt int) string {
	switch pt {
	case 65:
		return "视频"
	case 66:
		return "课程"
	}
	return fmt.Sprintf("类型%d", pt)
}

func (a *app) aiItemCard(c *ui.Context, it *services.ChannelItem) {
	t := c.Theme()
	coverH := float32(118)
	ui.Box(c.Key(fmt.Sprint(it.ProductID))).Grow(1).
		OnClick(func() { a.openAIItem(it) }).Children(func() {
		ui.Column(c).Children(func() {
			imgURL := normalizeURL(firstNonEmpty(it.Cover, it.Logo))
			if src := a.image(imgURL); src != nil {
				ui.Box(c).Height(coverH).Radius(4).Children(func() {
					ui.Image(c, src).MaxWidthPercent(100).Height(coverH).Fit(ui.Cover).Radius(4)
				})
			} else {
				ui.Box(c).Height(coverH).Radius(4).Background(t.SurfaceHover)
			}
			ui.Column(c).Padding(spaceMD, spaceLG, spaceMD, spaceLG).Gap(spaceXS).Children(func() {
				ui.Row(c).Gap(spaceSM).Children(func() {
					if d := aiDifficultyLabel(it.DifficultyLevel); d != "" {
						ui.Text(c, d).FontSize(fontMicro).FontWeight(weightMedium).TextColor(t.TextMuted).NoWrap()
					}
					ui.Text(c, aiProductTypeName(it.ProductType)).FontSize(fontMicro).TextColor(t.TextMuted).NoWrap()
				})
				ui.Text(c, it.Title).FontSize(fontTitle).MaxLines(2)
				if it.Summary != "" {
					ui.Text(c, it.Summary).FontSize(fontCaption).TextColor(t.TextMuted).MaxLines(2)
				}
				ui.Row(c).Gap(spaceMD).Children(func() {
					if it.Duration > 0 {
						ui.Textf(c, "%d 分钟", (it.Duration+30)/60).FontSize(fontMicro).TextColor(t.TextMuted)
					}
					if it.LearnCount > 0 {
						ui.Textf(c, "%d 人学过", it.LearnCount).FontSize(fontMicro).TextColor(t.TextMuted)
					}
				})
			})
		})
	})
}

// openAIItem 内容路由：视频/文章（product_type 65）→ 文章页；其余 → 课程详情。
func (a *app) openAIItem(it *services.ChannelItem) {
	if it.ProductType == 65 && it.EnID != "" {
		a.router.Push("/article/" + it.EnID + "?type=1")
		return
	}
	if it.ClassEnID != "" {
		a.router.Push("/course/" + it.ClassEnID)
		return
	}
	if it.EnID != "" {
		a.router.Push("/course/" + it.EnID)
	}
}

// loadAIChannel 首屏：频道信息 / VIP / 分类并行拉取，各自独立错误位。
func (a *app) loadAIChannel() {
	if a.win == nil {
		return
	}
	s := &a.ai
	s.loading = true
	a.win.Invalidate()
	service := activeService()
	gen := s.gen

	go func() {
		info, infoErr := service.ChannelInfo(aiChannelID)
		vip, vipErr := service.ChannelVipInfo(aiChannelID)
		cats, catsErr := service.ChannelHomepage(aiChannelID)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if gen != s.gen {
				return
			}
			s.loading = false
			if infoErr != nil {
				if a.authBounce(infoErr) {
					return
				}
				s.infoErr = infoErr.Error()
			} else {
				s.info = info
			}
			if vipErr != nil {
				s.vipErr = vipErr.Error()
			} else {
				s.vip = vip
			}
			if catsErr != nil {
				s.catsErr = catsErr.Error()
			} else {
				s.cats = cats
				if len(s.cats) > 0 && len(s.cats[0].List) > 0 {
					a.loadAITopic()
				}
			}
		})
	}()
}

// loadAITopic 当前二级分类的内容详情；失败时 UI 回退内嵌 items。
func (a *app) loadAITopic() {
	if a.win == nil {
		return
	}
	s := &a.ai
	cat := a.aiCurrentCat()
	if cat == nil || s.subIdx >= len(cat.List) {
		return
	}
	topicID := cat.List[s.subIdx].ID
	if topicID == 0 {
		return
	}
	a.win.Invalidate()
	service := activeService()
	go func() {
		topic, err := service.ChannelTopicDetail(topicID)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if err != nil {
				s.topicErr = err.Error()
				s.topics = nil
				return
			}
			s.topicErr = ""
			if topic != nil {
				s.topics = topic // service 已解包 topic 包装层
			}
		})
	}()
}
