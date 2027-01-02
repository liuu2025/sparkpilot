package host

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sparkpilot/server/internal/modules/adminops"
	"sparkpilot/server/internal/modules/automation"
	"sparkpilot/server/internal/modules/douyinaccount"
	"sparkpilot/server/internal/modules/emoji"
	"sparkpilot/server/internal/modules/identity"
	"sparkpilot/server/internal/modules/scheduler"
	"sparkpilot/server/internal/modules/sendtask"
	"sparkpilot/server/internal/modules/subscription"
	"sparkpilot/server/internal/modules/support"
	"sparkpilot/server/internal/platform/database"
	"sparkpilot/server/internal/platform/screenshot"
	"sparkpilot/server/internal/platform/webui"
	"strconv"
	"time"
)

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	value, err := strconv.Atoi(os.Getenv(key))
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

func Run(ctx context.Context) error {
	mux := http.NewServeMux()
	dataDir := env("SPARKPILOT_DATA_DIR", "/data")
	db, err := database.Open(env("SPARKPILOT_DB_PATH", filepath.Join(dataDir, "app.sqlite")))
	if err != nil {
		return err
	}
	defer db.Close()
	accounts, err := identity.Register(mux, db, dataDir,
		env("SPARKPILOT_PUBLIC_APP_URL", "http://127.0.0.1:6020"), identity.HubConfig{
			BaseURL:           os.Getenv("SPARKPILOT_VERIFICATION_HUB_URL"),
			Project:           os.Getenv("SPARKPILOT_VERIFICATION_HUB_PROJECT"),
			Key:               os.Getenv("SPARKPILOT_VERIFICATION_HUB_KEY"),
			LocalTestAccounts: os.Getenv("SPARKPILOT_LOCAL_TEST_ACCOUNTS"),
		})
	if err != nil {
		return err
	}
	adminops.Register(mux, db, accounts.Admin)
	support.Register(mux, db, accounts.Owner, accounts.Admin)
	subscriptions, err := subscription.Register(mux, db, accounts.Owner, os.Getenv("SPARKPILOT_CARD_CODE_ENCRYPTION_KEY"), subscription.HubConfig{
		BaseURL: os.Getenv("SPARKPILOT_CARD_HUB_URL"), AppID: os.Getenv("SPARKPILOT_CARD_HUB_APP_ID"), Key: os.Getenv("SPARKPILOT_CARD_HUB_KEY"),
		QuotaEntitlement: os.Getenv("SPARKPILOT_CARD_HUB_QUOTA_ENTITLEMENT"), QuotaUnit: os.Getenv("SPARKPILOT_CARD_HUB_QUOTA_UNIT"),
	})
	if err != nil {
		return err
	}
	if subscriptions.Center != nil {
		go subscriptions.Center.Run(ctx)
	}
	screenshots := screenshot.Store{DB: db, Root: filepath.Join(dataDir, "error-screenshots"), Retention: 30 * 24 * time.Hour}
	if err = screenshots.ImportLegacy(); err != nil {
		return err
	}
	if err = screenshots.CleanupExpired(time.Now()); err != nil {
		return err
	}
	screenshots.RegisterHTTP(mux, accounts.Owner, accounts.Admin)
	automationFactory := automation.BrowserFactory()
	automationCoordinator := automation.NewCoordinator()
	login, douyinAccounts, credentials, err := douyinaccount.Register(mux, db, dataDir, env("SPARKPILOT_LOGIN_STATE_DIR", "/login-state"), douyinaccount.LoginOptions{
		RemoteBaseURL: env("SPARKPILOT_LOGIN_REMOTE_BASE_URL", "http://127.0.0.1"),
		MaxConcurrent: envInt("SPARKPILOT_LOGIN_MAX_CONCURRENT", 1),
		LoginTimeout:  time.Duration(envInt("SPARKPILOT_LOGIN_TIMEOUT_SECONDS", 300)) * time.Second,
	}, accounts.Owner, accounts.Admin, automationFactory, automationCoordinator, screenshots, scheduler.ApplyOwnershipTransfer)
	if err != nil {
		return err
	}
	defer login.Close()
	emojis := emoji.Register(mux, db, dataDir, accounts.Owner, accounts.Admin, automationFactory, automationCoordinator, credentials)
	douyinAccounts.SetEmojiChecker(emojis)
	sendTasks, err := sendtask.Register(mux, db, dataDir, accounts.Owner, accounts.Admin, automationFactory, automationCoordinator, credentials, screenshots, credentials, subscriptions, emojis)
	if err != nil {
		return err
	}
	if _, err = scheduler.Register(ctx, mux, db, accounts.Owner, accounts.Admin, sendTasks, os.Getenv("SPARKPILOT_ENABLE_REAL_SENDING") == "true", subscriptions); err != nil {
		return err
	}
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	webui.Register(mux, os.Getenv("SPARKPILOT_WEB_DIR"))
	server := &http.Server{Addr: env("SPARKPILOT_ADDR", "0.0.0.0:6010"), Handler: allowedHosts(mux, env("SPARKPILOT_PUBLIC_APP_URL", "http://127.0.0.1:6020")), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	result := make(chan error, 1)
	go func() { result <- server.ListenAndServe() }()
	select {
	case err := <-result:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}

func allowedHosts(next http.Handler, publicAppURL string) http.Handler {
	allowed := map[string]bool{"127.0.0.1": true, "localhost": true, "::1": true}
	if configured, err := url.Parse(publicAppURL); err == nil && configured.Hostname() != "" {
		allowed[configured.Hostname()] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, err := url.Parse("http://" + r.Host)
		if err != nil || !allowed[host.Hostname()] {
			http.Error(w, "host denied", http.StatusForbidden)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			parsed, err := url.Parse(origin)
			if err != nil || parsed.Host != r.Host || (parsed.Scheme != "http" && parsed.Scheme != "https") {
				http.Error(w, "origin denied", 403)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}
