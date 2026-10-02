package application

import (
	"errors"
	automationapp "sparkpilot/server/internal/modules/automation/application"
	automationdomain "sparkpilot/server/internal/modules/automation/domain"
	"sparkpilot/server/internal/modules/sendtask/domain"
	"time"
)

func initializationFailure(browser Browser, err error) (string, string, bool, map[string]any) {
	code, message, retryable := "browser_open_failed", "打开抖音聊天页失败", true
	details := map[string]any{}
	if provider, ok := browser.(automationapp.InitializationDiagnosticsProvider); ok {
		for key, value := range provider.InitializationDiagnostics() {
			details[key] = value
		}
	}
	var initializationErr *automationapp.InitializationError
	if errors.As(err, &initializationErr) {
		code, message, retryable = initializationErr.Code, initializationErr.Message, initializationErr.Retryable
		for key, value := range initializationErr.Details {
			details[key] = value
		}
	} else if err != nil {
		details["reason"] = err.Error()
	}
	return code, message, retryable, details
}

func (s *Service) saveInitializationCredential(run *domain.Run, browser Browser, failure error, screenshotURL string) {
	if s.credentialStatus == nil {
		return
	}
	now := time.Now().UTC()
	result := automationdomain.CredentialResult{Status: "unknown", CheckedAt: now, Message: "页面没有提供足够信息确认登录状态", ScreenshotURL: screenshotURL}
	details := map[string]any{}
	if provider, ok := browser.(automationapp.InitializationDiagnosticsProvider); ok {
		details = provider.InitializationDiagnostics()
	}
	var initializationErr *automationapp.InitializationError
	if errors.As(failure, &initializationErr) {
		switch initializationErr.Code {
		case "credential_invalid":
			result.Status, result.Message = "invalid", initializationErr.Message
		case "credential_account_mismatch":
			result.Status, result.Message = "mismatch", initializationErr.Message
		case "security_verification_required":
			result.Status, result.Message = "unknown", initializationErr.Message
		}
	}
	if failure == nil || details["uid_matches"] == true {
		result.Status, result.Message, result.LastValidAt = "valid", "登录凭证有效", &now
	}
	_ = s.credentialStatus.SaveCredentialResult(run.OwnerID, run.DouyinUID, result)
}
