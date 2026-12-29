package httpapi

// Bindable marks a handler parameter type that is visible in the generated
// client request contract (a request DTO or a visible scalar input).
type Bindable interface {
	Bindable()
}

// RequestTransparent marks a handler parameter type that is server-side only
// and must not appear in the generated client request contract.
type RequestTransparent interface {
	RequestTransparent()
}
