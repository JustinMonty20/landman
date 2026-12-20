//go:build postgres

package vacancyjob

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/JustinMonty20/landman/internal/connector/union"
	"github.com/JustinMonty20/landman/internal/jobs"
	"github.com/JustinMonty20/landman/internal/taxartifact"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAssessmentRangeWalkPublicationAndReplay(t *testing.T) {
	dsn := os.Getenv("API_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("disposable database required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var name string
	if err := pool.QueryRow(ctx, `SELECT current_database()`).Scan(&name); err != nil || !strings.HasPrefix(name, "landman_api_test_") {
		t.Fatal("requires disposable database", err)
	}
	for _, sql := range []string{`TRUNCATE vacancy_live_assessments,vacancy_live_structures,vacancy_live_generations CASCADE`, `DELETE FROM vacancy_latest_observations WHERE source_name='union_assessed_value_0'`, `DELETE FROM ingest_replay_attempts WHERE capture_id IN (SELECT id FROM ingest_captures WHERE source_name='union_assessed_value_0')`, `DELETE FROM ingest_captures WHERE source_name='union_assessed_value_0'`} {
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	mode, requests, stats := 0, 0, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		q := r.URL.Query()
		if q.Get("where") == "OBJECTID IS NULL OR OBJECTID < 0" {
			body := `{"features":[]}`
			if mode == 4 {
				body = `{"features":[{"attributes":{"OBJECTID":null,"parcel_number":"invalid-id"}}]}`
			}
			if _, err := fmt.Fprint(w, body); err != nil {
				t.Errorf("write fixture identity domain: %v", err)
			}
			return
		}
		ids := []int64{1, 1, 3}
		if mode == 2 {
			ids = append(ids, 4)
		}
		var response any
		if q.Has("outStatistics") {
			stats++
			n, hi := len(ids), int64(3)
			if mode == 2 {
				hi = 4
			}
			if mode == 1 && stats%2 == 0 {
				n++
				hi = 4
			}
			response = map[string]any{"features": []any{map[string]any{"attributes": map[string]any{"row_count": n, "min_objectid": 1, "max_objectid": hi}}}}
		} else {
			var lo, hi int64
			if n, err := fmt.Sscanf(q.Get("where"), "OBJECTID >= %d AND OBJECTID <= %d", &lo, &hi); err != nil || n != 2 {
				http.Error(w, "invalid fixture range", http.StatusBadRequest)
				return
			}
			var matching []int64
			for _, id := range ids {
				if id >= lo && id <= hi {
					matching = append(matching, id)
				}
			}
			if q.Has("returnCountOnly") {
				response = map[string]any{"count": len(matching)}
			} else {
				if mode == 5 && lo == 1 && hi == 3 {
					matching = []int64{2, 2, 3}
				}
				limited := mode == 6 && lo == 1 && hi == 3
				if limited {
					matching = append(matching, 1)
				}
				if mode == 3 && lo == 1 {
					http.Error(w, "fixture refusal", http.StatusForbidden)
					return
				}
				features := make([]any, 0, len(matching))
				for _, id := range matching {
					features = append(features, map[string]any{"attributes": map[string]any{"OBJECTID": id, "parcel_number": "001", "parcel_year": 2026, "assess_category": "AV", "market_building": 0}})
				}
				response = map[string]any{"features": features, "exceededTransferLimit": limited}
			}
		}
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Errorf("write fixture response: %v", err)
		}
	}))
	defer server.Close()
	source, err := union.NewGISSource(union.GISSourceConfig{BaseURL: server.URL + "/server/rest/services/OperationalLayers/MapServer/215/query", RateLimit: 1000})
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	store, err := taxartifact.NewLocal(root)
	if err != nil {
		t.Fatal(err)
	}
	runner, err := jobs.NewRunner(pool)
	if err != nil {
		t.Fatal(err)
	}
	job := Job{Source: source, Pool: pool, Artifacts: store, Layer: union.AssessedValueLayer}
	run := func() error {
		_, _, err := runner.Run(ctx, jobs.Definition{ID: AssessedValueID, Run: job.Import})
		return err
	}
	latest := func(wantRows int, wantUncertain bool) string {
		t.Helper()
		var capture string
		var rows int
		var uncertain, proof bool
		err := pool.QueryRow(ctx, `SELECT g.capture_id::text,g.observed_count,g.temporal_uncertain,g.parser_admission_verified FROM vacancy_live_generations g JOIN vacancy_latest_observations h ON h.capture_id=g.capture_id WHERE g.source_name='union_assessed_value_0'`).Scan(&capture, &rows, &uncertain, &proof)
		if err != nil || rows != wantRows || uncertain != wantUncertain || !proof {
			t.Fatalf("rows=%d uncertain=%t proof=%t error=%v", rows, uncertain, proof, err)
		}
		return capture
	}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	stable := latest(3, false)
	for _, changedMode := range []int{5, 6} {
		mode = changedMode
		stats = 0
		if err := run(); err != nil {
			t.Fatalf("resolvable source evidence change failed: mode=%d error=%v", mode, err)
		}
		latest(3, true)
	}
	mode = 1
	stats = 0
	if err := run(); err != nil {
		t.Fatalf("normal source change failed: %v", err)
	}
	changed := latest(3, true)
	before := requests
	if err := job.Replay(ctx, changed); err != nil {
		t.Fatal(err)
	}
	if requests != before || latest(3, true) != changed {
		t.Fatal("replay fetched source or changed quality")
	}
	mode = 2
	stats = 0
	if err := run(); err != nil {
		t.Fatal(err)
	}
	current := latest(4, false)
	before = requests
	if err := job.Replay(ctx, stable); err != nil {
		t.Fatal(err)
	}
	if requests != before || latest(4, false) != current {
		t.Fatal("old replay replaced current observation")
	}
	mode = 3
	stats = 0
	if err := run(); err == nil {
		t.Fatal("HTTP refusal accepted")
	}
	if latest(4, false) != current {
		t.Fatal("failed capture replaced current observation")
	}
	var failed string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM ingest_captures WHERE source_name='union_assessed_value_0' AND published_at IS NULL ORDER BY observed_at DESC LIMIT 1`).Scan(&failed); err != nil {
		t.Fatal(err)
	}
	before = requests
	if err := job.Replay(ctx, failed); err == nil {
		t.Fatal("failed capture replay accepted")
	}
	if requests != before || latest(4, false) != current {
		t.Fatal("failed replay fetched or replaced current observation")
	}
	mode = 4
	stats = 0
	if err := run(); err == nil || !strings.Contains(err.Error(), "missing or negative OBJECTID") {
		t.Fatalf("missing source identity accepted: %v", err)
	}
	if latest(4, false) != current {
		t.Fatal("missing identity replaced current observation")
	}
}
