// Package internal holds no code. Its test guards the dependency direction
// described in docs/architecture.md.
package internal

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const module = "github.com/vinaycharlie01/mediumpilot/internal/"

// allowed lists, per package, every import from outside the standard library.
var allowed = map[string][]string{
	"domain":                       {},
	"config":                       {},
	"application/ports":            {module + "domain"},
	"application/services":         {module + "domain", module + "application/ports"},
	"adapters/inbound/mcp":         {module + "domain", module + "application/services", "github.com/modelcontextprotocol/go-sdk/mcp"},
	"adapters/outbound/medium":     {module + "domain", module + "adapters/outbound/mediumhtml", "github.com/mmcdole/gofeed", "golang.org/x/net/html"},
	"adapters/outbound/filesystem": {module + "domain"},
	"adapters/outbound/browser":    {module + "domain"},
	"adapters/outbound/excalidraw": {
		module + "domain", "golang.org/x/image/font", "golang.org/x/image/font/gofont/gomono",
		"golang.org/x/image/font/gofont/goregular", "golang.org/x/image/font/sfnt",
		"golang.org/x/image/math/fixed", "golang.org/x/image/vector",
	},
	"adapters/outbound/clipboard": {module + "domain", module + "adapters/outbound/mediumhtml"},
	// mediumhtml converts formats and does no I/O, so both adapters may share it.
	"adapters/outbound/mediumhtml": {
		"github.com/yuin/goldmark", "github.com/yuin/goldmark/ast", "github.com/yuin/goldmark/extension",
		"github.com/yuin/goldmark/extension/ast", "github.com/yuin/goldmark/renderer/html",
		"github.com/yuin/goldmark/text", "github.com/yuin/goldmark/util",
		"golang.org/x/net/html", "golang.org/x/net/html/atom",
	},
}

// The core does no I/O, so these standard packages are closed to it as well.
var closedToCore = []string{"net/http", "os", "os/exec", "encoding/json", "encoding/xml", "log/slog"}

func TestDependencyDirection(t *testing.T) {
	seen := map[string]bool{}
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		pkg := filepath.ToSlash(filepath.Dir(path))
		seen[pkg] = true
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range file.Imports {
			name, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			if !mayImport(pkg, name) {
				t.Errorf("%s must not import %s", path, name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for pkg := range allowed {
		if !seen[pkg] {
			t.Errorf("package %s is listed but has no code", pkg)
		}
	}
}

func mayImport(pkg, name string) bool {
	first, _, _ := strings.Cut(name, "/")
	if strings.Contains(first, ".") { // not the standard library
		return slices.Contains(allowed[pkg], name)
	}
	core := pkg == "domain" || strings.HasPrefix(pkg, "application/")
	return !core || !slices.Contains(closedToCore, name)
}
