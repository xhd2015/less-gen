package httpapi

import "context"

// Request is the transport-neutral request surface needed by Handler.
//
// Body may be called more than once only if an implementation chooses to do
// so; Handler reads it at most once. Adapters own any body-size limit.
//
// Transport is an optional adapter-owned value, such as *gin.Context. It is
// only exposed to a handler when Options.TransportContextType is configured.
type Request interface {
	Context() context.Context
	PathParam(name string) (string, bool)
	QueryParam(name string) (string, bool)
	Body() ([]byte, error)
	Transport() any
}
