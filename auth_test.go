package main

import (
	"errors"
	"fmt"
	"testing"

	"dedao-mygo/services"
)

// 会话失效 → 回登录页：分类判别与状态落地。

func TestIsAuthErrorMessage(t *testing.T) {
	cases := map[string]bool{
		"HTTP 401 from https://www.dedao.cn/api/pc/user/info": true,
		"request failed: status code 401":                     true,
		"service error: 请登录后重试 (code 301)":                    true,
		"HTTP 403 from https://x":                             false, // 风控/限流，不是登录态
		"HTTP 400 from https://x":                             false,
		"service error: user no legal (code 4000)":            false, // 权益类，不是登录态
		"": false,
	}
	for msg, want := range cases {
		if got := services.IsAuthErrorMessage(msg); got != want {
			t.Errorf("IsAuthErrorMessage(%q) = %v，期望 %v", msg, got, want)
		}
	}
	// error 包装链路上的 401
	wrapped := fmt.Errorf("加载用户中心失败: %w", &services.HTTPStatusError{Code: 401, URL: "https://x"})
	if !services.IsAuthError(wrapped) {
		t.Error("包装过的 HTTPStatusError(401) 应判为登录态失效")
	}
	if services.IsAuthError(errors.New("x")) {
		t.Error("普通错误不应判为登录态失效")
	}
}

// 401 落地：停播放、清登录态、清各页状态、登录页带原因。
func TestDropToLoginResetsState(t *testing.T) {
	a := newTestApp()
	a.authed = true
	a.user = &services.User{Nickname: "tester"}

	// 放一些会被 resetPages 清掉的状态
	a.purchasedStateFor(services.CateCourse).loaded = true
	a.authBounce(&services.HTTPStatusError{Code: 401, URL: "https://x"})

	if a.authed {
		t.Error("401 后应回到登录门卫")
	}
	if a.user != nil {
		t.Error("401 后应清空当前用户")
	}
	if a.login.errMsg != authExpiredMsg {
		t.Errorf("登录页应显示过期原因，得到 %q", a.login.errMsg)
	}
	if a.purchasedStateFor(services.CateCourse).loaded {
		t.Error("401 后已购列表状态应重置")
	}
}
