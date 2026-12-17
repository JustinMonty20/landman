package main

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRules(t *testing.T) {
	tests := []struct {
		name, source string
		want         []string
	}{
		{"record bare error", `package p; import "fmt"; func f(rows []struct{ ID string }) error { for _, row := range rows { err := save(row); if err != nil { _ = row.ID; return err } }; return nil }; func save(any) error { return nil }; var _ = fmt.Errorf`, []string{"record_error_context"}},
		{"record wrap missing id", `package p; import "fmt"; func f(rows []struct{ ID string }) error { for _, row := range rows { err := save(row); if err != nil { _ = row.ID; return fmt.Errorf("store: %w", err) } }; return nil }; func save(any) error { return nil }`, []string{"record_error_id"}},
		{"record wrap with id", `package p; import "fmt"; func f(rows []struct{ ID string }) error { for _, row := range rows { err := save(row); if err != nil { return fmt.Errorf("store record %s: %w", row.ID, err) } }; return nil }; func save(any) error { return nil }`, nil},
		{"empty operation", `package p; import "fmt"; func store(err error) error { return fmt.Errorf("failed: %w", err) }`, []string{"error_operation"}},
		{"named operation", `package p; import "fmt"; func store(err error) error { return fmt.Errorf("store parcel: %w", err) }`, nil},
		{"unrelated bare error", `package p; func f() error { if err := save(); err != nil { return err }; return nil }; func save() error { return nil }`, nil},
		{"no visible stable id", `package p; func f(rows []string) error { for _, row := range rows { _ = row; if err := save(); err != nil { return err } }; return nil }; func save() error { return nil }`, nil},
		{"caller context", `package p; import "context"; func f(ctx context.Context, pool interface{Exec(context.Context) error}) error { _ = pool.Exec(context.Background()); return pool.Exec(ctx) }`, []string{"dropped_context"}},
		{"cleanup rollback", `package p; import "context"; func f(ctx context.Context, tx interface{Rollback(context.Context) error}) { defer tx.Rollback(context.Background()) }`, nil},
		{"log attempt", `package p; import ("log"; "github.com/JustinMonty20/landman/internal/jobs"); const JobID = "fixture"; func f(ctx any) { attempt, _ := jobs.AttemptID(ctx); log.Printf("[%s] stage", JobID); log.Printf("[%s] attempt=%s stage", JobID, attempt) }`, []string{"job_log_attempt"}},
		{"sensitive keys", `package p; import "log/slog"; func f() { slog.Info("stage", "token", "hidden"); slog.Info("stage", slog.String("raw_record", "hidden")); slog.Info("stage", "capture_id", "safe") }`, []string{"sensitive_log_key", "sensitive_log_key"}},
		{"job ID missing", `package p; import ("log"; "github.com/JustinMonty20/landman/internal/jobs"); func f(ctx any) { attempt, _ := jobs.AttemptID(ctx); log.Printf("attempt=%s stage", attempt) }`, []string{"job_log_id"}},
		{"nested range", `package p; func f(rows []R) error { for _, row := range rows { for _, sub := range row.Items { if err := save(row.ID, sub.ID); err != nil { return err } } }; return nil }`, []string{"record_error_context"}},
		{"group key", `package p; import "log/slog"; func f() { slog.Group("request", "access_token", "hidden") }`, []string{"sensitive_log_key"}},
		{"group name", `package p; import "log/slog"; func f() { slog.Group("token", "status", "ok") }`, nil},
		{"mixed attributes", `package p; import "log/slog"; func f() { slog.Info("start", slog.String("stage", "token"), "password", "hidden") }`, []string{"sensitive_log_key"}},
		{"non-slog text", `package p; import "fmt"; func f() { fmt.Printf("token=%s", "not a structured key") }`, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			set := token.NewFileSet()
			file, err := parser.ParseFile(set, "internal/vacancy/fixture.go", tc.source, 0)
			if err != nil {
				t.Fatal(err)
			}
			got := []string{}
			for _, f := range check("internal/vacancy/fixture.go", set, file) {
				if f.Path != "internal/vacancy/fixture.go" || f.Line < 1 || strings.Contains(f.Message, "hidden") {
					t.Fatalf("bad diagnostic: %+v", f)
				}
				got = append(got, f.Rule)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("rules %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCommandContract(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "landmancheck")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", bin, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, output)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "good.go"), []byte("package p\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.go"), []byte("package p\nfunc SecretData( {\n"), 0600); err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), bin, "good.go")
	command.Dir = dir
	out, err := command.CombinedOutput()
	if err != nil || string(out) != "[]\n" {
		t.Fatalf("empty result: %q, %v", out, err)
	}
	command = exec.CommandContext(t.Context(), bin, "bad.go")
	command.Dir = dir
	out, err = command.CombinedOutput()
	if err == nil || strings.Contains(string(out), "SecretData") || strings.Contains(string(out), "func ") {
		t.Fatalf("parse failure leaked source or passed: %q, %v", out, err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "internal", "vacancy"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "internal", "vacancy", "record.go"), []byte(`package p
func f(rows []struct{ ID string }) error {
 for _, row := range rows {
  if err := save(row); err != nil { _ = row.ID; return err }
 }
 return nil
}
func save(any) error { return nil }
`), 0600); err != nil {
		t.Fatal(err)
	}
	command = exec.CommandContext(t.Context(), bin, "internal/vacancy/record.go")
	command.Dir = dir
	out, err = command.CombinedOutput()
	if err != nil {
		t.Fatalf("finding exit: %v: %s", err, out)
	}
	var got []finding
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("bad JSON: %s: %v", out, err)
	}
	if len(got) != 1 || got[0].Path != "internal/vacancy/record.go" || got[0].Line != 4 || got[0].Rule != "record_error_context" || strings.Contains(string(out), "save(row)") {
		t.Fatalf("finding: %s", out)
	}
}
