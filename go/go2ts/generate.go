package go2ts

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/xhd2015/less-gen/go/load"
)

// Generate loads Go packages and returns TypeScript type declarations for the
// requested root types. Referenced named types are included recursively.
func Generate(cfg Config) (string, error) {
	if cfg.Dir == "" {
		cfg.Dir = "."
	}
	patterns := cfg.Patterns
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	if len(cfg.Types) == 0 {
		return "", fmt.Errorf("go2ts: no root types requested")
	}

	loaded, err := load.Load(cfg.Dir, patterns...)
	if err != nil {
		return "", fmt.Errorf("go2ts: load packages: %w", err)
	}
	b := newBuilder(cfg, loaded)
	for _, name := range cfg.Types {
		t, err := b.findType(name)
		if err != nil {
			return "", err
		}
		if err := b.addRoot(t); err != nil {
			return "", err
		}
	}
	if b.nameErr != nil {
		return "", b.nameErr
	}
	return b.renderTS(), nil
}

// GenerateFile generates TypeScript declarations and writes them to cfg.Output.
func GenerateFile(cfg Config) error {
	if cfg.Output == "" {
		return fmt.Errorf("go2ts: output path is empty")
	}
	code, err := Generate(cfg)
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
