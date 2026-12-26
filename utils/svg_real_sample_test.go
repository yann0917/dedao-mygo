package utils

import (
	"os"
	"strings"
	"testing"
)

// loadRealSamplePage 读取官方网页端单栏模式（1000×900 视口）的真实页面 SVG 样本。
// 该样本由 Playwright 从渲染后的 DOM 导出（2026-12-26，书：自洽大脑，封面章），
// 代表按屏幕尺寸下载时 get_pages 返回解密后的真实结构。
func loadRealSamplePage(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("testdata/sample_page_1000.svg")
	if err != nil {
		t.Skipf("真实样本不存在，跳过：%v", err)
	}
	return string(b)
}

// TestRealSamplePageParse 用真实单栏页面验证解析与渲染全链路：
// 版面宽度识别、文本行提取、HTML 渲染均应正常工作。
func TestRealSamplePageParse(t *testing.T) {
	svg := loadRealSamplePage(t)
	sc := &SvgContent{ChapterID: "coverpage", Contents: []string{svg}}

	pages, err := parseChapterPages(sc)
	if err != nil {
		t.Fatalf("解析真实页面失败: %v", err)
	}
	if len(pages) != 1 {
		t.Fatalf("页数 %d，期望 1", len(pages))
	}
	if pages[0].width != 1000 {
		t.Fatalf("版面宽度 %v，期望 1000（根节点 width 属性）", pages[0].width)
	}
	textCount := 0
	for _, line := range pages[0].lineContent {
		textCount += len(line)
	}
	if textCount < 100 {
		t.Fatalf("提取文本元素 %d 个，期望 >=100（原页有 123 个 text）", textCount)
	}

	result, _, err := OneByOneHtml(eBookTypeHtml, 1, sc, nil, pages)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if !strings.Contains(result, "版") {
		t.Fatalf("渲染输出缺少正文文本")
	}
	// 章节锚点 id 挂在页面容器上
	if !strings.Contains(result, `<div id="coverpage">`) {
		t.Fatalf("渲染输出缺少章节锚点容器")
	}
}
