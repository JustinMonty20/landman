package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func checkIngestionWiring(fset *token.FileSet, file *ast.File) []string {
	var problems []string
	aliases := map[string]string{}
	for _, imp := range file.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		name := filepath.Base(path)
		if imp.Name != nil {
			name = imp.Name.Name
		}
		aliases[name] = path
		if name == "." && strings.Contains(path, "/internal/") {
			problems = append(problems, fset.Position(imp.Pos()).String()+": use a named package for internal imports")
		}
		if path == "encoding/csv" && filepath.Dir(fset.Position(imp.Pos()).Filename) == filepath.Join("cmd", "landman") {
			problems = append(problems, fset.Position(imp.Pos()).String()+": county tax file parsing belongs in taxjob, not the command")
		}
	}
	isSelector := func(expr ast.Expr, pkg, name string) bool {
		sel, ok := expr.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != name {
			return false
		}
		id, ok := sel.X.(*ast.Ident)
		return ok && strings.HasSuffix(aliases[id.Name], pkg)
	}
	callbacks := make(map[*ast.FuncLit]bool)
	implicitDefinitions := map[*ast.CompositeLit]bool{}
	ast.Inspect(file, func(node ast.Node) bool {
		lit, ok := node.(*ast.CompositeLit)
		if !ok {
			return true
		}
		if slice, ok := lit.Type.(*ast.ArrayType); ok && isSelector(slice.Elt, "/internal/jobs", "Definition") {
			for _, elt := range lit.Elts {
				if definition, ok := elt.(*ast.CompositeLit); ok {
					implicitDefinitions[definition] = true
				}
			}
		}
		return true
	})
	ast.Inspect(file, func(node ast.Node) bool {
		lit, ok := node.(*ast.CompositeLit)
		if !ok || !(isSelector(lit.Type, "/internal/jobs", "Definition") || implicitDefinitions[lit]) {
			return true
		}
		var taxID, scheduled bool
		var run *ast.FuncLit
		for _, elt := range lit.Elts {
			field, ok := elt.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			key, ok := field.Key.(*ast.Ident)
			if !ok {
				continue
			}
			switch key.Name {
			case "ID":
				id, ok := field.Value.(*ast.Ident)
				taxID = ok && id.Name == "taxJobID"
			case "Schedule":
				scheduled = true
			case "Run":
				run, _ = field.Value.(*ast.FuncLit)
			}
		}
		if taxID && scheduled {
			problems = append(problems, fset.Position(lit.Pos()).String()+": offline county tax job must not have a calendar schedule")
		}
		if run != nil {
			callbacks[run] = taxID
		}
		return true
	})
	ast.PreorderStack(file, nil, func(node ast.Node, stack []ast.Node) bool {
		sel, ok := node.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		name := sel.Sel.Name
		tax := (name == "Run" || name == "Replay") && isSelector(sel, "/internal/connector/union/taxjob", name)
		if tax {
			name = "taxjob." + name
		} else if call, ok := stack[len(stack)-1].(*ast.CallExpr); !ok || call.Fun != sel {
			return true
		} else if name != "Import" && name != "Replay" && name != "Reprocess" && name != "RefreshWithGate" {
			return true
		}
		for i := len(stack) - 1; i >= 0; i-- {
			fn, _ := stack[i].(*ast.FuncLit)
			if isTaxJob, found := callbacks[fn]; found {
				if !tax || isTaxJob {
					return true
				}
				break
			}
		}
		problems = append(problems, fset.Position(sel.Pos()).String()+": "+name+" must run inside jobs.Definition.Run via jobs.Runner")
		return true
	})
	return problems
}

func TestCommandIngestionWiring(t *testing.T) {
	err := filepath.WalkDir("cmd", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		for _, problem := range checkIngestionWiring(fset, file) {
			t.Error(problem)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestIngestionWiringRejectsRegressions(t *testing.T) {
	const imports = `package main
import (
 "github.com/JustinMonty20/landman/internal/connector/union/taxjob"
 "github.com/JustinMonty20/landman/internal/jobs"
)`
	for _, tc := range []struct{ name, source, want string }{
		{"aliased tax", "package main\nimport tx \"github.com/JustinMonty20/landman/internal/connector/union/taxjob\"\nfunc bad() { tx.Run(ctx, pool, input) }", "taxjob.Run must run inside"},
		{"direct call", imports + "\n" + `func bad() { taxjob.Run(ctx, pool, input) }`, "inside jobs.Definition.Run"},
		{"method value", imports + "\n" + `var bypass = taxjob.Run`, "taxjob.Run must run inside"},
		{"direct replay", imports + "\n" + `func bad() { taxjob.Replay(ctx, pool, dir, id) }`, "inside jobs.Definition.Run"},
		{"scheduled tax", imports + "\n" + `var bad = jobs.Definition{ID: taxJobID, Schedule: calendar, Run: func(ctx context.Context) (jobs.Result, error) { return taxjob.Run(ctx, pool, input) }}`, "must not have a calendar"},
		{"direct importer", imports + "\n" + `func bad() { parcelJob.Import(ctx) }`, "Import must run inside jobs.Definition.Run"},
		{"wrong job identity", imports + "\n" + `var bad = jobs.Definition{ID: parcelJobID, Run: func(ctx context.Context) (jobs.Result, error) { return taxjob.Run(ctx, pool, input) }}`, "taxjob.Run must run inside"},
		{"command parses files", imports + "\n" + `import "encoding/csv"`, "parsing belongs in taxjob"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, "cmd/landman/fixture.go", tc.source, 0)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(checkIngestionWiring(fset, file), "\n"); !strings.Contains(got, tc.want) {
				t.Fatalf("checkIngestionWiring() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestIngestionWiringAllowsRunnerCallbackAndUnrelatedImports(t *testing.T) {
	const source = `package main
import (
 "encoding/json"
 "github.com/JustinMonty20/landman/internal/connector/union/taxjob"
 "github.com/JustinMonty20/landman/internal/jobs"
)
var valid = jobs.Definition{ID: taxJobID, Run: func(ctx context.Context) (jobs.Result, error) { return taxjob.Run(ctx, pool, input) }}
var other = []jobs.Definition{{ID: parcelJobID, Run: func(ctx context.Context) (jobs.Result, error) { return parcelJob.Import(ctx) }}}`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "fixture.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := checkIngestionWiring(fset, file); len(got) != 0 {
		t.Fatalf("valid tax definition: %v", got)
	}
}
