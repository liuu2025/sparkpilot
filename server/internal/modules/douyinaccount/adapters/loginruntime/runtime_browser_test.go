package loginruntime_test

import (
	"context"
	"os"
	"testing"
	"time"

	loginbrowser "sparkpilot/server/internal/modules/douyinaccount/adapters/browser"
	"sparkpilot/server/internal/modules/douyinaccount/adapters/loginruntime"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
)

// This test exercises the same isolated display and Chromium combination used by
// a real login session. It stays opt-in because it needs the Docker GUI tools and
// live access to Douyin.
func TestRuntimeCanOpenDouyinLoginPage(t *testing.T) {
	if os.Getenv("SPARKPILOT_BROWSER_TEST") != "1" {
		t.Skip("requires the Docker Chromium environment")
	}
	manager := loginruntime.New(loginruntime.Config{
		DataDir:         t.TempDir(),
		PublicBaseURL:   "http://127.0.0.1",
		MaxConcurrent:   1,
		DisplayStart:    190,
		VNCPortStart:    5990,
		WebPortStart:    6190,
		PublicPortStart: 6190,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer cancel()
	runtime, err := manager.Acquire(ctx, "browser-open")
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Release()
	client := loginbrowser.New(runtime)
	defer client.Close()
	if err = client.Open(ctx); err != nil {
		t.Fatalf("open Douyin on isolated display %s: %v", runtime.Display, err)
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			t.Fatal("Douyin QR code did not become ready on the isolated display")
		case <-ticker.C:
			observation, observeErr := client.Observe(ctx)
			if observeErr != nil {
				t.Fatal(observeErr)
			}
			if observation.Status == domain.WaitingQR && len(observation.QR) > 0 {
				return
			}
		}
	}
}
