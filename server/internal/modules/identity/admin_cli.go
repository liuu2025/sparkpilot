package identity

import (
	"io"
	"os"
	"path/filepath"
	identitycli "sparkpilot/server/internal/modules/identity/adapters/cli"
	identitysqlite "sparkpilot/server/internal/modules/identity/adapters/sqlite"
	"sparkpilot/server/internal/modules/identity/application"
	"sparkpilot/server/internal/platform/database"
)

func RunAdminCLI(args []string, output io.Writer) error {
	dataDir := environment("SPARKPILOT_DATA_DIR", "/data")
	db, err := database.Open(environment("SPARKPILOT_DB_PATH", filepath.Join(dataDir, "app.sqlite")))
	if err != nil {
		return err
	}
	defer db.Close()
	service, err := application.New(identitysqlite.Repository{DB: db})
	if err != nil {
		return err
	}
	return identitycli.Run(args, service, output, environment("SPARKPILOT_BACKEND_PUBLIC_URL", "http://127.0.0.1:6010"))
}

func environment(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
