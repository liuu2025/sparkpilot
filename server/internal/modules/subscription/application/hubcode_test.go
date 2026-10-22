package application

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeHubPaste(t *testing.T) {
	const card = "SH-ABCDEF-GHIJKL-MNOPQR-STUV27"
	const other = "SH-ZYXWVU-TSRQPO-NMLKJI-HGFED2"
	const canonical = "SHABCDEFGHIJKLMNOPQRSTUV27"
	tests := []struct {
		name, input, want string
		err               error
	}{
		{"pure", card, canonical, nil},
		{"lowercase", " \t" + strings.ToLower(card) + "\n", canonical, nil},
		{"compact", canonical, canonical, nil},
		{"blessing", strings.Repeat("祝你生活愉快，万事顺遂。", 20) + "\n" + card + "\n请妥善保存。", canonical, nil},
		{"label", "祝你生活愉快！\n卡密：" + card, canonical, nil},
		{"inline explanation", "卡密：" + card + "。请在本项目兑换。", canonical, nil},
		{"unknown labeled format", "祝你生活愉快！\n卡密: next_1234.ABCD", "NEXT_1234.ABCD", nil},
		{"unknown pure prefix", "future-1234-abcd", "FUTURE1234ABCD", nil},
		{"unknown symbols", "next:1234+/=", "NEXT:1234+/=", nil},
		{"same repeated", card + "\n卡密：" + strings.ToLower(card), canonical, nil},
		{"two different", card + "\n" + other, "", ErrMultipleCodes},
		{"known and unknown labeled", card + "\n卡密：next-1234", "", ErrMultipleCodes},
		{"two unknown labeled", "卡密：next-1234\n卡密：other-5678", "", ErrMultipleCodes},
		{"dash variants", "祝你顺利！\n" + strings.ReplaceAll(card, "-", "—"), canonical, nil},
		{"wrapped separators", "祝你顺利！\nSH- ABCDEF-\nGHIJKL - MNOPQR- STUV27", canonical, nil},
		{"no card", "祝你生活愉快！", "", ErrHubCodeRequired},
		{"ascii prose", "please use your card 1234", "", ErrHubCodeRequired},
		{"empty", " \n", "", ErrHubCodeRequired},
		{"invalid utf8", string([]byte{0xff}), "", ErrHubCodeRequired},
		{"truncated in prose", "祝你顺利！\n" + card[:len(card)-1], "", ErrHubCodeRequired},
		{"invalid base32 in prose", "祝你顺利！\n" + strings.Replace(card, "STUV27", "STUV29", 1), "", ErrHubCodeRequired},
		{"invalid label", "卡密：这不是卡密", "", ErrHubCodeRequired},
		{"one card plus invalid label", card + "\n卡密：另一张未提供", "", ErrHubCodeRequired},
		{"raw limit", strings.Repeat("祝", 4097), "", ErrRedemptionTooLong},
		{"raw limit with card", strings.Repeat("祝", 4096) + "\n" + card, "", ErrRedemptionTooLong},
		{"maximum message", strings.Repeat("祝", 4096-len(card)-1) + "\n" + card, canonical, nil},
		{"maximum pure code", strings.Repeat("A", 100), strings.Repeat("A", 100), nil},
		{"normalized limit", strings.Repeat("A-", 100), strings.Repeat("A", 100), nil},
		{"long pure code", strings.Repeat("A", 101), "", ErrHubCodeTooLong},
		{"long labeled code", "卡密：" + strings.Repeat("A", 101), "", ErrHubCodeTooLong},
		{"control", "NEXT\x001234", "", ErrHubCodeRequired},
		{"url", "https://example.test/" + card, "", ErrHubCodeRequired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NormalizeHubCode(tt.input)
			if got != tt.want || !errors.Is(err, tt.err) {
				t.Fatalf("got=%q err=%v; want=%q err=%v", got, err, tt.want, tt.err)
			}
		})
	}
}

func TestHubExtractionNeverTakesPartOfLongerToken(t *testing.T) {
	const card = "SH-ABCDEF-GHIJKL-MNOPQR-STUV27"
	const canonical = "SHABCDEFGHIJKLMNOPQRSTUV27"
	for _, wrapper := range [][2]string{{"X", ""}, {"", "X"}, {"", "-ABCDEF"}, {"_", ""}, {"", "_more"}, {"前缀", ""}, {"", "后缀"}, {"", "9"}, {"NEXT/", ""}, {"", "\u0301"}} {
		input := wrapper[0] + card + wrapper[1]
		if got, _ := NormalizeHubCode("祝你顺利！\n" + input); got != "" {
			t.Fatalf("extracted from glued message: %q", got)
		}
		// A standalone unknown token may be previewed, but must not be shortened
		// into the known card embedded inside it.
		if got, _ := NormalizeHubCode(input); got == canonical {
			t.Fatal("shortened unknown pure card to a known-format substring")
		}
	}
}
