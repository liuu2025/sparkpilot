package process

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sparkpilot/server/internal/modules/sendtask/domain"
	"sparkpilot/server/internal/modules/sendtask/workerprotocol"
	"strings"
	"sync"
	"time"
)

const maxWorkerStderrBytes = 4096

type tailBuffer struct {
	mu  sync.Mutex
	max int
	buf []byte
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.max {
		t.buf = append([]byte(nil), t.buf[len(t.buf)-t.max:]...)
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(string(t.buf))
}

const (
	handshakeTimeout   = 30 * time.Second
	initializationIdle = 90 * time.Second
	targetIdle         = 60 * time.Second
	heartbeatTimeout   = 30 * time.Second
	shutdownGrace      = 5 * time.Second
)

type Executor struct {
	Binary     string
	TempDir    string
	CanRestart func(runID string) (bool, error)
}

func (e Executor) Execute(run domain.Run, state []byte, request domain.ExecutionRequest, publish func(domain.Run) error) (domain.Run, error) {
	latest := run
	for attempt := 0; attempt < 2; attempt++ {
		result, err := e.runOnce(latest, state, request, publish)
		latest = result
		if err == nil {
			return latest, nil
		}
		canRestart := attempt == 0 && safeToRestart(latest)
		if canRestart && e.CanRestart != nil {
			allowed, checkErr := e.CanRestart(latest.ID)
			canRestart = checkErr == nil && allowed
		}
		if canRestart {
			latest.WorkerRestartAttempts++
			latest.Status = domain.RunRecovering
			now := time.Now().UTC()
			latest.LastProgressAt = &now
			latest.Errors = append(latest.Errors, workerError("automation_worker_restarting", "自动化子进程异常退出，正在执行一次安全恢复", true, latest.CurrentPhase, err))
			if saveErr := publish(latest); saveErr != nil {
				return latest, saveErr
			}
			continue
		}
		markInterrupted(&latest, err)
		_ = publish(latest)
		return latest, err
	}
	return latest, errors.New("automation worker exhausted")
}

func (e Executor) runOnce(run domain.Run, state []byte, request domain.ExecutionRequest, publish func(domain.Run) error) (domain.Run, error) {
	root := e.TempDir
	if root == "" {
		root = os.TempDir()
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return run, err
	}
	dir, err := os.MkdirTemp(root, "run-")
	if err != nil {
		return run, err
	}
	defer os.RemoveAll(dir)
	payload, err := json.Marshal(workerprotocol.Request{Version: workerprotocol.Version, Run: run, StorageState: state, Execution: request})
	if err != nil {
		return run, err
	}
	requestPath := filepath.Join(dir, "request.json")
	if err = os.WriteFile(requestPath, payload, 0600); err != nil {
		return run, err
	}
	binary := e.Binary
	if binary == "" {
		binary, err = os.Executable()
		if err != nil {
			return run, err
		}
	}
	cmd := exec.Command(binary, "automation-worker", "--request", requestPath)
	configureProcessGroup(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return run, err
	}
	stderrTail := &tailBuffer{max: maxWorkerStderrBytes}
	cmd.Stderr = stderrTail
	if err = cmd.Start(); err != nil {
		return run, err
	}

	events := make(chan workerprotocol.Event, 16)
	scanDone := make(chan error, 1)
	go scanEvents(stdout, events, scanDone)
	waitDone := make(chan error, 1)
	go func() { waitDone <- cmd.Wait() }()

	latest := run
	started := time.Now()
	lastHeartbeat, lastProgress := started, started
	ready := false
	applyEvent := func(event workerprotocol.Event) error {
		switch event.Type {
		case "ready":
			ready = true
			lastHeartbeat, lastProgress = time.Now(), time.Now()
		case "heartbeat":
			lastHeartbeat = time.Now()
		case "progress", "result":
			lastHeartbeat, lastProgress = time.Now(), time.Now()
			if event.Run != nil {
				if eventErr := validateWorkerRun(run, *event.Run); eventErr != nil {
					return eventErr
				}
				latest = *event.Run
				if eventErr := publishWithBusyRetry(publish, latest); eventErr != nil {
					return fmt.Errorf("persist worker progress: %w", eventErr)
				}
			}
		case "error":
			return errors.New(event.Error)
		}
		return nil
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case event := <-events:
			if err = applyEvent(event); err != nil {
				terminateProcess(cmd, waitDone, shutdownGrace)
				return latest, err
			}
		case waitErr := <-waitDone:
			if waitErr != nil {
				if tail := stderrTail.String(); tail != "" {
					log.Printf("automation worker stderr (run=%s): %s", run.ID, tail)
					return latest, fmt.Errorf("automation worker exited: %w: %s", waitErr, tail)
				}
				return latest, fmt.Errorf("automation worker exited: %w", waitErr)
			}
			// cmd.Wait may win the select before the scanner delivers the final
			// progress/result lines already buffered in the stdout pipe.
			deadline := time.NewTimer(time.Second)
			for !runFinished(latest.Status) {
				select {
				case event := <-events:
					if err = applyEvent(event); err != nil {
						deadline.Stop()
						return latest, err
					}
				case scanErr := <-scanDone:
					if scanErr != nil {
						deadline.Stop()
						return latest, fmt.Errorf("automation worker protocol: %w", scanErr)
					}
				case <-deadline.C:
					return latest, errors.New("automation worker exited without a terminal result")
				}
			}
			deadline.Stop()
			if !runFinished(latest.Status) {
				return latest, errors.New("automation worker exited without a terminal result")
			}
			return latest, nil
		case scanErr := <-scanDone:
			if scanErr != nil {
				terminateProcess(cmd, waitDone, shutdownGrace)
				return latest, fmt.Errorf("automation worker protocol: %w", scanErr)
			}
		case now := <-ticker.C:
			var timeoutErr error
			switch {
			case !ready && now.Sub(started) > handshakeTimeout:
				timeoutErr = errors.New("自动化子进程启动握手超过30秒")
			case ready && now.Sub(lastHeartbeat) > heartbeatTimeout:
				timeoutErr = errors.New("自动化子进程连续30秒没有心跳")
			case ready && now.Sub(lastProgress) > idleLimit(latest):
				timeoutErr = fmt.Errorf("自动化子进程在%s阶段长时间没有进展", latest.CurrentPhase)
			}
			if timeoutErr != nil {
				terminateProcess(cmd, waitDone, shutdownGrace)
				return latest, timeoutErr
			}
		}
	}
}

func validateWorkerRun(expected, actual domain.Run) error {
	if actual.ID != expected.ID || actual.OwnerID != expected.OwnerID || actual.DouyinUID != expected.DouyinUID ||
		actual.Mode != expected.Mode || actual.Source != expected.Source || !actual.CreatedAt.Equal(expected.CreatedAt) {
		return errors.New("automation worker returned mismatched run identity")
	}
	return nil
}

func isSQLiteBusy(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "database is locked") || strings.Contains(msg, "sqlite_busy")
}

func publishWithBusyRetry(publish func(domain.Run) error, run domain.Run) error {
	backoff := []time.Duration{100 * time.Millisecond, 200 * time.Millisecond, 400 * time.Millisecond, 800 * time.Millisecond, 1200 * time.Millisecond}
	var err error
	for attempt := 0; attempt <= len(backoff); attempt++ {
		err = publish(run)
		if err == nil || !isSQLiteBusy(err) || attempt == len(backoff) {
			return err
		}
		time.Sleep(backoff[attempt])
	}
	return err
}

func scanEvents(reader io.Reader, events chan<- workerprotocol.Event, done chan<- error) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, workerprotocol.Prefix) {
			continue
		}
		var event workerprotocol.Event
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, workerprotocol.Prefix)), &event); err != nil {
			done <- err
			return
		}
		if event.Version != workerprotocol.Version {
			done <- fmt.Errorf("unsupported worker protocol version %d", event.Version)
			return
		}
		events <- event
	}
	done <- scanner.Err()
}

func idleLimit(run domain.Run) time.Duration {
	if run.CurrentPhase == "" || run.CurrentPhase == domain.PhaseInitialization || run.CurrentPhase == domain.PhaseSnapshot {
		return initializationIdle
	}
	return targetIdle
}

func safeToRestart(run domain.Run) bool {
	if len(run.Targets) != 0 {
		return false
	}
	return run.Status == domain.RunCreated || run.Status == domain.RunInitializing || run.Status == domain.RunRecovering
}

func markInterrupted(run *domain.Run, cause error) {
	now := time.Now().UTC()
	for index := range run.Targets {
		target := &run.Targets[index]
		if target.Status == domain.TargetSending {
			target.Status = domain.TargetSendUnknown
			target.FailedAt, target.UpdatedAt = &now, now
			target.Errors = append(target.Errors, workerError("worker_exited_after_send_started", "发送动作已经开始，但子进程退出，结果无法确认且不会自动补发", false, domain.PhaseConfirm, cause))
		}
	}
	run.Status, run.FinishedAt, run.LastProgressAt = domain.RunAborted, &now, &now
	run.Errors = append(run.Errors, workerError("automation_worker_failed", "自动化子进程异常结束", false, run.CurrentPhase, cause))
	recount(run)
}

func workerError(code, message string, retryable bool, phase domain.Phase, cause error) domain.ErrorRecord {
	details := map[string]any{}
	if cause != nil {
		details["reason"] = cause.Error()
	}
	return domain.ErrorRecord{Code: code, Message: message, Retryable: retryable, Phase: phase, OccurredAt: time.Now().UTC(), Details: details}
}

func recount(run *domain.Run) {
	run.VerifiedCount, run.FailedCount, run.UnknownCount, run.PendingCount, run.SkippedDailyLimitCount = 0, 0, 0, 0, 0
	for _, target := range run.Targets {
		switch target.Status {
		case domain.TargetDryRunVerified, domain.TargetSent:
			run.VerifiedCount++
		case domain.TargetSendUnknown:
			run.UnknownCount++
		case domain.TargetSkippedDailyLimit:
			run.SkippedDailyLimitCount++
		case domain.TargetPending, domain.TargetLocating, domain.TargetOpened, domain.TargetRetryPending, domain.TargetSending:
			run.PendingCount++
		default:
			run.FailedCount++
		}
	}
}

func runFinished(status domain.RunStatus) bool {
	return status == domain.RunCompleted || status == domain.RunCompletedWithErrors || status == domain.RunAborted
}
