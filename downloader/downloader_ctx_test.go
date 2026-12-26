package downloader

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// 取消语义：入口、循环、休眠、错误判别都应随 ctx 中断。

func TestDownloadContextCanceledBeforeStart(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	v := Datum{ID: 1, Enid: "a1", Title: "第一讲", Type: "audio", M3U8URL: "https://example.invalid/x.m3u8"}
	_, err := DownloadContext(ctx, v, "", t.TempDir())
	if !IsCanceled(err) {
		t.Fatalf("已取消的 ctx 应立即返回取消错误，得到 %v", err)
	}
}

func TestSaveContextCanceledBeforeStart(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := SaveContext(ctx, URL{URL: "https://example.invalid/x.mp4", Ext: "mp4"}, "x", 1)
	if !IsCanceled(err) {
		t.Fatalf("SaveContext 已取消 ctx 应立即返回，得到 %v", err)
	}
}

// 取消的音频下载不得改动进度记录（取消不是内容失败）。
func TestDownloadAudioCanceledDoesNotMarkProgress(t *testing.T) {
	dir := t.TempDir()
	store, err := NewProgressStore(dir, "course-x")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "MP3"), 0755); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	v := Datum{ID: 9, Enid: "a9", Title: "第九讲", Type: "audio", M3U8URL: "https://example.invalid/x.m3u8"}
	v.Progress = store
	if _, err := DownloadContext(ctx, v, "", dir); !IsCanceled(err) {
		t.Fatalf("应返回取消错误，得到 %v", err)
	}
	if _, ok := store.Get(progressKey(v)); ok {
		t.Error("取消不应写入进度记录（完成或失败都不写）")
	}
}

func TestCtxSleepWakesOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	if err := ctxSleep(ctx, 5*time.Second); !IsCanceled(err) {
		t.Fatalf("ctxSleep 应随取消返回，得到 %v", err)
	}
	if time.Since(start) > time.Second {
		t.Errorf("取消应立即唤醒，实际耗时 %v", time.Since(start))
	}
}

func TestIsCanceledDistinguishesDeadline(t *testing.T) {
	if IsCanceled(context.DeadlineExceeded) {
		t.Error("超时不算取消（仍按失败处理）")
	}
	if !IsCanceled(context.Canceled) {
		t.Error("context.Canceled 应判为取消")
	}
	if !IsCanceled(errors.Join(context.Canceled, errors.New("x"))) {
		t.Error("包装过的取消错误也应识别")
	}
}
