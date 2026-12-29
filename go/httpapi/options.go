package httpapi

import (
	"context"
	"reflect"
)

// Binding injects a value by its exact Go type.
//
// Binding types must be named types; basic types such as int and string are
// rejected so that two different values cannot be confused by type.
type Binding struct {
	Type    reflect.Type
	Resolve func(ctx context.Context, req Request) (any, error)
}

// ScalarBinding binds a named scalar type from the path, query or JSON body
// field named by Field.
//
// ScalarBinding exists for existing types that cannot easily implement
// FieldBound. New types should implement FieldBound instead.
type ScalarBinding struct {
	Type  reflect.Type
	Field string
}

// FieldBound is implemented by a named scalar type to declare the request
// field it is bound from:
//
//	type ID int64
//	func (ID) BindField() string { return "id" }
type FieldBound interface {
	BindField() string
}

// Options configures Compile.
type Options struct {
	// Bindings injects values by exact Go type, typically session/request
	// context values such as types.UserID or *server.Scope.
	Bindings []Binding

	// ScalarBindings is an optional compatibility path for named scalar types
	// that do not implement FieldBound.
	ScalarBindings []ScalarBinding

	// TransportContextType optionally allows a handler's first parameter to be
	// an adapter-specific context, such as *gin.Context. The value comes from
	// Request.Transport().
	TransportContextType reflect.Type
}
