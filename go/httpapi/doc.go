// Package httpapi compiles typed Go handler functions and binds their
// arguments independent of any HTTP framework.
//
// # Handler shape
//
// A handler is a function with at most one result and an optional trailing
// error:
//
//	func(ctx context.Context, id types.ID, req *CreateRequest) (*CreateResponse, error)
//
// The first parameter may be context.Context, or the type configured as
// Options.TransportContextType (for example *gin.Context). Remaining parameters
// are classified by type:
//
//   - a type registered in Options.Bindings is injected from its resolver,
//     typically a session or request-scope value;
//   - a named scalar type implementing FieldBound (or registered in
//     Options.ScalarBindings) is bound from a path, query or JSON body field;
//   - one final struct or pointer-to-struct parameter is the request DTO.
//
// Binding precedence for both request struct fields and scalar parameters is
// path, then query, then JSON body. A BindError means the request itself could
// not be bound; adapters normally translate it to HTTP 400. Errors returned by
// the handler are passed through unchanged.
//
// # Adapter boundary
//
// Handler.Invoke never writes an HTTP response. A transport adapter implements
// Request and decides how to read/limit the body, how to expose path/query
// values, and how to translate results and errors into its application's wire
// format. Successful responses, error envelopes and response post-processing
// therefore stay with the application rather than in this package.
//
// Compile validates and caches the handler signature. The resulting Handler is
// immutable and safe for concurrent Invoke calls.
package httpapi
