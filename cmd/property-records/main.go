package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/JustinMonty20/landman/internal/jobs"
	"github.com/JustinMonty20/landman/internal/parcelrecords"
	"github.com/jackc/pgx/v5/pgxpool"
)

const cleanupAllowance = 5 * time.Second

type config struct {
	database       string
	browser        string
	limit          int
	timeout        time.Duration
	disableSandbox bool
}

func loadConfig(args []string, getenv func(string) string, output io.Writer) (config, error) {
	var c config
	flags := flag.NewFlagSet("property-records", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.IntVar(&c.limit, "max-operations", 1, "Maximum queued operations to claim before exit (1-100).")
	flags.DurationVar(&c.timeout, "timeout", 10*time.Minute, "Maximum task duration, plus at most 5s for cleanup.")
	if err := flags.Parse(args); err != nil {
		return c, err
	}
	if flags.NArg() != 0 {
		return c, errors.New("unexpected property-records arguments")
	}
	if c.limit < 1 || c.limit > 100 {
		return c, errors.New("max-operations must be between 1 and 100")
	}
	if c.timeout <= 0 || c.timeout > 12*time.Hour {
		return c, errors.New("timeout must be greater than zero and at most 12h")
	}
	if value := getenv("PROPERTY_RECORDS_DISABLE_SANDBOX"); value != "" {
		var err error
		c.disableSandbox, err = strconv.ParseBool(value)
		if err != nil {
			return c, errors.New("PROPERTY_RECORDS_DISABLE_SANDBOX must be a boolean")
		}
	}
	c.database = getenv("DATABASE_URL")
	if c.database == "" {
		return c, errors.New("DATABASE_URL is required")
	}
	c.browser = getenv("PROPERTY_RECORDS_CHROMIUM")
	if info, err := os.Stat(c.browser); err != nil || info.IsDir() || info.Mode()&0111 == 0 {
		return c, errors.New("PROPERTY_RECORDS_CHROMIUM must name an executable browser")
	}
	return c, nil
}

func run(parent context.Context, c config) error {
	ctx, cancel := context.WithTimeout(parent, c.timeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	startup, stopStartup := context.WithTimeout(ctx, 20*time.Second)
	defer stopStartup()
	poolConfig, err := pgxpool.ParseConfig(c.database)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	// These worker-only limits also bound SQL issued by detached finalizers.
	poolConfig.ConnConfig.RuntimeParams["statement_timeout"] = "5000"
	poolConfig.ConnConfig.RuntimeParams["lock_timeout"] = "2000"
	pool, err := pgxpool.NewWithConfig(startup, poolConfig)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	defer pool.Close()
	runner, err := jobs.NewRunner(pool)
	if err != nil {
		return fmt.Errorf("create property-record job runner: %w", err)
	}
	if err := runner.RecoverInterrupted(startup); err != nil {
		return fmt.Errorf("recover interrupted property-record jobs: %w", err)
	}
	stopStartup()
	service := parcelrecords.Service{DB: pool, Runner: runner, Spatialest: parcelrecords.SpatialestReader{Executable: c.browser, DisableSandbox: c.disableSandbox}}
	log.Printf("private records: stage=start operations_limit=%d timeout=%s browser_sandbox_disabled=%t", c.limit, c.timeout, c.disableSandbox)
	if err := service.EnqueueDue(ctx); err != nil {
		return fmt.Errorf("enqueue due property-record settings: %w", err)
	}
	for i := 0; i < c.limit; i++ {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("process property-record batch: %w", err)
		}
		if err := service.ProcessPending(ctx); err != nil {
			return fmt.Errorf("process property-record operation: %w", err)
		}
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("finish property-record batch: %w", err)
	}
	log.Print("private records: stage=complete")
	return nil
}

// boundCleanup terminates a task whose detached cleanup cannot finish. Leases
// remain recoverable; this process cannot wait indefinitely for the database.
func boundCleanup(ctx context.Context) func() {
	done := make(chan struct{})
	go func() {
		select {
		case <-done:
			return
		case <-ctx.Done():
		}
		timer := time.NewTimer(cleanupAllowance)
		defer timer.Stop()
		select {
		case <-done:
			return
		case <-timer.C:
			log.Print("private records: stage=cleanup-timeout lease_recovery_required=true")
			os.Exit(1)
		}
	}()
	return func() { close(done) }
}

func main() {
	c, err := loadConfig(os.Args[1:], os.Getenv, os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err == nil {
		signals, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		ctx, cancel := context.WithTimeout(signals, c.timeout)
		defer cancel()
		stopGuard := boundCleanup(ctx)
		defer stopGuard()
		err = run(ctx, c)
		if signals.Err() != nil {
			log.Print("private records: stage=stopped")
			return
		}
	}
	if err != nil {
		log.Print(err)
		os.Exit(1)
	}
}
