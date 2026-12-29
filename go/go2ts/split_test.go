package go2ts

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerateContractFilesSplitsByAPIPath(t *testing.T) {
	dir := writeFixtureModule(t, `package fixture

import "context"

type Bindable interface{ Bindable() }
type RequestTransparent interface{ RequestTransparent() }
type Mux struct{}
func (*Mux) HandleFunc(pattern string, h any) {}
func HttpApiHandler(fn any, opts ...any) any { return fn }

type Req struct{ Name string }
func (*Req) Bindable() {}

type ID int64
func (ID) Bindable() {}

type Resp struct{ ID ID }

func handleItem(ctx context.Context, id ID, req *Req) ([]Resp, error) { return nil, nil }
func handleHealth(ctx context.Context) error { return nil }

func register(mux *Mux) {
	mux.HandleFunc("GET /health", HttpApiHandler(handleHealth))
	mux.HandleFunc("GET /items/{id}", HttpApiHandler(handleItem))
}
`)
	files, err := GenerateContractFiles(Config{Dir: dir, Patterns: []string{"."}})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"apiContract.ts", "health.ts", "items/$id.ts"} {
		if _, ok := files[name]; !ok {
			t.Fatalf("missing generated file %q; got %v", name, mapKeys(files))
		}
	}
	if strings.Contains(strings.Join(mapValues(files), "\n"), "shared/types.ts") {
		t.Fatalf("unexpected shared import")
	}
	item := files["items/$id.ts"]
	for _, want := range []string{
		"export interface Req",
		"export type ID = number;",
		"export interface Resp",
		"export type GetRequest = Req & { id: ID };",
		"export type GetResponse = Resp[];",
	} {
		if !strings.Contains(item, want) {
			t.Fatalf("items file missing %q:\n%s", want, item)
		}
	}
	contract := files["apiContract.ts"]
	for _, want := range []string{
		`import type * as RouteItemsId from "./items/$id";`,
		`"GET /items/{id}": {`,
		"request: RouteItemsId.GetRequest;",
		"response: RouteItemsId.GetResponse;",
		"export type ApiResponse<R extends ApiRoute> = ApiContract[R][\"response\"];",
	} {
		if !strings.Contains(contract, want) {
			t.Fatalf("apiContract.ts missing %q:\n%s", want, contract)
		}
	}
}

func TestGenerateContractFilesSharesTypesAcrossPaths(t *testing.T) {
	dir := writeFixtureModule(t, `package fixture

import "context"

type Bindable interface{ Bindable() }
type RequestTransparent interface{ RequestTransparent() }
type Mux struct{}
func (*Mux) HandleFunc(pattern string, h any) {}
func HttpApiHandler(fn any, opts ...any) any { return fn }

type Shared struct{ Name string }
type AResponse struct{ Shared Shared }
type BResponse struct{ Shared Shared }

func handleA(ctx context.Context) (*AResponse, error) { return nil, nil }
func handleB(ctx context.Context) (*BResponse, error) { return nil, nil }

func register(mux *Mux) {
	mux.HandleFunc("GET /api/a", HttpApiHandler(handleA))
	mux.HandleFunc("GET /api/b", HttpApiHandler(handleB))
}
`)
	files, err := GenerateContractFiles(Config{Dir: dir, Patterns: []string{"."}})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"apiContract.ts", "shared/types.ts", "a.ts", "b.ts"} {
		if _, ok := files[name]; !ok {
			t.Fatalf("missing generated file %q; got %v", name, mapKeys(files))
		}
	}
	if !strings.Contains(files["shared/types.ts"], "export interface Shared") {
		t.Fatalf("shared/types.ts missing Shared:\n%s", files["shared/types.ts"])
	}
	for _, name := range []string{"a.ts", "b.ts"} {
		if !strings.Contains(files[name], `import type { Shared } from "./shared/types";`) {
			t.Fatalf("%s missing shared import:\n%s", name, files[name])
		}
	}
	contract := files["apiContract.ts"]
	for _, want := range []string{
		`import type * as RouteA from "./a";`,
		`import type * as RouteB from "./b";`,
		`"GET /api/a": {`,
		`"GET /api/b": {`,
	} {
		if !strings.Contains(contract, want) {
			t.Fatalf("apiContract.ts missing %q:\n%s", want, contract)
		}
	}
}

func TestResolveDefaultOutDirUsesShallowestPackageJSON(t *testing.T) {
	repo := t.TempDir()
	mustMkdir(t, filepath.Join(repo, ".git"))
	app := filepath.Join(repo, "app")
	mustMkdir(t, app)
	writeTestFile(t, filepath.Join(app, "package.json"), "{}")
	writeTestFile(t, filepath.Join(repo, "server", "voiceworker", "package.json"), "{}")
	writeTestFile(t, filepath.Join(repo, "node_modules", "dep", "package.json"), "{}")
	got, err := ResolveDefaultOutDir(repo)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(app, "src", "api", "generated")
	if got != want {
		t.Fatalf("ResolveDefaultOutDir = %q, want %q", got, want)
	}
}

func TestWriteContractFilesCleansGeneratedAndPreservesHandwritten(t *testing.T) {
	out := t.TempDir()
	writeTestFile(t, filepath.Join(out, "old.ts"), generatedHeader("")+"export type Old = string;\n")
	writeTestFile(t, filepath.Join(out, "keep.ts"), "export type Keep = string;\n")
	err := writeContractFiles(out, map[string]string{
		"apiContract.ts": generatedHeader("") + "export interface ApiContract {}\n",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "old.ts")); !os.IsNotExist(err) {
		t.Fatalf("old generated file was not removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "keep.ts")); err != nil {
		t.Fatalf("handwritten file was removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "apiContract.ts")); err != nil {
		t.Fatalf("new generated file missing: %v", err)
	}
}

func mapKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	return keys
}

func mapValues(m map[string]string) []string {
	values := make([]string, 0, len(m))
	for _, value := range m {
		values = append(values, value)
	}
	return values
}

func mustMkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
}

func writeTestFile(t *testing.T, name, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}
