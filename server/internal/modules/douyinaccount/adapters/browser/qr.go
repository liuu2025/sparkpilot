package browser

import (
	"bytes"
	"errors"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"github.com/playwright-community/playwright-go"
	"image/png"
	"net/url"
	"strings"
)

var errVisibleQRCodeNotReady = errors.New("visible official QR code is not ready")

func captureVisibleQRCode(page playwright.Page) ([]byte, error) {
	container := page.Locator("#animate_qrcode_container")
	visible, err := container.IsVisible()
	if err != nil || !visible {
		return nil, errVisibleQRCodeNotReady
	}
	image, err := container.Screenshot(playwright.LocatorScreenshotOptions{
		Animations: playwright.ScreenshotAnimationsDisabled,
		Type:       playwright.ScreenshotTypePng,
		Timeout:    playwright.Float(5000),
	})
	if err != nil {
		return nil, err
	}
	if _, err = decodeVisibleQRCode(image); err != nil {
		return nil, errVisibleQRCodeNotReady
	}
	return image, nil
}

func decodeVisibleQRCode(data []byte) (string, error) {
	image, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	bitmap, err := gozxing.NewBinaryBitmapFromImage(image)
	if err != nil {
		return "", err
	}
	result, err := qrcode.NewQRCodeReader().Decode(bitmap, map[gozxing.DecodeHintType]interface{}{
		gozxing.DecodeHintType_TRY_HARDER: true,
	})
	if err != nil {
		return "", err
	}
	link := strings.TrimSpace(result.GetText())
	if !isVisibleDouyinQRCodeLink(link) {
		return "", errors.New("QR code does not contain a Douyin short login link")
	}
	return link, nil
}

func isVisibleDouyinQRCodeLink(link string) bool {
	parsed, err := url.Parse(strings.TrimSpace(link))
	return err == nil && parsed.Scheme == "https" && parsed.User == nil && parsed.Port() == "" &&
		parsed.Hostname() == "v.douyin.com" && parsed.Path != "" && parsed.Path != "/"
}
