package httpapi

import "reflect"

// ScalarInfo describes a scalar handler parameter and its request field.
type ScalarInfo struct {
	Type  reflect.Type
	Field string
}

// HandlerInfo describes a compiled handler for generators and diagnostics.
type HandlerInfo struct {
	RequestType  reflect.Type
	ResponseType reflect.Type
	Bindings     []reflect.Type
	Scalars      []ScalarInfo
	HasResult    bool
	HasError     bool
}
