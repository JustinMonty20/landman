// Command landmancheck checks narrow Landman ingestion and storage conventions.
// It reports syntax it can identify without loading dependencies or source records.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
)

type finding struct {
	Path    string `json:"path"`
	Line    int    `json:"line"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

var errInvalidPath = errors.New("invalid input path")

func main() {
	if err := run(os.Args[1:]); err != nil {
		// Parser errors can contain source fragments. Never print them.
		fmt.Fprintln(os.Stderr, "landmancheck: cannot load input files")
		os.Exit(1)
	}
}

func run(paths []string) error {
	findings := make([]finding, 0)
	for _, path := range paths {
		if !filepath.IsLocal(path) || filepath.Clean(path) != path || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return errInvalidPath
		}
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, path, nil, 0)
		if err != nil {
			return fmt.Errorf("parse Go file: %w", err)
		}
		findings = append(findings, check(path, set, file)...)
	}
	sort.Slice(findings, func(i, j int) bool {
		a, b := findings[i], findings[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Rule < b.Rule
	})
	if err := json.NewEncoder(os.Stdout).Encode(findings); err != nil {
		return fmt.Errorf("write findings: %w", err)
	}
	return nil
}

func check(path string, set *token.FileSet, file *ast.File) []finding {
	imports := make(map[string]string)
	for _, imp := range file.Imports {
		name := literal(imp.Path)
		alias := name[strings.LastIndex(name, "/")+1:]
		if imp.Name != nil {
			alias = imp.Name.Name
		}
		imports[alias] = name
	}
	checkRecords := recordScope(path)
	var results []finding
	add := func(pos token.Pos, rule, message string) {
		results = append(results, finding{path, set.PositionFor(pos, false).Line, rule, message})
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		hasContext := slices.ContainsFunc(fn.Type.Params.List, func(field *ast.Field) bool {
			return imported(field.Type, imports, "context", "Context")
		})
		attemptNames := map[string]bool{}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if _, ok := n.(*ast.FuncLit); ok {
				return false
			}
			assign, ok := n.(*ast.AssignStmt)
			if !ok || len(assign.Rhs) != 1 || len(assign.Lhs) == 0 {
				return true
			}
			call, ok := assign.Rhs[0].(*ast.CallExpr)
			if ok && imported(call.Fun, imports, "github.com/JustinMonty20/landman/internal/jobs", "AttemptID") {
				if id, ok := assign.Lhs[0].(*ast.Ident); ok && id.Name != "_" {
					attemptNames[id.Name] = true
				}
			}
			return true
		})
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if _, ok := n.(*ast.FuncLit); ok {
				return false
			}
			switch node := n.(type) {
			case *ast.RangeStmt:
				if checkRecords {
					checkRange(node, imports, add)
				}
			case *ast.CallExpr:
				if checkRecords && imported(node.Fun, imports, "fmt", "Errorf") && len(node.Args) == 2 {
					switch strings.ToLower(strings.TrimSpace(literal(node.Args[0]))) {
					case "%w", "error: %w", "failed: %w":
						add(node.Pos(), "error_operation", "name the failed operation when wrapping an error")
					}
				}
				checkLog(node, imports, attemptNames, add)
				if hasContext {
					checkContext(node, imports, add)
				}
			}
			return true
		})
	}
	return results
}

func method(call *ast.CallExpr, name string) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == name
}

func imported(expr ast.Expr, imports map[string]string, path, name string) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != name {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && imports[id.Name] == path
}

func literal(expr ast.Expr) string {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return ""
	}
	value, err := strconv.Unquote(lit.Value)
	if err != nil {
		return ""
	}
	return value
}

func recordScope(path string) bool {
	for _, prefix := range []string{"internal/connector/", "internal/ingest/", "internal/parcelstore/", "internal/parcelevidence/", "internal/parcelrecords/", "internal/qualification/", "internal/soil/", "internal/taxstore/", "internal/vacancy/"} {
		if strings.HasPrefix(filepath.ToSlash(path), prefix) {
			return true
		}
	}
	return false
}

func checkRange(loop *ast.RangeStmt, imports map[string]string, add func(token.Pos, string, string)) {
	value, ok := loop.Value.(*ast.Ident)
	if !ok || value.Name == "_" {
		return
	}
	isID := func(expr ast.Expr) bool {
		sel, ok := expr.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		name, ok := sel.X.(*ast.Ident)
		if !ok || name.Name != value.Name {
			return false
		}
		switch sel.Sel.Name {
		case "ID", "ObjectID", "FeatureID", "RowID", "PIN":
			return true
		}
		return false
	}
	// Do not attribute an inner loop's failures to the outer record.
	var returns []*ast.ReturnStmt
	hasID := false
	ast.Inspect(loop.Body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.FuncLit, *ast.RangeStmt:
			return false
		case *ast.SelectorExpr:
			hasID = hasID || isID(node)
		case *ast.IfStmt:
			if errorGuard(node.Cond) {
				for _, stmt := range node.Body.List {
					if ret, ok := stmt.(*ast.ReturnStmt); ok {
						returns = append(returns, ret)
					}
				}
			}
		}
		return true
	})
	if !hasID {
		return
	}
	for _, ret := range returns {
		for _, expr := range ret.Results {
			if id, ok := expr.(*ast.Ident); ok && id.Name == "err" {
				add(ret.Pos(), "record_error_context", "wrap the failing operation and stable record ID")
			}
			call, ok := expr.(*ast.CallExpr)
			if !ok || !imported(call.Fun, imports, "fmt", "Errorf") || len(call.Args) < 2 {
				continue
			}
			if strings.Contains(literal(call.Args[0]), "%w") && !slices.ContainsFunc(call.Args[1:], isID) {
				add(call.Pos(), "record_error_id", "include the stable record ID in the wrapped error")
			}
		}
	}
}

func errorGuard(expr ast.Expr) bool {
	binary, ok := expr.(*ast.BinaryExpr)
	if !ok || binary.Op != token.NEQ {
		return false
	}
	a, ok := binary.X.(*ast.Ident)
	if !ok || a.Name != "err" {
		return false
	}
	b, ok := binary.Y.(*ast.Ident)
	return ok && b.Name == "nil"
}

func checkLog(call *ast.CallExpr, imports map[string]string, attempts map[string]bool, add func(token.Pos, string, string)) {
	if len(call.Args) == 0 {
		return
	}
	if imported(call.Fun, imports, "log", "Printf") && len(attempts) > 0 {
		jobID := false
		attempt := false
		for _, arg := range call.Args[1:] {
			if id, ok := arg.(*ast.Ident); ok {
				if id.Name == "JobID" {
					jobID = true
				}
				if attempts[id.Name] {
					attempt = true
				}
			}
		}
		if jobID && !attempt {
			add(call.Pos(), "job_log_attempt", "include the durable attempt ID with the job ID")
		}
		if attempt && !jobID && !strings.Contains(literal(call.Args[0]), "[%s]") {
			add(call.Pos(), "job_log_id", "include the job ID with the attempt ID")
		}
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || imports[pkg.Name] != "log/slog" {
		return
	}
	var start int
	switch sel.Sel.Name {
	case "String", "Any", "With", "Group":
		start = 0
	case "Info", "Warn", "Error", "Debug":
		start = 1
	case "InfoContext", "WarnContext", "ErrorContext", "DebugContext":
		start = 2
	default:
		return
	}
	for i := start; i+1 < len(call.Args); i++ {
		key := literal(call.Args[i])
		if sensitiveKey(key) {
			add(call.Args[i].Pos(), "sensitive_log_key", "do not log credentials or source record contents")
		}
		if key != "" {
			i++
		}
	}
}

func sensitiveKey(key string) bool {
	switch strings.ToLower(key) {
	case "password", "secret", "token", "access_token", "api_key", "authorization", "cookie", "payload", "raw_record", "request_body":
		return true
	}
	return false
}

func checkContext(call *ast.CallExpr, imports map[string]string, add func(token.Pos, string, string)) {
	if len(call.Args) == 0 {
		return
	}
	bg, ok := call.Args[0].(*ast.CallExpr)
	if !ok || !(imported(bg.Fun, imports, "context", "Background") || imported(bg.Fun, imports, "context", "TODO")) {
		return
	}
	for _, name := range []string{"Exec", "Query", "QueryRow", "Begin", "Commit", "Run", "Ingest", "Record"} {
		if method(call, name) {
			add(bg.Pos(), "dropped_context", "pass the caller context to the operation")
			return
		}
	}
}
