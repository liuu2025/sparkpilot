package browser

import (
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"sparkpilot/server/internal/modules/automation/domain"
)

const (
	defaultPageReadyTimeout  = 90 * time.Second
	defaultNavigationTimeout = 35 * time.Second
	batchPageSize            = 20
	quietWindowFullPage      = 9 * time.Second
	quietWindowTailPage      = 5 * time.Second
)

func configuredPageReadyTimeout() time.Duration {
	seconds, err := strconv.Atoi(os.Getenv("SPARKPILOT_PAGE_READY_TIMEOUT_SECONDS"))
	if err != nil || seconds < 1 {
		return defaultPageReadyTimeout
	}
	return time.Duration(seconds) * time.Second
}

func configuredNavigationTimeout(readyTimeout time.Duration) time.Duration {
	seconds, err := strconv.Atoi(os.Getenv("SPARKPILOT_NAVIGATION_TIMEOUT_SECONDS"))
	if err != nil || seconds < 1 {
		if readyTimeout > 0 && readyTimeout < defaultNavigationTimeout {
			return readyTimeout
		}
		return defaultNavigationTimeout
	}
	value := time.Duration(seconds) * time.Second
	if readyTimeout > 0 && value > readyTimeout {
		return readyTimeout
	}
	return value
}

func quietWindowForConversationCount(count int) time.Duration {
	if count > 0 && count%batchPageSize == 0 {
		return quietWindowFullPage
	}
	return quietWindowTailPage
}

type syncConvergenceTracker struct {
	lastConvCount  int
	lastSortCount  int
	lastPinnedSig  string
	lastChangeAt   time.Time
	hasInitialized bool
}

func pinnedSignature(state domain.PageState) (string, bool) {
	sorted := make(map[string]struct{}, len(state.SortedIDs))
	for _, id := range state.SortedIDs {
		sorted[id] = struct{}{}
	}
	ids := make([]string, 0)
	allSorted := true
	for _, conv := range state.Conversations {
		if !conv.Pinned || (conv.Type != 1 && conv.Type != 2) {
			continue
		}
		ids = append(ids, conv.ID)
		if _, ok := sorted[conv.ID]; !ok {
			allSorted = false
		}
	}
	sort.Strings(ids)
	return strings.Join(ids, ","), allSorted
}

// observe updates the convergence state and reports whether all conversation
// batches have remained quiet long enough to be treated as fully synced.
func (t *syncConvergenceTracker) observe(state domain.PageState, inFlight int, lastNetAt time.Time, now time.Time, requirePinnedSorted bool) bool {
	convCount := len(state.Conversations)
	sortCount := len(state.SortedIDs)
	pinSig, allPinnedSorted := pinnedSignature(state)
	if !t.hasInitialized || convCount != t.lastConvCount || sortCount != t.lastSortCount || pinSig != t.lastPinnedSig || inFlight > 0 {
		t.hasInitialized = true
		t.lastConvCount = convCount
		t.lastSortCount = sortCount
		t.lastPinnedSig = pinSig
		t.lastChangeAt = now
		return false
	}
	if !lastNetAt.IsZero() && lastNetAt.After(t.lastChangeAt) {
		t.lastChangeAt = lastNetAt
	}
	if convCount == 0 {
		return false
	}
	if requirePinnedSorted && !allPinnedSorted {
		return false
	}
	return now.Sub(t.lastChangeAt) >= quietWindowForConversationCount(convCount)
}

func allTargetsPresent(state domain.PageState, targetIDs []string) bool {
	if len(targetIDs) == 0 {
		return false
	}
	present := make(map[string]struct{}, len(state.Conversations))
	for _, conv := range state.Conversations {
		present[conv.ID] = struct{}{}
	}
	for _, id := range targetIDs {
		if _, ok := present[id]; !ok {
			return false
		}
	}
	return true
}
