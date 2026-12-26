package main

import (
	"io"
	"net/http"
	"strings"
	"time"

	"dedao-mygo/services"

	"github.com/egoist/mygo/ui"
)

// 远程图片异步加载：view 里调用 a.image(url)，首次触发后台下载，
// 下载完成后在主线程解码并刷新；加载完成前返回 nil，页面自行画占位。

var imgHTTP = &http.Client{Timeout: 20 * time.Second}

type imageEntry struct {
	done bool
	src  ui.ImageSource
}

// normalizeURL 清洗图片地址：得到接口偶尔返回带反引号包裹的 URL
// （与 webui 的 normalizeAssetUrl 同款处理）。
func normalizeURL(u string) string {
	return strings.TrimSpace(strings.ReplaceAll(u, "`", ""))
}

// firstNonEmpty 返回第一个非空字段，用于多候选封面字段择优。
func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

// image 返回已加载的图片；未就绪返回 nil（首次调用会触发后台加载）。
// 只在主线程访问（view 或 win.Update 内）。
func (a *app) image(url string) ui.ImageSource {
	url = normalizeURL(url)
	if url == "" {
		return nil
	}
	e, ok := a.images[url]
	if !ok {
		e = &imageEntry{}
		a.images[url] = e
		a.fetchImage(url)
	}
	return e.src
}

func (a *app) fetchImage(url string) {
	if a.win == nil {
		return
	}
	go func() {
		data, err := downloadBytes(url)
		a.win.Update(func() {
			e := a.images[url]
			if e == nil || e.done {
				return
			}
			e.done = true
			if err == nil {
				e.src, _ = ui.DecodeImage(data)
			}
		})
	}()
}

func downloadBytes(url string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	// 部分 CDN 拒绝 Go 默认 UA
	req.Header.Set("User-Agent", services.UserAgent)
	resp, err := imgHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

// cover 在图片未就绪时画一个带尺寸的占位块，避免布局跳动。
func cover(c *ui.Context, a *app, url string, w, h float32, radius float32) {
	if src := a.image(url); src != nil {
		ui.Image(c, src).Size(w, h).Fit(ui.Cover).Radius(radius)
		return
	}
	ui.Box(c).Size(w, h).Radius(radius).
		Background(c.Theme().Surface)
}
