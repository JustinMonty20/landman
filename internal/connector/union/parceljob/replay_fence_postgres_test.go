//go:build postgres

package parceljob

import (
	"context"
	"encoding/json"
	"github.com/JustinMonty20/landman/internal/connector/union"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JustinMonty20/landman/internal/jobs"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestFreshBaselineCaptureReplayFence(t *testing.T) {
	cfg, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(cfg.ConnConfig.Database, "landman_parceljob_test_") {
		t.Fatal("refusing non-disposable database")
	}
	ctx, done := context.WithTimeout(context.Background(), 30*time.Second)
	defer done()
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var db string
	if err = pool.QueryRow(ctx, `SELECT current_database()`).Scan(&db); err != nil || db != cfg.ConnConfig.Database {
		t.Fatal("database mismatch", err)
	}
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	job := Job{Root: root, DSN: os.Getenv("DATABASE_URL"), Quarantine: jobs.NewQuarantineStore(pool)}
	runner, err := jobs.NewRunner(pool)
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := os.ReadFile(filepath.Join("..", "testdata", "parcel-multiple-shells.json"))
	if err != nil {
		t.Fatal(err)
	}
	var source map[string]any
	if err = json.Unmarshal(fixture, &source); err != nil {
		t.Fatal(err)
	}
	attrs := source["attributes"].(map[string]any)
	attrs["OBJECTID"] = 7979797
	attrs["PID"] = "historical-live-a"
	var response []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("returnCountOnly") == "true" {
			if _, err := w.Write([]byte(`{"count":1}`)); err != nil {
				t.Error(err)
			}
			return
		}
		if _, err := w.Write(response); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	job.Source, err = union.NewGISSource(union.GISSourceConfig{BaseURL: server.URL + "/query", RateLimit: 1000})
	if err != nil {
		t.Fatal(err)
	}
	publish := func(fail bool) string {
		t.Helper()
		var e error
		response, e = json.Marshal(map[string]any{"spatialReference": map[string]any{"wkid": 3857}, "features": []any{source}})
		if e != nil {
			t.Fatal(e)
		}
		outcome, _, e := runner.Run(ctx, jobs.Definition{ID: JobID, Kind: jobs.AttemptFullScan, Run: job.Import})
		var capture string
		if fail {
			if e == nil || outcome != jobs.OutcomeFailed {
				t.Fatalf("expected failed B %s %v", outcome, e)
			}
			if e = pool.QueryRow(ctx, `SELECT c.id::text FROM ingest_captures c JOIN job_attempts a ON a.id=c.attempt_id WHERE a.job_id=$1 AND a.outcome='failed' ORDER BY a.started_at DESC LIMIT 1`, JobID).Scan(&capture); e != nil {
				t.Fatal(e)
			}
		} else if e != nil || (outcome != jobs.OutcomeSuccess && outcome != jobs.OutcomeSuccessWithQuarantine) {
			t.Fatalf("publication %s %v", outcome, e)
		}
		if capture == "" {
			if err := pool.QueryRow(ctx, `SELECT c.id::text FROM ingest_captures c JOIN job_attempts a ON a.id=c.attempt_id WHERE a.job_id=$1 ORDER BY a.started_at DESC LIMIT 1`, JobID).Scan(&capture); err != nil {
				t.Fatal(err)
			}
		}
		return capture
	}
	publish(false)
	if _, err = pool.Exec(ctx, `ALTER TABLE parcels ADD CONSTRAINT reject_historical_b CHECK (current_name_1 IS DISTINCT FROM 'HISTORICAL-B')`); err != nil {
		t.Fatal(err)
	}
	attrs["PID"] = "historical-live-a"
	attrs["CURR_NAME1"] = "HISTORICAL-B"
	capture := publish(true)
	if _, err = pool.Exec(ctx, `ALTER TABLE parcels DROP CONSTRAINT reject_historical_b`); err != nil {
		t.Fatal(err)
	}
	attrs["CURR_NAME1"] = "ACME LLC"
	source["geometry"] = nil
	publish(false)
	var beforeCutoff, beforeParcel, beforeEvidence string
	readState := func() (string, string, string) {
		t.Helper()
		var cutoff, parcel, evidence string
		if err := pool.QueryRow(ctx, `SELECT to_jsonb(c)::text FROM parcel_evidence_rejection_cutoff c WHERE source_parcel_id='historical-live-a'`).Scan(&cutoff); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `SELECT to_jsonb(p)::text FROM parcels p WHERE source_parcel_id='historical-live-a'`).Scan(&parcel); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `SELECT to_jsonb(e)::text FROM parcel_evidence_current e WHERE source_parcel_id='historical-live-a'`).Scan(&evidence); err != nil {
			t.Fatal(err)
		}
		return cutoff, parcel, evidence
	}
	beforeCutoff, beforeParcel, beforeEvidence = readState()
	outcome, _, err := runner.Run(ctx, jobs.Definition{ID: JobID, Kind: jobs.AttemptReplay, Run: func(ctx context.Context) (jobs.Result, error) { return job.Replay(ctx, capture) }})
	if err != nil || outcome != jobs.OutcomeSuccess {
		t.Fatalf("stale B replay: %s %v", outcome, err)
	}
	afterCutoff, afterParcel, afterEvidence := readState()
	if beforeCutoff != afterCutoff || beforeParcel != afterParcel || beforeEvidence != afterEvidence {
		t.Fatal("stale B replay changed rejection cutoff or published state")
	}
	var certified bool
	if err := pool.QueryRow(ctx, `SELECT parcel_row_version IS NOT NULL FROM parcel_evidence_current WHERE source_parcel_id='historical-live-a'`).Scan(&certified); err != nil || certified {
		t.Fatalf("stale B recertified C rejection: %t %v", certified, err)
	}
	t.Log("fresh baseline: A published, B failed and retained, C rejected; stale B replay preserved cutoff, parcel and uncertified evidence")
}
