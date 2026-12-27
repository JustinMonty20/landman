//go:build postgres

package vacancy

import (
	"context"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAutomaticValidationAndReplayFence(t *testing.T) {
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
	type observationHead struct {
		source     string
		captureID  string
		observedAt time.Time
	}
	priorRows, err := pool.Query(ctx, `SELECT source_name,capture_id::text,observed_at FROM vacancy_latest_observations WHERE source_name IN ('union_structures_171','union_assessed_value_0')`)
	if err != nil {
		t.Fatal(err)
	}
	var priorHeads []observationHead
	for priorRows.Next() {
		var h observationHead
		if err = priorRows.Scan(&h.source, &h.captureID, &h.observedAt); err != nil {
			priorRows.Close()
			t.Fatal(err)
		}
		priorHeads = append(priorHeads, h)
	}
	priorRows.Close()
	if err = priorRows.Err(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("testdata/publication.sql")
	if err != nil {
		t.Fatal(err)
	}
	fixtureText := strings.ReplaceAll(string(raw), "vacancy-test-", "auto-vacancy-test-")
	fixtureText = strings.ReplaceAll(fixtureText, "vacancy-publication-test", "auto-vacancy-publication-test")
	approval := regexp.MustCompile(`(?s)INSERT INTO vacancy_live_validation\(.*?;`)
	fixture := approval.ReplaceAllString(fixtureText, "")
	if fixture == fixtureText {
		t.Fatal("missing synthetic approval block")
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, fixture); err != nil {
		tx.Rollback(ctx)
		t.Fatal(err)
	}
	var structGenID, structCaptureID, assessGenID, assessCaptureID string
	if err = tx.QueryRow(ctx, `SELECT id::text,capture_id::text FROM vacancy_test_g WHERE source_name='union_structures_171'`).Scan(&structGenID, &structCaptureID); err != nil {
		if rbErr := tx.Rollback(ctx); rbErr != nil {
			t.Errorf("rollback: %v", rbErr)
		}
		t.Fatal("read structure fixture ids: ", err)
	}
	if err = tx.QueryRow(ctx, `SELECT id::text,capture_id::text FROM vacancy_test_g WHERE source_name='union_assessed_value_0'`).Scan(&assessGenID, &assessCaptureID); err != nil {
		if rbErr := tx.Rollback(ctx); rbErr != nil {
			t.Errorf("rollback: %v", rbErr)
		}
		t.Fatal("read assessment fixture ids: ", err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup := context.Background()
		priorBySource := make(map[string]observationHead, len(priorHeads))
		for _, h := range priorHeads {
			priorBySource[h.source] = h
		}
		for _, pair := range []struct{ source, captureID string }{
			{"union_structures_171", structCaptureID},
			{"union_assessed_value_0", assessCaptureID},
		} {
			if h, ok := priorBySource[pair.source]; ok {
				if _, e := pool.Exec(cleanup, `INSERT INTO vacancy_latest_observations(source_name,capture_id,observed_at) VALUES($1,$2::uuid,$3) ON CONFLICT(source_name) DO UPDATE SET capture_id=EXCLUDED.capture_id,observed_at=EXCLUDED.observed_at`, h.source, h.captureID, h.observedAt); e != nil {
					t.Errorf("restore latest observation %s: %v", pair.source, e)
				}
			} else if _, e := pool.Exec(cleanup, `DELETE FROM vacancy_latest_observations WHERE source_name=$1 AND capture_id=$2::uuid`, pair.source, pair.captureID); e != nil {
				t.Errorf("delete latest observation %s: %v", pair.source, e)
			}
		}
		for _, step := range []struct {
			sql  string
			args []any
		}{
			{`DELETE FROM vacancy_assessments WHERE parcel_id IN (SELECT id FROM parcels WHERE source_parcel_id LIKE 'auto-vacancy-test-%') OR structure_generation=$1::uuid OR assessment_generation=$2::uuid`, []any{structGenID, assessGenID}},
			{`DELETE FROM vacancy_live_shapes WHERE generation_id=$1::uuid`, []any{structGenID}},
			{`DELETE FROM vacancy_live_validation WHERE generation_id IN ($1::uuid,$2::uuid)`, []any{structGenID, assessGenID}},
			{`DELETE FROM vacancy_validation_result WHERE capture_id IN ($1::uuid,$2::uuid)`, []any{structCaptureID, assessCaptureID}},
			{`DELETE FROM vacancy_live_structures WHERE generation_id=$1::uuid`, []any{structGenID}},
			{`DELETE FROM vacancy_live_assessments WHERE generation_id=$1::uuid`, []any{assessGenID}},
			{`DELETE FROM vacancy_live_generations WHERE id IN ($1::uuid,$2::uuid)`, []any{structGenID, assessGenID}},
			{`DELETE FROM ingest_captures WHERE id IN ($1::uuid,$2::uuid)`, []any{structCaptureID, assessCaptureID}},
			{`DELETE FROM parcel_evidence_current WHERE source_parcel_id LIKE 'auto-vacancy-test-%'`, nil},
			{`DELETE FROM parcels WHERE source_parcel_id LIKE 'auto-vacancy-test-%'`, nil},
			{`DELETE FROM parcel_evidence_observations WHERE artifact_id='auto-vacancy-publication-test'`, nil},
		} {
			if _, e := pool.Exec(cleanup, step.sql, step.args...); e != nil {
				t.Errorf("cleanup %s: %v", step.sql, e)
			}
		}
	}()
	var pending int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM vacancy_validation_result r JOIN vacancy_latest_observations h ON h.capture_id=r.capture_id WHERE r.reason='pending_validation'`).Scan(&pending); err != nil || pending != 2 {
		t.Fatalf("pending captures %d: %v", pending, err)
	}
	assertCurrent := func(structures, assessments bool) {
		t.Helper()
		var hasStructures, hasAssessments bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM vacancy_current_validation WHERE generation_id=$1::uuid),
 EXISTS(SELECT 1 FROM vacancy_current_validation WHERE generation_id=$2::uuid)`, structGenID, assessGenID).Scan(&hasStructures, &hasAssessments); err != nil || hasStructures != structures || hasAssessments != assessments {
			t.Fatalf("current structures=%t assessment=%t, want %t/%t: %v", hasStructures, hasAssessments, structures, assessments, err)
		}
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	publish := func() {
		t.Helper()
		if err := Publish(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	assertRefusal := func(capture, reason string) {
		t.Helper()
		var got string
		if err := pool.QueryRow(ctx, `SELECT reason FROM vacancy_validation_result WHERE capture_id=$1::uuid
 AND NOT accepted AND policy_id IS NULL AND policy_version=2 ORDER BY id DESC LIMIT 1`, capture).Scan(&got); err != nil || !strings.Contains(got, reason) {
			t.Fatalf("refusal %q, want %q: %v", got, reason, err)
		}
	}

	// A worker clock ahead of PostgreSQL must refuse only its source.
	exec(`UPDATE vacancy_live_generations SET retrieved_at=now()+interval '5 minutes' WHERE id=$1::uuid`, assessGenID)
	if result, err := Run(ctx, pool); err != nil || result.Processed < 3 {
		t.Fatalf("clock skew blocked independent publication: result=%+v error=%v", result, err)
	}
	assertCurrent(true, false)
	assertRefusal(assessCaptureID, "vacancy validation must bind an unchanged live generation")
	var parcelOnly, siblingFootprint bool
	if err = pool.QueryRow(ctx, `SELECT
EXISTS(SELECT 1 FROM vacancy_assessments a JOIN parcels p ON p.id=a.parcel_id WHERE p.source_parcel_id='auto-vacancy-test-a' AND a.facts->>'parcel_signal'='supports' AND a.assessment_generation IS NULL),
EXISTS(SELECT 1 FROM vacancy_assessments a JOIN parcels p ON p.id=a.parcel_id WHERE p.source_parcel_id='auto-vacancy-test-b' AND a.structure_generation=$1::uuid AND a.facts->>'structure_signal'='opposes')`, structGenID).Scan(&parcelOnly, &siblingFootprint); err != nil || !parcelOnly || !siblingFootprint {
		t.Fatalf("refused source suppressed parcel or sibling evidence: parcel=%t sibling=%t: %v", parcelOnly, siblingFootprint, err)
	}
	exec(`UPDATE vacancy_live_generations SET retrieved_at=now()-interval '1 minute' WHERE id=$1::uuid`, assessGenID)
	exec(`DELETE FROM vacancy_latest_observations WHERE capture_id=$1::uuid`, structCaptureID)
	publish()
	assertCurrent(false, true)
	var partial int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM vacancy_assessments
 WHERE assessment_generation=$1::uuid AND structure_generation IS NULL`, assessGenID).Scan(&partial); err != nil || partial < 3 {
		t.Fatalf("partial assessments=%d: %v", partial, err)
	}
	exec(`INSERT INTO vacancy_latest_observations(source_name,capture_id,observed_at)
 SELECT source_name,id,observed_at FROM ingest_captures WHERE id=$1::uuid`, structCaptureID)
	exec(`DELETE FROM vacancy_live_structures WHERE generation_id=$1::uuid`, structGenID)
	publish()
	assertCurrent(false, true)
	assertRefusal(structCaptureID, "normalized rows")

	exec(`INSERT INTO vacancy_live_structures(generation_id,ordinal,object_id,pin,status,geometry,source_crs)
 VALUES($1::uuid,1,'1','auto-vacancy-test-b','unmapped','{"rings":[[[10,1],[15,1],[15,5],[10,5],[10,1]]]}',3857)`, structGenID)
	exec(`UPDATE vacancy_live_assessments
 SET parcel_year=CASE ordinal WHEN 1 THEN 2027 WHEN 2 THEN 2026 WHEN 3 THEN 2028 ELSE 10000 END,
 assess_category=CASE WHEN ordinal=3 THEN 'PY' ELSE 'AV' END WHERE generation_id=$1::uuid`, assessGenID)
	publish()
	assertCurrent(true, true)
	var reportedYear, proofYear int
	var hasSourceDate bool
	if err = pool.QueryRow(ctx, `SELECT v.selected_reported_av_year,(r.proof->>'selected_reported_av_year')::int,v.source_as_of IS NOT NULL
 FROM vacancy_current_validation v JOIN vacancy_validation_result r USING (generation_id)
 WHERE v.generation_id=$1::uuid AND r.accepted AND r.policy_id IS NULL AND r.policy_version=2
 ORDER BY r.id DESC LIMIT 1`, assessGenID).Scan(&reportedYear, &proofYear, &hasSourceDate); err != nil || reportedYear != 2027 || proofYear != reportedYear || hasSourceDate {
		t.Fatalf("reported AV year=%d proof year=%d source date=%t: %v", reportedYear, proofYear, hasSourceDate, err)
	}
	var scansAssessmentRows bool
	if err = pool.QueryRow(ctx, `SELECT pg_get_viewdef('vacancy_current_validation'::regclass) LIKE '%vacancy_live_assessments%'`).Scan(&scansAssessmentRows); err != nil || scansAssessmentRows {
		t.Fatalf("current validation repeats assessment-row selection: %t %v", scansAssessmentRows, err)
	}
	var tier string
	if err = pool.QueryRow(ctx, `SELECT a.tier FROM vacancy_assessments a JOIN parcels p ON p.id=a.parcel_id
 WHERE p.source_parcel_id='auto-vacancy-test-b'`).Scan(&tier); err != nil || tier != "low" {
		t.Fatalf("older appraisal or unknown overlapping status blocked parcel votes: tier=%q: %v", tier, err)
	}

	exec(`UPDATE vacancy_live_assessments SET parcel_year=parcel_year WHERE generation_id=$1::uuid`, assessGenID)
	assertCurrent(true, true)
	var acceptedBefore, acceptedAfter int
	acceptedCount := `SELECT count(*) FROM vacancy_validation_result WHERE generation_id IN ($1::uuid,$2::uuid) AND accepted`
	if err = pool.QueryRow(ctx, acceptedCount, structGenID, assessGenID).Scan(&acceptedBefore); err != nil {
		t.Fatal(err)
	}
	publish()
	if err = pool.QueryRow(ctx, acceptedCount, structGenID, assessGenID).Scan(&acceptedAfter); err != nil || acceptedAfter != acceptedBefore {
		t.Fatalf("rerun re-admitted captures: %d -> %d: %v", acceptedBefore, acceptedAfter, err)
	}
	exec(`UPDATE vacancy_live_generations SET temporal_uncertain=true WHERE id=$1::uuid`, assessGenID)
	assertCurrent(true, false)
	if _, err = pool.Exec(ctx, `INSERT INTO vacancy_live_validation SELECT * FROM vacancy_live_validation WHERE generation_id=$1::uuid LIMIT 1`, assessGenID); err == nil || !strings.Contains(err.Error(), "current capture protocol") {
		t.Fatalf("direct admission did not reject uncertain evidence: %v", err)
	}
	publish()
	assertRefusal(assessCaptureID, "temporal uncertainty")
	exec(`UPDATE vacancy_live_generations SET temporal_uncertain=false WHERE id=$1::uuid`, assessGenID)
	publish()
	assertCurrent(true, true)
	exec(`UPDATE vacancy_live_assessments SET assess_category='PY' WHERE generation_id=$1::uuid`, assessGenID)
	publish()
	assertCurrent(true, false)
	assertRefusal(assessCaptureID, "usable reported AV year")

	exec(`UPDATE vacancy_live_generations SET normalized_sha256=repeat('f',64) WHERE id=$1::uuid`, structGenID)
	publish()
	assertCurrent(false, false)
	assertRefusal(structCaptureID, "replay changed previously validated normalized proof")
	var retained int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM vacancy_assessments WHERE structure_generation=$1::uuid OR assessment_generation=$2::uuid`, structGenID, assessGenID).Scan(&retained); err != nil || retained != 0 {
		t.Fatalf("invalid replay retained %d: %v", retained, err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err = Publish(canceled, pool); !errors.Is(err, context.Canceled) {
		t.Fatalf("publication swallowed database cancellation: %v", err)
	}
}
