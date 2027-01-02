package application

import (
	"errors"
	"testing"
)

func TestNormalizeSettingsSupportsLegacyAndExplicitTimeFormats(t *testing.T) {
	tests := []struct {
		name        string
		legacy      bool
		format      string
		wantFormat  string
		wantInclude bool
	}{
		{name: "legacy disabled", format: "", wantFormat: "none"},
		{name: "legacy enabled", legacy: true, format: "", wantFormat: "full", wantInclude: true},
		{name: "compact", format: "compact", wantFormat: "compact", wantInclude: true},
		{name: "explicit none wins", legacy: true, format: "none", wantFormat: "none"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			settings, err := normalizeSettings("uid", "hello", test.legacy, test.format, "text", "", []string{"10:00"})
			if err != nil {
				t.Fatal(err)
			}
			if settings.MessageTimeFormat != test.wantFormat || settings.IncludeRealTime != test.wantInclude {
				t.Fatalf("format=%s include=%v", settings.MessageTimeFormat, settings.IncludeRealTime)
			}
		})
	}
	if _, err := normalizeSettings("uid", "hello", false, "invalid", "text", "", nil); err == nil {
		t.Fatal("invalid message time format was accepted")
	}
}

func TestNormalizeSettingsRequiresNonBlankMessageBody(t *testing.T) {
	for _, message := range []string{"", "   ", "\n\t"} {
		if _, err := normalizeSettings("uid", message, true, "full", "text", "", []string{"10:00"}); !errors.Is(err, ErrMessageRequired) {
			t.Fatalf("message %q error=%v", message, err)
		}
	}

	settings, err := normalizeSettings("uid", "  续火花啦🔥  ", true, "full", "text", "", []string{"10:00"})
	if err != nil {
		t.Fatal(err)
	}
	if settings.MessageText != "  续火花啦🔥  " {
		t.Fatalf("message formatting was changed: %q", settings.MessageText)
	}
}
