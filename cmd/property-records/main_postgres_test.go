//go:build postgres

package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/JustinMonty20/landman/internal/parcelrecords"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestWorkerClaimsPausedOperationWithoutAPI(t *testing.T) {
	dsn := os.Getenv("RECORDS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("RECORDS_TEST_DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var name string
	if err := pool.QueryRow(ctx, "SELECT current_database()").Scan(&name); err != nil || !strings.HasPrefix(name, "landman_records_test_") {
		t.Fatal("refusing non-disposable database")
	}
	stamp := fmt.Sprint(time.Now().UnixNano())
	var user, state, parcel string
	if err := pool.QueryRow(ctx, `INSERT INTO app_users(google_subject,email,display_name) VALUES($1,$2,'Fixture') RETURNING id::text`, stamp, stamp+"@example.test").Scan(&user); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(context.Background(), `DELETE FROM app_users WHERE id=$1`, user)
	if err := pool.QueryRow(ctx, `INSERT INTO user_lead_states(user_id,name,position) VALUES($1,'Fixture',0) RETURNING id::text`, user).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO parcels(county_id,county_code,source_name,source_parcel_id,parcel_number) VALUES('union','union','union_county_gis',$1,'07084007') RETURNING id::text`, stamp).Scan(&parcel); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(context.Background(), `DELETE FROM parcels WHERE id=$1`, parcel)
	if _, err := pool.Exec(ctx, `INSERT INTO user_parcels(user_id,parcel_id,state_id) VALUES($1,$2,$3)`, user, parcel, state); err != nil {
		t.Fatal(err)
	}
	service := parcelrecords.Service{DB: pool}
	op, err := service.Request(ctx, user, parcel)
	if err != nil {
		t.Fatal(err)
	}
	if tag, err := pool.Exec(ctx, `UPDATE user_parcel_record_settings SET spatialest_paused=true,devnet_paused=true WHERE user_id=$1 AND parcel_id=$2`, user, parcel); err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("pause both fixture sources: rows=%d err=%v", tag.RowsAffected(), err)
	}
	c := config{database: dsn, browser: "/not-used-for-paused-sources", limit: 1, timeout: 10 * time.Second}
	if err := run(ctx, c); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM user_parcel_record_operations WHERE id=$1`, op.ID).Scan(&status); err != nil || status != "partial" {
		t.Fatalf("status=%s err=%v", status, err)
	}
	var attempts int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM user_parcel_record_attempts WHERE operation_id=$1`, op.ID).Scan(&attempts); err != nil || attempts != 0 {
		t.Fatalf("paused sources produced attempts: count=%d err=%v", attempts, err)
	}
	if err := run(ctx, c); err != nil {
		t.Fatalf("empty queue: %v", err)
	}
	stopped, stop := context.WithCancel(ctx)
	stop()
	if err := run(stopped, c); err == nil {
		t.Fatal("canceled worker succeeded")
	}
	t.Run("blocked-finalization", func(t *testing.T) {
		testWorkerDeadline(t, dsn, pool, service, user, parcel, c)
	})
}
