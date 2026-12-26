package main

import (
	"strings"
	"time"

	"dedao-mygo/services"

	"github.com/egoist/mygo/ui"
)

// 课程详情页。对应 webui 的 CourseDetailPage：课程信息 + 章节/文章列表。
// 数据全部来自 CourseInfo(enid)（内含 chapter_list 与 flat_article_list）。

type courseDetailState struct {
	enid    string
	loading bool
	err     string
	info    *services.CourseInfo

	rows            []courseRow
	selectedArticle int
	listState       ui.ListState

	dlType  int // 0 mp3 / 1 pdf / 2 md
	dlMerge bool
}

type courseRow struct {
	chapter string // 非空表示章节头
	title   string
	enid    string
	kind    string // 文章形态：audio/video/图文
	time    string
}

func (a *app) courseDetailPage(c *ui.Context, enid string) {
	s := &a.course
	t := c.Theme()

	switch {
	case s.err != "":
		ui.Column(c).Fill().Center().Gap(12).Children(func() {
			ui.Text(c, "加载失败").TextColor(t.TextMuted)
			ui.Text(c, s.err).FontSize(fontBody).TextColor(t.TextMuted).MaxWidth(480).TextAlign(ui.Center)
			ui.Button(c, "重试").OnClick(func() { a.loadCourseDetail(enid) })
		})
	case s.info == nil && s.loading:
		ui.Column(c).Fill().Padding(spaceXL, space2XL).Gap(20).Children(func() {
			skeletonHeader(c)
			skeletonRows(c, 5)
		})
	case s.info != nil:
		a.courseDetailView(c)
	}

	if s.enid != enid && !s.loading && a.win != nil {
		a.loadCourseDetail(enid)
	}
}

func (a *app) courseDetailView(c *ui.Context) {
	s := &a.course
	t := c.Theme()
	info := s.info
	ci := info.ClassInfo

	ui.Column(c).Fill().Padding(spaceXL, space2XL).Gap(18).Children(func() {
		// 课程信息头
		ui.Row(c).Gap(20).Children(func() {
			cover(c, a, firstNonEmpty(ci.Logo, ci.IndexImg, ci.SquareImg), 84, 112, 8)
			ui.Column(c).Gap(8).Grow(1).Children(func() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, ci.Name).FontSize(fontHeading).FontWeight(weightSemibold).Grow(1)
					access := resolveCourseAccess(&ci)
					ui.Text(c, access.label).FontSize(fontMicro).FontWeight(weightMedium).
						TextColor(access.color(t)).NoWrap()
					if ci.PriceDesc != "" && !access.owned {
						ui.Text(c, ci.PriceDesc).FontSize(fontCaption).TextColor(t.TextMuted)
					}
				})
				if ci.LecturerNameAndTitle != "" {
					ui.Text(c, ci.LecturerNameAndTitle).FontSize(fontBody).TextColor(t.TextMuted).NoWrap()
				}
				if ci.Intro != "" {
					ui.Text(c, ci.Intro).FontSize(fontBody).TextColor(t.TextMuted).MaxLines(3)
				}
				ui.Row(c).Gap(16).Children(func() {
					status := "更新中"
					if ci.IsFinished == 1 {
						status = "已完结"
					}
					ui.Text(c, status).FontSize(fontCaption).TextColor(t.TextMuted)
					if ci.CurrentArticleCount > 0 {
						ui.Textf(c, "共 %d 篇", ci.CurrentArticleCount).FontSize(fontCaption).TextColor(t.TextMuted)
					}
					if ci.LearnUserCount > 0 {
						ui.Textf(c, "%d 人在学", ci.LearnUserCount).FontSize(fontCaption).TextColor(t.TextMuted)
					}
					if ci.Collection.CollectionCount > 0 {
						ui.Textf(c, "%d 人收藏", ci.Collection.CollectionCount).FontSize(fontCaption).TextColor(t.TextMuted)
					}
				})
			})
		})
		ui.Divider(c)

		// 讲师
		if ci.LecturerName != "" {
			ui.Row(c).Gap(14).AlignItems(ui.Center).Padding(spaceSM, 0).Children(func() {
				cover(c, a, ci.LecturerAvatar, 52, 52, 26)
				ui.Column(c).Gap(4).Grow(1).Children(func() {
					ui.Text(c, ci.LecturerName).FontSize(fontBody).FontWeight(weightSemibold)
					if ci.LecturerTitle != "" {
						ui.Text(c, ci.LecturerTitle).FontSize(fontCaption).TextColor(t.TextMuted).NoWrap()
					}
					if ci.LecturerIntro != "" {
						ui.Text(c, ci.LecturerIntro).FontSize(fontCaption).TextColor(t.TextMuted).MaxLines(3)
					}
				})
			})
		}

		// 课程亮点
		if ci.Highlight != "" {
			ui.Column(c).Gap(8).Children(func() {
				sectionHeader(c, icon("sparkles"), "课程亮点", nil)
				ui.Text(c, ci.Highlight).FontSize(fontBody).MaxLines(6)
			})
		}

		// 课程评价
		if len(info.ClassCommentInfo.CommentList) > 0 {
			ui.Column(c).Gap(8).Children(func() {
				score := info.ClassCommentInfo.AverageScore
				header := "课程评价"
				if score != "" {
					header = "课程评价 · " + score + " 分"
				}
				sectionHeader(c, icon("star"), header, nil)
				for _, cm := range info.ClassCommentInfo.CommentList {
					ui.Column(c).Gap(4).Padding(spaceSM, 0).Children(func() {
						ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
							cover(c, a, cm.AvatarS, 26, 26, 13)
							ui.Text(c, cm.Nickname).FontSize(fontBody).Grow(1).NoWrap()
							if cm.Score > 0 {
								ui.Text(c, strings.Repeat("★", cm.Score)).FontSize(fontMicro).TextColor(t.Accent)
							}
						})
						if cm.NoStyleContent != "" {
							ui.Text(c, cm.NoStyleContent).FontSize(fontCaption).TextColor(t.TextMuted).MaxLines(3)
						}
					})
				}
			})
		}

		// 下载入口（未报名且非会员内容时禁用，webui resolveCourseAccess 同口径）
		access := resolveCourseAccess(&ci)
		ui.Column(c).Gap(10).Children(func() {
			sectionHeader(c, icon("download"), "下载", nil)
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Segmented(c, &s.dlType, "MP3 音频", "文稿 PDF", "文稿 Markdown")
				ui.Checkbox(c, &s.dlMerge, "合并音频")
				ui.PrimaryButton(c, "开始下载").Disabled(!access.canDownload).OnClick(func() {
					a.startCourseDownload(s.enid, ci.Name, s.dlType+1, s.dlMerge, 0)
				})
			})
			if !access.canDownload && access.reason != "" {
				ui.Text(c, access.reason).FontSize(fontCaption).TextColor(t.TextMuted)
			}
		})

		// 全部文章（独立页面：游标分页 / 播放 / 单篇下载）
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "全部文章").FontSize(fontBody).FontWeight(weightSemibold).Grow(1)
			ui.PrimaryButton(c, "查看课程内容").OnClick(func() {
				a.router.Push("/course/" + s.enid + "/articles?title=" + ci.Name)
			})
		})

		// 文章列表（章节头做 List 的 pinned header）
		s.listState.Selected = &s.selectedArticle
		s.listState.Header = func(i int) bool {
			return i < len(s.rows) && s.rows[i].chapter != ""
		}
		list := ui.List(c, &s.listState, len(s.rows), func(i int) {
			r := s.rows[i]
			if r.chapter != "" {
				ui.Row(c).Padding(10, 2, 4, 2).Children(func() {
					ui.Text(c, r.chapter).FontSize(fontTitle).FontWeight(weightSemibold).TextColor(t.TextMuted)
				}).Background(t.Background)
				return
			}
			ui.Row(c.Key(r.enid)).Padding(6, 2).Gap(10).AlignItems(ui.Center).Children(func() {
				kindIcon(c, r.kind)
				ui.Column(c).Gap(4).Grow(1).Children(func() {
					ui.Text(c, r.title).FontSize(fontTitle).NoWrap()
					if r.time != "" {
						ui.Text(c, r.time).FontSize(fontCaption).TextColor(t.TextMuted).NoWrap()
					}
				})
			})
		}).Grow(1)
		if list.Changed() && s.selectedArticle >= 0 && s.selectedArticle < len(s.rows) {
			r := s.rows[s.selectedArticle]
			s.selectedArticle = -1
			if r.chapter == "" {
				a.router.Push("/article/" + r.enid + "?class=" + s.enid)
			}
		}
		list.Children(func() {
			if len(s.rows) == 0 {
				ui.Text(c, "暂无更新内容").TextColor(t.TextMuted).Padding(24)
			}
		})
	})
}

// kindIcon 文章形态图标芯片：音频/视频/图文。
func kindIcon(c *ui.Context, kind string) {
	t := c.Theme()
	var svg *ui.SVG
	switch kind {
	case "audio":
		svg = icon("headphones")
	case "video":
		svg = icon("play-circle")
	default:
		svg = icon("book-open")
	}
	ui.Box(c).Size(30, 30).Radius(4).Background(t.Surface).Center().Children(func() {
		ui.Icon(c, svg).FontSize(fontBody).TextColor(t.TextMuted)
	})
}

// kindLabel 文章形态标签：音频/视频/空（图文）。
func kindLabel(kind string) string {
	switch kind {
	case "audio":
		return "音频"
	case "video":
		return "视频"
	default:
		return "图文"
	}
}

// courseAccess 课程访问口径（webui resolveCourseAccess 同款）。
type courseAccess struct {
	owned       bool // 已报名
	canDownload bool
	reason      string // 不可下载时的说明
	label       string // 徽标文案
}

func (ca courseAccess) color(t *ui.Theme) ui.Color {
	if ca.owned {
		return ui.Hex("#4a9d6e")
	}
	return t.TextMuted
}

// resolveCourseAccess 判定：已订阅 → 已购可下载；会员内容且当前账号是会员 → 会员可看不可下载；
// 其余 → 未报名。
func resolveCourseAccess(ci *services.ClassInfo) courseAccess {
	switch {
	case ci.IsSubscribe == 1:
		return courseAccess{owned: true, canDownload: true, label: "已购"}
	case ci.IsInVip || ci.IsVip:
		return courseAccess{label: "会员内容", canDownload: false,
			reason: "会员专属内容，请在得到 App 内以会员身份收听"}
	default:
		return courseAccess{label: "未报名", canDownload: false,
			reason: "尚未购买该课程，仅可查看试读内容"}
	}
}

func articleKind(ab *services.ArticleBase) string {
	switch {
	case len(ab.AudioAliasIds) > 0 || ab.DdMediaID != 0:
		return "audio"
	case ab.VideoStatus == 1:
		return "video"
	default:
		return ""
	}
}

func articleTime(ab *services.ArticleBase) string {
	if ab.PublishTime <= 0 {
		return ""
	}
	return time.Unix(int64(ab.PublishTime), 0).Format("2006-01-02")
}

// buildCourseRows 把章节/文章拍平成带章节头的行模型。
func buildCourseRows(info *services.CourseInfo) []courseRow {
	var rows []courseRow
	if len(info.ChapterList) > 0 {
		for _, ch := range info.ChapterList {
			name := ch.Name
			if ch.OrderName != "" {
				name = ch.OrderName + " " + name
			}
			rows = append(rows, courseRow{chapter: name})
			for i := range ch.ArticleList {
				art := &ch.ArticleList[i]
				rows = append(rows, courseRow{
					title: art.Title,
					enid:  art.Enid,
					kind:  articleKind(art),
					time:  articleTime(art),
				})
			}
		}
		return rows
	}
	for i := range info.FlatArticleList {
		art := &info.FlatArticleList[i]
		rows = append(rows, courseRow{
			title: art.Title,
			enid:  art.Enid,
			kind:  articleKind(art),
			time:  articleTime(art),
		})
	}
	return rows
}

func (a *app) loadCourseDetail(enid string) {
	s := &a.course
	s.enid = enid
	s.loading = true
	s.info = nil
	s.err = ""
	s.rows = nil
	a.win.Invalidate()

	go func() {
		info, err := activeService().CourseInfo(enid)
		a.win.Update(func() {
			s.loading = false
			if err != nil {
				if a.authBounce(err) {
					return
				}
				s.err = err.Error()
				return
			}
			s.info = info
			s.rows = buildCourseRows(info)
		})
	}()
}
