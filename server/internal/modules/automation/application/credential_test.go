package application

import (
	"context"
	"sparkpilot/server/internal/modules/automation/domain"
	"testing"
	"time"
)

type credentialBrowser struct {
	observation domain.CredentialObservation
}

func (b *credentialBrowser) Open(context.Context, []byte, string) error { return nil }
func (b *credentialBrowser) WaitReady(context.Context) (domain.PageState, error) {
	return domain.PageState{}, nil
}
func (b *credentialBrowser) State(context.Context) (domain.PageState, error) {
	return domain.PageState{}, nil
}
func (b *credentialBrowser) InspectCredential(context.Context) (domain.CredentialObservation, error) {
	return b.observation, nil
}
func (b *credentialBrowser) LocateAndOpen(context.Context, string, int) error { return nil }
func (b *credentialBrowser) SendText(context.Context, string, string) error   { return nil }
func (b *credentialBrowser) Screenshot(context.Context) ([]byte, error)       { return nil, nil }
func (b *credentialBrowser) Close()                                           {}

func TestCredentialClassification(t *testing.T) {
	tests := []struct {
		name        string
		observation domain.CredentialObservation
		expectedUID string
		want        string
		timeout     time.Duration
	}{
		{name: "valid", observation: domain.CredentialObservation{UID: "uid", SDKReady: true}, expectedUID: "uid", want: "valid", timeout: 50 * time.Millisecond},
		{name: "mismatch", observation: domain.CredentialObservation{UID: "other", SDKReady: true}, expectedUID: "uid", want: "mismatch", timeout: 50 * time.Millisecond},
		{name: "invalid", observation: domain.CredentialObservation{LoginPanelVisible: true}, expectedUID: "uid", want: "invalid", timeout: 50 * time.Millisecond},
		{name: "unknown", observation: domain.CredentialObservation{SkeletonVisible: true}, expectedUID: "uid", want: "unknown", timeout: 8 * time.Millisecond},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			browser := &credentialBrowser{observation: test.observation}
			result := inspectCredentialWithTiming(context.Background(), browser, test.expectedUID, time.Millisecond, test.timeout)
			if result.Status != test.want {
				t.Fatalf("status=%s want=%s", result.Status, test.want)
			}
		})
	}
}
