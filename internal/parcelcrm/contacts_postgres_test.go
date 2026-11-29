//go:build postgres

package parcelcrm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/JustinMonty20/landman/internal/enformion"
)

const contactsOrigin = "http://127.0.0.1:5173"

func contactFixture(t *testing.T, provider http.Handler) (*Contacts, AccountID, AccountID, string, *atomic.Int32) {
	t.Helper()
	store, a, b, parcel := fixture(t)
	if _, err := store.favorite(t.Context(), a, parcel, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := store.DB.Exec(t.Context(), `UPDATE parcels SET current_name_1='ADA ONE',current_name_2='JO ONE',mailing_line_1='1 Main St',mailing_city='Monroe',mailing_state='NC',mailing_postal_code='28112' WHERE id=$1`, parcel); err != nil {
		t.Fatal(err)
	}
	calls := new(atomic.Int32)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); provider.ServeHTTP(w, r) }))
	t.Cleanup(server.Close)
	client, err := enformion.NewClient(enformion.Config{BaseURL: server.URL, APName: "test-account", APPassword: "test-password"}, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	return &Contacts{DB: store.DB, Client: client}, a, b, parcel, calls
}
func contactsHTTP(c *Contacts, user AccountID, parcel, method string, request any) *httptest.ResponseRecorder {
	var body []byte
	if request != nil {
		body, _ = json.Marshal(request)
	}
	r := httptest.NewRequest(method, contactsOrigin+"/api/me/favorites/"+parcel+"/contacts", bytes.NewReader(body))
	if method == "POST" {
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", contactsOrigin)
	}
	w := httptest.NewRecorder()
	c.Serve(w, r, user, contactsOrigin)
	return w
}
func lookupRequest(fingerprint, id string) map[string]any {
	return map[string]any{"request_id": id, "source_fingerprint": fingerprint, "owner_slot": 1, "kind": "person", "first_name": "Ada", "last_name": "One", "address_line1": "1 Main St", "page": 1}
}
func getFingerprint(t *testing.T, c *Contacts, user AccountID, parcel string) string {
	t.Helper()
	w := contactsHTTP(c, user, parcel, "GET", nil)
	if w.Code != 200 {
		t.Fatalf("GET contacts %d %s", w.Code, w.Body.String())
	}
	var out struct {
		Source  ContactSource   `json:"source"`
		Lookups []ContactLookup `json:"lookups"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out.Source.Fingerprint
}
func TestContactLookupHistoryIsolationAndFailure(t *testing.T) {
	var mode atomic.Int32
	c, a, b, parcel, calls := contactFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/PersonSearch" {
			t.Errorf("wrong provider path %s", r.URL.Path)
		}
		var req struct {
			Page           int                 `json:"Page"`
			ResultsPerPage int                 `json:"ResultsPerPage"`
			Addresses      []enformion.Address `json:"Addresses"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Page != 1 || req.ResultsPerPage != 10 || len(req.Addresses) != 1 || req.Addresses[0].AddressLine1 != "1 Main St" {
			t.Errorf("provider request %+v %v", req, err)
		}
		switch mode.Load() {
		case 0:
			fmt.Fprint(w, `[{"TahoeId":"person-a","FullName":"Ada One","PhoneNumbers":[{"PhoneNumber":"555-0101","IsConnected":true}],"EmailAddresses":[{"EmailAddress":"ada@example.test"}]},{"TahoeId":"person-b","FullName":"Ada Other","PhoneNumbers":[{"PhoneNumber":"555-0202"}]}]`)
		case 1:
			http.Error(w, "secret provider error", 400)
		case 2:
			fmt.Fprint(w, `[]`)
		case 3:
			fmt.Fprint(w, `{"Results":[]}`)
		}
	}))
	if w := contactsHTTP(c, b, parcel, "GET", nil); w.Code != 404 {
		t.Fatalf("foreign read: %d", w.Code)
	}
	if calls.Load() != 0 {
		t.Fatal("GET called provider")
	}
	fingerprint := getFingerprint(t, c, a, parcel)
	if _, err := c.DB.Exec(t.Context(), `UPDATE parcels SET mailing_line_1='2 Main St' WHERE id=$1`, parcel); err != nil {
		t.Fatal(err)
	}
	if got := contactsHTTP(c, a, parcel, "POST", lookupRequest(fingerprint, "f08d3bb6-0a62-4c29-9ba5-4a27ff69d163")); got.Code != 409 || calls.Load() != 0 {
		t.Fatalf("source refresh did not block stale request: %d", got.Code)
	}
	if _, err := c.DB.Exec(t.Context(), `UPDATE parcels SET mailing_line_1='1 Main St' WHERE id=$1`, parcel); err != nil {
		t.Fatal(err)
	}
	id := "ebd281dc-e51b-4baf-a678-fdb034966831"
	req := lookupRequest(fingerprint, id)
	w := contactsHTTP(c, a, parcel, "POST", req)
	if w.Code != 200 {
		t.Fatalf("lookup %d %s", w.Code, w.Body.String())
	}
	var first ContactLookup
	if err := json.Unmarshal(w.Body.Bytes(), &first); err != nil || first.Status != "success" || len(first.Candidates) != 2 || first.Candidates[0].Phones[0].Number != "555-0101" || first.Candidates[1].Phones[0].Number != "555-0202" || first.Candidates[0].ReviewStatus != "Unreviewed" {
		t.Fatalf("candidate split: %+v %v", first, err)
	}
	if first.Snapshot.RecordedOwner != "ADA ONE" || first.Snapshot.SubmittedAddress.Line1 != "1 Main St" || first.Snapshot.Mailing.City != "Monroe" {
		t.Fatalf("snapshot: %+v", first.Snapshot)
	}
	w = contactsHTTP(c, a, parcel, "POST", req)
	if w.Code != 200 || calls.Load() != 1 {
		t.Fatalf("replayed action %d calls %d", w.Code, calls.Load())
	}
	mode.Store(1)
	req["request_id"] = "ebd281dc-e51b-4baf-a678-fdb034966832"
	w = contactsHTTP(c, a, parcel, "POST", req)
	if w.Code != 200 || strings.Contains(w.Body.String(), "secret provider error") || !strings.Contains(w.Body.String(), `"status":"failed"`) {
		t.Fatalf("unsafe failure: %d %s", w.Code, w.Body.String())
	}
	mode.Store(2)
	req["request_id"] = "ebd281dc-e51b-4baf-a678-fdb034966833"
	w = contactsHTTP(c, a, parcel, "POST", req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"no_matches"`) {
		t.Fatalf("empty results: %d %s", w.Code, w.Body.String())
	}
	mode.Store(3)
	req["request_id"] = "ebd281dc-e51b-4baf-a678-fdb034966834"
	w = contactsHTTP(c, a, parcel, "POST", req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"failed"`) {
		t.Fatalf("unsupported envelope: %d %s", w.Code, w.Body.String())
	}
	get := contactsHTTP(c, a, parcel, "GET", nil)
	var history struct {
		Lookups []ContactLookup `json:"lookups"`
	}
	if err := json.Unmarshal(get.Body.Bytes(), &history); err != nil || len(history.Lookups) != 4 || len(history.Lookups[3].Candidates) != 2 {
		t.Fatalf("history: %+v %v", history, err)
	}
	var revision int64
	var state string
	if err := c.DB.QueryRow(t.Context(), `SELECT revision,state_id::text FROM user_parcels WHERE user_id=$1 AND parcel_id=$2`, a, parcel).Scan(&revision, &state); err != nil || revision != 1 || state == "" {
		t.Fatalf("contact changed lead state: %d %s %v", revision, state, err)
	}
	if got := contactsHTTP(c, b, parcel, "POST", lookupRequest(fingerprint, "ebd281dc-e51b-4baf-a678-fdb034966835")); got.Code != 404 {
		t.Fatalf("foreign write: %d", got.Code)
	}
	store := Store{DB: c.DB}
	if _, err := store.mutate(t.Context(), a, parcel, "remove", "", "", revision); err != nil {
		t.Fatal(err)
	}
	if got := contactsHTTP(c, a, parcel, "GET", nil); got.Code != 404 {
		t.Fatalf("removed favorite read %d", got.Code)
	}
	if got := contactsHTTP(c, a, parcel, "POST", lookupRequest(fingerprint, id)); got.Code != 404 || calls.Load() != 4 {
		t.Fatalf("removed favorite replay %d calls=%d", got.Code, calls.Load())
	}
	if got := contactsHTTP(c, a, parcel, "POST", lookupRequest(fingerprint, "ebd281dc-e51b-4baf-a678-fdb034966836")); got.Code != 404 || calls.Load() != 4 {
		t.Fatalf("removed favorite new action %d calls=%d", got.Code, calls.Load())
	}
	reactivationRevision := revision + 1
	if _, err := store.favorite(t.Context(), a, parcel, &reactivationRevision); err != nil {
		t.Fatal(err)
	}
	if got := contactsHTTP(c, a, parcel, "GET", nil); got.Code != 200 || !strings.Contains(got.Body.String(), "555-0101") {
		t.Fatalf("restored history %d %s", got.Code, got.Body.String())
	}
	if calls.Load() != 4 {
		t.Fatalf("favorite restore called provider %d", calls.Load())
	}
}
func TestContactClaimGuardsAndConcurrentRequests(t *testing.T) {
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	c, a, _, parcel, calls := contactFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { entered <- struct{}{}; <-release; fmt.Fprint(w, `[]`) }))
	fingerprint := getFingerprint(t, c, a, parcel)
	req := lookupRequest(fingerprint, "aba070e9-b171-41a0-95a4-13696250c200")
	bad := lookupRequest(strings.Repeat("0", 64), "aba070e9-b171-41a0-95a4-13696250c201")
	if got := contactsHTTP(c, a, parcel, "POST", bad); got.Code != 409 || calls.Load() != 0 {
		t.Fatalf("stale fingerprint: %d", got.Code)
	}
	business := lookupRequest(fingerprint, "aba070e9-b171-41a0-95a4-13696250c202")
	business["kind"] = "business"
	if got := contactsHTTP(c, a, parcel, "POST", business); got.Code != 409 || calls.Load() != 0 {
		t.Fatalf("business lookup must not call provider: %d", got.Code)
	}
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- contactsHTTP(c, a, parcel, "POST", req) }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("provider not reached")
	}
	duplicate := contactsHTTP(c, a, parcel, "POST", req)
	if duplicate.Code != 200 || !strings.Contains(duplicate.Body.String(), `"status":"pending"`) {
		t.Fatalf("in-flight replay: %d %s", duplicate.Code, duplicate.Body.String())
	}
	competing := lookupRequest(fingerprint, "aba070e9-b171-41a0-95a4-13696250c203")
	if got := contactsHTTP(c, a, parcel, "POST", competing); got.Code != 409 || calls.Load() != 1 {
		t.Fatalf("competing action: %d calls=%d", got.Code, calls.Load())
	}
	close(release)
	if got := <-done; got.Code != 200 {
		t.Fatalf("first completion: %d %s", got.Code, got.Body.String())
	}
	business["request_id"] = req["request_id"]
	if got := contactsHTTP(c, a, parcel, "POST", business); got.Code != 409 || calls.Load() != 1 {
		t.Fatalf("business reused person request: %d calls=%d", got.Code, calls.Load())
	}
	// A removed or excluded lead cannot start a new paid request.
	card, err := (Store{DB: c.DB}).card(t.Context(), a, parcel)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = (Store{DB: c.DB}).mutate(t.Context(), a, parcel, "exclude", "", "skip", card.Revision); err != nil {
		t.Fatal(err)
	}
	if got := contactsHTTP(c, a, parcel, "POST", competing); got.Code != 409 || calls.Load() != 1 {
		t.Fatalf("excluded request: %d", got.Code)
	}
	if got := contactsHTTP(c, a, parcel, "GET", nil); got.Code != 200 {
		t.Fatalf("excluded read: %d", got.Code)
	}
	if got := contactsHTTP(c, a, parcel, "POST", req); got.Code != 200 || calls.Load() != 1 {
		t.Fatalf("excluded replay: %d calls=%d", got.Code, calls.Load())
	}
	if _, err = c.DB.Exec(t.Context(), `DELETE FROM user_parcels WHERE user_id=$1 AND parcel_id=$2`, a, parcel); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = c.DB.QueryRow(t.Context(), `SELECT count(*) FROM user_parcel_contact_lookups WHERE user_id=$1 AND parcel_id=$2`, a, parcel).Scan(&count); err != nil || count != 0 {
		t.Fatalf("cascade: %d %v", count, err)
	}
}
func TestContactReservationOrderIgnoresDisplayTimestamps(t *testing.T) {
	var mode atomic.Int32
	c, a, _, parcel, calls := contactFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if mode.Load() == 1 {
			http.Error(w, "temporary", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprint(w, `[]`)
	}))
	fingerprint := getFingerprint(t, c, a, parcel)
	first := "00000000-0000-4000-8000-000000000101"
	second := "00000000-0000-4000-8000-000000000102"
	third := "00000000-0000-4000-8000-000000000103"
	if got := contactsHTTP(c, a, parcel, "POST", lookupRequest(fingerprint, first)); got.Code != 200 || !containsStatus(got.Body.Bytes(), "no_matches") {
		t.Fatalf("first lookup %d %s", got.Code, got.Body.String())
	}
	mode.Store(1)
	if got := contactsHTTP(c, a, parcel, "POST", lookupRequest(fingerprint, second)); got.Code != 200 || !containsStatus(got.Body.Bytes(), "unknown") {
		t.Fatalf("second lookup %d %s", got.Code, got.Body.String())
	}
	// Model an earlier BEGIN followed by a later reservation; display timestamps are not reservation order.
	if _, err := c.DB.Exec(t.Context(), `UPDATE user_parcel_contact_lookups SET created_at=CASE WHEN request_id=$3::uuid THEN '2020-01-01'::timestamptz ELSE '2022-01-01'::timestamptz END WHERE user_id=$1 AND parcel_id=$2`, a, parcel, second); err != nil {
		t.Fatal(err)
	}
	request := lookupRequest(fingerprint, third)
	if got := contactsHTTP(c, a, parcel, "POST", request); got.Code != 409 || calls.Load() != 2 {
		t.Fatalf("latest unknown must block despite old timestamp: %d calls=%d", got.Code, calls.Load())
	}
	get := contactsHTTP(c, a, parcel, "GET", nil)
	var history struct {
		Lookups []ContactLookup `json:"lookups"`
	}
	if err := json.Unmarshal(get.Body.Bytes(), &history); err != nil || len(history.Lookups) != 2 || history.Lookups[0].RequestID != second || history.Lookups[1].RequestID != first {
		t.Fatalf("history order %+v %v", history, err)
	}
	request["confirm_uncertain"] = true
	mode.Store(0)
	if got := contactsHTTP(c, a, parcel, "POST", request); got.Code != 200 || calls.Load() != 3 {
		t.Fatalf("confirmed action %d calls=%d", got.Code, calls.Load())
	}
	var orders []int64
	rows, err := c.DB.Query(t.Context(), `SELECT reservation_order FROM user_parcel_contact_lookups WHERE user_id=$1 AND parcel_id=$2 ORDER BY reservation_order`, a, parcel)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var order int64
		if err := rows.Scan(&order); err != nil {
			t.Fatal(err)
		}
		orders = append(orders, order)
	}
	err = rows.Err()
	rows.Close()
	if err != nil || len(orders) != 3 || orders[0] != 1 || orders[1] != 2 || orders[2] != 3 {
		t.Fatalf("reservation orders %v %v", orders, err)
	}
}

func TestContactRejectsMalformedRawUTF8BeforeProvider(t *testing.T) {
	c, a, _, parcel, calls := contactFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `[]`) }))
	request := lookupRequest(getFingerprint(t, c, a, parcel), "00000000-0000-4000-8000-000000000201")
	raw, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	raw = bytes.Replace(raw, []byte("Ada"), []byte{'A', 0xff, 'a'}, 1)
	r := httptest.NewRequest(http.MethodPost, contactsOrigin+"/api/me/favorites/"+parcel+"/contacts", bytes.NewReader(raw))
	r.Header.Set("Origin", contactsOrigin)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c.Serve(w, r, a, contactsOrigin)
	var count int
	err = c.DB.QueryRow(t.Context(), `SELECT count(*) FROM user_parcel_contact_lookups WHERE user_id=$1 AND parcel_id=$2`, a, parcel).Scan(&count)
	if err != nil || w.Code != 400 || calls.Load() != 0 || count != 0 {
		t.Fatalf("invalid UTF-8 %d calls=%d reservations=%d err=%v", w.Code, calls.Load(), count, err)
	}
}

func TestContactsHistoryCursorAndDisabled(t *testing.T) {
	c, a, _, parcel, calls := contactFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `[]`) }))
	fingerprint := getFingerprint(t, c, a, parcel)
	for i := 0; i < 11; i++ {
		req := lookupRequest(fingerprint, fmt.Sprintf("00000000-0000-4000-8000-%012d", i))
		if w := contactsHTTP(c, a, parcel, "POST", req); w.Code != 200 {
			t.Fatalf("lookup %d: %s", i, w.Body.String())
		}
	}
	// Invert display timestamps so neither the first page nor the cursor can rely on them.
	if _, err := c.DB.Exec(t.Context(), `UPDATE user_parcel_contact_lookups SET created_at='2020-01-01'::timestamptz + (11-reservation_order)*interval '1 day' WHERE user_id=$1 AND parcel_id=$2`, a, parcel); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", contactsOrigin+"/api/me/favorites/"+parcel+"/contacts", nil)
	w := httptest.NewRecorder()
	c.Serve(w, r, a, contactsOrigin)
	var page struct {
		Lookups []ContactLookup `json:"lookups"`
		Next    string          `json:"next"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || len(page.Lookups) != 10 || page.Next == "" || page.Lookups[0].RequestID != "00000000-0000-4000-8000-000000000010" {
		t.Fatalf("first page %+v %v", page, err)
	}
	r = httptest.NewRequest("GET", contactsOrigin+"/api/me/favorites/"+parcel+"/contacts?cursor="+page.Next, nil)
	w = httptest.NewRecorder()
	c.Serve(w, r, a, contactsOrigin)
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || len(page.Lookups) != 1 || page.Next != "" || page.Lookups[0].RequestID != "00000000-0000-4000-8000-000000000000" {
		t.Fatalf("last page %+v %v", page, err)
	}
	if calls.Load() != 11 {
		t.Fatalf("GET called provider: %d", calls.Load())
	}
	c.Client = nil
	if got := contactsHTTP(c, a, parcel, "GET", nil); got.Code != 200 || !strings.Contains(got.Body.String(), `"enabled":false`) {
		t.Fatalf("disabled read: %d %s", got.Code, got.Body.String())
	}
	if got := contactsHTTP(c, a, parcel, "POST", lookupRequest(fingerprint, "f581bd07-0a4e-4028-9908-d99e65b406d4")); got.Code != 409 {
		t.Fatalf("disabled write: %d", got.Code)
	}
}

func TestContactEntityLabelGuardsPaidClaims(t *testing.T) {
	c, owner, _, parcel, calls := contactFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `[]`) }))
	fingerprint := getFingerprint(t, c, owner, parcel)
	for index, label := range []string{"absent", "unknown", "not_detected", "matched", "not_detected"} {
		if label != "absent" {
			_, err := c.DB.Exec(t.Context(), `INSERT INTO parcel_owner_labels(parcel_id,out_of_state_mailing,entity_name_indicator,corporate_name_indicator,matched_suffix,matched_owner_line,classified_at) VALUES($1,'unknown',$2,'not_detected',CASE WHEN $2='matched' THEN 'LLC' END,CASE WHEN $2='matched' THEN 1 END,now()) ON CONFLICT(parcel_id) DO UPDATE SET entity_name_indicator=excluded.entity_name_indicator,matched_suffix=excluded.matched_suffix,matched_owner_line=excluded.matched_owner_line,classified_at=now()`, parcel, label)
			if err != nil {
				t.Fatal(err)
			}
		}
		response := contactsHTTP(c, owner, parcel, "GET", nil)
		var metadata struct {
			Source  ContactSource   `json:"source"`
			Enabled bool            `json:"enabled"`
			Lookups []ContactLookup `json:"lookups"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &metadata); err != nil || response.Code != 200 || metadata.Source.EntityOwner != (label == "matched") || metadata.Enabled == (label == "matched") || metadata.Source.Fingerprint != fingerprint {
			t.Fatalf("label=%s metadata=%+v status=%d err=%v", label, metadata, response.Code, err)
		}
		req := lookupRequest(fingerprint, fmt.Sprintf("a1111111-1111-4111-8111-%012d", index+1))
		before := calls.Load()
		result := contactsHTTP(c, owner, parcel, "POST", req)
		if label == "matched" {
			if result.Code != 409 || calls.Load() != before {
				t.Fatalf("entity paid claim status=%d provider calls=%d", result.Code, calls.Load())
			}
			replay := lookupRequest(fingerprint, "a1111111-1111-4111-8111-000000000003")
			if got := contactsHTTP(c, owner, parcel, "POST", replay); got.Code != 200 || calls.Load() != before {
				t.Fatalf("existing request replay status=%d provider calls=%d", got.Code, calls.Load())
			}
			if len(metadata.Lookups) == 0 {
				t.Fatal("entity history not readable")
			}
			provider := c.Client
			c.Client = nil
			withoutProvider := lookupRequest(fingerprint, "a1111111-1111-4111-8111-000000000099")
			if got := contactsHTTP(c, owner, parcel, "POST", withoutProvider); got.Code != 409 || calls.Load() != before || !strings.Contains(got.Body.String(), "entity owner") {
				t.Fatalf("entity rejection without provider: %d calls=%d", got.Code, calls.Load())
			}
			c.Client = provider
		} else if result.Code != 200 || calls.Load() != before+1 {
			t.Fatalf("nonentity paid claim label=%s status=%d calls=%d", label, result.Code, calls.Load())
		}
	}
}
