package main

import (
	"strings"

	"dedao-mygo/services"

	"github.com/egoist/mygo/ui"
)

// shellView 主界面：左侧边栏 + 细线分隔 + 右侧路由页面 + 底部播放条。
// 弹窗（发送到 ima / 更新）挂在窗口级。
func (a *app) shellView(c *ui.Context) {
	t := c.Theme()
	// Grow(1) 而不是 Fill：Fill 会把内容框整个占住，内容一高，
	// 底下播放条就被顶出窗口裁掉；Grow 只吃播放条之后剩下的高度。
	ui.Row(c).FillWidth().Grow(1).AlignItems(ui.Stretch).Children(func() {
		a.sidebar(c)
		ui.Divider(c).Background(t.Border)
		a.router.View(c, func(r *ui.Route) { a.route(c, r) })
	})
	a.playerBar(c)

	// 窗口级浮层
	if a.ima.open {
		ui.Modal(c, &a.ima.open, func() {
			a.imaDialogView(c)
		})
	}
	a.updateModal(c)
}

// route 按路径构建页面。详情页不在侧边栏里，由 navActivePath 归到所属列表项。
func (a *app) route(c *ui.Context, r *ui.Route) {
	switch {
	case r.Match("/home"):
		r.Title("首页")
		a.homePage(c)
	case r.Match("/recent"):
		r.Title("学习记录")
		a.recentPage(c)
	case r.Match("/rank"):
		r.Title("得到榜单")
		a.rankPage(c)
	case r.Match("/ai-channel"):
		r.Title("AI 学习圈")
		a.aiChannelPage(c)
	case r.Match("/algo"):
		r.Title("分类发现")
		a.algoPage(c)
	case r.Match("/search"):
		r.Title("搜索")
		a.searchPage(c)

	case r.Match("/purchased/manage"):
		r.Title("已购管理")
		a.managePage(c)
	case r.Match("/purchased/courses"), r.Match("/courses"):
		r.Title("已购课程")
		a.purchasedPage(c, services.CateCourse)
	case r.Match("/purchased/ebooks"):
		r.Title("已购电子书")
		a.purchasedPage(c, services.CateEbook)
	case r.Match("/purchased/audios"):
		r.Title("已购听书")
		a.purchasedPage(c, services.CateAudioBook)
	case r.Match("/purchased/compass"):
		r.Title("已购锦囊")
		a.purchasedPage(c, services.CateAce)

	case r.Match("/course/{enid}"):
		r.Title("课程详情")
		a.courseDetailPage(c, r.Param("enid"))
	case r.Match("/course/{enid}/articles"):
		r.Title("课程文章")
		a.courseArticlesPage(c, r)
	case r.Match("/article/{enid}"):
		r.Title("文章")
		a.articlePage(c, r)
	case r.Match("/audio/{enid}"):
		r.Title("听书详情")
		a.audioPage(c, r.Param("enid"))
	case r.Match("/audio-group/{enid}"):
		r.Title("听书合集")
		a.audioGroupPage(c, r)
	case r.Match("/ebook/{enid}"):
		r.Title("电子书详情")
		a.ebookPage(c, r.Param("enid"))
	case r.Match("/ebook/{enid}/read"):
		r.Title("电子书阅读")
		a.readerPage(c, r)
	case r.Match("/ebook/{enid}/comments"):
		r.Title("电子书书评")
		a.ebookCommentsPage(c, r)
	case r.Match("/product/{enid}"):
		r.Title("详情")
		a.productPage(c, r)

	case r.Match("/downloads"):
		r.Title("下载管理")
		a.downloadsPage(c)
	case r.Match("/user"):
		r.Title("用户中心")
		a.userPage(c)
	default:
		ui.Text(c, "页面不存在").Padding(spaceXL)
	}
}

type navItem struct {
	path string
	icon string
	name string
}

// navActivePath 当前页面对应的侧边栏项：详情页归到它所属的已购列表，
// 文章页可能来自课程 / 听书 / 合集，不高亮任何一项。
func (a *app) navActivePath() string {
	p := a.router.Path()
	switch {
	case strings.HasPrefix(p, "/course/"), p == "/courses":
		return "/purchased/courses"
	case strings.HasPrefix(p, "/ebook/"):
		return "/purchased/ebooks"
	case strings.HasPrefix(p, "/audio/"), strings.HasPrefix(p, "/audio-group/"):
		return "/purchased/audios"
	case strings.HasPrefix(p, "/product/"):
		if strings.Contains(a.router.Location(), "type=4") {
			return "/purchased/compass"
		}
		return "/purchased/ebooks"
	case strings.HasPrefix(p, "/article/"):
		return ""
	}
	return p
}

// sidebar 左边的导航：原生 Sidebar（系统控件优先），顶部应用名，
// 底部账号区 + 主题 / 折叠。
func (a *app) sidebar(c *ui.Context) {
	fold := a.prefs.SidebarFold
	width := float32(200)
	if fold {
		width = 56
	}
	nav := a.navActivePath()

	ui.Column(c).Width(width).Children(func() {
		// 顶上放应用的名字，跟右边的主区域分开。
		brand := "得到下载器"
		if fold {
			brand = "得"
		}
		ui.Text(c, brand).FontSize(fontBody).FontWeight(weightSemibold).
			Padding(spaceMD, spaceLG, spaceXS, spaceLG)
		ui.Sidebar(c, &nav, func() {
			// 分组与顺序对齐 webui；分类发现 / 搜索 / 下载管理是 native 版独有
			a.navSection(c, fold, "发现",
				navItem{"/home", "home", "首页"},
				navItem{"/recent", "history", "学习记录"},
				navItem{"/rank", "trophy", "得到榜单"},
				navItem{"/ai-channel", "sparkles", "AI 学习圈"},
				navItem{"/algo", "compass", "分类发现"},
				navItem{"/search", "search", "搜索"},
			)
			a.navSection(c, fold, "已购",
				navItem{"/purchased/manage", "rows-3", "已购管理"},
				navItem{"/purchased/courses", "graduation-cap", "课程"},
				navItem{"/purchased/ebooks", "book-marked", "电子书"},
				navItem{"/purchased/audios", "headphones", "听书"},
				navItem{"/purchased/compass", "lightbulb", "锦囊"},
			)
			a.navSection(c, fold, "账号",
				navItem{"/downloads", "download", "下载管理"},
				navItem{"/user", "user", "用户中心"},
			)
		}).Grow(1).OnChange(func() {
			a.router.Push(nav)
		})
		hairline(c)

		// 底部账号区：头像 + 名字，右侧主题与折叠。
		ui.Row(c).Padding(spaceSM, spaceMD).Gap(spaceSM).AlignItems(ui.Center).Children(func() {
			if a.user != nil {
				cover(c, a, a.user.Avatar, 28, 28, 4)
				if !fold {
					ui.Column(c).Gap(1).Grow(1).OnClick(func() { a.router.Push("/user") }).Children(func() {
						ui.Text(c, a.user.Nickname).FontSize(fontCaption).FontWeight(weightMedium).NoWrap()
						ui.Text(c, "当前账号").FontSize(fontMicro).TextColor(c.Theme().TextMuted).NoWrap()
					})
				} else {
					ui.Box(c).Grow(1)
				}
			} else {
				ui.Box(c).Grow(1)
			}
			if !fold {
				iconButton(c, themeIconName(a.prefs.ThemeMode), "主题："+themeModeLabel(a.prefs.ThemeMode), a.cycleTheme)
			}
			// 退出当前账号（会话过期时应用也会自动回到登录页）
			iconButton(c, "log-out", "退出当前账号", a.logoutActive)
			foldName := "panel-left-close"
			foldTip := "收起侧栏"
			if fold {
				foldName, foldTip = "panel-left-open", "展开侧栏"
			}
			iconButton(c, foldName, foldTip, func() {
				a.prefs.SidebarFold = !a.prefs.SidebarFold
				a.savePrefs()
			})
		})
	})
}

// navSection 侧边栏分组：折叠时不显示标题与文字，只留图标。
func (a *app) navSection(c *ui.Context, fold bool, title string, items ...navItem) {
	label := title
	if fold {
		label = ""
	}
	ui.SidebarSection(c, label, nil, func() {
		for _, it := range items {
			item := it.name
			if fold {
				item = ""
			}
			ui.SidebarItem(c, it.path, icon(it.icon), item)
		}
	})
}
