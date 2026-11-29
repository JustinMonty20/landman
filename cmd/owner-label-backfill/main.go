// Command owner-label-backfill classifies already stored Union GIS parcels without source requests.
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/JustinMonty20/landman/internal/jobs"
	"github.com/JustinMonty20/landman/internal/parcelstore"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("DATABASE_URL required")
	}
	ctx := context.Background()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		log.Fatal(err)
	}
	if config.MaxConns < 2 {
		log.Fatal("owner-label-backfill requires pool_max_conns >= 2 (job runner reserves one connection)")
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	if err = pool.Ping(ctx); err != nil {
		log.Fatal(err)
	}
	runner, err := jobs.NewRunner(pool)
	if err != nil {
		log.Fatal(err)
	}
	const jobID = parcelstore.OwnerLabelBackfillJobID
	if err := runner.RecoverInterrupted(ctx); err != nil {
		log.Fatalf("%s: recover interrupted attempts: %v", jobID, err)
	}
	log.Printf("job=%s source=union_county_gis stage=start stored-data classification", jobID)
	var total int64
	outcome, result, err := runner.Run(ctx, jobs.Definition{ID: jobID, Kind: jobs.AttemptReprocess, Run: func(ctx context.Context) (jobs.Result, error) {
		if attempt, ok := jobs.AttemptID(ctx); ok {
			log.Printf("job=%s attempt=%s source=union_county_gis stage=classify starting", jobID, attempt)
		}
		processed, count, err := parcelstore.BackfillOwnerLabels(ctx, pool)
		total = count
		return jobs.Result{Processed: int(processed)}, err
	}})
	if err != nil {
		log.Fatal(err)
	}
	if outcome != jobs.OutcomeSuccess {
		log.Fatalf("%s: %s", jobID, outcome)
	}
	fmt.Printf("classified %d stored parcels; %d of %d Union GIS parcels labeled\n", result.Processed, total, total)
}
