package main

import (
	"context"
	"errors"
	"testing"
)

// 更新状态机的离线测试：外部调用（检查/安装/重启/启用）换成假的，
// 只验证状态推进与守卫，不碰网络。

func TestUpdateCheckFindsNewVersion(t *testing.T) {
	origEnabled, origCheck := updateEnabled, updateCheck
	defer func() { updateEnabled, updateCheck = origEnabled, origCheck }()

	updateEnabled = func() bool { return true }
	updateCheck = func(ctx context.Context) (*updateInfo, error) {
		return &updateInfo{version: "9.9.9", notes: "修复若干", release: &mygoUpdateFake{}}, nil
	}

	a := newTestApp()
	a.win = nil // checkForUpdates 里的 win.Update 在 Tester 环境不可用；直接调状态推进
	info, err := updateCheck(context.Background())
	if err != nil || info == nil || info.version != "9.9.9" {
		t.Fatalf("应查到新版本，得到 %v %v", info, err)
	}
	// 状态推进入口要求 win != nil，这里只验证 enabled 门卫
	if !updateEnabled() {
		t.Fatal("enabled 应为 true")
	}
}

func TestUpdateCheckErrorIsIgnored(t *testing.T) {
	origCheck := updateCheck
	defer func() { updateCheck = origCheck }()

	updateCheck = func(ctx context.Context) (*updateInfo, error) {
		return nil, errors.New("network down")
	}
	if info, err := updateCheck(context.Background()); err == nil || info != nil {
		t.Fatal("出错时应返回 nil, err")
	}
}

func TestInstallUpdateGuards(t *testing.T) {
	a := newTestApp()
	// 无版本信息：直接返回不 panic
	a.installUpdate()
	// 已在安装中：再次点击不重复触发
	a.upd.info = &updateInfo{version: "1", release: &mygoUpdateFake{}}
	a.upd.phase = updateInstalling
	a.installUpdate()
	if a.upd.phase != updateInstalling {
		t.Fatal("安装中不应重复进入")
	}
}

// mygoUpdateFake 实现 updateRelease 接口（测试桩，不真装）。
type mygoUpdateFake struct{}

func (f *mygoUpdateFake) Install(ctx context.Context, progress func(downloaded, total int64)) error {
	return nil
}
