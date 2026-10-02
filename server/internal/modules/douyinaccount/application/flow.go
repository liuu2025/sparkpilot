package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
	"time"
)

var errLoginExpired = errors.New("login session expired")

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
	defer s.mu.Unlock()
	item.snapshot.Status = status
	item.snapshot.Message = message
	item.snapshot.UpdatedAt = time.Now().UTC()
	if status != domain.WaitingQR {
		item.qr = nil
		item.snapshot.QRVersion = ""
	}
}

func (s *Service) setRuntime(item *session, runtime LoginRuntime) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item.snapshot.RemoteURL = runtime.RemoteURL
	item.snapshot.UpdatedAt = time.Now().UTC()
}

func (s *Service) startLoginWindow(item *session, now time.Time) time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	if item.snapshot.ExpiresAt != nil {
		return *item.snapshot.ExpiresAt
	}
	expires := now.Add(s.config.LoginTimeout).UTC()
	item.snapshot.ExpiresAt = &expires
	item.snapshot.UpdatedAt = now.UTC()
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
	s.mu.Unlock()
}

func (s *Service) run(ctx context.Context, item *session) {
	defer item.cancel()
	runtime, err := s.runtimes.Acquire(ctx, item.snapshot.ID)
	if err != nil {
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
		s.update(item, domain.Cancelled, "登录已取消，登录环境已经释放")
		return
	}
	if errors.Is(err, errLoginExpired) {
		s.recordError(item, browser, "login_expired", "login", "登录已超时，登录环境已经释放，请重新开始")
		s.update(item, domain.Expired, "登录已超时，登录环境已经释放，请重新开始")
		return
	}
	var staged stageError
	if errors.As(err, &staged) {
		s.recordError(item, browser, staged.code, staged.phase, staged.message)
		s.update(item, domain.Failed, staged.message)
		return
	}
	s.recordError(item, browser, "login_unexpected", "login", "登录流程异常结束，请重新登录或检查远程页面")
	s.update(item, domain.Failed, "登录流程异常结束，请重新登录或检查远程页面")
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
	sawLoginUI := false
	identityPageOpened := false
	var previous domain.Identity
	stable := 0

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case action := <-item.actions:
			if err := browser.Act(ctx, action); err != nil {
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
			observation, err := browser.Observe(ctx)
			if err != nil {
				return stageError{"observe_login_failed", "observe", "读取抖音登录状态失败", err}
			}
			s.update(item, observation.Status, observation.Message)
			switch observation.Status {
			case domain.WaitingQR, domain.WaitingVerification, domain.WaitingSMS:
				sawLoginUI = true
				if loginDeadline.IsZero() {
					loginDeadline = s.startLoginWindow(item, now)
				}
			}
			if observation.Status == domain.WaitingQR {
				sum := sha256.Sum256(observation.QR)
				s.mu.Lock()
				item.qr = append([]byte(nil), observation.QR...)
				item.snapshot.QRVersion = ""
				if len(observation.QR) > 0 {
					item.snapshot.QRVersion = hex.EncodeToString(sum[:])
				}
				s.mu.Unlock()
			}
			if observation.Status == domain.Identifying && !observation.Identity.Ready() && sawLoginUI && !identityPageOpened {
				if err = browser.OpenIdentity(ctx); err != nil {
					return stageError{"open_identity_page_failed", "identify", "登录确认完成，但打开聊天页面识别账号失败", err}
				}
				identityPageOpened = true
				s.update(item, domain.Identifying, "登录确认完成，正在打开聊天页面识别账号")
				continue
			}
			if observation.Status != domain.Identifying || !observation.Identity.Ready() {
				stable = 0
				previous = domain.Identity{}
				continue
			}
			if observation.Identity == previous {
				stable++
			} else {
				previous = observation.Identity
				stable = 1
			}
			if stable < 3 {
				continue
			}
			return s.finalize(ctx, item, browser, previous)
		}
	}
}

func (s *Service) finalize(ctx context.Context, item *session, browser Browser, identity domain.Identity) error {
	s.update(item, domain.VerifyingStorage, "正在确认登录凭证可以恢复到同一账号")
	finalizeContext, cancel := context.WithTimeout(ctx, s.config.FinalizeTimeout)
	defer cancel()
	state, err := browser.Export(finalizeContext)
	if err != nil {
		return stageError{"export_credential_failed", "credential", "导出登录凭证失败", err}
	}
	if err = browser.Verify(finalizeContext, state, identity); err != nil {
		return stageError{"restore_credential_failed", "credential", "登录成功，但凭证恢复验证失败，请重新登录", err}
	}
	if err = finalizeContext.Err(); err != nil {
		return stageError{"finalize_login_timeout", "credential", "登录成功，但保存凭证超时，请重新登录", err}
	}
	if err = s.repository.Save(finalizeContext, identity, state); err != nil {
		return stageError{"save_account_failed", "storage", "凭证已验证，但保存抖音账号失败", err}
	}
	s.mu.Lock()
	copy := identity
	item.snapshot.Identity = &copy
	item.snapshot.Error = nil
	s.mu.Unlock()
	s.update(item, domain.LoggedIn, "登录成功，凭证已保存并通过恢复验证")
	return nil
}

func itemStatus(s *Service, item *session) domain.Status {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return item.snapshot.Status
}
