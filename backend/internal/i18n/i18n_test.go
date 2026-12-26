package i18n

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var verb = regexp.MustCompile(`%[a-z]`)

// Every text passed to New anywhere in the backend must have a translation that
// takes the same arguments, and the catalogue must hold nothing else.
func TestCatalogueIsComplete(t *testing.T) {
	used := map[string]bool{}
	err := filepath.WalkDir("../..", func(path string, _ fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			f, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || f.Sel.Name != "New" {
				return true
			}
			if pkg, ok := f.X.(*ast.Ident); !ok || pkg.Name != "i18n" {
				return true
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok {
				t.Errorf("%s: i18n.New needs a literal text", path)
				return true
			}
			text, _ := strconv.Unquote(lit.Value)
			used[text] = true
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(used) == 0 {
		t.Fatal("found no texts")
	}
	for text := range used {
		tr, ok := turkish[text]
		if !ok {
			t.Errorf("no Turkish for %q", text)
		} else if !slices.Equal(verb.FindAllString(text, -1), verb.FindAllString(tr, -1)) {
			t.Errorf("different arguments: %q and %q", text, tr)
		}
	}
	for text := range turkish {
		if !used[text] {
			t.Errorf("unused translation %q", text)
		}
	}
}

func TestText(t *testing.T) {
	m := New("%s cannot be empty.", New("Email body"))
	if got := Text(m, EN); got != "Email body cannot be empty." {
		t.Error(got)
	}
	if got := Text(m, TR); got != "E-posta metni boş olamaz." {
		t.Error(got)
	}
	if got := Text(New("the content is not ready for approval"), TR); got != "İçerik onaya hazır değil." {
		t.Error(got)
	}
}

func TestFromHeader(t *testing.T) {
	for h, want := range map[string]string{"": EN, "tr": TR, "tr-TR,tr;q=0.9,en;q=0.8": TR, "en-US,tr;q=0.5": EN, "de": EN} {
		if got := FromHeader(h); got != want {
			t.Errorf("%q: %s", h, got)
		}
	}
}
