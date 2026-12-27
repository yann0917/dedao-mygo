package main

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"dedao-mygo/services"

	"github.com/egoist/mygo/ui"
	ima "github.com/yann0917/ima-go"
)

// 新页面（已购/管理/阅读器/书评/AI 学习圈/听书合集/ima）的假数据渲染测试：
// 各状态能构建出帧、关键文案可见；win == nil 不发起任何请求。

// seedShell 构建一个已登录、停在 path 的假应用。
func seedShell(t *testing.T, path string) *app {
	t.Helper()
	a := newTestApp()
	a.authed = true
	a.user = &services.User{Nickname: "tester"}
	a.router = ui.NewRouter(path)
	return a
}

func wantTexts(t *testing.T, a *app, wants []string) {
	t.Helper()
	tt := ui.NewTester(a.view, 1120, 720)
	for _, want := range wants {
		if !tt.HasText(want) {
			t.Errorf("应包含 %q，texts=%q", want, tt.Texts())
		}
	}
}

func TestPurchasedPageRenders(t *testing.T) {
	a := seedShell(t, "/purchased/courses")
	s := a.purchasedStateFor(services.CateCourse)
	s.filterLoaded = true
	s.filters = []services.NavbarChild{
		{Name: "全部", Filter: services.CatAll},
		{Name: "课程", Filter: "class"},
	}
	s.filter = services.CatAll
	s.total = 5
	s.page = 1
	s.items = []services.Course{
		{Enid: "c1", Title: "科学思维课", Author: "卓克", CourseNum: 100, PublishNum: 80, Progress: 35},
		{Enid: "c2", Title: "管理学课", Author: "宁向东", IsGroup: true, GroupID: 9},
	}
	wantTexts(t, a, []string{"已购课程", "全部", "科学思维课", "已更 80/100", "内容分组", "详情", "下载", "加载更多"})
}

func TestEbookPurchasedActions(t *testing.T) {
	a := seedShell(t, "/purchased/ebooks")
	s := a.purchasedStateFor(services.CateEbook)
	s.filterLoaded = true
	s.filter = services.CatAll
	s.items = []services.Course{
		{Enid: "e1", Title: "置身事内", Author: "兰小欢", Price: "59.00"},
	}
	wantTexts(t, a, []string{"已购电子书", "置身事内", "阅读", "详情", "书评"})
}

func TestEbookDetailRenders(t *testing.T) {
	a := seedShell(t, "/ebook/e1")
	a.ebook.enid = "e1"
	a.ebook.detail = &services.EbookDetail{
		Title:               "置身事内",
		BookAuthor:          "兰小欢",
		Count:               153000, // 接口字段是字数，不是章节数
		Price:               "59.00",
		CanTrialRead:        true,
		TrialReadProportion: "30%",
		BookIntro:           "一部讲述中国政府与经济的书",
		CatalogList: []services.Catelog{
			{Text: "版权信息", Level: 0},
			{Text: "第一章", Level: 0},
			{Text: "第一节", Level: 1},
		},
	}
	var noteOwner services.NotesOwner
	noteOwner.Name = "读者甲"
	notes := &services.EbookNoteListResponse{}
	notes.List = []services.EbookNote{{NoteID: 1, Note: "写得很好", NotesOwner: noteOwner}}
	a.ebook.notes = notes
	wantTexts(t, a, []string{
		"置身事内", "兰小欢", "章节数", "字数", "15.3 万字",
		"阅读", "加入书架", "下载", "简介", "目录", "热门笔记", "读者甲",
	})
	// 章节数是目录条数（3），不是字数 153000
	tt := ui.NewTester(a.view, 1120, 720)
	if !slices.Contains(tt.Texts(), "3") {
		t.Errorf("章节数应显示目录条数 3，texts=%q", tt.Texts())
	}
}

func TestReaderRenders(t *testing.T) {
	a := seedShell(t, "/ebook/e1/read")
	a.reader.enid = "e1"
	a.reader.title = "置身事内"
	a.reader.W, a.reader.H, a.reader.layoutInit = 900, 600, true
	a.reader.settingsOpen = true // 默认收起，测试打开设置面板
	wantTexts(t, a, []string{"置身事内", "章节", "字号", "行距", "字体", "主题", "翻页"})
}

func TestCommentsRenders(t *testing.T) {
	a := seedShell(t, "/ebook/e1/comments")
	a.comments.enid = "e1"
	a.comments.title = "置身事内"
	a.comments.total = 1
	a.comments.score = "8.6"
	note := services.EbookNote{
		NoteID:    1,
		NoteTitle: "值得一读",
		NoteLine:  `[{"type":"paragraph","contents":[[{"type":"text","text":{"content":"很有启发","bold":true}}]]}]`,
	}
	note.NotesCount = services.NotesCount{LikeCount: 3, CommentCount: 1}
	a.comments.items = []services.EbookNote{note}
	wantTexts(t, a, []string{"置身事内", "总评论 1", "平均评分 8.6", "值得一读", "很有启发", "点赞 3"})
}

func TestAIChannelRenders(t *testing.T) {
	a := seedShell(t, "/ai-channel")
	info := &services.ChannelInfo{Title: "AI 学习圈", Description: "前沿 AI 内容"}
	info.Statistics.TotalSubscribers = 12345
	a.ai.info = info
	a.ai.vip = &services.ChannelVipInfo{}
	item := services.ChannelItem{
		ProductID: 1, EnID: "x1", ClassEnID: "k1",
		Title: "理解大模型", ProductType: 66, DifficultyLevel: 1,
		Duration: 600, LearnCount: 99,
	}
	topic := services.ChannelTopicCategory{Title: "大模型入门", Intro: "零基础", Length: 1}
	topic.Items = []services.ChannelItem{item}
	cat := services.ChannelHomepageCategory{CategoryName: "通识"}
	cat.List = []services.ChannelTopicCategory{topic}
	a.ai.cats = []services.ChannelHomepageCategory{cat}
	wantTexts(t, a, []string{
		"AI 学习圈", "12345 人加入", "未开通会员", "通识",
		"大模型入门", "理解大模型", "入门", "课程",
	})
}

func TestAudioGroupRenders(t *testing.T) {
	a := seedShell(t, "/audio-group/g1")
	a.group.enid = "g1"
	item := services.OutsideItem{Title: "第一讲"}
	item.Extra.Enid = "i1"
	item.Extra.AudioAliasID = "a1"
	item.Extra.Duration = 900
	item.Extra.OdobAudioDetail = services.Audio{MP3PlayURL: "https://x/m3u8", Duration: 900}
	detail := &services.OutsideDetail{Count: 1}
	detail.SPU.Title = "资治通鉴"
	detail.SPU.Summary = "名家讲书合集"
	detail.SPU.Extra.TeacherName = "XXX"
	detail.SPU.Extra.GroupTypeName = "名家讲书"
	detail.SPU.Extra.OdobConsumerNum = 321
	detail.Items = []services.OutsideItem{item}
	a.group.detail = detail
	a.group.items = detail.Items
	wantTexts(t, a, []string{"资治通鉴", "名家讲书", "播放整组", "本合集内容", "第一讲", "文稿"})
}

func TestManageRenders(t *testing.T) {
	a := seedShell(t, "/purchased/manage")
	ts := &a.manage.tabs[manageTabCourse]
	ts.loaded = true
	ts.filterLoaded = true
	ts.filter = services.CatAll
	ts.page, ts.size, ts.total = 1, 20, 1
	ts.items = []services.Course{{Enid: "m1", Title: "逻辑学通识课", Author: "王小雨", Progress: 50}}
	wantTexts(t, a, []string{"已购管理", "课程", "电子书", "听书", "锦囊", "逻辑学通识课", "已学 50%", "详情"})
}

func TestImaDialogRenders(t *testing.T) {
	a := seedShell(t, "/home")
	a.ima.listsSent = true
	a.ima.nbList = []ima.Notebook{{Name: "默认笔记本", NoteNumber: 3}}
	a.openImaDialog("article", "art1", "第 1 讲", 1)
	wantTexts(t, a, []string{
		"发送到 ima", "目标", "笔记", "知识库", "不放入笔记本",
		"重新发送已同步的文稿", "发送", "关闭",
	})
}

func TestDownloadsCancelRenders(t *testing.T) {
	a := seedShell(t, "/downloads")
	running := &downloadTask{id: 2, kind: "课程", title: "逻辑学通识课", status: "running", pct: 42}
	ctx, cancel := context.WithCancel(context.Background())
	running.cancel = cancel
	a.downMgr.tasks = []*downloadTask{
		{id: 1, kind: "听书", title: "置身事内", status: "canceled"},
		running,
	}
	wantTexts(t, a, []string{"下载管理", "逻辑学通识课", "取消", "置身事内", "已取消", "重新发起下载可续传"})

	// 取消只触发中断；状态由下载协程回写（此处验证调用安全）
	a.cancelTask(running)
	if ctx.Err() == nil {
		t.Error("cancelTask 应触发 context 取消")
	}
}

func TestCourseArticlesRenders(t *testing.T) {
	a := seedShell(t, "/course/k1/articles")
	a.articles.classEnid = "k1"
	a.articles.title = "科学思维课"
	art := services.ArticleIntro{}
	art.ID = 1
	art.Enid = "a1"
	art.Title = "第 1 讲"
	art.IsRead = true
	art.PublishTime = int(time.Now().Unix())
	art.Audio = &services.Audio{MP3PlayURL: "https://x/m3u8"}
	a.articles.items = []services.ArticleIntro{art}
	a.articles.hasMore = false
	wantTexts(t, a, []string{
		"科学思维课", "播放全部", "发送到 ima", "课程详情",
		"第 1 讲", "已读", "播放", "文章", "下载",
	})
}

// 折叠态侧边栏：条目只留图标，但必须有「展开侧栏」按钮且能翻转偏好。
// （曾因底部控件横排溢出 56 宽，展开按钮被挤出可视区点不到。）
func TestSidebarFold(t *testing.T) {
	a := seedShell(t, "/home")
	a.prefs.SidebarFold = true
	wantTexts(t, a, []string{"得", "展开侧栏", "退出当前账号"})

	a.toggleSidebarFold()
	if a.prefs.SidebarFold {
		t.Error("toggleSidebarFold 应翻转为展开")
	}
	// 展开后条目文字回到侧边栏
	wantTexts(t, a, []string{"首页", "学习记录", "已购管理", "收起侧栏"})
}

// 榜单页二级分类较多时纵向结构仍完整：分组与组内榜单名都在帧里，
// 分类行在横向滚动容器内（曾因 Segmented 不收缩被窗口裁掉尾部）。
func TestRankOverflowRenders(t *testing.T) {
	a := seedShell(t, "/rank")
	groups := []string{"课程", "电子书", "听书", "锦囊"}
	types := make([]string, 0, 14)
	for i := 1; i <= 14; i++ {
		types = append(types, fmt.Sprintf("榜单分类%02d", i))
	}
	a.rank.base = &services.RankSquareBaseInfo{NavList: []services.RankNavGroup{
		{Name: groups[0], RankTypeList: nil},
	}}
	for i, name := range types {
		a.rank.base.NavList[0].RankTypeList = append(a.rank.base.NavList[0].RankTypeList,
			services.RankTypeInfo{RankID: 100 + i, Title: name})
	}
	for _, g := range groups[1:] {
		a.rank.base.NavList = append(a.rank.base.NavList, services.RankNavGroup{Name: g})
	}
	wantTexts(t, a, append([]string{"排行榜", groups[0], groups[3]}, types...))
}

// 下载弹窗：详情页只留一个「下载」按钮，格式/选项收进弹窗；
// 三种内容类型各自的格式项都要出现在弹窗里。
func TestDownloadDialogRenders(t *testing.T) {
	steps := []struct {
		kind string
		want []string
	}{
		{"course", []string{"下载", "置身事内", "格式", "MP3 音频", "文稿 PDF", "文稿 Markdown", "合并音频", "开始下载"}},
		{"audio", []string{"下载", "格式", "MP3 音频", "文稿 PDF", "文稿 Markdown", "开始下载"}},
		{"ebook", []string{"下载", "置身事内", "格式", "HTML", "PDF", "EPUB", "开始下载"}},
	}
	for _, st := range steps {
		a := seedShell(t, "/home")
		a.openDownloadDialog(st.kind, "e1", "置身事内")
		wantTexts(t, a, st.want)
		if st.kind != "course" && hasTexts(t, a, "合并音频") {
			t.Errorf("%s 弹窗不应出现合并音频选项", st.kind)
		}
	}
}

func hasTexts(t *testing.T, a *app, want string) bool {
	t.Helper()
	tt := ui.NewTester(a.view, 1120, 720)
	return tt.HasText(want)
}
