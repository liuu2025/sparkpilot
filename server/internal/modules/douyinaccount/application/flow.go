package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
	"time"
)

var errLoginExpired = errors.New("login session expired")

const transientQRCodeGrace = 5 * time.Second

type stageError struct {
	code    string
	phase   string
	message string
	err     error
}

func (e stageError) Error() string { return e.message }
func (e stageError) Unwrap() error { return e.err }

func (s *Service) update(item *session, status domain.Status, message string) {
	s.mu.Lock()
	if item.snapshot.Status == status && item.snapshot.Message == message {
		s.mu.Unlock()
		return
	}
	item.snapshot.Status = status
	item.snapshot.Message = message
	item.snapshot.UpdatedAt = time.Now().UTC()
	if status != domain.WaitingQR {
		item.qr = nil
		item.qrObservedAt = time.Time{}
		item.snapshot.QRVersion = ""
	}
	snapshot := cloneSnapshot(item.snapshot)
	s.mu.Unlock()
	s.persistAttempt(snapshot)
}

func (s *Service) setRuntime(item *session, runtime LoginRuntime) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item.snapshot.RemoteURL = runtime.RemoteURL
	item.snapshot.UpdatedAt = time.Now().UTC()
}

func (s *Service) recordQRCode(item *session, qr []byte, now time.Time) time.Time {
	s.mu.Lock()
	if len(qr) == 0 {
		if len(item.qr) > 0 && !item.qrObservedAt.IsZero() && now.Sub(item.qrObservedAt) > transientQRCodeGrace {
			item.qr = nil
			item.qrObservedAt = time.Time{}
			item.snapshot.QRVersion = ""
		}
		if item.snapshot.ExpiresAt != nil {
			expires := *item.snapshot.ExpiresAt
			s.mu.Unlock()
			return expires
		}
		s.mu.Unlock()
		return time.Time{}
	}
	item.qr = append([]byte(nil), qr...)
	item.qrObservedAt = now
	sum := sha256.Sum256(qr)
	item.snapshot.QRVersion = hex.EncodeToString(sum[:])
	if item.snapshot.ExpiresAt != nil {
		expires := *item.snapshot.ExpiresAt
		s.mu.Unlock()
		return expires
	}
	expires := now.Add(s.config.LoginTimeout).UTC()
	item.snapshot.ExpiresAt = &expires
	item.snapshot.UpdatedAt = now.UTC()
	snapshot := cloneSnapshot(item.snapshot)
	s.mu.Unlock()
	s.persistAttempt(snapshot)
	return expires
}

func (s *Service) recordError(item *session, browser Browser, code, phase, message string) {
	record := domain.ErrorRecord{Code: code, Phase: phase, Message: message, OccurredAt: time.Now().UTC()}
	shooter, canCapture := browser.(ScreenshotBrowser)
	if s.screenshots != nil && canCapture {
		captureContext, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if image, err := shooter.Screenshot(captureContext); err == nil {
			if id, saveErr := s.screenshots.Save(item.snapshot.OwnerID, image); saveErr == nil {
				record.ScreenshotURL = "/api/v1/error-screenshots/" + id
			}
		}
	}
	s.mu.Lock()
	item.snapshot.Error = &record
	item.snapshot.UpdatedAt = time.Now().UTC()
	snapshot := cloneSnapshot(item.snapshot)
	s.mu.Unlock()
	s.persistAttempt(snapshot)
}

func (s *Service) persistAttempt(snapshot domain.Snapshot) {
	if s.attempts != nil {
		if err := s.attempts.UpdateLoginAttempt(snapshot); err != nil {
			log.Printf("保存抖音登录记录失败 session=%s err=%v", shortSessionID(snapshot.ID), err)
		}
	}
}

func (s *Service) run(ctx context.Context, item *session) {
	startedAt := time.Now()
	defer item.cancel()
	runtime, err := s.runtimes.Acquire(ctx, item.snapshot.ID)
	if err != nil {
		log.Printf("抖音登录环境创建失败 session=%s elapsed=%s err=%v", shortSessionID(item.snapshot.ID), time.Since(startedAt).Round(time.Millisecond), err)
		s.update(item, domain.Failed, "无法创建独立登录环境，请稍后重试")
		close(item.done)
		return
	}
	defer func() {
		if runtime.Release != nil {
			runtime.Release()
		}
		close(item.done)
	}()
	s.setRuntime(item, runtime)
	browser := s.factory(runtime)
	defer browser.Close()

	err = s.login(ctx, item, browser)
	if err == nil {
		return
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		log.Printf("抖音登录已取消 session=%s elapsed=%s", shortSessionID(item.snapshot.ID), time.Since(startedAt).Round(time.Millisecond))
		s.update(item, domain.Cancelled, "登录已取消，登录环境已经释放")
		return
	}
	if errors.Is(err, errLoginExpired) {
		log.Printf("抖音登录已超时 session=%s elapsed=%s", shortSessionID(item.snapshot.ID), time.Since(startedAt).Round(time.Millisecond))
		s.recordError(item, browser, "login_expired", "login", "登录已超时，登录环境已经释放，请重新开始")
		s.update(item, domain.Expired, "登录已超时，登录环境已经释放，请重新开始")
		return
	}
	var staged stageError
	if errors.As(err, &staged) {
		log.Printf("抖音登录失败 session=%s phase=%s code=%s elapsed=%s err=%v", shortSessionID(item.snapshot.ID), staged.phase, staged.code, time.Since(startedAt).Round(time.Millisecond), staged.err)
		s.recordError(item, browser, staged.code, staged.phase, staged.message)
		s.update(item, domain.Failed, staged.message)
		return
	}
	s.recordError(item, browser, "login_unexpected", "login", "登录流程异常结束，请重新登录或检查远程页面")
	log.Printf("抖音登录异常结束 session=%s elapsed=%s err=%v", shortSessionID(item.snapshot.ID), time.Since(startedAt).Round(time.Millisecond), err)
	s.update(item, domain.Failed, "登录流程异常结束，请重新登录或检查远程页面")
}

func shortSessionID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func (s *Service) login(ctx context.Context, item *session, browser Browser) error {
	startupDeadline := time.Now().Add(s.config.StartupTimeout)
	startupContext, cancelStartup := context.WithDeadline(ctx, startupDeadline)
	if err := browser.Open(startupContext); err != nil {
		cancelStartup()
		return stageError{"open_login_page_failed", "open", "打开抖音登录页面失败", err}
	}
	cancelStartup()
	ticker := time.NewTicker(s.config.PollInterval)
	defer ticker.Stop()
	var loginDeadline time.Time
	var previous domain.Identity
	identityStable := 0
	var chatReadySince time.Time

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case action := <-item.actions:
			actionContext, cancel := boundedContext(ctx, loginDeadline)
			err := browser.Act(actionContext, action)
			windowErr := loginWindowError(ctx, actionContext)
			cancel()
			if windowErr != nil {
				return windowErr
			}
			if err != nil {
				s.recordError(item, browser, "login_action_failed", "verification", "操作未完成，请检查当前验证页面；短信不会自动重发")
				s.update(item, itemStatus(s, item), "操作未完成，请检查当前验证页面；短信不会自动重发")
			}
		case <-ticker.C:
			now := time.Now()
			if loginDeadline.IsZero() && !now.Before(startupDeadline) {
				return stageError{"login_page_not_ready", "open", "抖音登录页面长时间没有准备完成，请重新开始", errors.New("login page did not become actionable")}
			}
			if !loginDeadline.IsZero() && !now.Before(loginDeadline) {
				return errLoginExpired
			}
			observeContext, cancel := boundedContext(ctx, loginDeadline)
			observation, err := browser.Observe(observeContext)
			windowErr := loginWindowError(ctx, observeContext)
			cancel()
			if windowErr != nil {
				return windowErr
			}
			if err != nil {
				return stageError{"observe_login_failed", "observe", "读取抖音登录状态失败", err}
			}
			s.update(item, observation.Status, observation.Message)
			if observation.Status == domain.WaitingQR {
				deadline := s.recordQRCode(item, observation.QR, now)
				if loginDeadline.IsZero() && !deadline.IsZero() {
					loginDeadline = deadline
				}
			}
			if observation.Status != domain.Identifying || !observation.Identity.Ready() {
				identityStable = 0
				previous = domain.Identity{}
				chatReadySince = time.Time{}
				continue
			}
			if observation.Identity == previous {
				identityStable++
			} else {
				previous = observation.Identity
				identityStable = 1
				chatReadySince = time.Time{}
			}
			if identityStable < 3 {
				continue
			}
			s.mu.Lock()
			copy := previous
			item.snapshot.Identity = &copy
			s.mu.Unlock()
			if observation.SavePromptVisible {
				chatReadySince = time.Time{}
				s.update(item, domain.VerifyingStorage, "登录成功，正在等待登录状态保存")
				continue
			}
			if !observation.ChatReady {
				chatReadySince = time.Time{}
				s.update(item, domain.VerifyingStorage, "登录成功，正在等待聊天数据加载")
				continue
			}
			if chatReadySince.IsZero() {
				chatReadySince = now
				s.update(item, domain.VerifyingStorage, "聊天数据已加载，正在等待登录状态稳定")
				continue
			}
			if now.Sub(chatReadySince) < s.config.PostLoginStableFor {
				s.update(item, domain.VerifyingStorage, "聊天数据已加载，正在等待登录状态稳定")
				continue
			}
			return s.finalize(ctx, item, browser, previous, loginDeadline)
		}
	}
}

func boundedContext(ctx context.Context, deadline time.Time) (context.Context, context.CancelFunc) {
	if deadline.IsZero() {
		return context.WithCancel(ctx)
	}
	return context.WithDeadline(ctx, deadline)
}

func loginWindowError(parent, bounded context.Context) error {
	if err := parent.Err(); err != nil {
		return err
	}
	if errors.Is(bounded.Err(), context.DeadlineExceeded) {
		return errLoginExpired
	}
	return nil
}

func (s *Service) finalize(ctx context.Context, item *session, browser Browser, identity domain.Identity, loginDeadline time.Time) error {
	if expected := domain.ExpectedUID(ctx); expected != "" && identity.UID != expected {
		return stageError{"relogin_account_mismatch", "credential", "登录的抖音号与要重新登录的账号不一致，未保存凭证，请使用原抖音号重试", ErrAccountNotFound}
	}
	s.update(item, domain.VerifyingStorage, "聊天数据已加载，正在保存登录凭证")
	finalizeContext, cancel := boundedContext(ctx, loginDeadline)
	defer cancel()
	state, err := browser.Export(finalizeContext)
	if err != nil {
		if windowErr := loginWindowError(ctx, finalizeContext); windowErr != nil {
			return windowErr
		}
		return stageError{"export_credential_failed", "credential", "导出登录凭证失败", err}
	}
	if err = s.repository.Save(finalizeContext, identity, state); err != nil {
		if windowErr := loginWindowError(ctx, finalizeContext); windowErr != nil {
			return windowErr
		}
		return stageError{"save_account_failed", "storage", "凭证已验证，但保存抖音账号失败", err}
	}
	s.mu.Lock()
	copy := identity
	item.snapshot.Identity = &copy
	item.snapshot.Error = nil
	confirmed := cloneSnapshot(item.snapshot)
	s.mu.Unlock()
	confirmed.Status, confirmed.Message, confirmed.UpdatedAt = domain.LoggedIn, "登录成功，凭证已保存", time.Now().UTC()
	// Record only a fully saved login. This advisory must never turn successfully
	// saved credentials into a failed login when its bookkeeping is unavailable.
	if s.attempts != nil {
		var confirmationErr error
		for attempt := 0; attempt < 3; attempt++ {
			confirmationErr = s.attempts.UpdateLoginAttempt(confirmed)
			if confirmationErr == nil {
				break
			}
			if attempt < 2 {
				time.Sleep(50 * time.Millisecond)
			}
		}
		if confirmationErr != nil {
			log.Printf("保存抖音登录完成记录失败 session=%s err=%v", shortSessionID(confirmed.ID), confirmationErr)
		}
	}
	s.mu.Lock()
	item.snapshot = confirmed
	item.qr = nil
	item.qrObservedAt = time.Time{}
	item.snapshot.QRVersion = ""
	s.mu.Unlock()
	return nil
}

func itemStatus(s *Service, item *session) domain.Status {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return item.snapshot.Status
}
