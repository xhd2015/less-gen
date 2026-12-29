package go2ts

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/xhd2015/less-gen/go/load"
	"golang.org/x/tools/go/packages"
)

const (
	httpApiHandlerName     = "HttpApiHandler"
	bindableName           = "Bindable"
	requestTransparentName = "RequestTransparent"
)

type contractRoute struct {
	pattern  string
	request  string
	response string
	refs     map[string]bool
}

type scalarContractField struct {
	name string
	typ  types.Type
}

// GenerateContract scans packages for the standard HttpApiHandler /
// Bindable / RequestTransparent conventions and returns generated TypeScript
// containing the referenced type declarations plus an ApiContract interface.
func GenerateContract(cfg Config) (string, error) {
	data, err := buildContract(cfg)
	if err != nil {
		return "", err
	}
	code := data.b.renderTS()
	if !strings.HasSuffix(code, "\n") {
		code += "\n"
	}
	code += renderApiContract(data.routes)
	return code, nil
}

type contractData struct {
	b      *builder
	routes []contractRoute
}

func buildContract(cfg Config) (*contractData, error) {
	if cfg.Dir == "" {
		cfg.Dir = "."
	}
	patterns := cfg.Patterns
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	loaded, err := load.Load(cfg.Dir, patterns...)
	if err != nil {
		return nil, fmt.Errorf("go2ts: load packages: %w", err)
	}
	pkgs := collectPackageGraph(loaded.Packages)
	bindable, err := findUniqueInterface(pkgs, bindableName)
	if err != nil {
		return nil, err
	}
	transparent, err := findUniqueInterface(pkgs, requestTransparentName)
	if err != nil {
		return nil, err
	}
	handlerFunc, err := findUniqueFunc(pkgs, httpApiHandlerName)
	if err != nil {
		return nil, err
	}
	b := newBuilder(cfg, loaded)
	b.reserveTypeNames("ApiContract", "ApiRoute", "ApiRequest", "ApiResponse")
	routes, err := collectContractRoutes(loaded, b, bindable, transparent, handlerFunc)
	if err != nil {
		return nil, err
	}
	if b.nameErr != nil {
		return nil, b.nameErr
	}
	return &contractData{b: b, routes: routes}, nil
}

// GenerateContractFile generates an API contract file.
func GenerateContractFile(cfg Config) error {
	if cfg.Output == "" {
		return fmt.Errorf("go2ts: output path is empty")
	}
	code, err := GenerateContract(cfg)
	if err != nil {
		return err
	}
	if dir := filepath.Dir(cfg.Output); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("go2ts: create output dir: %w", err)
		}
	}
	if err := os.WriteFile(cfg.Output, []byte(code), 0644); err != nil {
		return fmt.Errorf("go2ts: write %s: %w", cfg.Output, err)
	}
	return nil
}

func collectPackageGraph(roots []*packages.Package) []*packages.Package {
	seen := map[string]bool{}
	var out []*packages.Package
	var visit func(*packages.Package)
	visit = func(pkg *packages.Package) {
		if pkg == nil {
			return
		}
		key := pkg.PkgPath
		if key == "" {
			key = pkg.ID
		}
		if key != "" && seen[key] {
			return
		}
		if key != "" {
			seen[key] = true
		}
		out = append(out, pkg)
		for _, imported := range pkg.Imports {
			visit(imported)
		}
	}
	for _, pkg := range roots {
		visit(pkg)
	}
	return out
}

func findUniqueInterface(pkgs []*packages.Package, name string) (*types.Interface, error) {
	var found []struct {
		iface   *types.Interface
		pkgPath string
	}
	for _, pkg := range pkgs {
		if pkg.Types == nil {
			continue
		}
		obj := pkg.Types.Scope().Lookup(name)
		if obj == nil {
			continue
		}
		tn, ok := obj.(*types.TypeName)
		if !ok {
			continue
		}
		t := tn.Type()
		var iface *types.Interface
		switch x := t.(type) {
		case *types.Named:
			iface, _ = x.Underlying().(*types.Interface)
		case *types.Interface:
			iface = x
		}
		if iface == nil {
			continue
		}
		iface.Complete()
		found = append(found, struct {
			iface   *types.Interface
			pkgPath string
		}{iface: iface, pkgPath: pkg.PkgPath})
	}
	if len(found) == 0 {
		return nil, fmt.Errorf("go2ts: interface %q not found in loaded packages", name)
	}
	if len(found) > 1 {
		where := make([]string, 0, len(found))
		for _, item := range found {
			where = append(where, item.pkgPath)
		}
		return nil, fmt.Errorf("go2ts: interface %q found in multiple packages: %s", name, strings.Join(where, ", "))
	}
	return found[0].iface, nil
}

func findUniqueFunc(pkgs []*packages.Package, name string) (*types.Func, error) {
	var found []*types.Func
	var where []string
	for _, pkg := range pkgs {
		if pkg.Types == nil {
			continue
		}
		obj := pkg.Types.Scope().Lookup(name)
		fn, ok := obj.(*types.Func)
		if !ok {
			continue
		}
		found = append(found, fn)
		where = append(where, pkg.PkgPath)
	}
	if len(found) == 0 {
		return nil, fmt.Errorf("go2ts: function %q not found in loaded packages", name)
	}
	if len(found) > 1 {
		return nil, fmt.Errorf("go2ts: function %q found in multiple packages: %s", name, strings.Join(where, ", "))
	}
	return found[0], nil
}

func collectContractRoutes(loaded *load.Packages, b *builder, bindable, transparent *types.Interface, target *types.Func) ([]contractRoute, error) {
	seen := map[string]bool{}
	var routes []contractRoute
	patterns := map[string]bool{}
	for _, pkg := range loaded.Packages {
		key := pkg.PkgPath
		if key == "" {
			key = pkg.ID
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		if pkg.TypesInfo == nil {
			continue
		}
		for _, file := range pkg.Syntax {
			parents := nodeParents(file)
			var scanErr error
			ast.Inspect(file, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || scanErr != nil {
					return scanErr == nil
				}
				fn := calledFunc(pkg.TypesInfo, call.Fun)
				if fn == nil || !sameFunc(fn, target) {
					return true
				}
				route, err := contractFromCall(loaded.Fset, pkg, parents, call, b, bindable, transparent)
				if err != nil {
					scanErr = err
					return false
				}
				if patterns[route.pattern] {
					scanErr = fmt.Errorf("go2ts: duplicate API route pattern %q at %s", route.pattern, loaded.Fset.Position(call.Pos()))
					return false
				}
				patterns[route.pattern] = true
				routes = append(routes, route)
				return true
			})
			if scanErr != nil {
				return nil, scanErr
			}
		}
	}
	sort.Slice(routes, func(i, j int) bool { return routes[i].pattern < routes[j].pattern })
	return routes, nil
}

func contractFromCall(fset *token.FileSet, pkg *packages.Package, parents map[ast.Node]ast.Node, call *ast.CallExpr, b *builder, bindable, transparent *types.Interface) (contractRoute, error) {
	pos := fset.Position(call.Pos())
	pattern, ok := routePattern(call, parents, pkg.TypesInfo)
	if !ok {
		return contractRoute{}, fmt.Errorf("go2ts: %s: %s call is not enclosed by a route registration with a constant route pattern", pos, httpApiHandlerName)
	}
	if len(call.Args) == 0 {
		return contractRoute{}, fmt.Errorf("go2ts: %s: %s call has no handler argument", pos, httpApiHandlerName)
	}
	handler := calledFunc(pkg.TypesInfo, call.Args[0])
	if handler == nil {
		return contractRoute{}, fmt.Errorf("go2ts: %s: cannot resolve %s handler argument", pos, httpApiHandlerName)
	}
	sig, ok := handler.Type().(*types.Signature)
	if !ok {
		return contractRoute{}, fmt.Errorf("go2ts: %s: handler %s is not a function", pos, handler.Name())
	}
	requestExpr, responseExpr, refs, err := contractTypes(sig, b, bindable, transparent)
	if err != nil {
		return contractRoute{}, fmt.Errorf("go2ts: %s: handler %s: %w", pos, handler.Name(), err)
	}
	return contractRoute{pattern: strings.TrimSpace(pattern), request: requestExpr, response: responseExpr, refs: refs}, nil
}

func contractTypes(sig *types.Signature, b *builder, bindable, transparent *types.Interface) (string, string, map[string]bool, error) {
	refs := map[string]bool{}
	mergeRefs := func(next map[string]bool) {
		for name := range next {
			refs[name] = true
		}
	}
	var dto types.Type
	var scalars []scalarContractField
	seenScalars := map[string]bool{}
	for i := 0; i < sig.Params().Len(); i++ {
		param := sig.Params().At(i)
		t := param.Type()
		if i == 0 && isContextType(t) {
			continue
		}
		if isContextType(t) {
			return "", "", nil, fmt.Errorf("context.Context must be the first parameter")
		}
		isBindable := types.Implements(t, bindable)
		isTransparent := types.Implements(t, transparent)
		if isBindable && isTransparent {
			return "", "", nil, fmt.Errorf("parameter %d implements both Bindable and RequestTransparent", i)
		}
		if !isBindable && !isTransparent {
			return "", "", nil, fmt.Errorf("parameter %d (%s) implements neither Bindable nor RequestTransparent", i, t)
		}
		if isTransparent {
			continue
		}
		if structType, ok := requestStructType(t); ok {
			if dto != nil {
				return "", "", nil, fmt.Errorf("multiple Bindable request struct parameters: %s and %s", dto, structType)
			}
			dto = structType
			continue
		}
		if !isScalarType(t) {
			return "", "", nil, fmt.Errorf("Bindable parameter %d (%s) is neither a request struct nor a scalar", i, t)
		}
		name := param.Name()
		if name == "" || name == "_" {
			return "", "", nil, fmt.Errorf("Bindable scalar parameter %d must be named", i)
		}
		if seenScalars[name] {
			return "", "", nil, fmt.Errorf("duplicate Bindable scalar request field %q", name)
		}
		seenScalars[name] = true
		scalars = append(scalars, scalarContractField{name: name, typ: t})
	}

	requestParts := make([]string, 0, 2)
	if dto != nil {
		ts, refsForType, err := b.typeScriptWithRefs(dto)
		if err != nil {
			return "", "", nil, err
		}
		mergeRefs(refsForType)
		requestParts = append(requestParts, ts)
	}
	if len(scalars) > 0 {
		fields := make([]string, 0, len(scalars))
		for _, scalar := range scalars {
			ts, refsForType, err := b.typeScriptWithRefs(scalar.typ)
			if err != nil {
				return "", "", nil, err
			}
			mergeRefs(refsForType)
			fields = append(fields, fmt.Sprintf("%s: %s", scalar.name, ts))
		}
		requestParts = append(requestParts, "{ "+strings.Join(fields, "; ")+" }")
	}
	request := "void"
	if len(requestParts) > 0 {
		request = strings.Join(requestParts, " & ")
	}

	response := "void"
	results := sig.Results()
	n := results.Len()
	errorIface := types.Universe.Lookup("error").Type().Underlying().(*types.Interface)
	if n > 0 && types.Implements(results.At(n-1).Type(), errorIface) {
		n--
	}
	if n > 1 {
		return "", "", nil, fmt.Errorf("handler must return at most one result and an optional error")
	}
	if n == 1 {
		ts, refsForType, err := b.typeScriptWithRefs(unwrapTopPointer(results.At(0).Type()))
		if err != nil {
			return "", "", nil, err
		}
		mergeRefs(refsForType)
		response = ts
	}
	return request, response, refs, nil
}

func (b *builder) typeScript(t types.Type) (string, error) {
	if t == nil {
		return "void", nil
	}
	schema := b.convertType(t)
	if schema == nil {
		return "", fmt.Errorf("cannot render Go type %s", t)
	}
	return renderType(schema, false), nil
}

func (b *builder) typeScriptWithRefs(t types.Type) (string, map[string]bool, error) {
	if t == nil {
		return "void", nil, nil
	}
	schema := b.convertType(t)
	if schema == nil {
		return "", nil, fmt.Errorf("cannot render Go type %s", t)
	}
	return renderType(schema, false), collectTypeRefs(schema), nil
}

func routePattern(call *ast.CallExpr, parents map[ast.Node]ast.Node, info *types.Info) (string, bool) {
	for node := parents[call]; node != nil; node = parents[node] {
		outer, ok := node.(*ast.CallExpr)
		if !ok || len(outer.Args) == 0 {
			continue
		}
		if value, ok := constString(info, outer.Args[0]); ok {
			return value, true
		}
	}
	return "", false
}

func constString(info *types.Info, expr ast.Expr) (string, bool) {
	if tv, ok := info.Types[expr]; ok && tv.Value != nil && tv.Value.Kind() == constant.String {
		return constant.StringVal(tv.Value), true
	}
	if lit, ok := expr.(*ast.BasicLit); ok && lit.Kind == token.STRING {
		value, err := strconv.Unquote(lit.Value)
		if err == nil {
			return value, true
		}
	}
	return "", false
}

func nodeParents(root ast.Node) map[ast.Node]ast.Node {
	parents := map[ast.Node]ast.Node{}
	var stack []ast.Node
	ast.Inspect(root, func(n ast.Node) bool {
		if n == nil {
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			return false
		}
		if len(stack) > 0 {
			parents[n] = stack[len(stack)-1]
		}
		stack = append(stack, n)
		return true
	})
	return parents
}

func calledFunc(info *types.Info, expr ast.Expr) *types.Func {
	switch e := expr.(type) {
	case *ast.Ident:
		fn, _ := info.Uses[e].(*types.Func)
		return fn
	case *ast.SelectorExpr:
		fn, _ := info.Uses[e.Sel].(*types.Func)
		return fn
	case *ast.ParenExpr:
		return calledFunc(info, e.X)
	case *ast.IndexExpr:
		return calledFunc(info, e.X)
	case *ast.IndexListExpr:
		return calledFunc(info, e.X)
	default:
		return nil
	}
}

func sameFunc(a, b *types.Func) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil || a.Pkg() == nil || b.Pkg() == nil {
		return false
	}
	return a.Name() == b.Name() && a.Pkg().Path() == b.Pkg().Path()
}

func isContextType(t types.Type) bool {
	named, ok := t.(*types.Named)
	if !ok || named.Obj() == nil || named.Obj().Pkg() == nil {
		return false
	}
	return named.Obj().Pkg().Path() == "context" && named.Obj().Name() == "Context"
}

func requestStructType(t types.Type) (types.Type, bool) {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	if _, ok := t.Underlying().(*types.Struct); ok {
		return t, true
	}
	return nil, false
}

func isScalarType(t types.Type) bool {
	if _, ok := t.(*types.Pointer); ok {
		return false
	}
	_, ok := t.Underlying().(*types.Basic)
	return ok
}

func unwrapTopPointer(t types.Type) types.Type {
	for {
		p, ok := t.(*types.Pointer)
		if !ok {
			return t
		}
		t = p.Elem()
	}
}

func renderApiContract(routes []contractRoute) string {
	var sb strings.Builder
	sb.WriteString("\nexport interface ApiContract {\n")
	for _, route := range routes {
		fmt.Fprintf(&sb, "  %q: {\n", route.pattern)
		fmt.Fprintf(&sb, "    request: %s;\n", route.request)
		fmt.Fprintf(&sb, "    response: %s;\n", route.response)
		sb.WriteString("  };\n")
	}
	sb.WriteString("}\n\n")
	sb.WriteString("export type ApiRoute = keyof ApiContract;\n")
	sb.WriteString("export type ApiRequest<R extends ApiRoute> = ApiContract[R][\"request\"];\n")
	sb.WriteString("export type ApiResponse<R extends ApiRoute> = ApiContract[R][\"response\"];\n")
	return sb.String()
}
