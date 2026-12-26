package main

import (
	"bytes"
	"image/png"

	"github.com/skip2/go-qrcode"
)

// localQRCodePNG 在得到不返回二维码图片时，本地按内容生成二维码 PNG。
func localQRCodePNG(content string, size int) ([]byte, error) {
	qr, err := qrcode.New(content, qrcode.Medium)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, qr.Image(size)); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
