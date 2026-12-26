package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// 界面偏好：与 config.json 分开存（ui.json），只含纯界面设置。
// 读写都在主线程（view / OnClick / win.Update）。

type uiPrefs struct {
	ThemeMode   string          `json:"themeMode"`   // system / light / dark
	SidebarFold bool            `json:"sidebarFold"` // 侧栏只留图标
	ListViews   map[string]bool `json:"listViews"`   // 已购分类 → 列表视图（缺省卡片）
	Reader      readerSettings  `json:"reader"`      // 电子书阅读器排版
}

// defaultPrefs 不读磁盘的默认偏好（测试用，避免吃到真实 ui.json）。
func defaultPrefs() uiPrefs {
	return uiPrefs{ThemeMode: "system", ListViews: map[string]bool{}, Reader: defaultReaderSettings()}
}

func prefsPath() string {
	return filepath.Join(dataDir(), "ui.json")
}

func loadPrefs() uiPrefs {
	p := defaultPrefs()
	data, err := os.ReadFile(prefsPath())
	if err != nil {
		return p
	}
	// 解析失败沿用默认值
	_ = json.Unmarshal(data, &p)
	if p.ThemeMode != "light" && p.ThemeMode != "dark" {
		p.ThemeMode = "system"
	}
	if p.ListViews == nil {
		p.ListViews = map[string]bool{}
	}
	return p
}

// savePrefs 落盘；无窗口（Tester）环境不写，避免污染真实配置。
func (a *app) savePrefs() {
	if a.win == nil {
		return
	}
	data, err := json.MarshalIndent(a.prefs, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(prefsPath(), data, 0o644)
}

// cycleTheme 跟随系统 → 浅色 → 深色 循环。
func (a *app) cycleTheme() {
	switch a.prefs.ThemeMode {
	case "system":
		a.prefs.ThemeMode = "light"
	case "light":
		a.prefs.ThemeMode = "dark"
	default:
		a.prefs.ThemeMode = "system"
	}
	a.savePrefs()
	if a.win != nil {
		a.win.Invalidate()
	}
}

func themeIconName(mode string) string {
	switch mode {
	case "light":
		return "sun"
	case "dark":
		return "moon"
	default:
		return "monitor"
	}
}

func themeModeLabel(mode string) string {
	switch mode {
	case "light":
		return "浅色"
	case "dark":
		return "深色"
	default:
		return "跟随系统"
	}
}

// setListView 记录某已购分类的卡片/列表视图偏好。
func (a *app) setListView(cat string, list bool) {
	a.prefs.ListViews[cat] = list
	a.savePrefs()
}
