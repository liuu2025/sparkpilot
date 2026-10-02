package application

import "testing"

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
			settings, err := normalizeSettings("uid", "hello", test.legacy, test.format, []string{"10:00"})
			if err != nil {
				t.Fatal(err)
			}
			if settings.MessageTimeFormat != test.wantFormat || settings.IncludeRealTime != test.wantInclude {
				t.Fatalf("format=%s include=%v", settings.MessageTimeFormat, settings.IncludeRealTime)
			}
		})
	}
	if _, err := normalizeSettings("uid", "hello", false, "invalid", nil); err == nil {
		t.Fatal("invalid message time format was accepted")
	}
}
