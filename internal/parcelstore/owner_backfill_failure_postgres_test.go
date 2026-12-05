//go:build postgres

package parcelstore_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/JustinMonty20/landman/internal/jobs"
	"github.com/JustinMonty20/landman/internal/parcelstore"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestOwnerBackfillRetainsCommittedProgressAfterBatchFailure(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	config, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(config.ConnConfig.Database, "landman_owner_test_") && config.ConnConfig.Database != "landman_parcelstore_test_ci" {
		t.Fatal("refusing non-task database")
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	prefix := fmt.Sprintf("owner-failure-%d-", time.Now().UnixNano())
	_, err = pool.Exec(ctx, `INSERT INTO parcels(county_id,county_code,source_name,source_parcel_id,current_name_1)
SELECT 'union','union','union_county_gis',$1||n::text,'Jane Doe' FROM generate_series(1,501) n`, prefix)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(context.Background(), `DELETE FROM parcels WHERE source_parcel_id LIKE $1||'%'`, prefix)
	_, err = pool.Exec(ctx, `INSERT INTO parcel_owner_labels(parcel_id,out_of_state_mailing,entity_name_indicator,corporate_name_indicator,classified_at)
SELECT id,'unknown','not_detected','not_detected',now() FROM parcels WHERE source_parcel_id LIKE $1||'%'`, prefix)
	if err != nil {
		t.Fatal(err)
	}
	var lastID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM parcels WHERE source_parcel_id LIKE $1||'%' ORDER BY id DESC LIMIT 1`, prefix).Scan(&lastID); err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `CREATE FUNCTION owner_backfill_failure_fixture() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
IF NEW.parcel_id::text = TG_ARGV[0] THEN RAISE EXCEPTION 'fixture second batch'; END IF;
RETURN NEW;
END $$`)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(context.Background(), `DROP FUNCTION IF EXISTS owner_backfill_failure_fixture() CASCADE`)
	_, err = pool.Exec(ctx, fmt.Sprintf(`CREATE TRIGGER owner_backfill_failure_fixture BEFORE UPDATE ON parcel_owner_labels FOR EACH ROW EXECUTE FUNCTION owner_backfill_failure_fixture('%s')`, lastID))
	if err != nil {
		t.Fatal(err)
	}
	runner, err := jobs.NewRunner(pool)
	if err != nil {
		t.Fatal(err)
	}
	outcome, result, err := runner.Run(ctx, jobs.Definition{ID: parcelstore.OwnerLabelBackfillJobID, Kind: jobs.AttemptReprocess, Run: func(ctx context.Context) (jobs.Result, error) {
		processed, _, err := parcelstore.BackfillOwnerLabels(ctx, pool)
		return jobs.Result{Processed: int(processed)}, err
	}})
	if outcome != jobs.OutcomeFailed || result.Processed != 500 || err == nil || !strings.Contains(err.Error(), lastID) || !strings.Contains(err.Error(), "fixture second batch") {
		t.Fatalf("failed batch outcome=%s progress=%d error=%v", outcome, result.Processed, err)
	}
	var persisted int
	if err := pool.QueryRow(ctx, `SELECT processed_count FROM job_attempts WHERE job_id=$1 ORDER BY started_at DESC LIMIT 1`, parcelstore.OwnerLabelBackfillJobID).Scan(&persisted); err != nil || persisted != 500 {
		t.Fatalf("durable failed attempt progress %d: %v", persisted, err)
	}
	var upgraded int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM parcel_owner_labels l JOIN parcels p ON p.id=l.parcel_id WHERE p.source_parcel_id LIKE $1||'%' AND l.classifier_version=1`, prefix).Scan(&upgraded); err != nil || upgraded != 500 {
		t.Fatalf("committed rows %d: %v", upgraded, err)
	}
	if _, err := pool.Exec(ctx, `DROP TRIGGER owner_backfill_failure_fixture ON parcel_owner_labels`); err != nil {
		t.Fatal(err)
	}
	processed, _, err := parcelstore.BackfillOwnerLabels(ctx, pool)
	if err != nil || processed != 1 {
		t.Fatalf("restart progress %d: %v", processed, err)
	}
}
