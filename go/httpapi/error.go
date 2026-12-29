package httpapi

import "fmt"

// BindError reports a request value that could not be bound to a handler
// argument. Adapters normally translate a BindError to HTTP 400.
type BindError struct {
	Field string
	Err   error
}

func (e *BindError) Error() string {
	if e.Field == "" {
		return e.Err.Error()
	}
	return fmt.Sprintf("bind %s: %v", e.Field, e.Err)
}

func (e *BindError) Unwrap() error {
	return e.Err
}
