package browser

import (
	"errors"
	"testing"
)

func TestTransientNavigationError(t *testing.T) {
	for _, message := range []string{
		"playwright: Execution context was destroyed, most likely because of a navigation",
		"playwright: Cannot find context with specified id",
		"navigation interrupted by another navigation",
	} {
		if !transientNavigationError(errors.New(message)) {
			t.Fatalf("navigation interruption was treated as fatal: %s", message)
		}
	}
	for _, message := range []string{"browser has been closed", "evaluation failed", "timeout"} {
		if transientNavigationError(errors.New(message)) {
			t.Fatalf("non-navigation error was treated as transient: %s", message)
		}
	}
}

func TestDiagnosticLocationRemovesSensitiveURLParts(t *testing.T) {
	got := diagnosticLocation("https://www.douyin.com/chat?token=secret#fragment")
	if got != "https://www.douyin.com/chat" {
		t.Fatalf("diagnostic location=%q", got)
	}
}
