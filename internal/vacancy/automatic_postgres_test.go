//go:build postgres

package vacancy

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAutomaticValidationAndReplayFence(t *testing.T) {
	t.Setenv("VACANCY_SOURCE_POLICY_PATH", "")
	dsn := os.Getenv("API_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("disposable database required")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var name string
	if err = pool.QueryRow(ctx, `SELECT current_database()`).Scan(&name); err != nil || !strings.HasPrefix(name, "landman_api_test_") {
		t.Fatal("requires disposable database", err)
	}
	defer func() {
		cleanup := context.Background()
		for _, sql := range []string{
			`DELETE FROM vacancy_assessments WHERE parcel_id IN (SELECT id FROM parcels WHERE source_parcel_id LIKE 'auto-vacancy-test-%')`,
			`DELETE FROM parcel_evidence_current WHERE source_parcel_id LIKE 'auto-vacancy-test-%'`,
			`DELETE FROM parcels WHERE source_parcel_id LIKE 'auto-vacancy-test-%'`,
			`DELETE FROM parcel_evidence_observations WHERE artifact_id='auto-vacancy-publication-test'`,
			`TRUNCATE vacancy_source_policy CASCADE`,
		} {
			if _, e := pool.Exec(cleanup, sql); e != nil {
				t.Errorf("cleanup: %v", e)
			}
		}
	}()
	raw, err := os.ReadFile("testdata/publication.sql")
	if err != nil {
		t.Fatal(err)
	}
	fixtureText := strings.ReplaceAll(string(raw), "vacancy-test-", "auto-vacancy-test-")
	fixtureText = strings.ReplaceAll(fixtureText, "vacancy-publication-test", "auto-vacancy-publication-test")
	start := strings.Index(fixtureText, "INSERT INTO vacancy_live_validation(")
	end := strings.Index(fixtureText, "INSERT INTO vacancy_live_assessments(")
	if start < 0 || end < start {
		t.Fatal("missing synthetic approval block")
	}
	fixture := fixtureText[:start] + fixtureText[end:]
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, fixture); err != nil {
		tx.Rollback(ctx)
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var pending int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM vacancy_validation_result r JOIN vacancy_latest_observations h ON h.capture_id=r.capture_id WHERE r.reason='pending_validation'`).Scan(&pending); err != nil || pending != 2 {
		t.Fatalf("pending captures %d: %v", pending, err)
	}
	if err = Publish(ctx, pool); err == nil || !strings.Contains(err.Error(), "VACANCY_SOURCE_POLICY_PATH") {
		t.Fatalf("missing policy file: %v", err)
	}
	t.Setenv("VACANCY_SOURCE_POLICY_PATH", "testdata/source_policy.json")
	if _, err = pool.Exec(ctx, `UPDATE vacancy_live_structures SET status='unmapped' WHERE pin='auto-vacancy-test-b'`); err != nil {
		t.Fatal(err)
	}
	if err = Publish(ctx, pool); err == nil || !strings.Contains(err.Error(), "unmapped or missing status") {
		t.Fatalf("status refusal: %v", err)
	}
	var siblingValid bool
	if err = pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM vacancy_current_validation WHERE source_name='union_assessed_value_0')`).Scan(&siblingValid); err != nil || !siblingValid {
		t.Fatalf("structure refusal lost the assessment result: %v", err)
	}
	var rejected int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM vacancy_validation_result WHERE source_name='union_structures_171' AND NOT accepted AND reason LIKE '%unmapped%'`).Scan(&rejected); err != nil || rejected == 0 {
		t.Fatalf("lost refusal audit: %d %v", rejected, err)
	}
	if _, err = pool.Exec(ctx, `UPDATE vacancy_live_structures SET status='existing' WHERE pin='auto-vacancy-test-b'`); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `UPDATE vacancy_live_generations SET observed_count=2 WHERE source_name='union_structures_171'`); err != nil {
		t.Fatal(err)
	}
	if err = Publish(ctx, pool); err == nil || !strings.Contains(err.Error(), "normalized rows") {
		t.Fatalf("count mismatch admitted: %v", err)
	}
	if _, err = pool.Exec(ctx, `UPDATE vacancy_live_generations SET observed_count=1 WHERE source_name='union_structures_171'`); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `UPDATE vacancy_live_assessments SET parcel_year=2025 WHERE generation_id=(SELECT id FROM vacancy_live_generations WHERE source_name='union_assessed_value_0' AND capture_id=(SELECT capture_id FROM vacancy_latest_observations WHERE source_name='union_assessed_value_0'))`); err != nil {
		t.Fatal(err)
	}
	if err = Publish(ctx, pool); err == nil || !strings.Contains(err.Error(), "no AV rows") {
		t.Fatalf("unobserved AV year admitted: %v", err)
	}
	if err = pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM vacancy_current_validation WHERE source_name='union_structures_171')`).Scan(&siblingValid); err != nil || !siblingValid {
		t.Fatalf("assessment refusal lost the structures result: %v", err)
	}
	if _, err = pool.Exec(ctx, `UPDATE vacancy_live_assessments SET parcel_year=2026 WHERE generation_id=(SELECT id FROM vacancy_live_generations WHERE source_name='union_assessed_value_0' AND capture_id=(SELECT capture_id FROM vacancy_latest_observations WHERE source_name='union_assessed_value_0'))`); err != nil {
		t.Fatal(err)
	}
	if err = Publish(ctx, pool); err != nil {
		t.Fatalf("automatic publish: %v", err)
	}
	var assessments, admissions int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM vacancy_assessments WHERE structure_generation IN (SELECT generation_id FROM vacancy_live_validation WHERE machine_policy_id IS NOT NULL)`).Scan(&assessments); err != nil || assessments < 3 {
		t.Fatalf("assessments %d: %v", assessments, err)
	}
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM vacancy_validation_result r JOIN vacancy_latest_observations h ON h.capture_id=r.capture_id WHERE r.accepted`).Scan(&admissions); err != nil || admissions != 3 {
		t.Fatalf("admissions %d: %v", admissions, err)
	}
	if err = Publish(ctx, pool); err != nil {
		t.Fatalf("idempotent rerun: %v", err)
	}
	var after int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM vacancy_validation_result r JOIN vacancy_latest_observations h ON h.capture_id=r.capture_id WHERE r.accepted`).Scan(&after); err != nil || after != admissions {
		t.Fatalf("rerun re-admitted %d: %v", after, err)
	}
	if _, err = pool.Exec(ctx, `UPDATE vacancy_live_generations SET temporal_uncertain=true WHERE source_name='union_assessed_value_0'`); err != nil {
		t.Fatal(err)
	}
	var currentAssessment bool
	if err = pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM vacancy_current_validation WHERE source_name='union_assessed_value_0')`).Scan(&currentAssessment); err != nil || currentAssessment {
		t.Fatalf("uncertain evidence remained admitted: %t %v", currentAssessment, err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO vacancy_live_validation SELECT * FROM vacancy_live_validation WHERE source_name='union_assessed_value_0' LIMIT 1`); err == nil || !strings.Contains(err.Error(), "current capture protocol") {
		t.Fatalf("direct admission did not reject uncertain evidence: %v", err)
	}
	if err = Publish(ctx, pool); err == nil || !strings.Contains(err.Error(), "temporal uncertainty") {
		t.Fatalf("uncertain evidence published: %v", err)
	}
	if _, err = pool.Exec(ctx, `UPDATE vacancy_live_generations SET temporal_uncertain=false WHERE source_name='union_assessed_value_0'`); err != nil {
		t.Fatal(err)
	}
	if err = Publish(ctx, pool); err != nil {
		t.Fatalf("restored evidence did not publish: %v", err)
	}
	for _, status := range []string{"unmapped", "existing"} {
		if _, err = pool.Exec(ctx, `UPDATE vacancy_live_structures SET status=$1 WHERE pin='auto-vacancy-test-b'`, status); err != nil {
			t.Fatal(err)
		}
		wantCurrent := status == "existing"
		if err = Publish(ctx, pool); (err == nil) != wantCurrent {
			t.Fatalf("recheck %s: %v", status, err)
		}
		var current bool
		if err = pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM vacancy_current_validation WHERE source_name='union_structures_171')`).Scan(&current); err != nil || current != wantCurrent {
			t.Fatalf("after %s: current=%t, error=%v", status, current, err)
		}
	}
	migration, err := os.ReadFile("../../db/migrations/000076_vacancy_automatic_validation.sql")
	if err != nil {
		t.Fatal(err)
	}
	_, down, ok := strings.Cut(string(migration), "-- +goose Down")
	if !ok {
		t.Fatal("missing downgrade")
	}
	downgrade, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = downgrade.Exec(ctx, down)
	if rollbackErr := downgrade.Rollback(ctx); rollbackErr != nil {
		t.Fatal(rollbackErr)
	}
	if err == nil || !strings.Contains(err.Error(), "cannot downgrade after automatic vacancy policy installation") {
		t.Fatalf("downgrade could expose unchecked tiers: %v", err)
	}
	policyData, err := os.ReadFile("testdata/source_policy.json")
	if err != nil {
		t.Fatal(err)
	}
	altered := strings.Replace(string(policyData), "Fixture contract explicitly permits this data use", "Changed same-version terms", 1)
	policyPath := filepath.Join(t.TempDir(), "policy.json")
	for _, invalid := range []struct{ original, replacement string }{
		{"https://example.test/structures-coverage", "https://"},
		{"2026-01-01T00:00:00Z", "2031-01-01T00:00:00Z"},
		{"retired", "existing"},
		{"2026-01-01", "2025-01-01"},
	} {
		input := strings.ReplaceAll(string(policyData), invalid.original, invalid.replacement)
		if err = os.WriteFile(policyPath, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("VACANCY_SOURCE_POLICY_PATH", policyPath)
		if err = Publish(ctx, pool); err == nil || strings.Contains(err.Error(), "same-version") {
			t.Fatalf("expected invalid policy before import for %s: %v", invalid.original, err)
		}
	}
	if err = os.WriteFile(policyPath, []byte(altered), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VACANCY_SOURCE_POLICY_PATH", policyPath)
	if err = Publish(ctx, pool); err == nil || !strings.Contains(err.Error(), "changed same-version") {
		t.Fatalf("mutable policy accepted: %v", err)
	}
	t.Setenv("VACANCY_SOURCE_POLICY_PATH", "testdata/source_policy.json")
	if _, err = pool.Exec(ctx, `UPDATE vacancy_live_generations SET normalized_sha256=repeat('f',64) WHERE source_name='union_structures_171'`); err != nil {
		t.Fatal(err)
	}
	if err = Publish(ctx, pool); err == nil {
		t.Fatal("invalid replay republished")
	}
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM vacancy_assessments a JOIN vacancy_latest_observations h ON h.source_name='union_structures_171' JOIN vacancy_live_generations g ON g.capture_id=h.capture_id AND g.id=a.structure_generation`).Scan(&after); err != nil || after != 0 {
		t.Fatalf("invalid replay retained %d: %v", after, err)
	}
}
