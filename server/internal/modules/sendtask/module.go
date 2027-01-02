package sendtask

import (
	"database/sql"
	"net/http"
	"path/filepath"
	automationapp "sparkpilot/server/internal/modules/automation/application"
	"sparkpilot/server/internal/modules/sendtask/adapters/httpapi"
	processadapter "sparkpilot/server/internal/modules/sendtask/adapters/process"
	sendtasksqlite "sparkpilot/server/internal/modules/sendtask/adapters/sqlite"
	"sparkpilot/server/internal/modules/sendtask/application"
	"time"
)

func Register(
	mux *http.ServeMux,
	db *sql.DB,
	dataDir string,
	owner func(*http.Request) (string, bool),
	admin func(*http.Request) (string, bool),
	factory application.BrowserFactory,
	coordinator *automationapp.Coordinator,
	credentials application.CredentialProvider,
	screenshots application.ScreenshotStore,
	credentialStatus application.CredentialStatusRecorder,
	allowances application.AllowanceProvider,
	emojis application.EmojiChecker,
) (*application.Service, error) {
	runs := sendtasksqlite.RunRepository{DB: db, LegacyDir: filepath.Join(dataDir, "automation", "runs")}
	if err := runs.ImportLegacy(); err != nil {
		return nil, err
	}
	if err := runs.RecoverInterrupted(time.Now().UTC()); err != nil {
		return nil, err
	}
	snapshots := sendtasksqlite.SnapshotRepository{DB: db}
	if err := snapshots.RecoverInterruptedSyncs(time.Now().UTC()); err != nil {
		return nil, err
	}
	service := application.New(factory, coordinator, credentials, runs, screenshots, credentialStatus, allowances)
	service.SetSnapshots(snapshots)
	service.SetEmojis(emojis)
	service.SetWorker(processadapter.Executor{TempDir: filepath.Join(dataDir, "automation-worker-private"), CanRestart: runs.CanRestart})
	httpapi.Handler{Service: service, Owner: owner, Admin: admin}.Register(mux)
	return service, nil
}
