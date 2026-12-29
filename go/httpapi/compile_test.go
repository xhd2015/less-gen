package httpapi

import (
	"context"
	"reflect"
	"testing"
)

func TestCompileSupportedSignatures(t *testing.T) {
	t.Run("context request response error", func(t *testing.T) {
		fn := func(ctx context.Context, req *testRequestDTO) (*testResponse, error) {
			return nil, nil
		}
		h := mustCompile(t, fn, Options{})
		info := h.Info()
		if info.RequestType != reflect.TypeOf((*testRequestDTO)(nil)) {
			t.Fatalf("RequestType = %v", info.RequestType)
		}
		if info.ResponseType != reflect.TypeOf((*testResponse)(nil)) {
			t.Fatalf("ResponseType = %v", info.ResponseType)
		}
		if !info.HasResult || !info.HasError {
			t.Fatalf("HasResult/HasError = %v/%v", info.HasResult, info.HasError)
		}
		if len(info.Bindings) != 0 || len(info.Scalars) != 0 {
			t.Fatalf("unexpected bindings/scalars: %v/%v", info.Bindings, info.Scalars)
		}
	})

	t.Run("no context request only error", func(t *testing.T) {
		fn := func(req *testRequestDTO) error { return nil }
		h := mustCompile(t, fn, Options{})
		info := h.Info()
		if info.RequestType != reflect.TypeOf((*testRequestDTO)(nil)) {
			t.Fatalf("RequestType = %v", info.RequestType)
		}
		if info.HasResult || !info.HasError || info.ResponseType != nil {
			t.Fatalf("result/error metadata = %v/%v/%v", info.HasResult, info.HasError, info.ResponseType)
		}
	})

	t.Run("multiple field bound scalars", func(t *testing.T) {
		fn := func(id testID, sessionID testSessionID) (*testResponse, error) {
			return nil, nil
		}
		h := mustCompile(t, fn, Options{})
		info := h.Info()
		if info.RequestType != nil {
			t.Fatalf("RequestType = %v", info.RequestType)
		}
		if len(info.Scalars) != 2 {
			t.Fatalf("Scalars = %v", info.Scalars)
		}
		if info.Scalars[0].Type != reflect.TypeOf(testID(0)) || info.Scalars[0].Field != "id" {
			t.Fatalf("Scalars[0] = %+v", info.Scalars[0])
		}
		if info.Scalars[1].Type != reflect.TypeOf(testSessionID("")) || info.Scalars[1].Field != "sessionId" {
			t.Fatalf("Scalars[1] = %+v", info.Scalars[1])
		}
	})

	t.Run("scalar and request", func(t *testing.T) {
		fn := func(id testID, req *testRequestDTO) (*testResponse, error) {
			return nil, nil
		}
		h := mustCompile(t, fn, Options{})
		info := h.Info()
		if info.RequestType != reflect.TypeOf((*testRequestDTO)(nil)) {
			t.Fatalf("RequestType = %v", info.RequestType)
		}
		if len(info.Scalars) != 1 {
			t.Fatalf("Scalars = %v", info.Scalars)
		}
	})

	t.Run("result without error", func(t *testing.T) {
		fn := func(ctx context.Context) *testResponse { return nil }
		h := mustCompile(t, fn, Options{})
		info := h.Info()
		if !info.HasResult || info.HasError {
			t.Fatalf("HasResult/HasError = %v/%v", info.HasResult, info.HasError)
		}
	})

	t.Run("no result no error", func(t *testing.T) {
		fn := func(ctx context.Context) {}
		h := mustCompile(t, fn, Options{})
		info := h.Info()
		if info.HasResult || info.HasError {
			t.Fatalf("HasResult/HasError = %v/%v", info.HasResult, info.HasError)
		}
	})

	t.Run("transport context first", func(t *testing.T) {
		fn := func(tc *testTransport, req *testRequestDTO) (*testResponse, error) {
			return nil, nil
		}
		h := mustCompile(t, fn, Options{
			TransportContextType: reflect.TypeOf((*testTransport)(nil)),
		})
		if h.Info().RequestType != reflect.TypeOf((*testRequestDTO)(nil)) {
			t.Fatalf("RequestType = %v", h.Info().RequestType)
		}
	})

	t.Run("binding scalar request", func(t *testing.T) {
		fn := func(ctx context.Context, scope testScope, id testID, req *testRequestDTO) (*testResponse, error) {
			return nil, nil
		}
		h := mustCompile(t, fn, Options{
			Bindings: []Binding{testScopeBinding()},
		})
		info := h.Info()
		if len(info.Bindings) != 1 || info.Bindings[0] != reflect.TypeOf(testScope{}) {
			t.Fatalf("Bindings = %v", info.Bindings)
		}
		if len(info.Scalars) != 1 || info.Scalars[0].Type != reflect.TypeOf(testID(0)) {
			t.Fatalf("Scalars = %v", info.Scalars)
		}
	})
}

func TestCompileRejectsInvalidSpecs(t *testing.T) {
	okResolve := func(context.Context, Request) (any, error) { return testScope{}, nil }
	cases := []struct {
		name string
		fn   any
		opts Options
	}{
		{name: "nil handler"},
		{name: "not a function", fn: 42},
		{name: "variadic", fn: func(ids ...testID) error { return nil }},
		{
			name: "multiple request structs",
			fn:   func(a *testRequestDTO, b *testRequestDTO) error { return nil },
		},
		{
			name: "request not last",
			fn:   func(req *testRequestDTO, id testID) error { return nil },
		},
		{
			name: "unsupported parameter",
			fn:   func(ctx context.Context, n int) error { return nil },
		},
		{
			name: "context not first",
			fn:   func(id testID, ctx context.Context) error { return nil },
		},
		{
			name: "basic binding",
			fn:   func(ctx context.Context) error { return nil },
			opts: Options{Bindings: []Binding{{
				Type:    reflect.TypeOf(int(0)),
				Resolve: okResolve,
			}}},
		},
		{
			name: "binding nil type",
			fn:   func(ctx context.Context) error { return nil },
			opts: Options{Bindings: []Binding{{Resolve: okResolve}}},
		},
		{
			name: "binding nil resolve",
			fn:   func(ctx context.Context) error { return nil },
			opts: Options{Bindings: []Binding{{Type: reflect.TypeOf(testScope{})}}},
		},
		{
			name: "duplicate binding type",
			fn:   func(ctx context.Context) error { return nil },
			opts: Options{Bindings: []Binding{
				testScopeBinding(),
				testScopeBinding(),
			}},
		},
		{
			name: "binding context.Context",
			fn:   func(ctx context.Context) error { return nil },
			opts: Options{Bindings: []Binding{{
				Type:    reflect.TypeOf((*context.Context)(nil)).Elem(),
				Resolve: okResolve,
			}}},
		},
		{
			name: "scalar basic type",
			fn:   func(ctx context.Context) error { return nil },
			opts: Options{ScalarBindings: []ScalarBinding{{
				Type:  reflect.TypeOf(int(0)),
				Field: "id",
			}}},
		},
		{
			name: "scalar pointer type",
			fn:   func(ctx context.Context) error { return nil },
			opts: Options{ScalarBindings: []ScalarBinding{{
				Type:  reflect.TypeOf((*testID)(nil)),
				Field: "id",
			}}},
		},
		{
			name: "scalar interface type",
			fn:   func(ctx context.Context) error { return nil },
			opts: Options{ScalarBindings: []ScalarBinding{{
				Type:  reflect.TypeOf((*FieldBound)(nil)).Elem(),
				Field: "id",
			}}},
		},
		{
			name: "scalar unsupported kind",
			fn:   func(ctx context.Context) error { return nil },
			opts: Options{ScalarBindings: []ScalarBinding{{
				Type:  reflect.TypeOf(structBound{}),
				Field: "x",
			}}},
		},
		{
			name: "scalar empty field",
			fn:   func(ctx context.Context) error { return nil },
			opts: Options{ScalarBindings: []ScalarBinding{{
				Type:  reflect.TypeOf(testID(0)),
				Field: "",
			}}},
		},
		{
			name: "duplicate scalar binding",
			fn:   func(ctx context.Context) error { return nil },
			opts: Options{ScalarBindings: []ScalarBinding{
				{Type: reflect.TypeOf(testID(0)), Field: "id"},
				{Type: reflect.TypeOf(testID(0)), Field: "otherId"},
			}},
		},
		{
			name: "scalar conflicts with binding",
			fn:   func(ctx context.Context) error { return nil },
			opts: Options{
				Bindings: []Binding{{
					Type:    reflect.TypeOf(testID(0)),
					Resolve: okResolve,
				}},
				ScalarBindings: []ScalarBinding{{
					Type:  reflect.TypeOf(testID(0)),
					Field: "id",
				}},
			},
		},
		{
			name: "duplicate scalar parameter",
			fn:   func(a testID, b testID) error { return nil },
		},
		{
			name: "duplicate binding parameter",
			fn:   func(a testScope, b testScope) error { return nil },
			opts: Options{Bindings: []Binding{testScopeBinding()}},
		},
		{
			name: "field bound unsupported kind",
			fn:   func(v structBound) error { return nil },
		},
		{
			name: "multiple results",
			fn:   func() (int, int) { return 0, 0 },
		},
		{
			name: "error before result",
			fn:   func() (error, *testResponse) { return nil, nil },
		},
		{
			name: "transport context basic type",
			fn:   func(ctx context.Context) error { return nil },
			opts: Options{TransportContextType: reflect.TypeOf(int(0))},
		},
		{
			name: "transport context context.Context",
			fn:   func(ctx context.Context) error { return nil },
			opts: Options{TransportContextType: reflect.TypeOf((*context.Context)(nil)).Elem()},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Compile(tc.fn, tc.opts); err == nil {
				t.Fatal("Compile() succeeded, want error")
			}
		})
	}
}

func TestMustCompilePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("MustCompile did not panic")
		}
	}()
	MustCompile(42, Options{})
}

func TestHandlerInfoReturnsCopies(t *testing.T) {
	fn := func(scope testScope, req *testRequestDTO) error { return nil }
	h := mustCompile(t, fn, Options{Bindings: []Binding{testScopeBinding()}})

	first := h.Info()
	if len(first.Bindings) != 1 || first.Bindings[0] != reflect.TypeOf(testScope{}) {
		t.Fatalf("Bindings = %v", first.Bindings)
	}
	first.Bindings[0] = reflect.TypeOf(testID(0))

	second := h.Info()
	if len(second.Bindings) != 1 || second.Bindings[0] != reflect.TypeOf(testScope{}) {
		t.Fatalf("Info() did not copy Bindings: %v", second.Bindings)
	}
}
