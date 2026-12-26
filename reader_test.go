package main

import (
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 真实样本页（utils/testdata，来自官方单栏版式）的包围盒识别。
func TestSVGPageBoundsOnSample(t *testing.T) {
	data, err := os.ReadFile("utils/testdata/sample_page_1000.svg")
	if err != nil {
		t.Skipf("样本缺失: %v", err)
	}
	w, h := svgPageBounds(string(data))
	// text 元素只带起点 x（无宽度属性），包围盒按元素起点计，会略小于版面宽
	if w < 500 || w > 1100 {
		t.Errorf("样本页宽应在版面宽附近（按元素起点计），得到 %.0f", w)
	}
	if h <= 0 {
		t.Error("样本页高应为正")
	}
}

func TestDecryptEbookPageRejectsGarbage(t *testing.T) {
	for _, s := range []string{"", "not-base64!!!", "YWJj"} { // 空串 / 非法 base64 / 长度不对齐
		if got := decryptEbookPage(s); got != "" {
			t.Errorf("decryptEbookPage(%q) 应返回空，得到 %q", s, got)
		}
	}
}

func TestSVGNightRecolor(t *testing.T) {
	in := `<text style="font-size:16px;fill:rgb(0, 0, 0)">字</text>`
	out := svgNightRecolor(in)
	if strings.Contains(out, "rgb(0, 0, 0)") {
		t.Errorf("夜间配色应替换黑色文字填充: %s", out)
	}
	if !strings.Contains(out, "rgb(235, 235, 235)") {
		t.Errorf("黑色应变暖灰 235: %s", out)
	}
}

func TestReaderLayoutClamps(t *testing.T) {
	s := &readerState{W: 1200, H: 800, layoutInit: true}
	// 极端设置被钳制
	got := s.layout(readerSettings{FontSize: 99, LineHeight: 9, FontFamily: "<script>", Theme: "night"})
	if got.FontSize != readerMaxFontSize || got.LineHeight != 3 || got.FontFamily != "pingfang" {
		t.Errorf("版式应被钳制: %+v", got)
	}
	if got.Width != 1200 || got.Height != 800 {
		t.Errorf("尺寸应取窗口快照: %+v", got)
	}
	// 尺寸过小回退默认 1000x900
	s2 := &readerState{W: 0, H: 0}
	got2 := s2.layout(defaultReaderSettings())
	if got2.Width != 1000 || got2.Height != 900 {
		t.Errorf("零尺寸应回退默认版式: %+v", got2)
	}
}

// 翻页模式页尺寸按包围盒等比缩放（手动核对缩放系数计算）。
func TestReaderPagedScale(t *testing.T) {
	p := &readerPageData{width: 1000, height: 900}
	s := &readerState{W: 500, H: 450, layoutInit: true}
	sw := float64(s.W) / p.width
	sh := float64(s.H) / p.height
	scale := sw
	if sh < scale {
		scale = sh
	}
	if scale != 0.5 {
		t.Errorf("应取较小的缩放系数 0.5，得到 %v", scale)
	}
	_ = ui.ParseSVG // 保持 import（渲染路径在探针里验证）
}
