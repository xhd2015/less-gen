package go2ts

import (
	"strings"
	"testing"
)

func TestGenerateContractScansHttpApiHandler(t *testing.T) {
	dir := writeFixtureModule(t, `package fixture

import "context"

type Bindable interface{ Bindable() }
type RequestTransparent interface{ RequestTransparent() }

type Mux struct{}
func (*Mux) HandleFunc(pattern string, h any) {}
func wrap(h any) any { return h }
func HttpApiHandler(fn any, opts ...any) any { return fn }

type Meta struct{}
func (*Meta) RequestTransparent() {}

type Req struct{ Name string }
func (*Req) Bindable() {}

type ID int64
func (ID) Bindable() {}

type Resp struct{ ID ID }

func handleItem(ctx context.Context, meta *Meta, id ID, req *Req) ([]Resp, error) {
	return nil, nil
}

func handleHealth(ctx context.Context) error { return nil }

const itemPattern = "GET /items/{id}"

func register(mux *Mux) {
	mux.HandleFunc(itemPattern, wrap(HttpApiHandler(handleItem)))
	mux.HandleFunc("GET /health", HttpApiHandler(handleHealth))
}
`)
	out, err := GenerateContract(Config{Dir: dir, Patterns: []string{"."}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"export interface Req",
		"export type ID = number;",
		"export interface Resp",
		`"GET /health": {`,
		"request: void;",
		"response: void;",
		`"GET /items/{id}": {`,
		"request: Req & { id: ID };",
		"response: Resp[];",
		"export interface ApiContract",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Meta") {
		t.Fatalf("RequestTransparent type leaked into output:\n%s", out)
	}
}

func TestGenerateContractRejectsUnclassifiedParameter(t *testing.T) {
	dir := writeFixtureModule(t, `package fixture

import "context"

type Bindable interface{ Bindable() }
type RequestTransparent interface{ RequestTransparent() }
type Mux struct{}
func (*Mux) HandleFunc(pattern string, h any) {}
func HttpApiHandler(fn any, opts ...any) any { return fn }

func handle(ctx context.Context, value int) error { return nil }

func register(mux *Mux) {
	mux.HandleFunc("GET /bad", HttpApiHandler(handle))
}
`)
	_, err := GenerateContract(Config{Dir: dir, Patterns: []string{"."}})
	if err == nil || !strings.Contains(err.Error(), "implements neither Bindable nor RequestTransparent") {
		t.Fatalf("err = %v", err)
	}
}

func TestGenerateContractRequiresHttpApiHandler(t *testing.T) {
	dir := writeFixtureModule(t, `package fixture

type Bindable interface{ Bindable() }
type RequestTransparent interface{ RequestTransparent() }
`)
	_, err := GenerateContract(Config{Dir: dir, Patterns: []string{"."}})
	if err == nil || !strings.Contains(err.Error(), `function "HttpApiHandler" not found`) {
		t.Fatalf("err = %v", err)
	}
}

func TestGenerateContractPascalCasesUnexportedTypes(t *testing.T) {
	dir := writeFixtureModule(t, `package fixture

import "context"

type Bindable interface{ Bindable() }
type RequestTransparent interface{ RequestTransparent() }
type Mux struct{}
func (*Mux) HandleFunc(pattern string, h any) {}
func HttpApiHandler(fn any, opts ...any) any { return fn }

type itemID int64
func (itemID) Bindable() {}

type itemRequest struct{ Name string }
func (*itemRequest) Bindable() {}

type itemResponse struct{ ID itemID }

func handleItem(ctx context.Context, id itemID, req *itemRequest) ([]itemResponse, error) {
	return nil, nil
}

func register(mux *Mux) {
	mux.HandleFunc("GET /items/{id}", HttpApiHandler(handleItem))
}
`)
	out, err := GenerateContract(Config{Dir: dir, Patterns: []string{"."}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"export interface ItemRequest",
		"export type ItemID = number;",
		"export interface ItemResponse",
		"request: ItemRequest & { id: ItemID };",
		"response: ItemResponse[];",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "itemRequest") || strings.Contains(out, "itemResponse") || strings.Contains(out, "itemID") {
		t.Fatalf("lowercase generated type leaked:\n%s", out)
	}
}

func TestGenerateContractRejectsPascalNameCollision(t *testing.T) {
	dir := writeFixtureModule(t, `package fixture

import "context"

type Bindable interface{ Bindable() }
type RequestTransparent interface{ RequestTransparent() }
type Mux struct{}
func (*Mux) HandleFunc(pattern string, h any) {}
func HttpApiHandler(fn any, opts ...any) any { return fn }

type itemRequest struct{}
func (*itemRequest) Bindable() {}

type ItemRequest struct{}
type itemResponse struct {
	A itemRequest
	B ItemRequest
}

func handle(ctx context.Context, req *itemRequest) (*itemResponse, error) {
	return nil, nil
}

func register(mux *Mux) {
	mux.HandleFunc("GET /items", HttpApiHandler(handle))
}
`)
	_, err := GenerateContract(Config{Dir: dir, Patterns: []string{"."}})
	if err == nil || !strings.Contains(err.Error(), "TS type name collision") {
		t.Fatalf("err = %v", err)
	}
}
