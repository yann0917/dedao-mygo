package main

import (
	"testing"
	"time"

	"dedao-mygo/services"
)

// 回归：loadLabelContent 的缓存写入路径不得 panic（曾因 map 声明在未初始化的 struct 上炸过）。
func TestLabelCacheWriteNoPanic(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("缓存写入 panic: %v", r)
		}
	}()
	a := newTestApp() // newApp 必须初始化 labelCache
	if a.labelCache == nil {
		t.Fatal("app.labelCache 未初始化")
	}
	// 直接走写路径（同 loadLabelContent Update 里的语句）
	a.labelCache["4|test"] = labelCacheEntry{cont: &services.SunflowerContent{}, at: time.Now()}
	// 读路径命中
	if e, ok := a.labelCache["4|test"]; !ok || time.Since(e.at) > labelCacheTTL {
		t.Fatal("缓存读写不一致")
	}
}
