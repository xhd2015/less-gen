package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/xhd2015/less-gen/go/go2ts"
)

func main() {
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "generate" {
		args = args[1:]
	}

	fs := flag.NewFlagSet("go2ts", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	dir := fs.String("dir", ".", "directory whose go.mod is used to load Go packages")
	patterns := fs.String("patterns", "./...", "comma-separated go/packages patterns")
	types := fs.String("types", "", "comma-separated root Go type names")
	out := fs.String("out", "", "output TypeScript file (default stdout; use '-' for stdout)")
	mapping := fs.String("mapping", "", "comma-separated Go-to-TS type mappings, e.g. time.Time=string")
	header := fs.String("header", "", "generated file header")
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: go2ts generate [OPTIONS] [patterns...]\n\n")
		fmt.Fprintln(os.Stderr, "Without --types, scans patterns (default ./...) for the standard HttpApiHandler / Bindable / RequestTransparent conventions and generates an ApiContract.")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return
		}
		os.Exit(2)
	}
	typeNames := splitList(*types)
	patternList := splitList(*patterns)
	if fs.NArg() > 0 {
		patternList = splitList(strings.Join(fs.Args(), ","))
	}

	cfg := go2ts.Config{
		Dir:          *dir,
		Patterns:     patternList,
		Types:        typeNames,
		Output:       *out,
		Header:       *header,
		TypeMappings: parseMappings(*mapping),
	}
	if *out != "" && *out != "-" {
		var err error
		if len(typeNames) > 0 {
			err = go2ts.GenerateFile(cfg)
		} else {
			err = go2ts.GenerateContractFile(cfg)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	var code string
	var err error
	if len(typeNames) > 0 {
		code, err = go2ts.Generate(cfg)
	} else {
		code, err = go2ts.GenerateContract(cfg)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Print(code)
}

func splitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func parseMappings(s string) map[string]string {
	parts := splitList(s)
	if len(parts) == 0 {
		return nil
	}
	out := make(map[string]string, len(parts))
	for _, part := range parts {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key != "" && value != "" {
			out[key] = value
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
