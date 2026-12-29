package go2ts

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFixtureModule(t *testing.T, source string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module elucfixture\n\ngo 1.20\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "model.go"), []byte(source), 0644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func generateFixture(t *testing.T, source string, roots ...string) string {
	t.Helper()
	dir := writeFixtureModule(t, source)
	out, err := Generate(Config{
		Dir:      dir,
		Patterns: []string{"."},
		Types:    roots,
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestGenerateTopicListNullability(t *testing.T) {
	out := generateFixture(t, `package fixture

type Session struct {
	ID int64 `+"`json:\"id\"`"+`
}

type Todo struct {
	Name string `+"`json:\"name\"`"+`
}

type Embedded struct {
	Extra string `+"`json:\"extra\"`"+`
}

type Topic struct {
	Sessions          []Session           `+"`json:\"sessions\"`"+`
	Todos             []Todo              `+"`json:\"todos\"`"+`
	ArchivedSessions  []Session           `+"`json:\"archivedSessions,omitempty\"`"+`
	Sources           []string            `+"`json:\"sources,omitempty\"`"+`
	Fold              map[string]int      `+"`json:\"fold,omitempty\"`"+`
	DoneTodoCount     *int                `+"`json:\"doneTodoCount,omitempty\"`"+`
	AttachedTodo      *Todo               `+"`json:\"attachedTodo,omitempty\"`"+`
	Owner             *Session            `+"`json:\"owner\"`"+`
	Title             string              `+"`json:\"title\"`"+`
	Count             int64               `+"`json:\"count,omitempty\"`"+`
	Skipped           string              `+"`json:\"-\"`"+`
	unexported        int
	Embedded
}
`, "Topic")

	checks := []string{
		"export interface Session {",
		"export interface Todo {",
		"export interface Topic {",
		"sessions: Session[] | null;",
		"todos: Todo[] | null;",
		"archivedSessions?: Session[];",
		"sources?: string[];",
		"fold?: Record<string, number>;",
		"doneTodoCount?: number;",
		"attachedTodo?: Todo;",
		"owner: Session | null;",
		"title: string;",
		"count?: number;",
		"extra: string;",
	}
	for _, want := range checks {
		if !strings.Contains(out, want) {
			t.Errorf("generated TS missing %q:\n%s", want, out)
		}
	}
	for _, unwanted := range []string{"Skipped", "unexported", "json:"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("generated TS unexpectedly contains %q:\n%s", unwanted, out)
		}
	}
}

func TestGenerateAliasesAndMappings(t *testing.T) {
	out := generateFixture(t, `package fixture

import (
	"encoding/json"
	"time"
)

type ID string
type IDs []ID

type Item struct {
	ID     ID               `+"`json:\"id\"`"+`
	IDs    IDs              `+"`json:\"ids\"`"+`
	OptIDs IDs              `+"`json:\"optIds,omitempty\"`"+`
	At     time.Time        `+"`json:\"at\"`"+`
	Raw    json.RawMessage  `+"`json:\"raw,omitempty\"`"+`
	Bytes  []byte           `+"`json:\"bytes\"`"+`
}
`, "Item")

	checks := []string{
		"export type ID = string;",
		"export type IDs = ID[];",
		"id: ID;",
		"ids: IDs | null;",
		"optIds?: IDs;",
		"at: string;",
		"raw?: any;",
		"bytes: string;",
	}
	for _, want := range checks {
		if !strings.Contains(out, want) {
			t.Errorf("generated TS missing %q:\n%s", want, out)
		}
	}
}

func TestGenerateMissingType(t *testing.T) {
	dir := writeFixtureModule(t, `package fixture
type Present struct{}
`)
	_, err := Generate(Config{Dir: dir, Patterns: []string{"."}, Types: []string{"Missing"}})
	if err == nil || !strings.Contains(err.Error(), `type "Missing" not found`) {
		t.Fatalf("expected missing type error, got %v", err)
	}
}

func TestGenerateFlattensUnexportedEmbeddedStruct(t *testing.T) {
	out := generateFixture(t, `package fixture

type inner struct {
	Visible string `+"`json:\"visible\"`"+`
	hidden  string
}

type Outer struct {
	inner
	Name string `+"`json:\"name\"`"+`
}
`, "Outer")
	for _, want := range []string{"visible: string;", "name: string;"} {
		if !strings.Contains(out, want) {
			t.Fatalf("generated TS missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "hidden") {
		t.Fatalf("unexported field leaked:\n%s", out)
	}
}
