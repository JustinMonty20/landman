//go:build postgres

package taxjob

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"testing"
	"time"
)

func TestForeclosureMembershipPreservesSourceHistory(t *testing.T) {
	ctx := context.Background()
	pool := taxSharedDatabase(t)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := tx.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			t.Error(err)
		}
	}()
	stamp := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	var activeID, retiredID string
	for _, entry := range []struct {
		number    string
		id        *string
		fetchedAt time.Time
	}{{"UPGRADE-ACTIVE", &activeID, stamp}, {"UPGRADE-RETIRED", &retiredID, stamp.Add(-time.Hour)}} {
		if err := tx.QueryRow(ctx, `INSERT INTO tax_foreclosure_cases(county_id,source_name,case_number,parcel_set_sha256,legal_sha256,source_url,file_sha256,fetched_at) VALUES ('union','upgrade_history_test',$1,decode(repeat('a',64),'hex'),decode(repeat('b',64),'hex'),'fixture',decode(repeat('c',64),'hex'),$2) RETURNING id::text`, entry.number, entry.fetchedAt).Scan(entry.id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO tax_file_imports(county_id,source_name,source_url,fetched_at,byte_size,file_sha256,artifact_key,storage_mode,validation_result,active) VALUES ('union','upgrade_history_test','fixture',$1,0,decode(repeat('c',64),'hex'),'tax/upgrade_history_test/sha256/'||repeat('c',64),'local','valid',true)`, stamp); err != nil {
		t.Fatal(err)
	}
	var before int
	var originalHistory string
	if err := tx.QueryRow(ctx, `SELECT count(*), md5(jsonb_agg(to_jsonb(h) ORDER BY h.id)::text) FROM tax_ingest_history h WHERE record_id IN ($1::uuid,$2::uuid)`, activeID, retiredID).Scan(&before, &originalHistory); err != nil || before != 2 {
		t.Fatalf("genuine history before upgrade: %d %v", before, err)
	}
	if _, err := tx.Exec(ctx, `UPDATE tax_foreclosure_cases SET active=true WHERE id=$1`, activeID); err != nil {
		t.Fatal(err)
	}
	var active, retired bool
	if err := tx.QueryRow(ctx, `SELECT active FROM tax_foreclosure_cases WHERE id=$1`, activeID).Scan(&active); err != nil || !active {
		t.Fatalf("active membership: %t %v", active, err)
	}
	if err := tx.QueryRow(ctx, `SELECT active FROM tax_foreclosure_cases WHERE id=$1`, retiredID).Scan(&retired); err != nil || retired {
		t.Fatalf("retired membership: %t %v", retired, err)
	}
	var after int
	var retainedHistory string
	if err := tx.QueryRow(ctx, `SELECT count(*), md5(jsonb_agg(to_jsonb(h) ORDER BY h.id)::text) FROM tax_ingest_history h WHERE record_id IN ($1::uuid,$2::uuid)`, activeID, retiredID).Scan(&after, &retainedHistory); err != nil || after != before+1 || retainedHistory == originalHistory {
		t.Fatalf("membership change did not record history: %d -> %d, fingerprint %s -> %s (%v)", before, after, originalHistory, retainedHistory, err)
	}
	var preserved string
	if err := tx.QueryRow(ctx, `SELECT md5(jsonb_agg(to_jsonb(h) ORDER BY h.id)::text) FROM tax_ingest_history h WHERE record_id IN ($1::uuid,$2::uuid) AND before_value IS NULL`, activeID, retiredID).Scan(&preserved); err != nil || preserved != originalHistory {
		t.Fatalf("membership rewrote prior history: %s -> %s (%v)", originalHistory, preserved, err)
	}
	if _, err := tx.Exec(ctx, `UPDATE tax_foreclosure_cases SET status='confirmed' WHERE id=$1`, activeID); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM tax_ingest_history WHERE record_id=$1`, activeID).Scan(&after); err != nil || after != 3 {
		t.Fatalf("history trigger missing: %d %v", after, err)
	}
}
