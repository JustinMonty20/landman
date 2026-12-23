//go:build postgres

package vacancyjob

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/JustinMonty20/landman/internal/connector/union"
	"github.com/JustinMonty20/landman/internal/ingest"
	"github.com/JustinMonty20/landman/internal/jobs"
	"github.com/JustinMonty20/landman/internal/taxartifact"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAssessmentRetainedProtocolsAndReplay(t *testing.T) {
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
	if err := pool.QueryRow(ctx, `SELECT current_database()`).Scan(&database); err != nil || !strings.HasPrefix(database, "landman_api_test_") {
		t.Fatalf("refusing database %q: %v", database, err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE vacancy_live_generations,vacancy_source_policy CASCADE; DELETE FROM vacancy_latest_observations`); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := pool.Exec(ctx, `TRUNCATE vacancy_live_generations,vacancy_source_policy CASCADE; DELETE FROM vacancy_latest_observations`); err != nil {
			t.Error(err)
		}
	}()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	store, err := taxartifact.NewLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	runner, err := jobs.NewRunner(pool)
	if err != nil {
		t.Fatal(err)
	}
	engine := ingest.Engine{Pool: pool, Store: store}
	base := "https://offline.invalid/server/rest/services/Property_Tax_Live/Assessed_Value/MapServer/0/query"
	count := func(where string) url.Values {
		return url.Values{"f": {"json"}, "where": {where}, "returnCountOnly": {"true"}}
	}
	page := func(where string) url.Values {
		return url.Values{"f": {"json"}, "where": {where}, "returnGeometry": {"false"}, "outFields": {"*"}, "resultRecordCount": {"2000"}}
	}
	root := union.AssessmentWhere(0, 9223372036854775807)
	v1 := []struct {
		q    url.Values
		body string
	}{
		{count("1=1"), `{"count":1}`},
		{count(root), `{"count":1}`},
		{page(root), `{"features":[{"attributes":{"OBJECTID":7,"parcel_number":"001","parcel_year":2026,"assess_category":"AV","market_building":0}}]}`},
		{count(root), `{"count":1}`},
		{count("1=1"), `{"count":1}`},
	}
	runV1 := func() (string, error) {
		var captureID string
		_, _, err := runner.Run(ctx, jobs.Definition{ID: AssessedValueID, Run: func(ctx context.Context) (jobs.Result, error) {
			attempt, ok := jobs.AttemptID(ctx)
			if !ok {
				return jobs.Result{}, errors.New("missing attempt")
			}
			recorder, err := ingest.NewRecorder(store, "union_assessed_value_0", time.Now().UTC())
			if err != nil {
				return jobs.Result{}, err
			}
			if err = recorder.BindAttempt(AssessedValueID, attempt, "full_scan", 1); err != nil {
				return jobs.Result{}, err
			}
			for _, item := range v1 {
				if err = recorder.RecordHTTP(ctx, base+"?"+item.q.Encode(), union.AssessmentProtocolRevision, 0, 200, true, strings.NewReader(item.body)); err != nil {
					return jobs.Result{}, err
				}
			}
			captureID, err = engine.Ingest(ctx, recorder, &publisher{layer: union.AssessedValueLayer})
			return jobs.Result{Processed: 1}, err
		}})
		return captureID, err
	}
	approve := func(captureID string) error {
		_, err := pool.Exec(ctx, `INSERT INTO vacancy_live_validation(generation_id,capture_id,source_name,normalized_sha256,source_url,terms_evidence,coverage_evidence,count_evidence,snapshot_evidence,source_as_of,selected_reported_av_year)
 SELECT g.id,g.capture_id,g.source_name,g.normalized_sha256,$2,'fixture terms reviewed','fixture county coverage reviewed','fixture count reviewed','fixture stability reviewed',current_date,2026
 FROM vacancy_live_generations g WHERE g.capture_id=$1::uuid`, captureID, base)
		return err
	}
	check := func(captureID string) {
		t.Helper()
		var contract int
		var revision string
		var proof bool
		err := pool.QueryRow(ctx, `SELECT v.capture_contract_version,convert_from(c.manifest,'UTF8'),g.parser_admission_verified AND g.parser_manifest_sha256=c.manifest_sha256 AND digest(c.manifest,'sha256')=c.manifest_sha256
 FROM vacancy_live_validation v JOIN vacancy_live_generations g ON g.id=v.generation_id JOIN ingest_captures c ON c.id=v.capture_id WHERE v.capture_id=$1::uuid`, captureID).Scan(&contract, &revision, &proof)
		if err != nil || contract != 1 || !proof || !strings.Contains(revision, union.AssessmentProtocolRevision) {
			t.Fatalf("v1 approval/proof contract=%d proof=%t error=%v", contract, proof, err)
		}
	}
	original, err := runV1()
	if err != nil {
		t.Fatal(err)
	}
	if err := approve(original); err != nil {
		t.Fatal(err)
	}
	check(original)
	if err := engine.Replay(ctx, original, AssessedValueID, &publisher{layer: union.AssessedValueLayer}); err != nil {
		t.Fatal("old v1 replay failed: ", err)
	}
	check(original)
	t.Logf("baseline, persisted v1 capture=%s, approval/proof/immutability unchanged", original)
	for _, sql := range []string{
		`UPDATE vacancy_live_validation SET terms_evidence='changed' WHERE capture_id=$1::uuid`,
		`UPDATE ingest_captures SET manifest=convert_to('{}','UTF8') WHERE id=$1::uuid`,
	} {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(ctx, sql, original)
		if err == nil {
			t.Fatalf("immutable approved v1 evidence rewritten: %s", sql)
		}
		if e := tx.Rollback(ctx); e != nil {
			t.Fatal(e)
		}
	}
	second, err := runV1()
	if err != nil {
		t.Fatal(err)
	}
	if err := approve(second); err != nil {
		t.Fatal(err)
	}
	check(second)
	t.Logf("subsequent v1 capture=%s admitted on the baseline", second)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case q.Get("returnCountOnly") == "true":
			if _, err := fmt.Fprint(w, `{"count":1}`); err != nil {
				t.Error(err)
			}
		case q.Get("outStatistics") != "":
			if _, err := fmt.Fprint(w, `{"features":[{"attributes":{"row_count":1,"min_objectid":7,"max_objectid":7}}]}`); err != nil {
				t.Error(err)
			}
		default:
			if _, err := fmt.Fprint(w, `{"features":[{"attributes":{"OBJECTID":7,"parcel_number":"001","parcel_year":2026,"assess_category":"AV","market_building":1}}]}`); err != nil {
				t.Error(err)
			}
		}
	}))
	defer server.Close()
	_, _, err = runner.Run(ctx, jobs.Definition{ID: AssessedValueID, Run: func(ctx context.Context) (jobs.Result, error) {
		return importStatisticsFixture(ctx, pool, store, server.Client(), server.URL+"/server/rest/services/Property_Tax_Live/Assessed_Value/MapServer/0/query")
	}})
	if err != nil {
		t.Fatal(err)
	}
	var v2 string
	err = pool.QueryRow(ctx, `SELECT capture_id::text FROM vacancy_latest_observations WHERE source_name='union_assessed_value_0'`).Scan(&v2)
	if err != nil {
		t.Fatal(err)
	}
	var v2source string
	err = pool.QueryRow(ctx, `SELECT split_part(convert_from(c.manifest,'UTF8')::jsonb->'receipts'->0->>'request','?',1) FROM ingest_captures c WHERE id=$1::uuid`, v2).Scan(&v2source)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO vacancy_live_validation(generation_id,capture_id,source_name,normalized_sha256,source_url,terms_evidence,coverage_evidence,count_evidence,snapshot_evidence,source_as_of,selected_reported_av_year)
 SELECT g.id,g.capture_id,g.source_name,g.normalized_sha256,$2,'fixture terms reviewed','fixture county coverage reviewed','fixture count reviewed','fixture stability reviewed',current_date,2026 FROM vacancy_live_generations g WHERE g.capture_id=$1::uuid`, v2, v2source)
	if err != nil {
		t.Fatal("valid v2 admission: ", err)
	}
	t.Logf("subsequent v2 capture=%s admitted on the baseline", v2)
	for _, mutation := range []struct{ name, expr string }{
		{"mixed revision", `jsonb_set(convert_from(manifest,'UTF8')::jsonb,'{receipts,2,revision}','"assessment-count-first-v1"'::jsonb)`},
		{"wrong final receipt", `jsonb_set(convert_from(manifest,'UTF8')::jsonb,'{receipts,4,request}','"https://offline.invalid/wrong/query"'::jsonb)`},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := tx.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
					t.Error(err)
				}
			}()
			var capture string
			sql := `WITH altered AS (SELECT (` + mutation.expr + `)::text AS data FROM ingest_captures WHERE id=$1::uuid)
 INSERT INTO ingest_captures(source_name,observed_at,manifest,manifest_sha256,storage_mode,published_at)
 SELECT 'union_assessed_value_0',now(),convert_to(data,'UTF8'),digest(convert_to(data,'UTF8'),'sha256'),'local',now() FROM altered RETURNING id::text`
			if err = tx.QueryRow(ctx, sql, v2).Scan(&capture); err != nil {
				t.Fatal(err)
			}
			var generation string
			err = tx.QueryRow(ctx, `INSERT INTO vacancy_live_generations(source_name,capture_id,retrieved_at,observed_count,validation_note,normalized_sha256,normalizer_version,parser_admission_verified,parser_manifest_sha256)
 SELECT 'union_assessed_value_0',$1::uuid,now(),1,'synthetic rejection only',repeat('f',64),'vacancy-rows-v1',true,manifest_sha256 FROM ingest_captures WHERE id=$1::uuid RETURNING id::text`, capture).Scan(&generation)
			if err != nil {
				t.Fatal(err)
			}
			_, err = tx.Exec(ctx, `INSERT INTO vacancy_live_validation(generation_id,capture_id,source_name,normalized_sha256,source_url,terms_evidence,coverage_evidence,count_evidence,snapshot_evidence,source_as_of,selected_reported_av_year)
 VALUES($1::uuid,$2::uuid,'union_assessed_value_0',repeat('f',64),$3,'fixture terms','fixture coverage','fixture count','fixture stability',current_date,2026)`, generation, capture, v2source)
			if err == nil || !strings.Contains(err.Error(), "current capture protocol") {
				t.Fatalf("bad v2 admission accepted: %v", err)
			}
			t.Logf("%s rejected on the baseline", mutation.name)
		})
	}
	check(original)
	check(second)
}
