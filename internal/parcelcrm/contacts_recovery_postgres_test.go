//go:build postgres

package parcelcrm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestContactTransportUncertaintyRequiresNewConfirmedAction(t *testing.T) {
	var mode atomic.Int32
	c, a, _, parcel, calls := contactFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if mode.Load() == 0 {
			h, ok := w.(http.Hijacker)
			if !ok {
				t.Error("no hijacker")
				return
			}
			conn, _, err := h.Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			conn.Close()
			return
		}
		fmt.Fprint(w, `[]`)
	}))
	fingerprint := getFingerprint(t, c, a, parcel)
	request := lookupRequest(fingerprint, "408105ca-bf59-4541-a6e5-f07e11d15400")
	got := contactsHTTP(c, a, parcel, "POST", request)
	if got.Code != 200 || !containsStatus(got.Body.Bytes(), "unknown") || calls.Load() != 1 {
		t.Fatalf("transport result %d %s", got.Code, got.Body.String())
	}
	if got = contactsHTTP(c, a, parcel, "POST", request); got.Code != 200 || calls.Load() != 1 {
		t.Fatalf("replayed uncertain request %d", got.Code)
	}
	mode.Store(1)
	request["request_id"] = "408105ca-bf59-4541-a6e5-f07e11d15401"
	if got = contactsHTTP(c, a, parcel, "POST", request); got.Code != 409 || calls.Load() != 1 {
		t.Fatalf("unconfirmed new action %d", got.Code)
	}
	request["confirm_uncertain"] = true
	if got = contactsHTTP(c, a, parcel, "POST", request); got.Code != 200 || !containsStatus(got.Body.Bytes(), "no_matches") || calls.Load() != 2 {
		t.Fatalf("confirmed new action %d %s", got.Code, got.Body.String())
	}
}
func containsStatus(raw []byte, status string) bool {
	var response struct {
		Status string `json:"status"`
	}
	return json.Unmarshal(raw, &response) == nil && response.Status == status
}

func TestContactInterruptedClaimRequiresConfirmation(t *testing.T) {
	c, a, b, parcel, calls := contactFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `[]`) }))
	fingerprint := getFingerprint(t, c, a, parcel)
	source, _, _, err := c.source(t.Context(), c.DB, a, parcel, false)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, _ := json.Marshal(ContactSnapshot{ContactSource: source, RecordedOwner: "ADA ONE", FirstName: "Ada", LastName: "One", SubmittedAddress: source.Mailing, Page: 1, OwnerSlot: 1})
	old := "0e317205-28c6-45ba-b8d8-0f176da2526e"
	if _, err = c.DB.Exec(t.Context(), `INSERT INTO user_parcel_contact_lookups(user_id,parcel_id,request_id,reservation_order,status,snapshot,created_at) VALUES($1,$2,$3,1,'pending',$4,now()-interval '2 minutes')`, a, parcel, old, snapshot); err != nil {
		t.Fatal(err)
	}
	req := lookupRequest(fingerprint, "0e317205-28c6-45ba-b8d8-0f176da2526f")
	if got := contactsHTTP(c, a, parcel, "POST", req); got.Code != 409 || calls.Load() != 0 {
		t.Fatalf("unconfirmed interrupted request %d", got.Code)
	}
	req["confirm_uncertain"] = true
	if got := contactsHTTP(c, a, parcel, "POST", req); got.Code != 200 || calls.Load() != 1 {
		t.Fatalf("confirmed explicit request %d %s", got.Code, got.Body.String())
	}
	var status string
	if err := c.DB.QueryRow(t.Context(), `SELECT status FROM user_parcel_contact_lookups WHERE user_id=$1 AND parcel_id=$2 AND request_id=$3`, a, parcel, old).Scan(&status); err != nil || status != "unknown" {
		t.Fatalf("interrupted status %s %v", status, err)
	}
	// Database constraints enforce the account and parcel relation on candidates.
	var firstID string
	if err := c.DB.QueryRow(t.Context(), `SELECT id::text FROM user_parcel_contact_lookups WHERE user_id=$1 AND parcel_id=$2 AND request_id=$3`, a, parcel, old).Scan(&firstID); err != nil {
		t.Fatal(err)
	}
	_, err = c.DB.Exec(t.Context(), `INSERT INTO user_parcel_contact_candidates(user_id,parcel_id,lookup_id,position,contact) VALUES($1,$2,$3,0,'{}')`, b, parcel, firstID)
	var pgerr *pgconn.PgError
	if !errors.As(err, &pgerr) || pgerr.Code != "23503" {
		t.Fatalf("cross-account candidate FK accepted: %v", err)
	}
}

// A completion can change a pending row while a new claim reads its status.
// The new claim must decide from the committed status, not the old snapshot.
func TestContactClaimWaitsForInFlightCompletion(t *testing.T) {
	c, a, _, parcel, calls := contactFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `[]`) }))
	fingerprint := getFingerprint(t, c, a, parcel)
	source, _, _, err := c.source(t.Context(), c.DB, a, parcel, false)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := json.Marshal(ContactSnapshot{ContactSource: source, Kind: "person", RecordedOwner: "ADA ONE", SubmittedAddress: source.Mailing})
	if err != nil {
		t.Fatal(err)
	}
	old := "d3584f5c-132a-46f9-9ed8-c9a08cbd5200"
	if _, err := c.DB.Exec(t.Context(), `INSERT INTO user_parcel_contact_lookups(user_id,parcel_id,request_id,reservation_order,status,snapshot) VALUES($1,$2,$3,1,'pending',$4)`, a, parcel, old, snapshot); err != nil {
		t.Fatal(err)
	}
	tx, err := c.DB.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	var blocker int
	if err := tx.QueryRow(t.Context(), `SELECT pg_backend_pid()`).Scan(&blocker); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(t.Context(), `UPDATE user_parcel_contact_lookups SET status='unknown',error_code='outcome_uncertain',finished_at=now() WHERE user_id=$1 AND parcel_id=$2 AND request_id=$3`, a, parcel, old); err != nil {
		t.Fatal(err)
	}
	req := lookupRequest(fingerprint, "d3584f5c-132a-46f9-9ed8-c9a08cbd5201")
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		r := httptest.NewRequest(http.MethodPost, contactsOrigin+"/api/me/favorites/"+parcel+"/contacts", bytes.NewReader(body)).WithContext(ctx)
		r.Header.Set("Origin", contactsOrigin)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		c.Serve(w, r, a, contactsOrigin)
		done <- w
	}()
	deadline := time.Now().Add(4 * time.Second)
	waiting := false
	for time.Now().Before(deadline) {
		var count int
		err := c.DB.QueryRow(t.Context(), `SELECT count(*) FROM pg_stat_activity WHERE pid<>pg_backend_pid() AND state='active' AND wait_event_type='Lock' AND $1=ANY(pg_blocking_pids(pid)) AND query LIKE '%user_parcel_contact_lookups%'`, blocker).Scan(&count)
		if err != nil {
			t.Fatal(err)
		}
		if count > 0 {
			waiting = true
			break
		}
		select {
		case w := <-done:
			t.Fatalf("claim returned before status commit: %d %s", w.Code, w.Body.String())
		default:
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !waiting {
		t.Fatal("claim never waited for pending row")
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	select {
	case w := <-done:
		if w.Code != http.StatusConflict || calls.Load() != 0 {
			t.Fatalf("new action after uncertain completion: %d calls=%d", w.Code, calls.Load())
		}
	case <-ctx.Done():
		t.Fatal("claim did not finish after commit")
	}
}

func TestContactStorageFailureLogSanitized(t *testing.T) {
	var output bytes.Buffer
	original := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(original)
	logContactStorageFailure("claim", &pgconn.PgError{Code: "23505", Message: "private input", Detail: "secret source and credentials"})
	if got := output.String(); !strings.Contains(got, "stage=claim class=sqlstate_23505") || strings.Contains(got, "private input") || strings.Contains(got, "secret source") {
		t.Fatalf("unsafe storage log: %s", got)
	}
	output.Reset()
	logContactStorageFailure("history", fmt.Errorf("wrapped: %w", context.DeadlineExceeded))
	if got := output.String(); !strings.Contains(got, "stage=history class=deadline") || strings.Contains(got, "wrapped") {
		t.Fatalf("unsafe context log: %s", got)
	}
}
