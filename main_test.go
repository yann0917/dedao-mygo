package main

import (
	"testing"

	"dedao-mygo/services"

	"github.com/egoist/mygo/ui"
)

// newTestApp 测试专用：偏好用默认值，不读真实 ui.json
// （否则用户折了侧栏，测试就跟着只渲染图标）。
func newTestApp() *app {
	a := newApp()
	a.prefs = defaultPrefs()
	return a
}

// 视图冒烟测试：无窗口（a.win == nil）时不得发起任何网络请求，
// 且各视图能正常构建出帧。
func TestLoginView(t *testing.T) {
	a := newTestApp()
	tt := ui.NewTester(a.view, 1120, 720)
	if !tt.HasText("得到") {
		t.Errorf("登录页应显示标题，texts=%q", tt.Texts())
	}
}

// 侧边栏分组与条目对齐 webui（首页/学习记录/得到榜单/AI 学习圈 · 已购五项 · 账号）。
func TestShellView(t *testing.T) {
	a := newTestApp()
	a.authed = true
	a.user = &services.User{Nickname: "tester"}
	tt := ui.NewTester(a.view, 1120, 720)
	for _, want := range []string{"首页", "学习记录", "得到榜单", "AI 学习圈", "已购管理", "课程", "电子书", "听书", "锦囊", "用户中心"} {
		if !tt.HasText(want) {
			t.Errorf("侧边栏应包含 %q，texts=%q", want, tt.Texts())
		}
	}
}

// 详情页路径要归到所属的已购列表项（webui isActiveNav 的嵌套前缀规则）。
func TestNavActivePath(t *testing.T) {
	a := newTestApp()
	cases := map[string]string{
		"/home":                "/home",
		"/course/abc":          "/purchased/courses",
		"/course/abc/articles": "/purchased/courses",
		"/ebook/xyz":           "/purchased/ebooks",
		"/ebook/xyz/read":      "/purchased/ebooks",
		"/audio/xyz":           "/purchased/audios",
		"/audio-group/xyz":     "/purchased/audios",
		"/article/xyz":         "",
		"/purchased/manage":    "/purchased/manage",
		"/purchased/courses":   "/purchased/courses",
		"/product/abc?type=4":  "/purchased/compass",
		"/product/abc?type=2":  "/purchased/ebooks",
	}
	for path, want := range cases {
		a.router.Push(path)
		if got := a.navActivePath(); got != want {
			t.Errorf("%s → %q，期望 %q", path, got, want)
		}
	}
}

// 各路由（含占位页）都能构建出帧，不 panic。
func TestRoutesRender(t *testing.T) {
	for _, path := range []string{
		"/home", "/recent", "/rank", "/ai-channel", "/algo", "/search",
		"/purchased/manage", "/purchased/courses", "/purchased/ebooks", "/purchased/audios", "/purchased/compass",
		"/course/x", "/course/x/articles", "/article/x", "/audio/x", "/audio-group/x",
		"/ebook/x", "/ebook/x/read", "/ebook/x/comments", "/product/x?type=2",
		"/downloads", "/user", "/no-such-page",
	} {
		a := newTestApp()
		a.authed = true
		a.router = ui.NewRouter(path)
		tt := ui.NewTester(a.view, 1120, 720)
		if len(tt.Texts()) == 0 {
			t.Errorf("%s 渲染为空", path)
		}
	}
}
