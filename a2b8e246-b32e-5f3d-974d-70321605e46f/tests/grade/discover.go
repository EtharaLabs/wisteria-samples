// Command discover parses submitted Go test files and reports, for each file, its
// package clause, its top level test functions, and every construct the submission
// rules forbid: a forbidden import, a compiler directive, a declaration of TestMain,
// and any identifier carrying the reserved implementation prefix.
package main

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type report struct {
	Name  string   `json:"name"`
	Pkg   string   `json:"pkg"`
	Parse bool     `json:"parse"`
	Tests []string `json:"tests"`
	Imp   []string `json:"imp"`
	Dir   []string `json:"dir"`
	Dec   []string `json:"dec"`
}

// Packages a submitted test may not import, matched exactly or as a path prefix.
var forbiddenExact = map[string]bool{
	"C":             true,
	"embed":         true,
	"unsafe":        true,
	"plugin":        true,
	"syscall":       true,
	"os/exec":       true,
	"net":           true,
	"runtime/debug": true,
}

var forbiddenPrefix = []string{
	"net/",
	"go/",
	"debug/",
	"syscall/",
	"golang.org/x/sys/",
	"internal/",
}

const reservedPrefix = "zzfix"

func forbidden(path string) bool {
	if forbiddenExact[path] {
		return true
	}
	for _, prefix := range forbiddenPrefix {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

func isTestName(name string) bool {
	if !strings.HasPrefix(name, "Test") {
		return false
	}
	if len(name) == len("Test") {
		return true
	}
	r, _ := utf8.DecodeRuneInString(name[len("Test"):])
	return !unicode.IsLower(r)
}

func directive(text string) bool {
	for _, marker := range []string{"//go:", "//line ", "/*line ", "// +build", "//+build", "//export ", "//extern "} {
		if strings.HasPrefix(text, marker) {
			return true
		}
	}
	return false
}

func inspect(path string) report {
	rep := report{Name: filepath.Base(path), Tests: []string{}, Imp: []string{}, Dir: []string{}, Dec: []string{}}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil || file == nil {
		return rep
	}
	rep.Parse = true
	rep.Pkg = file.Name.Name

	osNames := map[string]bool{}
	for _, spec := range file.Imports {
		importPath, unquoteErr := strconv.Unquote(spec.Path.Value)
		if unquoteErr != nil {
			rep.Imp = append(rep.Imp, spec.Path.Value)
			continue
		}
		if forbidden(importPath) {
			rep.Imp = append(rep.Imp, importPath)
		}
		if importPath == "os" {
			local := "os"
			if spec.Name != nil {
				local = spec.Name.Name
			}
			if local == "." {
				rep.Imp = append(rep.Imp, "os imported into the file scope")
			}
			osNames[local] = true
		}
	}

	for _, group := range file.Comments {
		for _, comment := range group.List {
			if directive(comment.Text) {
				rep.Dir = append(rep.Dir, fset.Position(comment.Pos()).String())
			}
		}
	}

	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil {
			continue
		}
		if fn.Name.Name == "TestMain" {
			rep.Dec = append(rep.Dec, "TestMain")
			continue
		}
		if isTestName(fn.Name.Name) {
			rep.Tests = append(rep.Tests, fn.Name.Name)
		}
	}

	ast.Inspect(file, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.Ident:
			if strings.HasPrefix(strings.ToLower(n.Name), reservedPrefix) {
				rep.Dec = append(rep.Dec, n.Name)
			}
		case *ast.SelectorExpr:
			if x, isIdent := n.X.(*ast.Ident); isIdent && osNames[x.Name] && n.Sel.Name == "StartProcess" {
				rep.Imp = append(rep.Imp, "os.StartProcess")
			}
		}
		return true
	})
	return rep
}

func main() {
	reports := make([]report, 0, len(os.Args)-1)
	for _, path := range os.Args[1:] {
		reports = append(reports, inspect(path))
	}
	encoder := json.NewEncoder(os.Stdout)
	if err := encoder.Encode(map[string][]report{"files": reports}); err != nil {
		os.Exit(2)
	}
}
