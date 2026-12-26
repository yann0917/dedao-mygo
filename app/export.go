package app

import "dedao-mygo/services"

// GetArticleDetail 导出给 UI 层的听书文稿获取（按音频 aliasID）。
func GetArticleDetail(aliasID string) ([]services.Content, error) {
	return getArticleDetail(aliasID)
}
