package main

import (
	"dedao-mygo/services"
)

// 会话失效的统一出口：任何加载回调里发现登录态失效（HTTP 401 /
// 业务层未登录提示），停播放、清页面状态、回登录页重新扫码。
// 登录页的 kick 会自动发起新的扫码会话，失效原因显示在二维码下方。

const authExpiredMsg = "登录已过期，请重新扫码登录"

// authBounce 加载回调里统一调用：是登录态失效就回登录页并返回 true。
func (a *app) authBounce(err error) bool {
	if !services.IsAuthError(err) {
		return false
	}
	a.dropToLogin(authExpiredMsg)
	return true
}

// authBounceMsg 同 authBounce，用于错误已字符串化的回调（catch/ferr 等）。
func (a *app) authBounceMsg(msg string) bool {
	if !services.IsAuthErrorMessage(msg) {
		return false
	}
	a.dropToLogin(authExpiredMsg)
	return true
}

// dropToLogin 退出到登录页；reason 显示在登录页二维码下方。
func (a *app) dropToLogin(reason string) {
	a.playerStop()
	a.authed = false
	a.user = nil
	a.login = loginState{errMsg: reason} // phase=loginIdle，登录页自动重新起会话
	a.resetPages()
	if a.win != nil {
		a.win.Invalidate()
	}
}
