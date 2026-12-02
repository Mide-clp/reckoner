// Package clocktest checks that a package never reads the clock (carried
// from crypto-research-harness meme/core/internal/digest/digest_test.go
// TestNoClockInQueries): no time.Now, Since or Until in Go, and no now(),
// current_timestamp or similar in any SQL string.
package clocktest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var sqlClock = regexp.MustCompile(`(?i)\b(now\(\)|current_timestamp|current_date|current_time|localtimestamp|localtime|clock_timestamp|statement_timestamp|transaction_timestamp)\b`)

// Check fails t for every clock read in the non-test Go files of dir.
func Check(t *testing.T, dir string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		n++
		fs := token.NewFileSet()
		file, err := parser.ParseFile(fs, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(nd ast.Node) bool {
			switch x := nd.(type) {
			case *ast.SelectorExpr:
				if id, ok := x.X.(*ast.Ident); ok && id.Name == "time" && (x.Sel.Name == "Now" || x.Sel.Name == "Since" || x.Sel.Name == "Until") {
					t.Errorf("%s: time.%s in a point-in-time package", fs.Position(x.Pos()), x.Sel.Name)
				}
			case *ast.BasicLit:
				if x.Kind == token.STRING {
					if s, err := strconv.Unquote(x.Value); err == nil && sqlClock.MatchString(s) {
						t.Errorf("%s: SQL reads the clock: %q", fs.Position(x.Pos()), s)
					}
				}
			}
			return true
		})
	}
	if n == 0 {
		t.Fatalf("no Go files in %s", dir)
	}
}
