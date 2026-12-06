//go:build postgres

package main

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/JustinMonty20/landman/internal/parcelrecords"
	"github.com/jackc/pgx/v5/pgxpool"
)

// stalledDatabase forwards startup and work, then drops replies after the worker
// reaches a blocked finalization. Server query limits cannot end the client wait.
func stalledDatabase(t *testing.T, dsn, name string) (string, *atomic.Bool) {
	t.Helper()
	parsed, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var stalled atomic.Bool
	var mu sync.Mutex
	var connections []net.Conn
	var handlers sync.WaitGroup
	acceptDone := make(chan struct{})
	forward := func(dst, src net.Conn) {
		buffer := make([]byte, 32<<10)
		for {
			n, err := src.Read(buffer)
			if n > 0 && !stalled.Load() {
				if _, writeErr := dst.Write(buffer[:n]); writeErr != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}
	go func() {
		defer close(acceptDone)
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			server, err := net.DialTimeout("tcp", net.JoinHostPort(parsed.ConnConfig.Host, strconv.Itoa(int(parsed.ConnConfig.Port))), time.Second)
			if err != nil {
				client.Close()
				continue
			}
			mu.Lock()
			connections = append(connections, client, server)
			mu.Unlock()
			handlers.Add(1)
			go func() {
				defer handlers.Done()
				done := make(chan struct{})
				go func() {
					defer close(done)
					forward(server, client)
					client.Close()
					server.Close()
				}()
				forward(client, server)
				client.Close()
				server.Close()
				<-done
			}()
		}
	}()
	t.Cleanup(func() {
		listener.Close()
		<-acceptDone
		mu.Lock()
		for _, conn := range connections {
			conn.Close()
		}
		mu.Unlock()
		handlers.Wait()
	})
	endpoint := url.URL{Scheme: "postgres", Host: listener.Addr().String(), Path: "/" + parsed.ConnConfig.Database, User: url.UserPassword(parsed.ConnConfig.User, parsed.ConnConfig.Password)}
	query := url.Values{"sslmode": {"disable"}, "application_name": {name}}
	endpoint.RawQuery = query.Encode()
	return endpoint.String(), &stalled
}

func testWorkerDeadline(t *testing.T, dsn string, pool *pgxpool.Pool, service parcelrecords.Service, user, parcel string, c config) {
	t.Helper()
	executable := os.Getenv("TEST_PROPERTY_RECORDS_EXECUTABLE")
	if executable == "" {
		t.Skip("TEST_PROPERTY_RECORDS_EXECUTABLE is required for CLI deadline checks")
	}
	for _, signal := range []bool{false, true} {
		name := "timeout"
		if signal {
			name = "sigterm"
		}
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			op, err := service.Request(ctx, user, parcel)
			if err != nil {
				t.Fatal(err)
			}
			suffix := fmt.Sprint(time.Now().UnixNano())
			trigger := "fixture_finalize_" + suffix
			lock, err := pool.Acquire(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer lock.Release()
			const key int64 = 91833745
			if _, err := lock.Exec(ctx, `SELECT pg_advisory_lock($1)`, key); err != nil {
				t.Fatal(err)
			}
			defer lock.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, key)
			ddl := fmt.Sprintf(`CREATE FUNCTION %s() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.id::text='%s' AND NEW.status='partial' THEN IF current_setting('statement_timeout') <> '5s' OR current_setting('lock_timeout') <> '2s' THEN RAISE EXCEPTION 'worker SQL limits are missing'; END IF; PERFORM pg_advisory_xact_lock(%d); END IF; RETURN NEW; END $$;
CREATE TRIGGER %s BEFORE UPDATE ON user_parcel_record_operations FOR EACH ROW EXECUTE FUNCTION %s()`, trigger, op.ID, key, trigger, trigger)
			if _, err := pool.Exec(ctx, ddl); err != nil {
				t.Fatal(err)
			}
			defer pool.Exec(context.Background(), fmt.Sprintf(`DROP TRIGGER %s ON user_parcel_record_operations; DROP FUNCTION %s()`, trigger, trigger))
			application := "fixture-worker-" + suffix
			proxyDSN, stalled := stalledDatabase(t, dsn, application)
			timeout := "750ms"
			if signal {
				timeout = "10m"
			}
			command := exec.CommandContext(ctx, executable, "--timeout="+timeout)
			command.Env = append(os.Environ(), "DATABASE_URL="+proxyDSN, "PROPERTY_RECORDS_CHROMIUM="+executable)
			var output bytes.Buffer
			command.Stdout, command.Stderr = &output, &output
			started := time.Now()
			if err := command.Start(); err != nil {
				t.Fatal(err)
			}
			waited := false
			defer func() {
				if !waited {
					command.Process.Kill()
					command.Wait()
				}
			}()
			for {
				var blocked bool
				if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE application_name=$1 AND wait_event='advisory')`, application).Scan(&blocked); err != nil {
					t.Fatal(err)
				}
				if blocked {
					break
				}
				select {
				case <-ctx.Done():
					t.Fatal("worker did not reach blocked finalization")
				case <-time.After(10 * time.Millisecond):
				}
			}
			stalled.Store(true)
			bound := 750*time.Millisecond + cleanupAllowance + 2*time.Second
			if signal {
				started = time.Now()
				bound = cleanupAllowance + 2*time.Second
				if err := command.Process.Signal(syscall.SIGTERM); err != nil {
					t.Fatal(err)
				}
			}
			err = command.Wait()
			waited = true
			if err == nil || command.ProcessState.ExitCode() != 1 || !strings.Contains(output.String(), "stage=cleanup-timeout") || time.Since(started) > bound {
				t.Fatalf("worker did not enforce cleanup bound: elapsed=%s err=%v output=%s", time.Since(started), err, output.String())
			}
			var status string
			var version int64
			if err := pool.QueryRow(ctx, `SELECT status,lease_version FROM user_parcel_record_operations WHERE id=$1`, op.ID).Scan(&status, &version); err != nil || status != "running" || version != 1 {
				t.Fatalf("interrupted lease: status=%s version=%d err=%v", status, version, err)
			}
			if _, err := lock.Exec(ctx, `SELECT pg_advisory_unlock($1)`, key); err != nil {
				t.Fatal(err)
			}
			if _, err := pool.Exec(ctx, `UPDATE user_parcel_record_operations SET lease_until=now()-interval '1 second' WHERE id=$1`, op.ID); err != nil {
				t.Fatal(err)
			}
			if err := run(ctx, c); err != nil {
				t.Fatalf("recover expired lease: %v", err)
			}
			if err := pool.QueryRow(ctx, `SELECT status,lease_version FROM user_parcel_record_operations WHERE id=$1`, op.ID).Scan(&status, &version); err != nil || status != "partial" || version != 2 {
				t.Fatalf("recovered lease: status=%s version=%d err=%v", status, version, err)
			}
			t.Logf("blocked finalization exited within %s; expired lease was reclaimed", bound)
		})
	}
}
