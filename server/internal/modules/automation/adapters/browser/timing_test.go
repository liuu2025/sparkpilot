package browser

import (
	"sparkpilot/server/internal/modules/automation/domain"
	"testing"
	"time"
)

func TestQuietWindowUsesLongerWaitOnPageBoundary(t *testing.T) {
	if got := quietWindowForConversationCount(20); got != 9*time.Second {
		t.Fatalf("count=20 quiet=%v, want 9s", got)
	}
	if got := quietWindowForConversationCount(40); got != 9*time.Second {
		t.Fatalf("count=40 quiet=%v, want 9s", got)
	}
	if got := quietWindowForConversationCount(135); got != 5*time.Second {
		t.Fatalf("count=135 quiet=%v, want 5s", got)
	}
}

func TestSyncConvergenceWaitsForBatchesAndPinnedSorting(t *testing.T) {
	var tracker syncConvergenceTracker
	base := time.Now()
	batch1 := domain.PageState{
		Conversations: make([]domain.Conversation, 20),
		SortedIDs:     []string{"p1"},
	}
	batch1.Conversations[0] = domain.Conversation{ID: "p1", Type: 1, Pinned: true}
	if tracker.observe(batch1, 0, time.Time{}, base, true) {
		t.Fatal("should not converge on initial observation")
	}
	// Even 6 seconds after a 20-item batch, must still wait because a next batch may arrive.
	if tracker.observe(batch1, 0, time.Time{}, base.Add(6*time.Second), true) {
		t.Fatal("converged too early on multiple-of-20 batch")
	}
	// Batch 2 arrives with an unsorted pinned conversation.
	batch2 := domain.PageState{
		Conversations: make([]domain.Conversation, 35),
		SortedIDs:     []string{"p1"},
	}
	batch2.Conversations[0] = domain.Conversation{ID: "p1", Type: 1, Pinned: true}
	batch2.Conversations[1] = domain.Conversation{ID: "p2", Type: 2, Pinned: true}
	if tracker.observe(batch2, 0, time.Time{}, base.Add(7*time.Second), true) {
		t.Fatal("should reset when batch 2 arrives")
	}
	// Quiet for 6s on tail page (35), but p2 is not in SortedIDs yet -> still not ready in pinned mode.
	if tracker.observe(batch2, 0, time.Time{}, base.Add(14*time.Second), true) {
		t.Fatal("should wait for pinned conversation to enter SortedIDs")
	}
	// In non-pinned mode (snapshot sync), it can converge once quiet.
	batch2.SortedIDs = []string{"p1", "p2"}
	if tracker.observe(batch2, 0, time.Time{}, base.Add(15*time.Second), true) {
		t.Fatal("should reset when SortedIDs changes")
	}
	// In-flight request blocks convergence.
	if tracker.observe(batch2, 1, time.Time{}, base.Add(22*time.Second), true) {
		t.Fatal("should not converge with in-flight request")
	}
	if tracker.observe(batch2, 0, time.Time{}, base.Add(26*time.Second), true) {
		t.Fatal("should wait full tail quiet window after in-flight request finishes")
	}
	if !tracker.observe(batch2, 0, time.Time{}, base.Add(28*time.Second), true) {
		t.Fatal("expected convergence after tail quiet window with all pinned sorted")
	}
}

func TestAllTargetsPresent(t *testing.T) {
	state := domain.PageState{
		Conversations: []domain.Conversation{{ID: "a"}, {ID: "b"}},
	}
	if allTargetsPresent(state, []string{"a", "c"}) {
		t.Fatal("expected false when target c is missing")
	}
	if !allTargetsPresent(state, []string{"a", "b"}) {
		t.Fatal("expected true when all requested targets are present")
	}
}

func TestNavigationTimeoutBoundedByReadyTimeout(t *testing.T) {
	t.Setenv("SPARKPILOT_NAVIGATION_TIMEOUT_SECONDS", "")
	if got := configuredNavigationTimeout(90 * time.Second); got != 25*time.Second {
		t.Fatalf("got %v, want 25s", got)
	}
	if got := configuredNavigationTimeout(12 * time.Second); got != 12*time.Second {
		t.Fatalf("got %v, want 12s", got)
	}
}
