package httpapi

import (
	"context"
	"os"
	loginbrowser "sparkpilot/server/internal/modules/douyinaccount/adapters/browser"
	"sparkpilot/server/internal/modules/douyinaccount/application"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
	"testing"
	"time"
)

func TestJingxuanQRCodeProvidesAppLink(t *testing.T) {
	if os.Getenv("SPARKPILOT_BROWSER_TEST") != "1" {
		t.Skip("requires the Docker Chromium environment")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer cancel()
	client := loginbrowser.New(application.LoginRuntime{Display: os.Getenv("DISPLAY")})
	defer client.Close()
	if err := client.Open(ctx); err != nil {
		t.Fatal(err)
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			t.Fatal("jingxuan login QR code did not become ready")
		case <-ticker.C:
			observation, err := client.Observe(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if observation.Status != domain.WaitingQR || len(observation.QR) == 0 {
				continue
			}
			link, err := decodeLink(observation.QR)
			if err != nil {
				t.Fatal(err)
			}
			if !canLaunchApp(link) {
				t.Fatal("jingxuan returned an official web fallback instead of a Douyin app link")
			}
			return
		}
	}
}
