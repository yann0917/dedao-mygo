package main

import (
	"bytes"
	"image/png"
	"os"
	"testing"

	"dedao-mygo/services"
	"dedao-mygo/utils"
)

// 一次性探针：确认 GetQrcode 返回的 qrcode 字段形态（data URI / URL / 内容串）。
// 运行：QRPROBE=1 go test -run TestQrProbe -v
func TestQrProbe(t *testing.T) {
	if os.Getenv("QRPROBE") != "1" {
		t.Skip("需要 QRPROBE=1")
	}
	service := services.NewService(&services.CookieOptions{})
	token, err := service.LoginAccessToken()
	if err != nil {
		t.Fatalf("token: %v", err)
	}
	qr, err := service.GetQrcode(token)
	if err != nil {
		t.Fatalf("qrcode: %v", err)
	}
	s := ""
	if qr != nil {
		s = qr.Data.QrCode
	}
	if len(s) > 80 {
		s = s[:80]
	}
	t.Logf("qrcode prefix: %q", s)
	t.Logf("qrCodeString: %q", qr.Data.QrCodeString)

	// 主路径：data URI 解码后应为合法 PNG
	data, derr := decodeDataURI(qr.Data.QrCode)
	if derr != nil {
		t.Fatalf("decodeDataURI: %v", derr)
	}
	if _, perr := png.Decode(bytes.NewReader(data)); perr != nil {
		t.Fatalf("解码后的数据不是合法 PNG: %v", perr)
	}
	t.Logf("data URI 解码 OK：%d 字节 PNG", len(data))

	// 兜底路径：本地生成的授权 URL 二维码应为可解析的 QR 图
	fb, ferr := localQRCodePNG(services.QRCodeAuthorizeURL(qr.Data.QrCodeString), 448)
	if ferr != nil {
		t.Fatalf("localQRCodePNG: %v", ferr)
	}
	if parsed := utils.New().Get2(fb); parsed == nil {
		t.Fatal("兜底二维码无法解析")
	}
	t.Logf("兜底二维码 OK（内容 = %s）", services.QRCodeAuthorizeURL(qr.Data.QrCodeString))
}
