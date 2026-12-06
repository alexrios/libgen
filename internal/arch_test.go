package internal_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const modulePrefix = "github.com/alexrios/libgen/"

func parseDirImports(t *testing.T, dir string, includeTests bool) map[string][]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("reading dir %s: %v", dir, err)
	}
	fset := token.NewFileSet()
	out := make(map[string][]string)
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		if !includeTests && strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		full := filepath.Join(dir, e.Name())
		f, err := parser.ParseFile(fset, full, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parsing %s: %v", full, err)
		}
		for _, imp := range f.Imports {
			out[e.Name()] = append(out[e.Name()], strings.Trim(imp.Path.Value, `"`))
		}
	}
	return out
}

// TestArchitectureImportBoundaries enforces the package dependency DAG:
//
//	cmd/libgen -> internal/cli -> internal/libgen
//	                    \-> internal/tui -> internal/libgen
//
// and ensures TUI view renderers stay pure (no direct HTTP/OS/process/resilience I/O).
func TestArchitectureImportBoundaries(t *testing.T) {
	repoRoot := filepath.Clean("..")

	// 1. No public packages outside cmd/ and internal/.
	entries, err := os.ReadDir(repoRoot)
	if err != nil {
		t.Fatalf("reading repo root: %v", err)
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || e.Name() == "cmd" || e.Name() == "internal" {
			continue
		}
		goFiles, _ := filepath.Glob(filepath.Join(repoRoot, e.Name(), "*.go"))
		if len(goFiles) > 0 {
			t.Errorf("unexpected public Go package directory %q; all library packages must live under internal/", e.Name())
		}
	}

	// 2. cmd/libgen only imports internal/cli (never internal/libgen or internal/tui directly).
	for file, imps := range parseDirImports(t, filepath.Join(repoRoot, "cmd", "libgen"), false) {
		for _, imp := range imps {
			if strings.HasPrefix(imp, modulePrefix) && imp != modulePrefix+"internal/cli" {
				t.Errorf("cmd/libgen/%s imports %q; cmd/libgen may only import internal/cli", file, imp)
			}
		}
	}

	// 3. internal/libgen must never depend on internal/cli, internal/tui, or UI libraries.
	for file, imps := range parseDirImports(t, filepath.Join(repoRoot, "internal", "libgen"), true) {
		for _, imp := range imps {
			if imp == modulePrefix+"internal/cli" || imp == modulePrefix+"internal/tui" || strings.Contains(imp, "charmbracelet/") {
				t.Errorf("internal/libgen/%s imports forbidden dependency %q", file, imp)
			}
		}
	}

	// 4. internal/tui must never depend on internal/cli.
	for file, imps := range parseDirImports(t, filepath.Join(repoRoot, "internal", "tui"), true) {
		for _, imp := range imps {
			if imp == modulePrefix+"internal/cli" {
				t.Errorf("internal/tui/%s imports forbidden dependency %q", file, imp)
			}
		}
	}

	// 5. Pure TUI view renderers (view.go, components_*.go) must not import network, subprocess, or resilience packages.
	forbiddenViewImports := map[string]bool{
		"net/http":                           true,
		"os/exec":                            true,
		"github.com/failsafe-go/failsafe-go": true,
		"github.com/failsafe-go/failsafe-go/bulkhead": true,
	}
	for file, imps := range parseDirImports(t, filepath.Join(repoRoot, "internal", "tui"), false) {
		if file != "view.go" && !strings.HasPrefix(file, "components_") {
			continue
		}
		for _, imp := range imps {
			if forbiddenViewImports[imp] {
				t.Errorf("pure view renderer internal/tui/%s imports side-effecting package %q", file, imp)
			}
		}
	}
}

// TestNoDefaultHTTPClientInProduction ensures production code never uses http.DefaultClient
// or top-level http.Get/Post/Head helpers, which bypass LibGen+ User-Agent, cookie jar,
// timeouts, and failsafe-go resilience policies.
func TestNoDefaultHTTPClientInProduction(t *testing.T) {
	repoRoot := filepath.Clean("..")
	forbidden := map[string]bool{
		"DefaultClient": true,
		"Get":           true,
		"Post":          true,
		"PostForm":      true,
		"Head":          true,
	}
	fset := token.NewFileSet()
	err := filepath.WalkDir(filepath.Join(repoRoot, "internal"), func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		f, parseErr := parser.ParseFile(fset, path, nil, 0)
		if parseErr != nil {
			t.Fatalf("parsing %s: %v", path, parseErr)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			ident, ok := sel.X.(*ast.Ident)
			if ok && ident.Name == "http" && forbidden[sel.Sel.Name] {
				pos := fset.Position(sel.Pos())
				t.Errorf("%s:%d uses http.%s; use Client.HTTPClient/DownloadClient or a dedicated *http.Client", path, pos.Line, sel.Sel.Name)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("walking internal/: %v", err)
	}
}
