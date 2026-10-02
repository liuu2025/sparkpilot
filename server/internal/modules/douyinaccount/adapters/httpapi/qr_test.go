package httpapi

import (
	"net/url"
	"testing"
)

func TestOfficialLinkRejectsLookalikeHosts(t *testing.T) {
	for _, link := range []string{"https://v.douyin.com.evil.example/login", "https://evil.example/?next=https://v.douyin.com", "https://v.douyin.com@evil.example/", "http://v.douyin.com/", "javascript:alert(1)"} {
		if officialLink(link) {
			t.Fatalf("accepted %s", link)
		}
	}
	if !officialLink("https://v.douyin.com/test/") {
		t.Fatal("official QR link rejected")
	}
}

func TestOnlyAppLinkHostsAreAdvertisedForDirectLaunch(t *testing.T) {
	for _, original := range []string{
		"https://v.douyin.com/example/?hide_nav_bar=1",
		"https://api.amemv.com/ucenter_web/example?token=one-time-token&next_url=https%3A%2F%2Fapi.amemv.com%2Fpassport%2Fmobile%2Fscan_qrcode%2F",
	} {
		primary, fallback, ok := appLaunchLinks(original)
		if !ok || !canLaunchApp(original) {
			t.Fatalf("official QR URL was not wrapped: %s", original)
		}
		for _, candidate := range []string{primary, fallback} {
			parsed, err := url.Parse(candidate)
			if err != nil {
				t.Fatal(err)
			}
			if parsed.Query().Get("url") != original {
				t.Fatalf("wrapped URL lost the one-time QR link: %s", candidate)
			}
		}
	}
	if canLaunchApp("https://evil.example/ucenter_web/example") {
		t.Fatal("untrusted URL was advertised as a Douyin app launch link")
	}
}
