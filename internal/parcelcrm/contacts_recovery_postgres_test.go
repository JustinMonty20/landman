//go:build postgres

package parcelcrm

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"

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
	if _, err = c.DB.Exec(t.Context(), `INSERT INTO user_parcel_contact_lookups(user_id,parcel_id,request_id,status,snapshot,created_at) VALUES($1,$2,$3,'pending',$4,now()-interval '2 minutes')`, a, parcel, old, snapshot); err != nil {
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
