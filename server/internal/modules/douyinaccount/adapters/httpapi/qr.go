package httpapi

import (
	"bytes"
	"errors"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"image/png"
	"net/url"
	"strings"
)

func decodeLink(data []byte) (string, error) {
	image, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	bitmap, err := gozxing.NewBinaryBitmapFromImage(image)
	if err != nil {
		return "", err
	}
	result, err := qrcode.NewQRCodeReader().Decode(bitmap, map[gozxing.DecodeHintType]interface{}{gozxing.DecodeHintType_TRY_HARDER: true})
	if err != nil {
		return "", err
	}
	link := result.GetText()
	if !officialLink(link) {
		return "", errors.New("unrecognized login link")
	}
	return link, nil
}

func canLaunchApp(link string) bool {
	_, _, ok := appLaunchLinks(link)
	return ok
}

// appLaunchLinks wraps the one-time official QR URL in routes understood by
// Douyin itself. Opening the raw HTTPS URL can remain in a mobile browser and
// render a "scan with Douyin" fallback page, which is not a scan-free flow.
func appLaunchLinks(link string) (primary string, fallback string, ok bool) {
	link = strings.TrimSpace(link)
	if !officialLink(link) {
		return "", "", false
	}
	query := url.Values{}
	query.Set("url", link)
	query.Set("from", "webview")
	query.Set("refer", "web")
	query.Set("hide_nav_bar", "1")
	encoded := query.Encode()
	return "snssdk1128://webview?" + encoded, "aweme://webview/?" + encoded, true
}

func officialLink(link string) bool {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	switch u.Hostname() {
	case "v.douyin.com", "www.douyin.com", "douyin.com", "api.amemv.com":
		return true
	}
	return false
}
