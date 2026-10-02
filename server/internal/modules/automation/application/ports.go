package application

import (
	"context"
	"errors"
	"sparkpilot/server/internal/modules/automation/domain"
	"sync"
)

var (
	ErrRowIdentityUnavailable = errors.New("rendered row conversation id is not verified")
	ErrSendUnknown            = errors.New("message send result is unknown")
	ErrConversationChanged    = errors.New("current conversation changed before send")
	ErrTargetUnpinned         = errors.New("target was unpinned before send")
)

type Browser interface {
	Open(context.Context, []byte, string) error
	WaitReady(context.Context) (domain.PageState, error)
	State(context.Context) (domain.PageState, error)
	InspectCredential(context.Context) (domain.CredentialObservation, error)
	LocateAndOpen(context.Context, string, int) error
	SendText(context.Context, string, string) error
	Screenshot(context.Context) ([]byte, error)
	Close()
}

type BrowserFactory func() Browser

// Coordinator serializes every automated chat browser session in this process.
type Coordinator struct{ mu sync.Mutex }

func NewCoordinator() *Coordinator { return &Coordinator{} }
func (c *Coordinator) Lock()       { c.mu.Lock() }
func (c *Coordinator) Unlock()     { c.mu.Unlock() }
