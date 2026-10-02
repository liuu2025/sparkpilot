package browser

import (
	"os"
	"strconv"
	"time"
)

const defaultPageReadyTimeout = 27 * time.Second

func configuredPageReadyTimeout() time.Duration {
	seconds, err := strconv.Atoi(os.Getenv("SPARKPILOT_PAGE_READY_TIMEOUT_SECONDS"))
	if err != nil || seconds < 1 {
		return defaultPageReadyTimeout
	}
	return time.Duration(seconds) * time.Second
}
