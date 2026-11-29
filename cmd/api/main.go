package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/JustinMonty20/landman/internal/auth"
	"github.com/JustinMonty20/landman/internal/bravesearch"
	"github.com/JustinMonty20/landman/internal/enformion"
	"github.com/JustinMonty20/landman/internal/heapprof"
	"github.com/JustinMonty20/landman/internal/jobs"
	"github.com/JustinMonty20/landman/internal/parcelapi"
	"github.com/JustinMonty20/landman/internal/parcelcrm"
	"github.com/JustinMonty20/landman/internal/parcelrecords"
	"github.com/jackc/pgx/v5/pgxpool"
)

func run() error {
	config, err := auth.LoadConfig(os.Getenv)
	if err != nil {
		return err
	}
	providerConfig, err := enformion.LoadConfig(os.Getenv)
	if err != nil {
		return err
	}
	provider, err := enformion.NewClient(providerConfig, nil)
	if err != nil && !errors.Is(err, enformion.ErrDisabled) {
		return err
	}
	if errors.Is(err, enformion.ErrDisabled) {
		provider = nil
	}
	braveConfig, err := bravesearch.LoadConfig(os.Getenv)
	if err != nil {
		return err
	}
	brave, err := bravesearch.NewClient(braveConfig, nil)
	if err != nil && !errors.Is(err, bravesearch.ErrDisabled) {
		return err
	}
	if errors.Is(err, bravesearch.ErrDisabled) {
		brave = nil
	}
	if os.Getenv("DATABASE_URL") == "" {
		return errors.New("DATABASE_URL is required")
	}
	stopProfile, err := heapprof.Start(os.Getenv("LANDMAN_HEAP_PROFILE_DIR"))
	if err != nil {
		return err
	}
	defer stopProfile()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	startup, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	pool, err := pgxpool.New(startup, os.Getenv("DATABASE_URL"))
	if err != nil {
		return errors.New("invalid database configuration")
	}
	defer pool.Close()
	if err := auth.CheckSchema(startup, pool); err != nil {
		return err
	}
	var records *parcelrecords.Service
	if executable := os.Getenv("PROPERTY_RECORDS_CHROMIUM"); executable != "" {
		if info, e := os.Stat(executable); e != nil || info.IsDir() || info.Mode()&0111 == 0 {
			return errors.New("PROPERTY_RECORDS_CHROMIUM must name an executable browser")
		}
		runner, e := jobs.NewRunner(pool)
		if e != nil {
			return e
		}
		if e = runner.RecoverInterrupted(startup); e != nil {
			return e
		}
		records = &parcelrecords.Service{DB: pool, Runner: runner, Spatialest: parcelrecords.SpatialestReader{Executable: executable}}
	}
	handler, err := auth.New(startup, pool, config, parcelapi.New(pool), &parcelcrm.Contacts{DB: pool, Client: provider, Brave: brave}, records)
	if err != nil {
		return err
	}
	server := &http.Server{Addr: "127.0.0.1:8080", Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 16 << 10}
	var recordsDone chan struct{}
	if records != nil {
		recordsDone = make(chan struct{})
		go func() { defer close(recordsDone); records.Run(ctx) }()
	}
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(shutdown)
	}()
	log.Print("Application API: 127.0.0.1:8080. Open the UI at the configured redirect origin.")
	err = server.ListenAndServe()
	stop()
	<-shutdownDone
	if recordsDone != nil {
		select {
		case <-recordsDone:
		case <-time.After(15 * time.Second):
			log.Print("private records worker did not stop before deadline")
		}
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return errors.New("application API stopped")
}

func main() {
	if err := run(); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}
