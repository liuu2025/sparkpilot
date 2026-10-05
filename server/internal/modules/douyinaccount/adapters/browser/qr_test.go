package browser

import (
	"bytes"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestDecodeVisibleQRCodeAcceptsOnlyDouyinShortLink(t *testing.T) {
	shortLink := "https://v.douyin.com/example/"
	decoded, err := decodeVisibleQRCode(testQRCodePNG(t, shortLink))
	if err != nil || decoded != shortLink {
		t.Fatalf("decode short link = %q, %v", decoded, err)
	}

	longLink := "https://api.amemv.com/ucenter_web/app/aweme/scan_qrcode/?token=secret"
	if _, err = decodeVisibleQRCode(testQRCodePNG(t, longLink)); err == nil {
		t.Fatal("dense long login link was accepted")
	}
	if _, err = decodeVisibleQRCode(testQRCodePNG(t, "https://example.com/login")); err == nil {
		t.Fatal("non-Douyin link was accepted")
	}
}

func TestVisibleDouyinQRCodeLinkValidation(t *testing.T) {
	for _, link := range []string{
		"https://v.douyin.com/a/",
		"https://v.douyin.com/a?x=1",
	} {
		if !isVisibleDouyinQRCodeLink(link) {
			t.Fatalf("valid short link rejected: %s", link)
		}
	}
	for _, link := range []string{
		"http://v.douyin.com/a/",
		"https://v.douyin.com/",
		"https://api.amemv.com/ucenter_web/login",
		"https://v.douyin.com.evil.example/a/",
		"https://user@v.douyin.com/a/",
	} {
		if isVisibleDouyinQRCodeLink(link) {
			t.Fatalf("invalid link accepted: %s", link)
		}
	}
}

func testQRCodePNG(t *testing.T, content string) []byte {
	t.Helper()
	matrix, err := qrcode.NewQRCodeWriter().EncodeWithoutHint(content, gozxing.BarcodeFormat_QR_CODE, 320, 320)
	if err != nil {
		t.Fatal(err)
	}
	canvas := image.NewGray(image.Rect(0, 0, matrix.GetWidth(), matrix.GetHeight()))
	for y := 0; y < matrix.GetHeight(); y++ {
		for x := 0; x < matrix.GetWidth(); x++ {
			shade := uint8(255)
			if matrix.Get(x, y) {
				shade = 0
			}
			canvas.SetGray(x, y, color.Gray{Y: shade})
		}
	}
	var encoded bytes.Buffer
	if err = png.Encode(&encoded, canvas); err != nil {
		t.Fatal(err)
	}
	return encoded.Bytes()
}
