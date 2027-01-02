package automationworker

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sparkpilot/server/internal/modules/automation"
	automationapp "sparkpilot/server/internal/modules/automation/application"
	douyinsqlite "sparkpilot/server/internal/modules/douyinaccount/adapters/sqlite"
	emojisqlite "sparkpilot/server/internal/modules/emoji/adapters/sqlite"
	sendtasksqlite "sparkpilot/server/internal/modules/sendtask/adapters/sqlite"
	sendtaskapp "sparkpilot/server/internal/modules/sendtask/application"
	"sparkpilot/server/internal/modules/sendtask/domain"
	"sparkpilot/server/internal/modules/sendtask/workerprotocol"
	subscriptionsqlite "sparkpilot/server/internal/modules/subscription/adapters/sqlite"
	"sparkpilot/server/internal/platform/database"
	"sparkpilot/server/internal/platform/screenshot"
	"sync"
	"time"
)

func Run(requestPath string) error {
	data, err := os.ReadFile(requestPath)
	if err != nil {
		return err
	}
	var request workerprotocol.Request
	if err = json.Unmarshal(data, &request); err != nil {
		return err
	}
	// Remove the credential-bearing request as soon as it has been read.
	_ = os.Remove(requestPath)
	if request.Version != workerprotocol.Version || request.Run.ID == "" || len(request.StorageState) == 0 {
		return errors.New("invalid automation worker request")
	}

	emitter := &eventEmitter{}
	if err = emitter.emit(workerprotocol.Event{Version: workerprotocol.Version, Type: "ready", At: time.Now().UTC()}); err != nil {
		return err
	}
	stopHeartbeat := make(chan struct{})
	defer close(stopHeartbeat)
	go emitter.heartbeat(stopHeartbeat)

	dataDir := env("SPARKPILOT_DATA_DIR", "/data")
	db, err := database.Open(env("SPARKPILOT_DB_PATH", filepath.Join(dataDir, "app.sqlite")))
	if err != nil {
		_ = emitter.emit(workerprotocol.Event{Version: workerprotocol.Version, Type: "error", At: time.Now().UTC(), Error: "worker database unavailable"})
		return err
	}
	defer db.Close()

	runs := eventRepository{emitter: emitter}
	accounts := douyinsqlite.Repository{DB: db, SharedDir: env("SPARKPILOT_LOGIN_STATE_DIR", "/login-state")}
	screenshots := screenshot.Store{DB: db, Root: filepath.Join(dataDir, "error-screenshots"), Retention: 30 * 24 * time.Hour}
	service := sendtaskapp.New(
		automation.BrowserFactory(), automationapp.NewCoordinator(), accounts, runs,
		screenshots, accounts, subscriptionsqlite.Repository{DB: db},
	)
	service.SetEmojis(emojisqlite.Repository{DB: db})
	result := service.RunPrepared(request.Run, request.StorageState, request.Execution)
	if err = emitter.emit(workerprotocol.Event{Version: workerprotocol.Version, Type: "result", At: time.Now().UTC(), Run: &result}); err != nil {
		return err
	}
	return nil
}

type eventRepository struct{ emitter *eventEmitter }

func (r eventRepository) Save(run domain.Run) error {
	return r.emitter.emit(workerprotocol.Event{Version: workerprotocol.Version, Type: "progress", At: time.Now().UTC(), Run: &run})
}
func (eventRepository) Get(string, string) (domain.Run, error) {
	return domain.Run{}, sql.ErrNoRows
}
func (eventRepository) List(string, string, int, int) ([]domain.Run, int, error) {
	return nil, 0, nil
}
func (eventRepository) ListAll(string, domain.RunFilter) (domain.RunPage, error) {
	return domain.RunPage{}, nil
}
func (eventRepository) GetAll(string, string) (domain.Run, error) { return domain.Run{}, sql.ErrNoRows }

type eventEmitter struct{ mu sync.Mutex }

func (e *eventEmitter) emit(event workerprotocol.Event) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	_, err = fmt.Fprintf(os.Stdout, "%s%s\n", workerprotocol.Prefix, payload)
	return err
}

func (e *eventEmitter) heartbeat(done <-chan struct{}) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case now := <-ticker.C:
			_ = e.emit(workerprotocol.Event{Version: workerprotocol.Version, Type: "heartbeat", At: now.UTC()})
		}
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

// Keep compile-time assurance that the production repository remains usable
// by the parent even though worker progress is transported over IPC.
var _ sendtaskapp.RunRepository = sendtasksqlite.RunRepository{}
