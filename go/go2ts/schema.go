package go2ts

// Kind identifies the shape a TypeSchema describes.
type Kind string

const (
	KindPrimitive Kind = "primitive"
	KindStruct    Kind = "struct"
	KindArray     Kind = "array"
	KindMap       Kind = "map"
	KindPointer   Kind = "pointer"
	KindInterface Kind = "interface"
	KindAlias     Kind = "alias"
	KindNamed     Kind = "named"
)

// TypeSchema is a language-neutral description of a Go type's JSON shape.
type TypeSchema struct {
	Kind       Kind
	Name       string
	Package    string
	Fields     []*Field
	Element    *TypeSchema
	Value      *TypeSchema
	Underlying *TypeSchema
	// Nilable means the Go value can be nil and encoding/json can emit null.
	Nilable   bool
	EnumCases []EnumCase
}

// Field is one struct field as it appears in JSON.
type Field struct {
	Name       string
	JSONName   string
	Type       *TypeSchema
	JSONTag    string
	OmitEmpty  bool
	IsOptional bool
	Nullable   bool
	Embedded   bool
	Tags       map[string]string
	Comment    string
}

// EnumCase is one constant value of an enum-like Go type.
type EnumCase struct {
	Name  string
	Value any
}

// Config controls one Go-to-TypeScript generation pass.
type Config struct {
	// Dir is the directory containing the go.mod used to load Go packages.
	Dir string
	// Patterns are go/packages patterns. Defaults to []string{"./..."}.
	Patterns []string
	// Types are the root Go type names to generate. A name may be
	// qualified as "package.Type" when the same name exists in several packages.
	Types []string
	// Output is used by GenerateFile. Generate returns the source instead.
	Output string
	// OutputDir is used by GenerateContractDir. When empty, the directory is
	// inferred from the highest shallowest package.json in the repository:
	// <package-dir>/src/api/generated.
	OutputDir string
	// Header replaces the default generated-file header.
	Header string
	// TypeMappings maps a Go type (for example "time.Time") to a raw
	// TypeScript type (for example "string").
	TypeMappings map[string]string
}

// DefaultTypeMappings translates common Go standard-library JSON types.
var DefaultTypeMappings = map[string]string{
	"time.Time":                "string",
	"time.Duration":            "number",
	"json.Number":              "number",
	"encoding/json.Number":     "number",
	"json.RawMessage":          "any",
	"encoding/json.RawMessage": "any",
}
