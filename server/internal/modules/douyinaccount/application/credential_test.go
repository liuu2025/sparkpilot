package application

import (
	"errors"
	automationapp "sparkpilot/server/internal/modules/automation/application"
	automationdomain "sparkpilot/server/internal/modules/automation/domain"
	"testing"
	"time"
)

type credentialStatusRepository struct {
	status string
}

func (r credentialStatusRepository) StorageState(string, string) ([]byte, error) {
	return []byte(`{}`), nil
}

func (r credentialStatusRepository) CredentialStatus(string, string) (string, error) {
	return r.status, nil
}

func (credentialStatusRepository) AccountActive(string, string) (bool, error) {
	return true, nil
}

func (credentialStatusRepository) MarkCredentialChecking(string, string, time.Time) error {
	return nil
}

func (credentialStatusRepository) SaveCredentialResult(string, string, automationdomain.CredentialResult) error {
	return nil
}

func TestDefinitiveCredentialStateDoesNotStartAnotherBrowserCheck(t *testing.T) {
	tests := []struct {
		status string
		want   error
	}{
		{status: "invalid", want: ErrCredentialInvalid},
		{status: "mismatch", want: ErrCredentialMismatch},
		{status: "checking", want: ErrCredentialCheckActive},
	}
	for _, test := range tests {
		t.Run(test.status, func(t *testing.T) {
			factoryCalls := 0
			service := NewCredentialService(func() automationapp.Browser {
				factoryCalls++
				return nil
			}, nil, credentialStatusRepository{status: test.status}, nil)
			_, err := service.Start("owner", "douyin")
			if !errors.Is(err, test.want) {
				t.Fatalf("status=%s error=%v", test.status, err)
			}
			if factoryCalls != 0 {
				t.Fatalf("status=%s browser factory calls=%d", test.status, factoryCalls)
			}
		})
	}
}
