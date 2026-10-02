package application

import (
	"context"
	"sparkpilot/server/internal/modules/automation/domain"
	"time"
)

func InspectCredential(ctx context.Context, browser Browser, expectedUID string) domain.CredentialResult {
	return inspectCredentialWithTiming(ctx, browser, expectedUID, time.Second, 35*time.Second)
}

func inspectCredentialWithTiming(ctx context.Context, browser Browser, expectedUID string, interval, timeout time.Duration) domain.CredentialResult {
	result := domain.CredentialResult{Status: "unknown", CheckedAt: time.Now().UTC(), Message: "页面没有提供足够信息确认登录状态"}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	uidStable, loginStable := 0, 0
	for {
		select {
		case <-ctx.Done():
			result.Message = "登录凭证检测超时"
			return result
		case <-deadline.C:
			result.Message = "聊天页面加载超时，暂时无法确认登录状态"
			return result
		case <-ticker.C:
			observation, err := browser.InspectCredential(ctx)
			if err != nil {
				result.Message = "无法读取聊天页面登录状态"
				continue
			}
			result.Signals = observation
			if observation.UID != "" {
				uidStable++
				loginStable = 0
				if uidStable >= 2 {
					if observation.UID == expectedUID {
						now := time.Now().UTC()
						result.Status, result.Message, result.LastValidAt = "valid", "登录凭证有效", &now
					} else {
						result.Status, result.Message = "mismatch", "当前登录账号与平台绑定的抖音号不一致"
					}
					result.CheckedAt = time.Now().UTC()
					return result
				}
				continue
			}
			uidStable = 0
			if observation.VerificationVisible || observation.CaptchaVisible {
				result.Status, result.Message = "unknown", "抖音要求安全验证，暂时无法确认凭证是否有效"
				return result
			}
			if observation.LoginPanelVisible {
				loginStable++
				if loginStable >= 3 {
					result.Status, result.Message = "invalid", "登录凭证已失效，请重新登录"
					result.CheckedAt = time.Now().UTC()
					return result
				}
			} else {
				loginStable = 0
			}
		}
	}
}
