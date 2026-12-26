package main

// 图标集：Lucide（ISC License）24×24 描边 SVG，currentColor 取文字色。
// 纯装饰用途（可访问性上无需名称），尺寸跟随 FontSize。

import (
	"embed"
	"log"

	"github.com/egoist/mygo/ui"
)

//go:embed resources/icons/*.svg
var iconFS embed.FS

var icons = map[string]*ui.SVG{}

func init() {
	entries, err := iconFS.ReadDir("resources/icons")
	if err != nil {
		log.Fatalf("读取图标目录失败: %v", err)
	}
	for _, e := range entries {
		data, err := iconFS.ReadFile("resources/icons/" + e.Name())
		if err != nil {
			continue
		}
		svg, err := ui.ParseSVG(data)
		if err != nil {
			log.Fatalf("解析图标 %s 失败: %v", e.Name(), err)
		}
		name := e.Name()
		if ext := len(name) - 4; ext > 0 && name[ext:] == ".svg" {
			name = name[:ext]
		}
		icons[name] = svg
	}
}

// icon 取已解析的图标；未内置的名字返回 nil。
func icon(name string) *ui.SVG {
	return icons[name]
}
