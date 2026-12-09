//go:build postgres

package vacancyjob

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JustinMonty20/landman/internal/connector/union"
	"github.com/JustinMonty20/landman/internal/ingest"
	"github.com/JustinMonty20/landman/internal/jobs"
	"github.com/JustinMonty20/landman/internal/taxartifact"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Run before migration 74 and again after migration 74 on the same disposable database.
func TestAssessmentPopulatedV1Upgrade(t *testing.T) {
	stage := os.Getenv("ASSESSMENT_UPGRADE_STAGE")
	if stage == "" {
		t.Skip("two-stage disposable migration check")
	}
	if stage != "before73" && stage != "after74" {
		t.Fatal("invalid upgrade stage")
	}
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
	if err := pool.QueryRow(ctx, `SELECT current_database()`).Scan(&database); err != nil || !strings.HasPrefix(database, "landman_api_test_upgrade_") {
		t.Fatalf("refusing database %q: %v", database, err)
	}
	var version int
	if err := pool.QueryRow(ctx, `SELECT version_id FROM goose_db_version ORDER BY id DESC LIMIT 1`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	want := 73
	if stage == "after74" {
		want = 74
	}
	if version != want {
		t.Fatalf("migration version=%d want=%d", version, want)
	}
	dir := os.Getenv("ASSESSMENT_UPGRADE_STORE")
	if dir == "" {
		t.Fatal("explicit disposable artifact path required")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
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
		{page(root), `{"features":[{"attributes":{"OBJECTID":7,"parcel_number":"001","assess_category":"AV","market_building":0}}]}`},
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
		_, err := pool.Exec(ctx, `INSERT INTO vacancy_live_validation(generation_id,capture_id,source_name,normalized_sha256,source_url,terms_evidence,coverage_evidence,count_evidence,snapshot_evidence,source_as_of,effective_av_year)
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
	if stage == "before73" {
		id, err := runV1()
		if err != nil {
			t.Fatal(err)
		}
		if err := approve(id); err != nil {
			t.Fatal(err)
		}
		check(id)
		t.Logf("pre-upgrade version=73, v1 capture=%s, receipt_count=5, parser proof=true, manual contract=1", id)
		return
	}
	var original string
	err = pool.QueryRow(ctx, `SELECT v.capture_id::text FROM vacancy_live_validation v JOIN ingest_captures c ON c.id=v.capture_id
 WHERE c.source_name='union_assessed_value_0' ORDER BY c.observed_at LIMIT 1`).Scan(&original)
	if err != nil {
		t.Fatal("populated v1 validation missing: ", err)
	}
	check(original)
	if err := engine.Replay(ctx, original, AssessedValueID, &publisher{layer: union.AssessedValueLayer}); err != nil {
		t.Fatal("old v1 replay failed: ", err)
	}
	check(original)
	t.Logf("post-upgrade version=74, persisted v1 capture=%s, approval/proof/immutability unchanged", original)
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
	t.Logf("subsequent v1 capture=%s admitted after version 74", second)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case q.Get("returnCountOnly") == "true":
			fmt.Fprint(w, `{"count":1}`)
		case q.Get("outStatistics") != "":
			fmt.Fprint(w, `{"features":[{"attributes":{"row_count":1,"min_objectid":7,"max_objectid":7}}]}`)
		default:
			fmt.Fprint(w, `{"features":[{"attributes":{"OBJECTID":7,"parcel_number":"001","assess_category":"AV","market_building":1}}]}`)
		}
	}))
	defer server.Close()
	if _, err := x509.ParseCertificate(server.Certificate().Raw); err != nil {
		t.Fatal(err)
	}
	cert := filepath.Join(dir, "fixture-cert.pem")
	if err := os.WriteFile(cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SSL_CERT_FILE", cert)
	source, err := union.NewGISSource(union.GISSourceConfig{BaseURL: server.URL + "/server/rest/services/OperationalLayers/MapServer/215/query", RateLimit: 1000})
	if err != nil {
		t.Fatal(err)
	}
	job := Job{Source: source, Pool: pool, Artifacts: store, Layer: union.AssessedValueLayer}
	_, _, err = runner.Run(ctx, jobs.Definition{ID: AssessedValueID, Run: job.Import})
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
	_, err = pool.Exec(ctx, `INSERT INTO vacancy_live_validation(generation_id,capture_id,source_name,normalized_sha256,source_url,terms_evidence,coverage_evidence,count_evidence,snapshot_evidence,source_as_of,effective_av_year)
 SELECT g.id,g.capture_id,g.source_name,g.normalized_sha256,$2,'fixture terms reviewed','fixture county coverage reviewed','fixture count reviewed','fixture stability reviewed',current_date,2026 FROM vacancy_live_generations g WHERE g.capture_id=$1::uuid`, v2, v2source)
	if err != nil {
		t.Fatal("valid v2 admission: ", err)
	}
	t.Logf("subsequent v2 capture=%s admitted after version 74", v2)
	for _, mutation := range []struct{ name, expr string }{
		{"mixed revision", `jsonb_set(convert_from(manifest,'UTF8')::jsonb,'{receipts,2,revision}','"assessment-count-first-v1"'::jsonb)`},
		{"wrong final receipt", `jsonb_set(convert_from(manifest,'UTF8')::jsonb,'{receipts,4,request}','"https://offline.invalid/wrong/query"'::jsonb)`},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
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
			_, err = tx.Exec(ctx, `INSERT INTO vacancy_live_validation(generation_id,capture_id,source_name,normalized_sha256,source_url,terms_evidence,coverage_evidence,count_evidence,snapshot_evidence,source_as_of,effective_av_year)
 VALUES($1::uuid,$2::uuid,'union_assessed_value_0',repeat('f',64),$3,'fixture terms','fixture coverage','fixture count','fixture stability',current_date,2026)`, generation, capture, v2source)
			if err == nil || !strings.Contains(err.Error(), "current capture protocol") {
				t.Fatalf("bad v2 admission accepted: %v", err)
			}
			t.Logf("%s rejected under version 74", mutation.name)
		})
	}
	check(original)
	check(second)
}
