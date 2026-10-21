package process

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sparkpilot/server/internal/modules/sendtask/domain"
	"sparkpilot/server/internal/modules/sendtask/workerprotocol"
	"strings"
	"testing"
	"time"
)

func TestExecutorPersistsTerminalWorkerEvent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell helper is only used for the Linux production path")
	}
	created := time.Now().UTC().Truncate(time.Nanosecond)
	run := domain.Run{ID: "run", OwnerID: "owner", DouyinUID: "douyin", Mode: "send", Source: "test", Status: domain.RunCreated, CreatedAt: created, Targets: []domain.Target{}}
	finished := run
	finished.Status = domain.RunCompleted
	now := time.Now().UTC()
	finished.FinishedAt = &now
	events := []workerprotocol.Event{
		{Version: workerprotocol.Version, Type: "ready", At: now},
		{Version: workerprotocol.Version, Type: "progress", At: now, Run: &finished},
		{Version: workerprotocol.Version, Type: "result", At: now, Run: &finished},
	}
	var lines []string
	for _, event := range events {
		data, err := json.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}
		lines = append(lines, "printf '%s\\n' '"+workerprotocol.Prefix+string(data)+"'")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "worker.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\n"+strings.Join(lines, "\n")+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	var published int
	result, err := (Executor{Binary: script, TempDir: dir}).Execute(run, []byte(`{"cookies":[]}`), domain.ExecutionRequest{}, func(domain.Run) error {
		published++
		return nil
	})
	if err != nil || result.Status != domain.RunCompleted || published < 1 {
		t.Fatalf("worker protocol failed: status=%s published=%d err=%v", result.Status, published, err)
	}
}

func TestInterruptedSendingBecomesUnknownWithoutChangingPendingTargets(t *testing.T) {
	now := time.Now().UTC()
	run := domain.Run{Status: domain.RunFastScan, CurrentPhase: domain.PhaseSend, Targets: []domain.Target{
		{Status: domain.TargetSending, UpdatedAt: now},
		{Status: domain.TargetPending, UpdatedAt: now},
	}}
	markInterrupted(&run, errors.New("worker stopped"))
	if run.Status != domain.RunAborted || run.Targets[0].Status != domain.TargetSendUnknown || run.Targets[1].Status != domain.TargetPending {
		t.Fatalf("unsafe interruption result: %#v", run)
	}
	if run.UnknownCount != 1 || run.PendingCount != 1 {
		t.Fatalf("wrong counts: unknown=%d pending=%d", run.UnknownCount, run.PendingCount)
	}
}

func TestWorkerIdentityCannotChangeOverIPC(t *testing.T) {
	created := time.Now().UTC()
	expected := domain.Run{ID: "run", OwnerID: "owner", DouyinUID: "douyin", Mode: "send", Source: "test", CreatedAt: created}
	actual := expected
	actual.OwnerID = "another"
	if validateWorkerRun(expected, actual) == nil {
		t.Fatal("accepted mismatched worker identity")
	}
}

func TestWorkerRestartRequiresDurableSafetyCheck(t *testing.T) {
	for _, tc := range []struct {
		name         string
		allowed      bool
		checkErr     error
		wantRestarts int
	}{
		{"reservation_exists", false, nil, 0},
		{"database_unavailable", false, errors.New("storage unavailable"), 0},
		{"before_reservation", true, nil, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			executor := Executor{Binary: filepath.Join(t.TempDir(), "missing-worker"), TempDir: t.TempDir(), CanRestart: func(string) (bool, error) { calls++; return tc.allowed, tc.checkErr }}
			run := domain.Run{ID: "run", Status: domain.RunCreated}
			result, err := executor.Execute(run, []byte(`{}`), domain.ExecutionRequest{}, func(domain.Run) error { return nil })
			if err == nil || calls != 1 || result.WorkerRestartAttempts != tc.wantRestarts {
				t.Fatalf("calls=%d restarts=%d err=%v", calls, result.WorkerRestartAttempts, err)
			}
		})
	}
}
