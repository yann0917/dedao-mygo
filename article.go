package main

import (
	jsoniter "github.com/json-iterator/go"

	"dedao-mygo/mdconv"
	"dedao-mygo/services"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// 文章阅读页。对应 webui 的 ArticleDetailPage：
// ArticleInfo(enid, aType) → DdArticleToken → ArticleDetail → Markdown。
// 路由 /article/{enid}?class={课程enid}；aType: 1=课程文章 2=听书图文。

type articleState struct {
	enid      string
	aType     int
	classEnid string
	loading   bool
	err       string
	info      *services.ArticleInfo
	md        string
}

// mdLoadImage markdown 内的远程图片：拉取字节后交给 ui 解码。
func mdLoadImage(url string) (ui.ImageSource, error) {
	data, err := downloadBytes(url)
	if err != nil {
		return nil, err
	}
	return ui.DecodeImage(data)
}

func (a *app) articlePage(c *ui.Context, r *ui.Route) {
	enid := r.Param("enid")
	classEnid := r.Query("class")
	aType := 1
	if r.Query("type") == "2" {
		aType = 2 // 听书文稿
	}
	s := &a.article
	t := c.Theme()

	switch {
	case s.err != "":
		ui.Column(c).Fill().Center().Gap(spaceMD).Children(func() {
			ui.Text(c, "加载失败").TextColor(t.TextMuted)
			ui.Text(c, s.err).FontSize(fontBody).TextColor(t.TextMuted).MaxWidth(480).TextAlign(ui.Center)
			ui.Button(c, "重试").OnClick(func() { a.loadArticle(s.enid, s.aType, s.classEnid) })
		})
	case s.loading && s.md == "":
		ui.Column(c).Fill().Center().Children(func() { ui.Spinner(c) })
	case s.md != "":
		ui.Column(c).Fill().Padding(spaceLG, space2XL).Gap(spaceLG).Children(func() {
			if s.info != nil && (s.info.PrevArticleEnid != "" || s.info.NextArticleEnid != "") {
				ui.Row(c).Gap(spaceMD).AlignItems(ui.Center).Children(func() {
					if s.info.PrevArticleEnid != "" {
						ui.Button(c, "上一篇").OnClick(func() {
							a.router.Push("/article/" + s.info.PrevArticleEnid + "?class=" + s.classEnid)
						})
					}
					if s.info.NextArticleEnid != "" {
						ui.Button(c, "下一篇").OnClick(func() {
							a.router.Push("/article/" + s.info.NextArticleEnid + "?class=" + s.classEnid)
						})
					}
				})
			}
			ui.Scroll(c).Grow(1).Children(func() {
				ui.Column(c).MaxWidth(720).Padding(0, 0, 32, 0).Children(func() {
					markdown.View(c, s.md, &a.mdOpts)
				})
			})
		})
	}

	if s.enid != enid || s.classEnid != classEnid || s.aType != aType {
		if !s.loading && a.win != nil {
			a.loadArticle(enid, aType, classEnid)
		}
	}
}

func (a *app) loadArticle(enid string, aType int, classEnid string) {
	s := &a.article
	s.enid = enid
	s.aType = aType
	s.classEnid = classEnid
	s.loading = true
	s.md = ""
	s.err = ""
	a.win.Invalidate()

	go func() {
		info, err := activeService().ArticleInfo(enid, aType)
		var md string
		if err == nil {
			var detail *services.ArticleDetail
			detail, err = activeService().ArticleDetail(info.DdArticleToken, mdconv.ArticleAppID)
			if err == nil && detail != nil {
				var contents []services.Content
				if jerr := jsoniter.UnmarshalFromString(detail.Content, &contents); jerr != nil {
					err = jerr
				} else {
					md = mdconv.ContentsToMarkdown(contents)
				}
			}
		}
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
			s.md = md
		})
	}()
}
