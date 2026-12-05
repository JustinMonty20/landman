//go:build postgres

package main

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestOneConnectionConfigurationDoesNotStartJob(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("requires explicitly named disposable DATABASE_URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(config.ConnConfig.Database, "landman_owner_test_") {
		t.Skip("requires explicitly named disposable landman_owner_test_ database")
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var db string
	if err := pool.QueryRow(ctx, `SELECT current_database()`).Scan(&db); err != nil || !strings.HasPrefix(db, "landman_owner_test_") {
		t.Fatal("refusing non-task database")
	}
	var attempts, changed int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM job_attempts WHERE job_id=$1`, "union_parcel_owner_label_backfill").Scan(&attempts); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM parcel_owner_labels WHERE classifier_version=1`).Scan(&changed); err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(ctx, "go", "run", ".")
	separator := "?"
	if strings.Contains(dsn, "?") {
		separator = "&"
	}
	command.Env = append(os.Environ(), "DATABASE_URL="+dsn+separator+"pool_max_conns=1")
	output, runErr := command.CombinedOutput()
	if ctx.Err() != nil || runErr == nil || !strings.Contains(string(output), "pool_max_conns >= 2") {
		t.Fatalf("one-slot command err=%v context=%v output=%s", runErr, ctx.Err(), output)
	}
	var afterAttempts, afterChanged int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM job_attempts WHERE job_id=$1`, "union_parcel_owner_label_backfill").Scan(&afterAttempts); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM parcel_owner_labels WHERE classifier_version=1`).Scan(&afterChanged); err != nil {
		t.Fatal(err)
	}
	if attempts != afterAttempts || changed != afterChanged {
		t.Fatalf("invalid config wrote attempts %d -> %d or labels %d -> %d", attempts, afterAttempts, changed, afterChanged)
	}
}
