package httpapi

import (
	"context"
	"fmt"
	"reflect"
)

// Invoke binds req, calls the handler and returns its result and error.
//
// It never writes an HTTP response. A *BindError means request binding failed
// (adapters normally map it to 400); any other error came from the handler.
func (h *Handler) Invoke(req Request) (any, error) {
	if req == nil {
		return nil, &BindError{Field: "request", Err: fmt.Errorf("request is nil")}
	}
	ctx := req.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	body := &bodySource{req: req}
	args := make([]reflect.Value, len(h.plans))

	for i, p := range h.plans {
		switch p.kind {
		case paramContext:
			v, err := valueForType(ctx, p.typ)
			if err != nil {
				return nil, &BindError{Field: "context", Err: err}
			}
			args[i] = v
		case paramTransportContext:
			v, err := valueForType(req.Transport(), p.typ)
			if err != nil {
				return nil, &BindError{Field: "transport context", Err: err}
			}
			args[i] = v
		case paramBinding:
			value, err := p.binding.Resolve(ctx, req)
			if err != nil {
				return nil, &BindError{Field: p.typ.String(), Err: err}
			}
			v, err := valueForType(value, p.typ)
			if err != nil {
				return nil, &BindError{Field: p.typ.String(), Err: err}
			}
			args[i] = v
		case paramScalar:
			v, err := parseScalar(req, body, p.scalarField, p.typ)
			if err != nil {
				return nil, err
			}
			args[i] = v
		case paramRequest:
			var ptr reflect.Value
			if p.requestValue {
				ptr = reflect.New(p.typ)
			} else {
				ptr = reflect.New(p.typ.Elem())
			}
			if err := parseRequestStruct(req, body, ptr); err != nil {
				return nil, err
			}
			if p.requestValue {
				args[i] = ptr.Elem()
			} else {
				args[i] = ptr
			}
		default:
			return nil, fmt.Errorf("httpapi: unknown parameter plan kind %d", p.kind)
		}
	}

	out := h.fn.Call(args)
	if h.hasError && !isNilValue(out[h.errorIndex]) {
		err, ok := out[h.errorIndex].Interface().(error)
		if !ok {
			return nil, fmt.Errorf("httpapi: handler error value does not implement error: %s", out[h.errorIndex].Type())
		}
		return nil, err
	}
	if h.hasResult {
		return out[h.resultIndex].Interface(), nil
	}
	return nil, nil
}

// Info returns a copy of the compiled handler metadata.
func (h *Handler) Info() HandlerInfo {
	info := h.info
	info.Bindings = append([]reflect.Type(nil), h.info.Bindings...)
	info.Scalars = append([]ScalarInfo(nil), h.info.Scalars...)
	return info
}

func valueForType(value any, target reflect.Type) (reflect.Value, error) {
	if value == nil {
		return reflect.Value{}, fmt.Errorf("value is nil")
	}
	rv := reflect.ValueOf(value)
	if !rv.Type().AssignableTo(target) {
		return reflect.Value{}, fmt.Errorf("cannot use %s as %s", rv.Type(), target)
	}
	return rv, nil
}

func isNilValue(v reflect.Value) bool {
	if !v.IsValid() {
		return true
	}
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
		return v.IsNil()
	default:
		return false
	}
}
