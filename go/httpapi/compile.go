package httpapi

import (
	"context"
	"fmt"
	"reflect"
)

var (
	contextType    = reflect.TypeOf((*context.Context)(nil)).Elem()
	errorType      = reflect.TypeOf((*error)(nil)).Elem()
	fieldBoundType = reflect.TypeOf((*FieldBound)(nil)).Elem()
)

var basicTypes = map[reflect.Type]bool{
	reflect.TypeOf(false):         true,
	reflect.TypeOf(int(0)):        true,
	reflect.TypeOf(int8(0)):       true,
	reflect.TypeOf(int16(0)):      true,
	reflect.TypeOf(int32(0)):      true,
	reflect.TypeOf(int64(0)):      true,
	reflect.TypeOf(uint(0)):       true,
	reflect.TypeOf(uint8(0)):      true,
	reflect.TypeOf(uint16(0)):     true,
	reflect.TypeOf(uint32(0)):     true,
	reflect.TypeOf(uint64(0)):     true,
	reflect.TypeOf(uintptr(0)):    true,
	reflect.TypeOf(float32(0)):    true,
	reflect.TypeOf(float64(0)):    true,
	reflect.TypeOf(complex64(0)):  true,
	reflect.TypeOf(complex128(0)): true,
	reflect.TypeOf(""):            true,
}

func isBasicType(t reflect.Type) bool {
	return t != nil && basicTypes[t]
}

func isScalarKind(k reflect.Kind) bool {
	switch k {
	case reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64,
		reflect.String:
		return true
	}
	return false
}

type paramKind uint8

const (
	paramContext paramKind = iota
	paramTransportContext
	paramBinding
	paramScalar
	paramRequest
)

type paramPlan struct {
	kind         paramKind
	typ          reflect.Type
	binding      Binding
	scalarField  string
	requestValue bool
}

// Handler is a compiled handler. It is immutable after Compile and safe for
// concurrent Invoke calls.
type Handler struct {
	fn          reflect.Value
	plans       []paramPlan
	hasResult   bool
	hasError    bool
	resultIndex int
	errorIndex  int
	info        HandlerInfo
}

// Compile validates fn's signature and builds a Handler. It never calls fn.
func Compile(fn any, opts Options) (*Handler, error) {
	if fn == nil {
		return nil, fmt.Errorf("httpapi: handler is nil")
	}
	rv := reflect.ValueOf(fn)
	if rv.Kind() != reflect.Func {
		return nil, fmt.Errorf("httpapi: handler must be a func, got %T", fn)
	}
	ft := rv.Type()
	if ft.IsVariadic() {
		return nil, fmt.Errorf("httpapi: variadic handler %s is not supported", ft)
	}

	bindingByType := make(map[reflect.Type]Binding, len(opts.Bindings))
	for i, b := range opts.Bindings {
		if b.Type == nil {
			return nil, fmt.Errorf("httpapi: binding[%d]: type is nil", i)
		}
		if b.Resolve == nil {
			return nil, fmt.Errorf("httpapi: binding[%d] (%s): resolve is nil", i, b.Type)
		}
		if isBasicType(b.Type) {
			return nil, fmt.Errorf("httpapi: binding[%d]: %s is a basic type; use a named type", i, b.Type)
		}
		if b.Type == contextType {
			return nil, fmt.Errorf("httpapi: binding[%d]: context.Context is reserved for the first parameter", i)
		}
		if _, ok := bindingByType[b.Type]; ok {
			return nil, fmt.Errorf("httpapi: duplicate binding type %s", b.Type)
		}
		bindingByType[b.Type] = b
	}

	if opts.TransportContextType != nil {
		if opts.TransportContextType == contextType {
			return nil, fmt.Errorf("httpapi: transport context type cannot be context.Context")
		}
		if isBasicType(opts.TransportContextType) {
			return nil, fmt.Errorf("httpapi: transport context type %s is a basic type", opts.TransportContextType)
		}
	}

	scalarByType := make(map[reflect.Type]string, len(opts.ScalarBindings))
	for i, sb := range opts.ScalarBindings {
		if sb.Type == nil {
			return nil, fmt.Errorf("httpapi: scalar binding[%d]: type is nil", i)
		}
		if sb.Field == "" {
			return nil, fmt.Errorf("httpapi: scalar binding[%d] (%s): field is empty", i, sb.Type)
		}
		if isBasicType(sb.Type) {
			return nil, fmt.Errorf("httpapi: scalar binding[%d]: %s is a basic type; use a named type", i, sb.Type)
		}
		if sb.Type.Kind() == reflect.Ptr || sb.Type.Kind() == reflect.Interface {
			return nil, fmt.Errorf("httpapi: scalar binding[%d]: %s must be a concrete non-pointer type", i, sb.Type)
		}
		if !isScalarKind(sb.Type.Kind()) {
			return nil, fmt.Errorf("httpapi: scalar binding[%d]: unsupported scalar type %s", i, sb.Type)
		}
		if _, ok := bindingByType[sb.Type]; ok {
			return nil, fmt.Errorf("httpapi: type %s is both a binding and a scalar", sb.Type)
		}
		if _, ok := scalarByType[sb.Type]; ok {
			return nil, fmt.Errorf("httpapi: duplicate scalar binding type %s", sb.Type)
		}
		scalarByType[sb.Type] = sb.Field
	}

	plans := make([]paramPlan, 0, ft.NumIn())
	usedTypes := make(map[reflect.Type]bool, ft.NumIn())
	var usedBindings []reflect.Type
	var usedScalars []ScalarInfo
	var requestType reflect.Type
	requestIndex := -1

	for i := 0; i < ft.NumIn(); i++ {
		pt := ft.In(i)
		if i == 0 && pt == contextType {
			plans = append(plans, paramPlan{kind: paramContext, typ: pt})
			continue
		}
		if i == 0 && opts.TransportContextType != nil && pt == opts.TransportContextType {
			plans = append(plans, paramPlan{kind: paramTransportContext, typ: pt})
			continue
		}
		if b, ok := bindingByType[pt]; ok {
			if usedTypes[pt] {
				return nil, fmt.Errorf("httpapi: duplicate handler parameter type %s", pt)
			}
			usedTypes[pt] = true
			plans = append(plans, paramPlan{kind: paramBinding, typ: pt, binding: b})
			usedBindings = append(usedBindings, pt)
			continue
		}

		field, ok := scalarByType[pt]
		if !ok && pt.Kind() != reflect.Ptr && pt.Kind() != reflect.Interface && pt.Implements(fieldBoundType) {
			fb, isFieldBound := reflect.New(pt).Elem().Interface().(FieldBound)
			if !isFieldBound {
				return nil, fmt.Errorf("httpapi: %s implements FieldBound but could not be read", pt)
			}
			field = fb.BindField()
			if field == "" {
				return nil, fmt.Errorf("httpapi: %s.BindField returned an empty field", pt)
			}
			if !isScalarKind(pt.Kind()) {
				return nil, fmt.Errorf("httpapi: %s implements FieldBound with unsupported scalar type", pt)
			}
			scalarByType[pt] = field
			ok = true
		}
		if ok {
			if pt.Kind() == reflect.Ptr || pt.Kind() == reflect.Interface {
				return nil, fmt.Errorf("httpapi: scalar parameter %s must be a concrete non-pointer type", pt)
			}
			if !isScalarKind(pt.Kind()) {
				return nil, fmt.Errorf("httpapi: unsupported scalar parameter type %s", pt)
			}
			if usedTypes[pt] {
				return nil, fmt.Errorf("httpapi: duplicate handler parameter type %s", pt)
			}
			usedTypes[pt] = true
			plans = append(plans, paramPlan{kind: paramScalar, typ: pt, scalarField: field})
			usedScalars = append(usedScalars, ScalarInfo{Type: pt, Field: field})
			continue
		}

		isPointerRequest := pt.Kind() == reflect.Ptr && pt.Elem().Kind() == reflect.Struct
		isValueRequest := pt.Kind() == reflect.Struct
		if isPointerRequest || isValueRequest {
			if requestIndex >= 0 {
				return nil, fmt.Errorf("httpapi: multiple request struct parameters: %s and %s", requestType, pt)
			}
			requestIndex = i
			requestType = pt
			plans = append(plans, paramPlan{
				kind:         paramRequest,
				typ:          pt,
				requestValue: isValueRequest,
			})
			continue
		}

		return nil, fmt.Errorf("httpapi: parameter %d (%s) of %s is not supported; register it with Options.Bindings/ScalarBindings, implement FieldBound, or use one pointer-to-struct request", i, pt, ft)
	}

	if requestIndex >= 0 && requestIndex != ft.NumIn()-1 {
		return nil, fmt.Errorf("httpapi: request struct parameter must be last, got %s at index %d", requestType, requestIndex)
	}

	hasResult := false
	hasError := false
	resultIndex := -1
	errorIndex := -1
	var resultType reflect.Type
	numResult := ft.NumOut()
	if numResult > 0 && ft.Out(numResult-1).Implements(errorType) {
		hasError = true
		errorIndex = numResult - 1
		numResult--
	}
	if numResult > 1 {
		return nil, fmt.Errorf("httpapi: handler must return at most one result and an optional error, got %s", ft)
	}
	if numResult == 1 {
		hasResult = true
		resultIndex = 0
		resultType = ft.Out(0)
	}

	info := HandlerInfo{
		RequestType:  requestType,
		ResponseType: resultType,
		Bindings:     append([]reflect.Type(nil), usedBindings...),
		Scalars:      append([]ScalarInfo(nil), usedScalars...),
		HasResult:    hasResult,
		HasError:     hasError,
	}

	return &Handler{
		fn:          rv,
		plans:       plans,
		hasResult:   hasResult,
		hasError:    hasError,
		resultIndex: resultIndex,
		errorIndex:  errorIndex,
		info:        info,
	}, nil
}

// MustCompile is Compile with panic on an invalid handler.
func MustCompile(fn any, opts Options) *Handler {
	h, err := Compile(fn, opts)
	if err != nil {
		panic(err)
	}
	return h
}
