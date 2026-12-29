package httpapi

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"sync"
	"testing"
)

type testContextKey struct{}

func TestInvokeContextBindingAndRequest(t *testing.T) {
	ctx := context.WithValue(context.Background(), testContextKey{}, "ctx-value")
	fn := func(ctx context.Context, scope testScope, req *testRequestDTO) (*testResponse, error) {
		if got := ctx.Value(testContextKey{}); got != "ctx-value" {
			return nil, fmt.Errorf("context value = %v", got)
		}
		return &testResponse{
			Value: fmt.Sprintf("%d/%s/%s", req.ID, req.Name, scope.Name),
		}, nil
	}
	h := mustCompile(t, fn, Options{
		Bindings: []Binding{{
			Type: reflect.TypeOf(testScope{}),
			Resolve: func(ctx context.Context, req Request) (any, error) {
				if got := ctx.Value(testContextKey{}); got != "ctx-value" {
					return nil, fmt.Errorf("binding context value = %v", got)
				}
				return testScope{Name: "scope"}, nil
			},
		}},
	})

	req := &testRequest{
		ctx:   ctx,
		path:  map[string]string{"id": "42"},
		query: map[string]string{"name": "from-query"},
		body:  []byte(`{"id":99,"name":"from-body"}`),
	}
	result, err := h.Invoke(req)
	if err != nil {
		t.Fatalf("Invoke() error = %v", err)
	}
	resp, ok := result.(*testResponse)
	if !ok {
		t.Fatalf("result type = %T", result)
	}
	if resp.Value != "42/from-query/scope" {
		t.Fatalf("response = %q", resp.Value)
	}
	if req.bodyCalls != 1 {
		t.Fatalf("Body() calls = %d, want 1", req.bodyCalls)
	}
}

func TestScalarBindingPrecedenceAndErrors(t *testing.T) {
	fn := func(ctx context.Context, id testID, sessionID testSessionID) (string, error) {
		return fmt.Sprintf("%d/%s", id, sessionID), nil
	}
	h := mustCompile(t, fn, Options{})

	t.Run("path then query then body", func(t *testing.T) {
		req := &testRequest{
			path:  map[string]string{"id": "1"},
			query: map[string]string{"id": "2", "sessionId": "query-session"},
			body:  []byte(`{"id":3,"sessionId":"body-session"}`),
		}
		result, err := h.Invoke(req)
		if err != nil {
			t.Fatalf("Invoke() error = %v", err)
		}
		if result != "1/query-session" {
			t.Fatalf("result = %v", result)
		}
		if req.bodyCalls != 0 {
			t.Fatalf("Body() calls = %d, want 0", req.bodyCalls)
		}
	})

	t.Run("body fallback", func(t *testing.T) {
		req := &testRequest{
			body: []byte(`{"id":5,"sessionId":"body-session"}`),
		}
		result, err := h.Invoke(req)
		if err != nil {
			t.Fatalf("Invoke() error = %v", err)
		}
		if result != "5/body-session" {
			t.Fatalf("result = %v", result)
		}
		if req.bodyCalls != 1 {
			t.Fatalf("Body() calls = %d, want 1", req.bodyCalls)
		}
	})

	t.Run("missing scalar", func(t *testing.T) {
		req := &testRequest{body: []byte(`{"sessionId":"s"}`)}
		_, err := h.Invoke(req)
		bindErr := mustBindError(t, err)
		if bindErr.Field != "id" {
			t.Fatalf("BindError.Field = %q", bindErr.Field)
		}
	})

	t.Run("invalid scalar", func(t *testing.T) {
		req := &testRequest{path: map[string]string{"id": "abc"}}
		_, err := h.Invoke(req)
		bindErr := mustBindError(t, err)
		if bindErr.Field != "id" {
			t.Fatalf("BindError.Field = %q", bindErr.Field)
		}
	})

	t.Run("null scalar", func(t *testing.T) {
		req := &testRequest{body: []byte(`{"id":null,"sessionId":"s"}`)}
		_, err := h.Invoke(req)
		bindErr := mustBindError(t, err)
		if bindErr.Field != "id" {
			t.Fatalf("BindError.Field = %q", bindErr.Field)
		}
	})

	t.Run("malformed body", func(t *testing.T) {
		req := &testRequest{body: []byte(`{"id":`)}
		_, err := h.Invoke(req)
		mustBindError(t, err)
	})

	t.Run("empty query scalar", func(t *testing.T) {
		req := &testRequest{query: map[string]string{"id": "", "sessionId": "s"}}
		_, err := h.Invoke(req)
		bindErr := mustBindError(t, err)
		if bindErr.Field != "id" {
			t.Fatalf("BindError.Field = %q", bindErr.Field)
		}
	})
}

func TestLegacyScalarBinding(t *testing.T) {
	fn := func(id legacyID) (legacyID, error) { return id, nil }
	h := mustCompile(t, fn, Options{
		ScalarBindings: []ScalarBinding{{
			Type:  reflect.TypeOf(legacyID(0)),
			Field: "id",
		}},
	})
	req := &testRequest{path: map[string]string{"id": "11"}}
	result, err := h.Invoke(req)
	if err != nil {
		t.Fatalf("Invoke() error = %v", err)
	}
	if got, ok := result.(legacyID); !ok || got != legacyID(11) {
		t.Fatalf("result = %#v", result)
	}
}

func TestScalarAndRequestTogether(t *testing.T) {
	fn := func(id testID, req *testRequestDTO) (string, error) {
		limit := 0
		if req.Limit != nil {
			limit = *req.Limit
		}
		return fmt.Sprintf(
			"%d|%d|%s|%.1f|%t|%s|%s|%d",
			id, req.ID, req.Name, req.Score, req.Active,
			req.SessionID, req.Items[0], limit,
		), nil
	}
	h := mustCompile(t, fn, Options{})
	req := &testRequest{
		path: map[string]string{"id": "8"},
		query: map[string]string{
			"name":      "from-query",
			"sessionId": "query-session",
			"limit":     "7",
		},
		body: []byte(`{"id":99,"name":"from-body","score":1.5,"active":true,"sessionId":"body-session","limit":4,"items":["a","b"]}`),
	}
	result, err := h.Invoke(req)
	if err != nil {
		t.Fatalf("Invoke() error = %v", err)
	}
	const want = "8|8|from-query|1.5|true|query-session|a|7"
	if result != want {
		t.Fatalf("result = %q, want %q", result, want)
	}
	if req.bodyCalls != 1 {
		t.Fatalf("Body() calls = %d, want 1", req.bodyCalls)
	}
}

func TestRequestStructParsing(t *testing.T) {
	fn := func(req *testRequestDTO) (*testRequestDTO, error) { return req, nil }
	h := mustCompile(t, fn, Options{})

	dtoLimit := func(req *testRequestDTO) int {
		if req.Limit == nil {
			return -1
		}
		return *req.Limit
	}

	t.Run("body only", func(t *testing.T) {
		req := &testRequest{
			body: []byte(`{"id":3,"name":"n","score":1.5,"active":true,"sessionId":"s","limit":4,"items":["a","b"]}`),
		}
		result, err := h.Invoke(req)
		if err != nil {
			t.Fatalf("Invoke() error = %v", err)
		}
		got := result.(*testRequestDTO)
		if got.ID != 3 || got.Name != "n" || got.Score != 1.5 || !got.Active {
			t.Fatalf("request = %+v", got)
		}
		if got.SessionID != testSessionID("s") || dtoLimit(got) != 4 {
			t.Fatalf("request session/limit = %+v", got)
		}
		if len(got.Items) != 2 || got.Items[0] != "a" || got.SessionID != "s" {
			t.Fatalf("request items = %+v", got.Items)
		}
	})

	t.Run("path and query override body", func(t *testing.T) {
		req := &testRequest{
			path: map[string]string{"id": "7", "name": "path-name"},
			query: map[string]string{
				"name":      "query-name",
				"score":     "3.5",
				"active":    "true",
				"sessionId": "query-session",
				"limit":     "9",
				"skip":      "skip-value",
				"private":   "private-value",
			},
			body: []byte(`{"id":1,"name":"body","score":2.5,"active":false,"sessionId":"body-session","limit":1,"skip":"body-skip"}`),
		}
		result, err := h.Invoke(req)
		if err != nil {
			t.Fatalf("Invoke() error = %v", err)
		}
		got := result.(*testRequestDTO)
		if got.ID != 7 || got.Name != "path-name" {
			t.Fatalf("path fields = %+v", got)
		}
		if got.Score != 3.5 || !got.Active || got.SessionID != testSessionID("query-session") {
			t.Fatalf("body/query fields = %+v", got)
		}
		if dtoLimit(got) != 9 {
			t.Fatalf("limit = %d", dtoLimit(got))
		}
		if got.Skip != "" || got.private != "" {
			t.Fatalf("ignored fields = %+v", got)
		}
	})

	t.Run("empty body with path and query", func(t *testing.T) {
		req := &testRequest{
			path:  map[string]string{"id": "4"},
			query: map[string]string{"name": "q"},
		}
		result, err := h.Invoke(req)
		if err != nil {
			t.Fatalf("Invoke() error = %v", err)
		}
		got := result.(*testRequestDTO)
		if got.ID != 4 || got.Name != "q" {
			t.Fatalf("request = %+v", got)
		}
		if req.bodyCalls != 1 {
			t.Fatalf("Body() calls = %d, want 1", req.bodyCalls)
		}
	})

	t.Run("invalid JSON body", func(t *testing.T) {
		req := &testRequest{body: []byte(`{"id":`)}
		_, err := h.Invoke(req)
		bindErr := mustBindError(t, err)
		if bindErr.Field != "body" {
			t.Fatalf("BindError.Field = %q", bindErr.Field)
		}
	})

	t.Run("unsupported query field type", func(t *testing.T) {
		req := &testRequest{query: map[string]string{"items": "a"}}
		_, err := h.Invoke(req)
		bindErr := mustBindError(t, err)
		if bindErr.Field != "items" {
			t.Fatalf("BindError.Field = %q", bindErr.Field)
		}
	})

	t.Run("empty query int", func(t *testing.T) {
		req := &testRequest{query: map[string]string{"id": ""}}
		_, err := h.Invoke(req)
		bindErr := mustBindError(t, err)
		if bindErr.Field != "id" {
			t.Fatalf("BindError.Field = %q", bindErr.Field)
		}
	})
}

func TestRequestStructByValue(t *testing.T) {
	fn := func(req testRequestDTO) (string, error) {
		return fmt.Sprintf("%d/%s", req.ID, req.Name), nil
	}
	h := mustCompile(t, fn, Options{})
	req := &testRequest{
		path: map[string]string{"id": "7"},
		body: []byte(`{"name":"from-body"}`),
	}
	result, err := h.Invoke(req)
	if err != nil {
		t.Fatalf("Invoke() error = %v", err)
	}
	if result != "7/from-body" {
		t.Fatalf("result = %v", result)
	}
}

func TestBodyReadError(t *testing.T) {
	boom := errors.New("boom")

	t.Run("request struct", func(t *testing.T) {
		fn := func(req *testRequestDTO) error { return nil }
		h := mustCompile(t, fn, Options{})
		req := &testRequest{bodyErr: boom}
		_, err := h.Invoke(req)
		bindErr := mustBindError(t, err)
		if bindErr.Field != "body" {
			t.Fatalf("BindError.Field = %q", bindErr.Field)
		}
		if !errors.Is(err, boom) {
			t.Fatalf("error chain does not contain body error: %v", err)
		}
	})

	t.Run("scalar body fallback", func(t *testing.T) {
		fn := func(id testID) error { return nil }
		h := mustCompile(t, fn, Options{})
		req := &testRequest{bodyErr: boom}
		_, err := h.Invoke(req)
		bindErr := mustBindError(t, err)
		if bindErr.Field != "body" {
			t.Fatalf("BindError.Field = %q", bindErr.Field)
		}
		if !errors.Is(err, boom) {
			t.Fatalf("error chain does not contain body error: %v", err)
		}
	})
}

func TestBindingErrors(t *testing.T) {
	boom := errors.New("boom")
	fn := func(scope testScope) (*testResponse, error) {
		return &testResponse{Value: scope.Name}, nil
	}

	t.Run("resolver error", func(t *testing.T) {
		h := mustCompile(t, fn, Options{Bindings: []Binding{{
			Type: reflect.TypeOf(testScope{}),
			Resolve: func(context.Context, Request) (any, error) {
				return nil, boom
			},
		}}})
		_, err := h.Invoke(&testRequest{})
		mustBindError(t, err)
		if !errors.Is(err, boom) {
			t.Fatalf("error chain does not contain resolver error: %v", err)
		}
	})

	t.Run("wrong resolver type", func(t *testing.T) {
		h := mustCompile(t, fn, Options{Bindings: []Binding{{
			Type: reflect.TypeOf(testScope{}),
			Resolve: func(context.Context, Request) (any, error) {
				return "wrong", nil
			},
		}}})
		_, err := h.Invoke(&testRequest{})
		mustBindError(t, err)
	})

	t.Run("nil resolver value", func(t *testing.T) {
		h := mustCompile(t, fn, Options{Bindings: []Binding{{
			Type: reflect.TypeOf(testScope{}),
			Resolve: func(context.Context, Request) (any, error) {
				return nil, nil
			},
		}}})
		_, err := h.Invoke(&testRequest{})
		mustBindError(t, err)
	})
}

func TestTransportContext(t *testing.T) {
	fn := func(tc *testTransport, id testID) (string, error) {
		if tc == nil {
			return "", errors.New("nil transport")
		}
		return tc.Value + ":" + strconv.FormatInt(int64(id), 10), nil
	}
	opts := Options{
		TransportContextType: reflect.TypeOf((*testTransport)(nil)),
	}
	h := mustCompile(t, fn, opts)

	t.Run("success", func(t *testing.T) {
		req := &testRequest{
			path:      map[string]string{"id": "5"},
			transport: &testTransport{Value: "tr"},
		}
		result, err := h.Invoke(req)
		if err != nil {
			t.Fatalf("Invoke() error = %v", err)
		}
		if result != "tr:5" {
			t.Fatalf("result = %v", result)
		}
	})

	t.Run("missing", func(t *testing.T) {
		req := &testRequest{path: map[string]string{"id": "5"}}
		_, err := h.Invoke(req)
		bindErr := mustBindError(t, err)
		if bindErr.Field != "transport context" {
			t.Fatalf("BindError.Field = %q", bindErr.Field)
		}
	})

	t.Run("wrong type", func(t *testing.T) {
		req := &testRequest{
			path:      map[string]string{"id": "5"},
			transport: "wrong",
		}
		_, err := h.Invoke(req)
		mustBindError(t, err)
	})
}

func TestInvokeReturnsAndErrors(t *testing.T) {
	t.Run("result only", func(t *testing.T) {
		fn := func() *testResponse { return &testResponse{Value: "ok"} }
		h := mustCompile(t, fn, Options{})
		result, err := h.Invoke(&testRequest{})
		if err != nil {
			t.Fatalf("Invoke() error = %v", err)
		}
		if got, ok := result.(*testResponse); !ok || got.Value != "ok" {
			t.Fatalf("result = %#v", result)
		}
	})

	t.Run("result and error", func(t *testing.T) {
		boom := errors.New("boom")
		fn := func() (*testResponse, error) {
			return &testResponse{Value: "ignored"}, boom
		}
		h := mustCompile(t, fn, Options{})
		result, err := h.Invoke(&testRequest{})
		if result != nil {
			t.Fatalf("result = %#v, want nil", result)
		}
		if !errors.Is(err, boom) {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("error only", func(t *testing.T) {
		boom := errors.New("boom")
		fn := func() error { return boom }
		h := mustCompile(t, fn, Options{})
		result, err := h.Invoke(&testRequest{})
		if result != nil {
			t.Fatalf("result = %#v, want nil", result)
		}
		if !errors.Is(err, boom) {
			t.Fatalf("error = %v", err)
		}
		if h.Info().HasResult {
			t.Fatal("Info().HasResult = true")
		}
	})

	t.Run("error only nil", func(t *testing.T) {
		fn := func() error { return nil }
		h := mustCompile(t, fn, Options{})
		result, err := h.Invoke(&testRequest{})
		if result != nil || err != nil {
			t.Fatalf("result/error = %v/%v", result, err)
		}
	})

	t.Run("no return values", func(t *testing.T) {
		fn := func() {}
		h := mustCompile(t, fn, Options{})
		result, err := h.Invoke(&testRequest{})
		if result != nil || err != nil {
			t.Fatalf("result/error = %v/%v", result, err)
		}
	})

	t.Run("typed nil result", func(t *testing.T) {
		fn := func() *testResponse { return nil }
		h := mustCompile(t, fn, Options{})
		result, err := h.Invoke(&testRequest{})
		if err != nil {
			t.Fatalf("Invoke() error = %v", err)
		}
		got, ok := result.(*testResponse)
		if !ok || got != nil {
			t.Fatalf("result = %#v", result)
		}
	})
}

func TestBodyReadOnce(t *testing.T) {
	t.Run("request struct", func(t *testing.T) {
		fn := func(req *testRequestDTO) error { return nil }
		h := mustCompile(t, fn, Options{})
		req := &testRequest{body: []byte(`{"name":"n"}`)}
		if _, err := h.Invoke(req); err != nil {
			t.Fatalf("Invoke() error = %v", err)
		}
		if req.bodyCalls != 1 {
			t.Fatalf("Body() calls = %d, want 1", req.bodyCalls)
		}
	})

	t.Run("scalar found in path does not read body", func(t *testing.T) {
		fn := func(id testID) error { return nil }
		h := mustCompile(t, fn, Options{})
		req := &testRequest{
			path: map[string]string{"id": "1"},
			body: []byte(`{"id":2}`),
		}
		if _, err := h.Invoke(req); err != nil {
			t.Fatalf("Invoke() error = %v", err)
		}
		if req.bodyCalls != 0 {
			t.Fatalf("Body() calls = %d, want 0", req.bodyCalls)
		}
	})
}

func TestConcurrentInvoke(t *testing.T) {
	fn := func(ctx context.Context, id testID, req *testRequestDTO) (string, error) {
		return fmt.Sprintf("%d:%s", id, req.Name), nil
	}
	h := mustCompile(t, fn, Options{})

	const workers = 32
	var wg sync.WaitGroup
	errCh := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			req := &testRequest{
				path: map[string]string{"id": strconv.Itoa(i)},
				body: []byte(fmt.Sprintf(`{"name":"n%d"}`, i)),
			}
			result, err := h.Invoke(req)
			if err != nil {
				errCh <- fmt.Errorf("worker %d: %w", i, err)
				return
			}
			want := fmt.Sprintf("%d:n%d", i, i)
			if result != want {
				errCh <- fmt.Errorf("worker %d: result = %v, want %s", i, result, want)
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Error(err)
	}
}
