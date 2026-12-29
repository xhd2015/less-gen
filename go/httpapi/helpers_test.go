package httpapi

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type testRequest struct {
	ctx       context.Context
	path      map[string]string
	query     map[string]string
	body      []byte
	bodyErr   error
	transport any
	bodyCalls int
}

func (r *testRequest) Context() context.Context {
	if r.ctx == nil {
		return context.Background()
	}
	return r.ctx
}

func (r *testRequest) PathParam(name string) (string, bool) {
	value, ok := r.path[name]
	return value, ok
}

func (r *testRequest) QueryParam(name string) (string, bool) {
	value, ok := r.query[name]
	return value, ok
}

func (r *testRequest) Body() ([]byte, error) {
	r.bodyCalls++
	return r.body, r.bodyErr
}

func (r *testRequest) Transport() any {
	return r.transport
}

type testID int64

func (testID) BindField() string { return "id" }

type testSessionID string

func (testSessionID) BindField() string { return "sessionId" }

type legacyID int64

type testScope struct {
	Name string
}

type testTransport struct {
	Value string
}

type testResponse struct {
	Value string `json:"value"`
}

type testRequestDTO struct {
	ID        int           `json:"id"`
	Name      string        `json:"name"`
	Score     float64       `json:"score"`
	Active    bool          `json:"active"`
	SessionID testSessionID `json:"sessionId"`
	Limit     *int          `json:"limit"`
	Skip      string        `json:"-"`
	Items     []string      `json:"items"`
	private   string
}

type structBound struct{}

func (structBound) BindField() string { return "x" }

func testScopeBinding() Binding {
	return Binding{
		Type: reflect.TypeOf(testScope{}),
		Resolve: func(context.Context, Request) (any, error) {
			return testScope{Name: "scope"}, nil
		},
	}
}

func mustCompile(t *testing.T, fn any, opts Options) *Handler {
	t.Helper()
	h, err := Compile(fn, opts)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	return h
}

func mustBindError(t *testing.T, err error) *BindError {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	var bindErr *BindError
	if !errors.As(err, &bindErr) {
		t.Fatalf("expected *BindError, got %T: %v", err, err)
	}
	return bindErr
}
