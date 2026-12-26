// Package mdconv 把得到文章内容（services.Content 数组）转成 Markdown。
// 供 UI 渲染（ui/markdown）与 ima 发送共用。
package mdconv

import (
	"strings"

	jsoniter "github.com/json-iterator/go"

	"dedao-mygo/services"
	"dedao-mygo/utils"
)

// ArticleAppID 得到文章详情接口的应用标识。
const ArticleAppID = "1632426125495894021"

func ContentsToMarkdown(contents []services.Content) (res string) {
	for _, content := range contents {
		switch content.Type {
		case "audio":
			title := strings.TrimRight(content.Title, ".mp3")
			res += utils.MarkdownHeader(1) + title + "\r\n\r\n"
		case "header":
			content.Text = strings.Trim(content.Text, " ")
			if len(content.Text) > 0 {
				res += utils.MarkdownHeader(content.Level) + content.Text + "\r\n\r\n"
			}
		case "blockquote":
			texts := strings.Split(content.Text, "\n")
			for _, text := range texts {
				res += "> " + text + "\r\n"
				res += "> \r\n"
			}
			res = strings.TrimRight(res, "> \r\n")
			res += "\r\n\r\n"
		case "paragraph":
			resP, err := paragraphToMarkdown(content.Contents)
			if err != nil {
				return
			}
			res += resP
		case "list":
			resL, err := listToMarkdown(content.Contents)
			if err != nil {
				return
			}
			res += resL
		case "elite":
			res += utils.MarkdownHeader(2) + "划重点\r\n\r\n" + content.Text + "\r\n\r\n"
		case "image":
			res += "![" + content.URL + "](" + content.URL
			if content.Legend != "" {
				res += " \"" + content.Legend + "\""
			}
			res += ")" + "\r\n\r\n"
		case "label-group":
			res += utils.MarkdownHeader(2) + "`" + content.Text + "`" + "\r\n\r\n"
		}
	}

	res += "---\r\n"
	return
}

func paragraphToMarkdown(content interface{}) (res string, err error) {
	tmpJSON, err := jsoniter.Marshal(content)
	if err != nil {
		return
	}

	cont := services.Contents{}
	if err = jsoniter.Unmarshal(tmpJSON, &cont); err != nil {
		return
	}

	for _, item := range cont {
		subContent := strings.Trim(item.Text.Content, " ")
		link := utils.NormalizeMarkdownLink(item.Text.Link)
		switch item.Type {
		case "text":
			if item.Text.Bold {
				res += " **" + subContent + "** "
			} else if item.Text.Highlight {
				res += " *" + subContent + "* "
			} else if link != "" {
				res += "[" + subContent + "](" + link + ") "
			} else {
				res += subContent
			}
		}
	}

	res = strings.Trim(res, " ")
	res = strings.Trim(res, "\r\n")
	res += "\r\n\r\n"
	return
}

func listToMarkdown(content interface{}) (res string, err error) {
	tmpJSON, err := jsoniter.Marshal(content)
	if err != nil {
		return
	}

	var cont []services.Contents
	if err = jsoniter.Unmarshal(tmpJSON, &cont); err != nil {
		return
	}

	for _, group := range cont {
		for _, item := range group {
			subContent := strings.Trim(item.Text.Content, " ")
			link := utils.NormalizeMarkdownLink(item.Text.Link)
			switch item.Type {
			case "text":
				if item.Text.Bold {
					res += "* **" + subContent + "** "
				} else if item.Text.Highlight {
					res += "* *" + subContent + "* "
				} else if link != "" {
					res += "* [" + subContent + "](" + link + ") "
				} else {
					res += "* " + subContent
				}
			}
		}
		res += "\r\n\r\n"
	}

	return
}
