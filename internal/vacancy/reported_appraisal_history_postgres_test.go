//go:build postgres

package vacancy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/JustinMonty20/landman/internal/parcelapi"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const legacyAssessmentManifest = `{"source":"union_assessed_value_0","kind":"full_scan","count":1,"receipts":[{"http_status":200,"response_complete":true,"request":"https://atlas.unioncountync.gov/server/rest/services/Property_Tax_Live/Assessed_Value/MapServer/0/query?f=json&returnCountOnly=true&where=1%3D1","revision":"assessment-count-first-v1"},{"http_status":200,"response_complete":true,"request":"https://atlas.unioncountync.gov/server/rest/services/Property_Tax_Live/Assessed_Value/MapServer/0/query?f=json&returnCountOnly=true&where=OBJECTID+%3E%3D+0+AND+OBJECTID+%3C%3D+9223372036854775807","revision":"assessment-count-first-v1"},{"http_status":200,"response_complete":true,"request":"https://atlas.unioncountync.gov/server/rest/services/Property_Tax_Live/Assessed_Value/MapServer/0/query?f=json&outFields=%2A&resultRecordCount=2000&returnGeometry=false&where=OBJECTID+%3E%3D+0+AND+OBJECTID+%3C%3D+9223372036854775807","revision":"assessment-count-first-v1"},{"http_status":200,"response_complete":true,"request":"https://atlas.unioncountync.gov/server/rest/services/Property_Tax_Live/Assessed_Value/MapServer/0/query?f=json&returnCountOnly=true&where=OBJECTID+%3E%3D+0+AND+OBJECTID+%3C%3D+9223372036854775807","revision":"assessment-count-first-v1"},{"http_status":200,"response_complete":true,"request":"https://atlas.unioncountync.gov/server/rest/services/Property_Tax_Live/Assessed_Value/MapServer/0/query?f=json&returnCountOnly=true&where=1%3D1","revision":"assessment-count-first-v1"}]}`

func TestReportedAppraisalHistoryAndInvalidation(t *testing.T) {
	dsn := os.Getenv("API_TEST_DATABASE_URL")
	if dsn == "" || dsn != os.Getenv("DATABASE_URL") {
		t.Fatal("explicit matching disposable DSNs required")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var database string
	if err = pool.QueryRow(ctx, `SELECT current_database()`).Scan(&database); err != nil || !strings.HasPrefix(database, "landman_api_test_") {
		t.Fatalf("refusing database %q: %v", database, err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE vacancy_live_generations,vacancy_source_policy CASCADE; DELETE FROM vacancy_latest_observations`); err != nil {
		t.Fatal(err)
	}
	defer func() {
		for _, sql := range []string{
			`TRUNCATE vacancy_live_generations,vacancy_source_policy CASCADE`,
			`DELETE FROM vacancy_latest_observations`,
			`DELETE FROM parcel_evidence_current WHERE source_parcel_id LIKE 'history-vacancy-test-%'`,
			`DELETE FROM parcels WHERE source_parcel_id='reported-av-history' OR source_parcel_id LIKE 'history-vacancy-test-%'`,
			`DELETE FROM parcel_evidence_observations WHERE artifact_id='history-vacancy-publication-test'`,
		} {
			if _, err := pool.Exec(ctx, sql); err != nil {
				t.Error(err)
			}
		}
	}()
	seedReportedAVHistory(t, ctx, pool)
	checkReportedAVHistory(t, ctx, pool)
}

func seedReportedAVHistory(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(ctx, `INSERT INTO vacancy_source_policy(source_name,version,source_url,source_as_of,valid_from,valid_until,coverage_evidence,coverage_reference,terms_evidence,terms_reference,snapshot_evidence,snapshot_reference,effective_av_year)
VALUES('union_assessed_value_0',1,'https://atlas.unioncountync.gov/server/rest/services/Property_Tax_Live/Assessed_Value/MapServer/0/query',current_date,date_trunc('day',now()),date_trunc('day',now())+interval '2 days','legacy county coverage','https://example.test/coverage','legacy terms','https://example.test/terms','legacy snapshot','https://example.test/snapshot',extract(year from current_date)::integer)`); err != nil {
		t.Fatal(err)
	}
	for ordinal := 1; ordinal <= 3; ordinal++ {
		createLegacyAssessmentGeneration(t, ctx, pool, ordinal, true, true)
	}
	var validations, accepted int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM vacancy_live_validation WHERE source_name='union_assessed_value_0'`).Scan(&validations); err != nil || validations != 3 {
		t.Fatalf("legacy validations=%d: %v", validations, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM vacancy_validation_result WHERE source_name='union_assessed_value_0' AND accepted`).Scan(&accepted); err != nil || accepted != 3 {
		t.Fatalf("legacy accepted results=%d: %v", accepted, err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO parcels(county_id,county_code,source_name,source_parcel_id,parcel_number,shape)
VALUES('union','179','union_county_gis','reported-av-history','reported-av-history',ST_MakeEnvelope(0,0,1,1,3857));
INSERT INTO vacancy_assessments(parcel_id,tier,rule_version,parcel_generation,structure_generation,assessment_generation,facts,reason)
SELECT p.id,'unknown',1,'retained-history',v.generation_id,v.generation_id,
jsonb_build_object('reported_av_year',v.selected_reported_av_year,'building_value',0),'legacy published tier'
FROM parcels p CROSS JOIN vacancy_live_validation v
JOIN vacancy_latest_observations h ON h.source_name=v.source_name AND h.capture_id=v.capture_id
WHERE p.source_parcel_id='reported-av-history' AND v.source_name='union_assessed_value_0'`); err != nil {
		t.Fatal(err)
	}
	t.Log("seeded baseline with three immutable admitted assessment histories and published legacy facts")
}

func createLegacyAssessmentGeneration(t *testing.T, ctx context.Context, pool *pgxpool.Pool, ordinal int, addRow, admit bool) string {
	t.Helper()
	hash := strings.Repeat(fmt.Sprintf("%x", ordinal), 64)
	var captureID, generationID string
	if err := pool.QueryRow(ctx, `INSERT INTO ingest_captures(source_name,observed_at,manifest,manifest_sha256,storage_mode,published_at)
VALUES('union_assessed_value_0',now()-($2::integer*interval '1 minute'),convert_to($1,'UTF8'),digest(convert_to($1,'UTF8'),'sha256'),'local',now()) RETURNING id::text`, legacyAssessmentManifest, max(4-ordinal, 0)).Scan(&captureID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO vacancy_live_generations(source_name,capture_id,retrieved_at,observed_count,validation_note,normalized_sha256,normalizer_version,parser_admission_verified,parser_manifest_sha256)
SELECT source_name,id,observed_at,1,'legacy migration fixture',$2,'vacancy-rows-v1',true,manifest_sha256 FROM ingest_captures WHERE id=$1::uuid RETURNING id::text`, captureID, hash).Scan(&generationID); err != nil {
		t.Fatal(err)
	}
	if addRow {
		if _, err := pool.Exec(ctx, `INSERT INTO vacancy_live_assessments(generation_id,ordinal,object_id,parcel_number,parcel_year,assess_category,market_building)
VALUES($1::uuid,1,$2,'reported-av-history',extract(year from current_date)::integer,'AV',0)`, generationID, fmt.Sprintf("legacy-%d", ordinal)); err != nil {
			t.Fatal(err)
		}
	}
	if !admit {
		return generationID
	}
	if _, err := pool.Exec(ctx, `INSERT INTO vacancy_latest_observations(source_name,capture_id,observed_at)
SELECT source_name,id,observed_at FROM ingest_captures WHERE id=$1::uuid
ON CONFLICT(source_name) DO UPDATE SET capture_id=EXCLUDED.capture_id,observed_at=EXCLUDED.observed_at`, captureID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO vacancy_live_validation(generation_id,capture_id,source_name,normalized_sha256,source_url,terms_evidence,coverage_evidence,count_evidence,snapshot_evidence,source_as_of,effective_av_year,selected_reported_av_year,machine_policy_id)
SELECT g.id,g.capture_id,g.source_name,g.normalized_sha256,p.source_url,'legacy terms','legacy county coverage','legacy count','legacy snapshot',p.source_as_of,p.effective_av_year,extract(year from current_date)::integer,p.id
FROM vacancy_live_generations g CROSS JOIN vacancy_source_policy p
WHERE g.id=$1::uuid AND p.source_name=g.source_name AND p.version=1`, generationID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO vacancy_validation_result(source_name,generation_id,capture_id,normalized_sha256,policy_id,policy_version,accepted,reason,proof)
SELECT v.source_name,v.generation_id,v.capture_id,v.normalized_sha256,p.id,p.version,true,'legacy_accept',jsonb_build_object('legacy_ordinal',$2::integer,'selected_reported_av_year',v.selected_reported_av_year)
FROM vacancy_live_validation v JOIN vacancy_source_policy p ON p.id=v.machine_policy_id WHERE v.generation_id=$1::uuid`, generationID, ordinal); err != nil {
		t.Fatal(err)
	}
	return generationID
}

func rollbackHistoryTest(t *testing.T, ctx context.Context, tx pgx.Tx) {
	t.Helper()
	if err := tx.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		t.Errorf("roll back history test transaction: %v", err)
	}
}

func checkReportedAVHistory(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	var year int
	if err := pool.QueryRow(ctx, `SELECT extract(year from current_date)::integer`).Scan(&year); err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 3)
	for ordinal := 1; ordinal <= 3; ordinal++ {
		hash := strings.Repeat(fmt.Sprintf("%x", ordinal), 64)
		var selected, backfills, accepted int
		if err := pool.QueryRow(ctx, `SELECT v.generation_id::text,coalesce(v.selected_reported_av_year,-1),
count(*) FILTER (WHERE r.reason='accepted_migration_backfill'),count(*) FILTER (WHERE r.accepted)
FROM vacancy_live_validation v JOIN vacancy_validation_result r ON r.generation_id=v.generation_id
WHERE v.normalized_sha256=$1 GROUP BY v.generation_id,v.selected_reported_av_year`, hash).Scan(&ids[ordinal-1], &selected, &backfills, &accepted); err != nil {
			t.Fatal(err)
		}
		if selected != year || backfills != 0 || accepted != 1 {
			t.Fatalf("retained generation %d selected=%d backfills=%d accepted=%d", ordinal, selected, backfills, accepted)
		}

	}

	var reportedYear int
	var legacyKey, preservedValue bool
	if err := pool.QueryRow(ctx, `SELECT (facts->>'reported_av_year')::integer,
facts ? 'effective_av_year',facts @> '{"building_value":0}'::jsonb
FROM vacancy_assessments WHERE assessment_generation=$1::uuid`, ids[2]).Scan(&reportedYear, &legacyKey, &preservedValue); err != nil || reportedYear != year || legacyKey || !preservedValue {
		t.Fatalf("published facts before Publish: reported year=%d legacy key=%t preserved value=%t: %v", reportedYear, legacyKey, preservedValue, err)
	}

	unadmitted := createLegacyAssessmentGeneration(t, ctx, pool, 4, false, false)
	guard, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer rollbackHistoryTest(t, ctx, guard)
	if _, err = guard.Exec(ctx, `CREATE FUNCTION vacancy_test_forbid_derived_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'unexpected derived-table delete'; END $$;
CREATE TRIGGER vacancy_test_forbid_derived_delete_trigger BEFORE DELETE ON vacancy_assessments
FOR EACH STATEMENT EXECUTE FUNCTION vacancy_test_forbid_derived_delete();`); err != nil {
		t.Fatal(err)
	}
	if _, err = guard.Exec(ctx, `INSERT INTO vacancy_live_assessments(generation_id,ordinal,object_id,parcel_number,parcel_year,assess_category,market_building)
VALUES($1::uuid,1,'unadmitted','reported-av-unadmitted',extract(year from current_date)::integer,'AV',0)`, unadmitted); err != nil {
		t.Fatalf("unadmitted insert touched derived assessments: %v", err)
	}
	if _, err = guard.Exec(ctx, `DROP TRIGGER vacancy_test_forbid_derived_delete_trigger ON vacancy_assessments; DROP FUNCTION vacancy_test_forbid_derived_delete()`); err != nil {
		t.Fatal(err)
	}
	if err = guard.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var derived int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM vacancy_assessments WHERE assessment_generation=$1::uuid`, ids[2]).Scan(&derived); err != nil || derived != 1 {
		t.Fatalf("unadmitted insert changed published tier rows=%d: %v", derived, err)
	}

	refusal, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer rollbackHistoryTest(t, ctx, refusal)
	if _, err = refusal.Exec(ctx, `UPDATE vacancy_latest_observations h SET capture_id=g.capture_id,observed_at=c.observed_at
FROM vacancy_live_generations g JOIN ingest_captures c ON c.id=g.capture_id
WHERE h.source_name='union_assessed_value_0' AND g.id=$1::uuid`, unadmitted); err != nil {
		t.Fatal(err)
	}
	if _, err = refusal.Exec(ctx, `INSERT INTO vacancy_live_validation(generation_id,capture_id,source_name,normalized_sha256,source_url,terms_evidence,coverage_evidence,count_evidence,snapshot_evidence,source_as_of,effective_av_year,machine_policy_id)
SELECT g.id,g.capture_id,g.source_name,g.normalized_sha256,p.source_url,'new terms','new county coverage','new count','new snapshot',p.source_as_of,p.effective_av_year,p.id
FROM vacancy_live_generations g CROSS JOIN vacancy_source_policy p
WHERE g.id=$1::uuid AND p.source_name=g.source_name AND p.version=1`, unadmitted); err != nil {
		t.Fatal(err)
	}
	_, err = refusal.Exec(ctx, `SET CONSTRAINTS vacancy_validate_reported_av_year_trigger IMMEDIATE`)
	if rollbackErr := refusal.Rollback(ctx); rollbackErr != nil {
		t.Fatal(rollbackErr)
	}
	if err == nil || !strings.Contains(err.Error(), "newest usable AV year") {
		t.Fatalf("runtime admission accepted a null selected year: %v", err)
	}

	mismatch, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer rollbackHistoryTest(t, ctx, mismatch)
	if _, err = mismatch.Exec(ctx, `UPDATE vacancy_latest_observations h SET capture_id=g.capture_id,observed_at=c.observed_at
FROM vacancy_live_generations g JOIN ingest_captures c ON c.id=g.capture_id
WHERE h.source_name='union_assessed_value_0' AND g.id=$1::uuid`, unadmitted); err != nil {
		t.Fatal(err)
	}
	if _, err = mismatch.Exec(ctx, `INSERT INTO vacancy_live_validation(generation_id,capture_id,source_name,normalized_sha256,source_url,terms_evidence,coverage_evidence,count_evidence,snapshot_evidence,source_as_of,effective_av_year,selected_reported_av_year,machine_policy_id)
SELECT g.id,g.capture_id,g.source_name,g.normalized_sha256,p.source_url,'new terms','new county coverage','new count','new snapshot',p.source_as_of,p.effective_av_year,p.effective_av_year-1,p.id
FROM vacancy_live_generations g CROSS JOIN vacancy_source_policy p
WHERE g.id=$1::uuid AND p.source_name=g.source_name AND p.version=1`, unadmitted); err != nil {
		if !strings.Contains(err.Error(), "vacancy_live_validation_check") {
			t.Fatalf("unexpected mismatched year error: %v", err)
		}
		if rollbackErr := mismatch.Rollback(ctx); rollbackErr != nil {
			t.Fatal(rollbackErr)
		}
	} else {
		if rollbackErr := mismatch.Rollback(ctx); rollbackErr != nil {
			t.Fatal(rollbackErr)
		}
		t.Fatal("runtime admission accepted mismatched effective and selected AV years")
	}

	if _, err = pool.Exec(ctx, `UPDATE vacancy_live_assessments SET parcel_year=parcel_year WHERE generation_id=$1::uuid`, ids[2]); err != nil {
		t.Fatal(err)
	}
	var admitted bool
	if err = pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM vacancy_live_validation WHERE generation_id=$1::uuid)`, ids[2]).Scan(&admitted); err != nil || !admitted {
		t.Fatalf("no-op update invalidated current admission: %t %v", admitted, err)
	}
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM vacancy_assessments WHERE assessment_generation=$1::uuid`, ids[2]).Scan(&derived); err != nil || derived != 1 {
		t.Fatalf("no-op update changed derived rows=%d: %v", derived, err)
	}

	if _, err = pool.Exec(ctx, `INSERT INTO vacancy_live_assessments(generation_id,ordinal,object_id,parcel_number,parcel_year,assess_category,market_building)
VALUES($1::uuid,2,'insert-change','reported-av-history',extract(year from current_date)::integer,'AV',0)`, ids[0]); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `DELETE FROM vacancy_live_assessments WHERE generation_id=$1::uuid AND ordinal=1`, ids[1]); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids[:2] {
		if err = pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM vacancy_live_validation WHERE generation_id=$1::uuid)`, id).Scan(&admitted); err != nil || admitted {
			t.Fatalf("insert/delete change retained admission %s: %t %v", id, admitted, err)
		}
	}
	if _, err = pool.Exec(ctx, `UPDATE vacancy_live_assessments SET parcel_year=parcel_year-1 WHERE generation_id=$1::uuid`, ids[2]); err != nil {
		t.Fatal(err)
	}
	if err = pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM vacancy_live_validation WHERE generation_id=$1::uuid)`, ids[2]).Scan(&admitted); err != nil || admitted {
		t.Fatalf("changed update retained admission: %t %v", admitted, err)
	}
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM vacancy_assessments WHERE assessment_generation=$1::uuid`, ids[2]).Scan(&derived); err != nil || derived != 0 {
		t.Fatalf("changed admitted row retained derived rows=%d: %v", derived, err)
	}
	checkTruncateInvalidation(t, ctx, pool, year)
	t.Log("baseline preserved retained admissions, skipped derived deletes for unadmitted inserts, and invalidated admitted INSERT/UPDATE/DELETE/TRUNCATE changes")
	legacyHead := createLegacyAssessmentGeneration(t, ctx, pool, 7, true, true)
	var eligible bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM vacancy_current_validation WHERE generation_id=$1::uuid)`, legacyHead).Scan(&eligible); err != nil || eligible {
		t.Fatalf("legacy policy admission served as automatic validation: eligible=%t: %v", eligible, err)
	}
	if err := validateSources(ctx, pool); err != nil {
		t.Fatalf("replace legacy admission: %v", err)
	}
	var historical, current int
	if err := pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE accepted AND policy_id IS NOT NULL),
 count(*) FILTER (WHERE accepted AND policy_id IS NULL AND policy_version=2)
 FROM vacancy_validation_result WHERE generation_id=$1::uuid`, legacyHead).Scan(&historical, &current); err != nil || historical != 1 || current != 1 {
		t.Fatalf("legacy evidence lost or not replaced: historical=%d current=%d: %v", historical, current, err)
	}
	if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM vacancy_current_validation
 WHERE generation_id=$1::uuid AND machine_policy_id IS NULL AND source_as_of IS NULL)`, legacyHead).Scan(&eligible); err != nil || !eligible {
		t.Fatalf("replaced legacy admission not current: %t: %v", eligible, err)
	}
	checkReportedAVPublication(t, ctx, pool)
}

func checkReportedAVPublication(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	fixture, err := os.ReadFile("testdata/publication.sql")
	if err != nil {
		t.Fatal(err)
	}
	fixtureText := strings.ReplaceAll(string(fixture), "vacancy-test-", "history-vacancy-test-")
	fixtureText = strings.ReplaceAll(fixtureText, "vacancy-publication-test", "history-vacancy-publication-test")
	approval := regexp.MustCompile(`(?s)INSERT INTO vacancy_live_validation\(.*?;`)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer rollbackHistoryTest(t, ctx, tx)
	if _, err = tx.Exec(ctx, approval.ReplaceAllString(fixtureText, "")); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err = Publish(ctx, pool); err != nil {
		t.Fatalf("publish from baseline: %v", err)
	}
	var parcelID string
	if err = pool.QueryRow(ctx, `SELECT id::text FROM parcels WHERE source_parcel_id='history-vacancy-test-a'`).Scan(&parcelID); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	parcelapi.New(pool).ServeHTTP(response, httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/parcels/"+parcelID+"/vacancy", nil))
	var result struct {
		Available bool                       `json:"available"`
		Facts     map[string]json.RawMessage `json:"facts"`
	}
	if err = json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || !result.Available || string(result.Facts["reported_av_year"]) != "2026" || result.Facts["effective_av_year"] != nil {
		t.Fatalf("vacancy API after upgraded Publish: status=%d body=%s", response.Code, response.Body.String())
	}
}

func checkTruncateInvalidation(t *testing.T, ctx context.Context, pool *pgxpool.Pool, year int) {
	t.Helper()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer rollbackHistoryTest(t, ctx, tx)

	// Re-admit a current assessment generation and verify TRUNCATE invalidates it and derived rows.
	var captureID, assessGenID string
	hash := strings.Repeat("5", 64)
	if err = tx.QueryRow(ctx, `INSERT INTO ingest_captures(source_name,observed_at,manifest,manifest_sha256,storage_mode,published_at)
VALUES('union_assessed_value_0',now(),convert_to($1,'UTF8'),digest(convert_to($1,'UTF8'),'sha256'),'local',now()) RETURNING id::text`, legacyAssessmentManifest).Scan(&captureID); err != nil {
		t.Fatal(err)
	}
	if err = tx.QueryRow(ctx, `INSERT INTO vacancy_live_generations(source_name,capture_id,retrieved_at,observed_count,validation_note,normalized_sha256,normalizer_version,parser_admission_verified,parser_manifest_sha256)
SELECT source_name,id,observed_at,1,'truncate assessment fixture',$2,'vacancy-rows-v1',true,manifest_sha256 FROM ingest_captures WHERE id=$1::uuid RETURNING id::text`, captureID, hash).Scan(&assessGenID); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO vacancy_live_assessments(generation_id,ordinal,object_id,parcel_number,parcel_year,assess_category,market_building)
VALUES($1::uuid,1,'truncate-assess','reported-av-history',$2,'AV',0)`, assessGenID, year); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO vacancy_latest_observations(source_name,capture_id,observed_at)
SELECT source_name,id,observed_at FROM ingest_captures WHERE id=$1::uuid
ON CONFLICT(source_name) DO UPDATE SET capture_id=EXCLUDED.capture_id,observed_at=EXCLUDED.observed_at`, captureID); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO vacancy_live_validation(generation_id,capture_id,source_name,normalized_sha256,source_url,terms_evidence,coverage_evidence,count_evidence,snapshot_evidence,source_as_of,selected_reported_av_year,machine_policy_id)
SELECT g.id,g.capture_id,g.source_name,g.normalized_sha256,p.source_url,'legacy terms','legacy county coverage','legacy count','legacy snapshot',NULL,$2,NULL
FROM vacancy_live_generations g CROSS JOIN vacancy_source_policy p
WHERE g.id=$1::uuid AND p.source_name=g.source_name AND p.version=1`, assessGenID, year); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO vacancy_validation_result(source_name,generation_id,capture_id,normalized_sha256,policy_id,policy_version,accepted,reason,proof)
SELECT v.source_name,v.generation_id,v.capture_id,v.normalized_sha256,NULL,2,true,'truncate_fixture',jsonb_build_object('selected_reported_av_year',$2::integer)
FROM vacancy_live_validation v WHERE v.generation_id=$1::uuid`, assessGenID, year); err != nil {
		t.Fatal(err)
	}

	// Admit a structure generation and attach a derived vacancy_assessments row referencing both.
	const structManifest = `{"source":"union_structures_171","kind":"full_scan","count":1,"receipts":[{"http_status":200,"response_complete":true,"request":"https://atlas.unioncountync.gov/server/rest/services/OperationalLayers/MapServer/171/query?f=json&returnCountOnly=true&where=1%3D1"},{"http_status":200,"response_complete":true,"request":"https://atlas.unioncountync.gov/server/rest/services/OperationalLayers/MapServer/171/query?f=json&returnIdsOnly=true&where=1%3D1"},{"http_status":200,"response_complete":true,"request":"https://atlas.unioncountync.gov/server/rest/services/OperationalLayers/MapServer/171/query?f=json&resultOffset=0&where=1%3D1"},{"http_status":200,"response_complete":true,"request":"https://atlas.unioncountync.gov/server/rest/services/OperationalLayers/MapServer/171/query?f=json&returnIdsOnly=true&where=1%3D1"},{"http_status":200,"response_complete":true,"request":"https://atlas.unioncountync.gov/server/rest/services/OperationalLayers/MapServer/171/query?f=json&returnCountOnly=true&where=1%3D1"}]}`
	if _, err = tx.Exec(ctx, `INSERT INTO vacancy_source_policy(source_name,version,source_url,source_as_of,valid_from,valid_until,coverage_evidence,coverage_reference,terms_evidence,terms_reference,snapshot_evidence,snapshot_reference,status_evidence,current_statuses,other_statuses)
VALUES('union_structures_171',1,'https://atlas.unioncountync.gov/server/rest/services/OperationalLayers/MapServer/171/query',current_date,date_trunc('day',now()),date_trunc('day',now())+interval '2 days','legacy county coverage','https://example.test/coverage','legacy terms','https://example.test/terms','legacy snapshot','https://example.test/snapshot','active structures',ARRAY['ACTIVE'],ARRAY['DEMOLISHED'])`); err != nil {
		t.Fatal(err)
	}
	var structCaptureID, structGenID string
	structHash := strings.Repeat("6", 64)
	if err = tx.QueryRow(ctx, `INSERT INTO ingest_captures(source_name,observed_at,manifest,manifest_sha256,storage_mode,published_at)
VALUES('union_structures_171',now(),convert_to($1,'UTF8'),digest(convert_to($1,'UTF8'),'sha256'),'local',now()) RETURNING id::text`, structManifest).Scan(&structCaptureID); err != nil {
		t.Fatal(err)
	}
	if err = tx.QueryRow(ctx, `INSERT INTO vacancy_live_generations(source_name,capture_id,retrieved_at,observed_count,validation_note,normalized_sha256,normalizer_version,parser_admission_verified,parser_manifest_sha256)
SELECT source_name,id,observed_at,1,'truncate structure fixture',$2,'vacancy-rows-v1',true,manifest_sha256 FROM ingest_captures WHERE id=$1::uuid RETURNING id::text`, structCaptureID, structHash).Scan(&structGenID); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO vacancy_live_structures(generation_id,ordinal,object_id,status,geometry,source_crs)
VALUES($1::uuid,1,'truncate-struct','ACTIVE','{"type":"Point","coordinates":[0,0]}'::jsonb,3857)`, structGenID); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO vacancy_latest_observations(source_name,capture_id,observed_at)
SELECT source_name,id,observed_at FROM ingest_captures WHERE id=$1::uuid
ON CONFLICT(source_name) DO UPDATE SET capture_id=EXCLUDED.capture_id,observed_at=EXCLUDED.observed_at`, structCaptureID); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO vacancy_live_validation(generation_id,capture_id,source_name,normalized_sha256,source_url,terms_evidence,coverage_evidence,count_evidence,snapshot_evidence,status_evidence,source_as_of,current_statuses,machine_policy_id)
SELECT g.id,g.capture_id,g.source_name,g.normalized_sha256,p.source_url,'legacy terms','legacy county coverage','legacy count','legacy snapshot',p.status_evidence,NULL,p.current_statuses,NULL
FROM vacancy_live_generations g CROSS JOIN vacancy_source_policy p
WHERE g.id=$1::uuid AND p.source_name=g.source_name AND p.version=1`, structGenID); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO vacancy_validation_result(source_name,generation_id,capture_id,normalized_sha256,policy_id,policy_version,accepted,reason,proof)
SELECT v.source_name,v.generation_id,v.capture_id,v.normalized_sha256,NULL,2,true,'truncate_fixture','{}'::jsonb
FROM vacancy_live_validation v WHERE v.generation_id=$1::uuid`, structGenID); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO vacancy_assessments(parcel_id,tier,rule_version,parcel_generation,structure_generation,assessment_generation,facts,reason)
SELECT id,'unknown',1,'truncate-history',$1::uuid,$2::uuid,'{}'::jsonb,'truncate check' FROM parcels WHERE source_parcel_id='reported-av-history'`, structGenID, assessGenID); err != nil {
		t.Fatal(err)
	}

	var currentAssess, currentStruct bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM vacancy_current_validation WHERE generation_id=$1::uuid)`, assessGenID).Scan(&currentAssess); err != nil || !currentAssess {
		t.Fatalf("assessment generation not current before truncate: %t %v", currentAssess, err)
	}
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM vacancy_current_validation WHERE generation_id=$1::uuid)`, structGenID).Scan(&currentStruct); err != nil || !currentStruct {
		t.Fatalf("structure generation not current before truncate: %t %v", currentStruct, err)
	}

	if _, err = tx.Exec(ctx, `TRUNCATE vacancy_live_assessments`); err != nil {
		t.Fatal(err)
	}
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM vacancy_current_validation WHERE generation_id=$1::uuid)`, assessGenID).Scan(&currentAssess); err != nil || currentAssess {
		t.Fatalf("truncate vacancy_live_assessments retained current validation: %t %v", currentAssess, err)
	}
	var derived int
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM vacancy_assessments WHERE assessment_generation=$1::uuid`, assessGenID).Scan(&derived); err != nil || derived != 0 {
		t.Fatalf("truncate vacancy_live_assessments retained derived rows=%d: %v", derived, err)
	}
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM vacancy_current_validation WHERE generation_id=$1::uuid)`, structGenID).Scan(&currentStruct); err != nil || !currentStruct {
		t.Fatalf("truncate vacancy_live_assessments unexpectedly invalidated structure validation: %t %v", currentStruct, err)
	}

	if _, err = tx.Exec(ctx, `TRUNCATE vacancy_live_structures`); err != nil {
		t.Fatal(err)
	}
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM vacancy_current_validation WHERE generation_id=$1::uuid)`, structGenID).Scan(&currentStruct); err != nil || currentStruct {
		t.Fatalf("truncate vacancy_live_structures retained current validation: %t %v", currentStruct, err)
	}
}
