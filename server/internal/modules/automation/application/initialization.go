package application

type InitializationError struct {
	Code      string
	Message   string
	Retryable bool
	Details   map[string]any
}

func (e *InitializationError) Error() string { return e.Message }

type InitializationDiagnosticsProvider interface {
	InitializationDiagnostics() map[string]any
}
