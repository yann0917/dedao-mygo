package app

import (
	"context"
	"errors"
	"testing"
)

// 取消注入：下载器在发起任何网络请求前就应感知取消。

func TestCourseDownloadCanceledBeforeAnyRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	d := &CourseDownload{DownloadType: 1, EnID: "course-enid", Title: "x", Ctx: ctx}
	if err := d.Download(); !errors.Is(err, context.Canceled) {
		t.Fatalf("已取消的课程下载应在请求前返回，得到 %v", err)
	}
}

func TestOdobDownloadCanceledBeforeAnyRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	d := &OdobDownload{DownloadType: 1, EnID: "odob-enid", Title: "x", Ctx: ctx}
	if err := d.Download(); !errors.Is(err, context.Canceled) {
		t.Fatalf("已取消的听书下载应在请求前返回，得到 %v", err)
	}
}

func TestEBookDownloadCanceledBeforeAnyRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	d := &EBookDownload{DownloadType: 1, EnID: "book-enid", Title: "x", Ctx: ctx}
	if err := d.Download(); !errors.Is(err, context.Canceled) {
		t.Fatalf("已取消的电子书下载应在请求前返回，得到 %v", err)
	}
}

// nil Ctx 等价 Background：不得 panic（CLI 兼容路径）。
func TestNilCtxEquivalentToBackground(t *testing.T) {
	if got := ctxOf(nil); got != context.Background() {
		t.Fatalf("ctxOf(nil) 应返回 context.Background()，得到 %v", got)
	}
	var _ ContextSetter = &CourseDownload{}
	var _ ContextSetter = &OdobDownload{}
	var _ ContextSetter = &EBookDownload{}
}
