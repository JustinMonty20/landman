//go:build postgres

package parcelstore_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestYearBuiltBaselineAndRollback(t *testing.T) {
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE parcels (LIKE public.parcels INCLUDING ALL) ON COMMIT DROP`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO parcels(county_id,county_code,source_name,source_parcel_id,year_built) VALUES
('union','179','fixture','zero',0),('union','179','fixture','lower',1600),
('union','179','fixture','upper',2200),('union','179','fixture','unknown',NULL)`); err != nil {
		t.Fatalf("insert supported years: %v", err)
	}
	for _, year := range []int{-1, 1599, 2201} {
		if _, err := tx.Exec(ctx, "SAVEPOINT invalid_year"); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO parcels(county_id,county_code,source_name,source_parcel_id,year_built)
VALUES('union','179','fixture','invalid',$1)`, year); err == nil {
			t.Fatalf("accepted invalid year %d", year)
		}
		if _, err := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT invalid_year"); err != nil {
			t.Fatal(err)
		}
	}
	migration, err := os.ReadFile("../../db/migrations/000004_parcels.sql")
	if err != nil {
		t.Fatal(err)
	}
	_, down, ok := strings.Cut(string(migration), "-- +goose Down")
	if !ok {
		t.Fatal("missing baseline downgrade")
	}
	if _, err := tx.Exec(ctx, "SAVEPOINT baseline_rollback"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, down); err == nil {
		t.Fatal("baseline downgrade discarded parcel records")
	}
	if _, err := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT baseline_rollback"); err != nil {
		t.Fatal(err)
	}
	var preserved bool
	if err := tx.QueryRow(ctx, `SELECT count(*)=4 AND count(*) FILTER (WHERE year_built=0)=1
AND count(*) FILTER (WHERE year_built IS NULL)=1 AND min(year_built)=0 AND max(year_built)=2200 FROM parcels`).Scan(&preserved); err != nil || !preserved {
		t.Fatalf("refused rollback changed years: preserved=%t error=%v", preserved, err)
	}
}
