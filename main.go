// dedao-mygo —— 得到课程下载器的 mygo native UI 版本。
// UI 参考 dedao-dl webui，核心层（services/request/config/utils/downloader）与
// dedao-dl 同源。本文件是应用入口：初始化配置、创建窗口、按登录态分流。
package main

import (
	"log"
	"os"
	"path/filepath"
	"time"

	dedaoapp "dedao-mygo/app"
	"dedao-mygo/config"
	"dedao-mygo/services"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// app 是整个窗口的应用状态。view 每帧从它构建界面。
type app struct {
	win    *mygo.Window
	router *ui.Router
	prefs  uiPrefs // 界面偏好（主题 / 侧栏 / 视图 / 阅读器排版）

	images     map[string]*imageEntry     // 远程图片缓存，键为 URL
	labelCache map[string]labelCacheEntry // 首页分类内容缓存（5 分钟 TTL）

	user *services.User // 当前登录用户，登录/启动时拉取一次

	authed     bool             // 登录门卫：true 显示主界面，false 显示登录页
	mdOpts     markdown.Options // 文章 markdown 渲染配置（含远程图片加载）
	commentsMd markdown.Options // 书评正文渲染：字号与页面字阶一致，行距略松

	login     loginState
	purchases map[string]*purchasedState // 已购四个分类的独立状态
	course    courseDetailState
	articles  courseArticlesState // 课程文章列表
	article   articleState        // 文章阅读（aType 1=课程文章 2=听书文稿）
	recent    recentState
	center    userState

	home     homeState
	search   searchState
	rank     rankState
	algo     algoState
	ebook    ebookState
	comments ebookCommentsState // 电子书书评
	reader   readerState        // 电子书阅读器
	audio    audioState
	group    audioGroupState     // 听书合集（名家讲书）
	ai       aiChannelState      // AI 学习圈
	manage   manageState         // 已购管理
	ima      imaState            // 发送到 ima
	dlDlg    downloadDialogState // 下载弹窗（格式/选项）
	upd      updateState         // 自动更新
	downMgr  downloadManagerState

	player playerState
}

// dataDir 配置与缓存目录。默认 ~/.dedao-mygo（打包成 .app 后 cwd 不可靠），
// 可用环境变量 DEDAO_MYGO_DATA 覆盖。
func dataDir() string {
	if v := os.Getenv("DEDAO_MYGO_DATA"); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return filepath.Join(home, ".dedao-mygo")
}

func newApp() *app {
	// 调试：DEDAO_MYGO_PAGE 指定起始页（配合 DEDAO_MYGO_FAKE=1 逐页查看）
	start := os.Getenv("DEDAO_MYGO_PAGE")
	if start == "" || start[0] != '/' {
		start = "/home" // 与 webui 一致：首页
	}
	return &app{
		router:     ui.NewRouter(start),
		prefs:      loadPrefs(),
		purchases:  map[string]*purchasedState{},
		images:     map[string]*imageEntry{},
		labelCache: map[string]labelCacheEntry{},
		mdOpts: markdown.Options{
			LoadImage: mdLoadImage,
			Theme:     &markdown.Theme{FontSize: 16, LineHeight: 1.7},
		},
		commentsMd: markdown.Options{
			LoadImage: mdLoadImage,
			Theme: &markdown.Theme{
				FontSize:     fontBody, // 15，与页面正文一致
				LineHeight:   2.1,      // CJK 长文书评的阅读密度（webui leading-7 同档）
				BlockSpacing: 1.0,      // 段落间也松开（默认 0.75em）
			},
		},
	}
}

func (a *app) view(c *ui.Context) {
	a.applyTheme(c)
	if !a.authed {
		a.loginView(c)
		return
	}
	a.shellView(c)
}

func main() {
	// UI 探针：假数据渲染主界面（不碰配置与 BadgerDB，避免锁冲突）。
	// DEDAO_MYGO_PAGE 指定起始页（如 /purchased/ebooks），默认 /home；
	// 播放条探针用 DEDAO_MYGO_UIPROBE=bar 单独渲染。
	if os.Getenv("DEDAO_MYGO_UIPROBE") == "1" {
		a := newApp()
		a.authed = true
		a.user = &services.User{Nickname: "验收用户", StudySerialDays: 12, TodayStudyTime: 2700}
		a.seedFakeData()
		a.player.queue = []playerTrack{{Title: "《入门》｜ 邓一丁解读", Sub: "每天听本书"}}
		a.player.idx = 0
		a.player.position = 204 * time.Second
		a.player.duration = 1981 * time.Second
		a.player.speed = 1.0
		page := os.Getenv("DEDAO_MYGO_PAGE")
		if page == "" || page[0] != '/' {
			page = "/home"
		}
		a.router = ui.NewRouter(page)
		mygo.App.WhenReady(func() {
			a.win = mygo.NewWindow(mygo.WindowOptions{
				Title: "dedao-mygo probe",
				Width: 1120, Height: 720,
				Content: ui.View(a.view),
			})
			a.initPlayerEngine()
			a.startPlayerTicker()
		})
		if err := mygo.App.Run(); err != nil {
			log.Fatal(err)
		}
		return
	}

	dir := dataDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Fatal(err)
	}
	config.Instance = config.New(filepath.Join(dir, "config.json"))
	if err := config.Instance.Init(); err != nil {
		log.Fatalf("初始化配置失败: %v", err)
	}
	dedaoapp.OutputDir = filepath.Join(dir, "output")

	// 目录建好后再读偏好（DEDAO_MYGO_DATA 此时已生效）
	a := newApp()
	a.prefs = loadPrefs()
	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "得到 dedao-mygo",
			Width:     1120,
			Height:    720,
			MinWidth:  880,
			MinHeight: 560,
			StateKey:  "main",
			Content:   ui.View(a.view),
		})
		a.initPlayerEngine()
		a.startPlayerTicker()
		startWatchdog()
		a.scheduleUpdateCheck()
		a.scheduleUpdateCheck()
		if config.Instance.HasActiveUser() {
			go func() {
				user := currentUser()
				a.win.Update(func() {
					a.user = user
					a.authed = true
				})
			}()
		} else if os.Getenv("DEDAO_MYGO_FAKE") == "1" {
			// 调试：无登录态时看主界面布局，页面数据用合成样本，不发请求
			a.user = &services.User{Nickname: "调试用户", StudySerialDays: 12, TodayStudyTime: 45}
			a.authed = true
			a.seedFakeData()
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// activeService 返回当前登录用户的 API 服务。
func activeService() *services.Service {
	return config.Instance.ActiveUserService()
}

// currentUser 返回当前登录用户；未登录或拉取失败返回 nil。
func currentUser() *services.User {
	u, err := activeService().User()
	if err != nil {
		return nil
	}
	return u
}
