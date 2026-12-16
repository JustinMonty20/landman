package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// checkIngestionWiring checks command wiring, not the importer implementations.
// The executable may configure the job but must not parse county files itself or
// invoke tax ingestion outside a runner-backed job definition.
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
		if path == "encoding/csv" {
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
	// Mark calls made by the Run callback of a jobs.Definition. Direct
	// importer calls in the command bypass durable attempts.
	inJob := map[*ast.CallExpr]bool{}
	inTaxJob := map[*ast.CallExpr]bool{}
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
			ast.Inspect(run.Body, func(node ast.Node) bool {
				if call, ok := node.(*ast.CallExpr); ok {
					inJob[call] = true
					if taxID {
						inTaxJob[call] = true
					}
				}
				return true
			})
		}
		return true
	})
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		for _, name := range []string{"Run", "Replay"} {
			if !inTaxJob[call] && isSelector(call.Fun, "/internal/connector/union/taxjob", name) {
				problems = append(problems, fset.Position(call.Pos()).String()+": taxjob."+name+" must run inside jobs.Definition.Run via jobs.Runner")
			}
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok && !inJob[call] {
			switch sel.Sel.Name {
			case "Import", "Replay", "Reprocess", "RefreshWithGate":
				if !isSelector(call.Fun, "/internal/connector/union/taxjob", "Replay") {
					problems = append(problems, fset.Position(call.Pos()).String()+": "+sel.Sel.Name+" must run inside jobs.Definition.Run via jobs.Runner")
				}
			}
		}
		return true
	})
	return problems
}

func TestCommandIngestionWiring(t *testing.T) {
	files, err := filepath.Glob(repositoryPath("cmd", "landman", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no cmd/landman production files found")
	}
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, problem := range checkIngestionWiring(fset, file) {
			t.Error(problem)
		}
	}
}

func TestIngestionWiringRejectsRegressions(t *testing.T) {
	const imports = `package main
import (
 "github.com/JustinMonty20/landman/internal/connector/union/taxjob"
 "github.com/JustinMonty20/landman/internal/jobs"
)`
	for _, tc := range []struct{ name, source, want string }{
		{"direct call", imports + "\n" + `func bad() { taxjob.Run(ctx, pool, input) }`, "inside jobs.Definition.Run"},
		{"direct replay", imports + "\n" + `func bad() { taxjob.Replay(ctx, pool, dir, id) }`, "inside jobs.Definition.Run"},
		{"scheduled tax", imports + "\n" + `var bad = jobs.Definition{ID: taxJobID, Schedule: calendar, Run: func(ctx context.Context) (jobs.Result, error) { return taxjob.Run(ctx, pool, input) }}`, "must not have a calendar"},
		{"direct importer", imports + "\n" + `func bad() { parcelJob.Import(ctx) }`, "Import must run inside jobs.Definition.Run"},
		{"wrong job identity", imports + "\n" + `var bad = jobs.Definition{ID: parcelJobID, Run: func(ctx context.Context) (jobs.Result, error) { return taxjob.Run(ctx, pool, input) }}`, "taxjob.Run must run inside"},
		{"command parses files", imports + "\n" + `import "encoding/csv"`, "parsing belongs in taxjob"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, "fixture.go", tc.source, 0)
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
