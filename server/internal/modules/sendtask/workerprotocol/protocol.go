package workerprotocol

import (
	"encoding/json"
	"sparkpilot/server/internal/modules/sendtask/domain"
	"time"
)

const Prefix = "SPARKPILOT_WORKER_IPC "
const Version = 1

type Request struct {
	Version      int                     `json:"version"`
	Run          domain.Run              `json:"run"`
	StorageState []byte                  `json:"storage_state"`
	Execution    domain.ExecutionRequest `json:"execution"`
}

type Event struct {
	Version int             `json:"version"`
	Type    string          `json:"type"`
	At      time.Time       `json:"at"`
	Run     *domain.Run     `json:"run,omitempty"`
	Error   string          `json:"error,omitempty"`
	Details json.RawMessage `json:"details,omitempty"`
}
