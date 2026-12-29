package go2ts

import (
	"fmt"
	"go/types"
	"reflect"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/xhd2015/less-gen/go/load"
)

type builder struct {
	cfg           Config
	loaded        *load.Packages
	defs          map[string]*namedDef
	tsNames       map[string]string
	tsOwners      map[string]string
	reservedNames map[string]bool
	nameErr       error
}

type namedDef struct {
	schema *TypeSchema
}

func newBuilder(cfg Config, loaded *load.Packages) *builder {
	return &builder{
		cfg:           cfg,
		loaded:        loaded,
		defs:          make(map[string]*namedDef),
		tsNames:       make(map[string]string),
		tsOwners:      make(map[string]string),
		reservedNames: make(map[string]bool),
	}
}

func (b *builder) findType(name string) (types.Type, error) {
	pkgName := ""
	typeName := name
	if i := strings.LastIndex(name, "."); i >= 0 {
		pkgName = name[:i]
		typeName = name[i+1:]
	}
	if typeName == "" {
		return nil, fmt.Errorf("invalid type name: %s", name)
	}

	var found []types.Type
	var where []string
	for _, pkg := range b.loaded.Packages {
		if pkg.Types == nil {
			continue
		}
		if pkgName != "" && pkg.Name != pkgName && pkg.PkgPath != pkgName {
			continue
		}
		obj := pkg.Types.Scope().Lookup(typeName)
		if obj == nil {
			continue
		}
		tn, ok := obj.(*types.TypeName)
		if !ok {
			continue
		}
		found = append(found, tn.Type())
		where = append(where, pkg.PkgPath)
	}
	if len(found) == 0 {
		return nil, fmt.Errorf("go2ts: type %q not found in loaded packages", name)
	}
	if len(found) > 1 {
		return nil, fmt.Errorf("go2ts: type %q found in multiple packages: %s; qualify it as package.Type", name, strings.Join(where, ", "))
	}
	return found[0], nil
}

func pkgPathOf(obj *types.TypeName) string {
	if obj == nil || obj.Pkg() == nil {
		return ""
	}
	return obj.Pkg().Path()
}

func (b *builder) mappingForNamed(named *types.Named) string {
	return b.mappingForTypeName(named.Obj())
}

func (b *builder) mappingForTypeName(obj *types.TypeName) string {
	if obj == nil {
		return ""
	}
	keys := []string{}
	if p := obj.Pkg(); p != nil {
		keys = append(keys, p.Path()+"."+obj.Name())
		if p.Name() != "" {
			keys = append(keys, p.Name()+"."+obj.Name())
		}
	}
	keys = append(keys, obj.Name())
	for _, key := range keys {
		if v, ok := b.cfg.TypeMappings[key]; ok && v != "" {
			return v
		}
	}
	for _, key := range keys {
		if v, ok := DefaultTypeMappings[key]; ok && v != "" {
			return v
		}
	}
	return ""
}

func isNilableType(t types.Type) bool {
	switch t.Underlying().(type) {
	case *types.Pointer, *types.Slice, *types.Map, *types.Interface:
		return true
	}
	return false
}

func (b *builder) namedKey(named *types.Named) string {
	obj := named.Obj()
	pkg := ""
	if obj.Pkg() != nil {
		pkg = obj.Pkg().Path()
	}
	return pkg + "." + obj.Name()
}

func tsTypeName(name string) string {
	if name == "" {
		return name
	}
	r, size := utf8.DecodeRuneInString(name)
	return string(unicode.ToUpper(r)) + name[size:]
}

func (b *builder) reserveTypeNames(names ...string) {
	for _, name := range names {
		b.reservedNames[name] = true
	}
}

func (b *builder) setNameErr(err error) {
	if b.nameErr == nil {
		b.nameErr = err
	}
}

func (b *builder) tsName(named *types.Named) string {
	key := b.namedKey(named)
	if existing, ok := b.tsNames[key]; ok {
		return existing
	}
	name := tsTypeName(named.Obj().Name())
	if b.reservedNames[name] {
		b.setNameErr(fmt.Errorf("go2ts: TS type name %q collides with reserved generated name (Go type %s)", name, key))
	} else if owner, exists := b.tsOwners[name]; exists && owner != key {
		b.setNameErr(fmt.Errorf("go2ts: TS type name collision: %q is used by %s and %s", name, owner, key))
	} else {
		b.tsOwners[name] = key
	}
	b.tsNames[key] = name
	return name
}

func (b *builder) ensureNamed(named *types.Named) *TypeSchema {
	b.tsName(named)
	key := b.namedKey(named)
	if def, ok := b.defs[key]; ok {
		if def.schema != nil {
			return def.schema
		}
		return b.namedRef(named)
	}
	def := &namedDef{}
	b.defs[key] = def
	def.schema = b.convertNamedDefinition(named)
	return def.schema
}

func (b *builder) namedRef(named *types.Named) *TypeSchema {
	obj := named.Obj()
	return &TypeSchema{
		Kind:    KindNamed,
		Name:    b.tsName(named),
		Package: pkgPathOf(obj),
		Nilable: isNilableType(named),
	}
}

func (b *builder) convertNamedDefinition(named *types.Named) *TypeSchema {
	obj := named.Obj()
	pkgPath := pkgPathOf(obj)

	if st, ok := named.Underlying().(*types.Struct); ok {
		return &TypeSchema{
			Kind:    KindStruct,
			Name:    b.tsName(named),
			Package: pkgPath,
			Fields:  b.convertStructFields(st),
		}
	}

	under := b.convertType(named.Underlying())
	return &TypeSchema{
		Kind:       KindAlias,
		Name:       b.tsName(named),
		Package:    pkgPath,
		Underlying: under,
		Nilable:    isNilableType(named),
	}
}

func (b *builder) addRoot(t types.Type) error {
	named, ok := t.(*types.Named)
	if !ok {
		return fmt.Errorf("go2ts: root type %s is not a named Go type", t)
	}
	if mapped := b.mappingForNamed(named); mapped != "" {
		return fmt.Errorf("go2ts: root type %s is mapped to %q and has no declaration", named.Obj().Name(), mapped)
	}
	b.ensureNamed(named)
	return nil
}

func (b *builder) convertType(t types.Type) *TypeSchema {
	if alias, ok := t.(*types.Alias); ok {
		if mapped := b.mappingForTypeName(alias.Obj()); mapped != "" {
			return &TypeSchema{Kind: KindPrimitive, Name: mapped}
		}
		return b.convertType(alias.Underlying())
	}
	if named, ok := t.(*types.Named); ok {
		if mapped := b.mappingForTypeName(named.Obj()); mapped != "" {
			return &TypeSchema{Kind: KindPrimitive, Name: mapped}
		}
		obj := named.Obj()
		if obj.Pkg() == nil {
			return &TypeSchema{Kind: KindInterface}
		}
		b.ensureNamed(named)
		return b.namedRef(named)
	}

	switch t := t.(type) {
	case *types.Basic:
		return &TypeSchema{Kind: KindPrimitive, Name: basicTSType(t)}
	case *types.Pointer:
		return &TypeSchema{
			Kind:    KindPointer,
			Element: b.convertType(t.Elem()),
			Nilable: true,
		}
	case *types.Slice:
		if isByteType(t.Elem()) {
			return &TypeSchema{Kind: KindPrimitive, Name: "string"}
		}
		return &TypeSchema{
			Kind:    KindArray,
			Element: b.convertType(t.Elem()),
			Nilable: true,
		}
	case *types.Array:
		return &TypeSchema{
			Kind:    KindArray,
			Element: b.convertType(t.Elem()),
		}
	case *types.Map:
		return &TypeSchema{
			Kind:    KindMap,
			Value:   b.convertType(t.Elem()),
			Nilable: true,
		}
	case *types.Struct:
		return &TypeSchema{
			Kind:   KindStruct,
			Fields: b.convertStructFields(t),
		}
	case *types.Interface:
		return &TypeSchema{Kind: KindInterface}
	}

	if u := t.Underlying(); u != nil && u != t {
		return b.convertType(u)
	}
	return &TypeSchema{Kind: KindInterface}
}

func basicTSType(t *types.Basic) string {
	switch {
	case t.Info()&types.IsBoolean != 0:
		return "boolean"
	case t.Info()&types.IsInteger != 0:
		return "number"
	case t.Info()&types.IsFloat != 0:
		return "number"
	case t.Info()&types.IsComplex != 0:
		return "number"
	case t.Info()&types.IsString != 0:
		return "string"
	default:
		return "any"
	}
}

func isByteType(t types.Type) bool {
	b, ok := t.(*types.Basic)
	return ok && b.Kind() == types.Uint8
}

func (b *builder) convertStructFields(st *types.Struct) []*Field {
	var fields []*Field
	seen := make(map[string]bool)

	for i := 0; i < st.NumFields(); i++ {
		field := st.Field(i)
		if !field.Exported() && !field.Anonymous() {
			continue
		}
		tag := st.Tag(i)
		jsonTag := reflect.StructTag(tag).Get("json")
		name, omitEmpty, skip, stringOpt, explicit := parseJSONTag(jsonTag, field.Name())
		if skip {
			continue
		}

		if field.Anonymous() && !explicit {
			if embedded := embeddedStructFields(b, field.Type()); embedded != nil {
				for _, nested := range embedded {
					if seen[nested.JSONName] {
						continue
					}
					seen[nested.JSONName] = true
					fields = append(fields, nested)
				}
				continue
			}
		}

		ft := b.convertType(field.Type())
		if stringOpt && ft.Kind == KindPrimitive && ft.Name != "string" && ft.Name != "any" {
			ft = &TypeSchema{Kind: KindPrimitive, Name: "string"}
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		fields = append(fields, &Field{
			Name:       field.Name(),
			JSONName:   name,
			Type:       ft,
			JSONTag:    jsonTag,
			OmitEmpty:  omitEmpty,
			IsOptional: omitEmpty,
			Nullable:   !omitEmpty && isNilableType(field.Type()),
			Embedded:   field.Anonymous(),
			Tags:       parseStructTags(tag),
		})
	}
	return fields
}

func embeddedStructFields(b *builder, t types.Type) []*Field {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	if named, ok := t.(*types.Named); ok {
		t = named.Underlying()
	}
	if st, ok := t.(*types.Struct); ok {
		return b.convertStructFields(st)
	}
	return nil
}

func parseJSONTag(tag, fieldName string) (name string, omitEmpty bool, skip bool, stringOpt bool, explicit bool) {
	if tag == "-" {
		return "", false, true, false, true
	}
	if tag == "" {
		return fieldName, false, false, false, false
	}
	parts := strings.Split(tag, ",")
	name = parts[0]
	if name == "-" {
		return "", false, true, false, true
	}
	if name != "" {
		explicit = true
	} else {
		name = fieldName
	}
	for _, opt := range parts[1:] {
		switch opt {
		case "omitempty", "omitzero":
			omitEmpty = true
		case "string":
			stringOpt = true
		}
	}
	return name, omitEmpty, false, stringOpt, explicit
}

func parseStructTags(tag string) map[string]string {
	if tag == "" {
		return nil
	}
	out := map[string]string{}
	for tag != "" {
		key, rest, ok := strings.Cut(tag, ":")
		if !ok {
			break
		}
		key = strings.TrimSpace(key)
		rest = strings.TrimLeft(rest, " ")
		if !strings.HasPrefix(rest, "\"") {
			break
		}
		value, remaining, ok := cutQuoted(rest[1:])
		if !ok {
			break
		}
		if key != "" {
			out[key] = value
		}
		tag = strings.TrimLeft(remaining, " ")
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func cutQuoted(s string) (value string, rest string, ok bool) {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			return s[:i], s[i+1:], true
		}
	}
	return "", "", false
}
