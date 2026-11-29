//go:build postgres

package parcelcrm

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/JustinMonty20/landman/internal/bravesearch"
)

func TestResearchPrivateTransientAction(t *testing.T) {
	store, owner, other, parcel := fixture(t)
	if _, err := store.favorite(t.Context(), owner, parcel, nil); err != nil {
		t.Fatal(err)
	}
	c := &Contacts{DB: store.DB}
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		fmt.Fprint(w, `{"query":{"more_results_available":false},"web":{"results":[{"title":"Example filing","url":"https://example.test/filing","description":"A tenant, not an owner"}]}}`)
	}))
	defer provider.Close()
	client, err := bravesearch.NewClient(bravesearch.Config{BaseURL: provider.URL, APIKey: "synthetic-key"}, provider.Client())
	if err != nil {
		t.Fatal(err)
	}
	c.Brave = client
	request := func(method string, user AccountID, body, origin, contentType string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, contactsOrigin+"/api/me/favorites/"+parcel+"/research", strings.NewReader(body))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", contentType)
		w := httptest.NewRecorder()
		c.ServeResearch(w, r, user, contactsOrigin)
		return w
	}
	get := request("GET", owner, "", "", "")
	if get.Code != 200 || !strings.Contains(get.Body.String(), `"enabled":true`) || calls.Load() != 0 {
		t.Fatalf("availability: %d %s", get.Code, get.Body.String())
	}
	source, _, _, err := c.source(t.Context(), c.DB, owner, parcel, false)
	if err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"query":"1 Main St buyer contact","source_fingerprint":%q}`, source.Fingerprint)
	for _, tc := range []struct {
		name                      string
		user                      AccountID
		body, origin, contentType string
		status                    int
	}{
		{"foreign", other, body, contactsOrigin, "application/json", 404},
		{"stale", owner, `{"query":"search","source_fingerprint":"` + strings.Repeat("0", 64) + `"}`, contactsOrigin, "application/json", 409},
		{"origin", owner, body, "https://evil.example", "application/json", 403},
		{"type", owner, body, contactsOrigin, "text/plain", 415},
		{"unknown", owner, `{"query":"search","source_fingerprint":"` + source.Fingerprint + `","extra":true}`, contactsOrigin, "application/json", 400},
		{"short", owner, `{"query":"a","source_fingerprint":"` + source.Fingerprint + `"}`, contactsOrigin, "application/json", 400},
		{"malformed UTF-8", owner, `{"query":"search ` + string([]byte{0xff}) + `","source_fingerprint":"` + source.Fingerprint + `"}`, contactsOrigin, "application/json", 400},
		{"oversized", owner, `{"query":"` + strings.Repeat("x", 513) + `","source_fingerprint":"` + source.Fingerprint + `"}`, contactsOrigin, "application/json", 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := request("POST", tc.user, tc.body, tc.origin, tc.contentType)
			if got.Code != tc.status || calls.Load() != 0 {
				t.Fatalf("code=%d calls=%d", got.Code, calls.Load())
			}
		})
	}
	var revision int64
	if err := store.DB.QueryRow(t.Context(), "SELECT revision FROM user_parcels WHERE user_id=$1 AND parcel_id=$2", string(owner), parcel).Scan(&revision); err != nil {
		t.Fatal(err)
	}
	got := request("POST", owner, body, contactsOrigin, "application/json")
	var output struct {
		Results  []bravesearch.Result `json:"results"`
		More     bool                 `json:"more_results_available"`
		Provider string               `json:"provider"`
	}
	if err := json.Unmarshal(got.Body.Bytes(), &output); err != nil || got.Code != 200 || len(output.Results) != 1 || output.Results[0].Description != "A tenant, not an owner" || output.Provider != "brave" || output.More || calls.Load() != 1 {
		t.Fatalf("response %d %+v %v", got.Code, output, err)
	}
	var count int
	var after int64
	if err := store.DB.QueryRow(t.Context(), "SELECT count(*) FROM user_parcel_contact_lookups WHERE user_id=$1 AND parcel_id=$2", string(owner), parcel).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if err := store.DB.QueryRow(t.Context(), "SELECT revision FROM user_parcels WHERE user_id=$1 AND parcel_id=$2", string(owner), parcel).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if count != 0 || revision != after {
		t.Fatalf("contact rows %d revision %d -> %d", count, revision, after)
	}
	if _, err := store.DB.Exec(t.Context(), `INSERT INTO parcel_owner_labels(parcel_id,out_of_state_mailing,entity_name_indicator,corporate_name_indicator,matched_suffix,matched_owner_line,classified_at) VALUES($1,'unknown','matched','not_detected','LLC',1,now())`, parcel); err != nil {
		t.Fatal(err)
	}
	if got := request("GET", owner, "", "", ""); got.Code != 200 || !strings.Contains(got.Body.String(), `"enabled":true`) {
		t.Fatalf("entity research availability: %d %s", got.Code, got.Body.String())
	}
	c.Brave, err = bravesearch.NewClient(bravesearch.Config{BaseURL: provider.URL, APIKey: "synthetic-key"}, provider.Client())
	if err != nil {
		t.Fatal(err)
	}
	if got := request("POST", owner, body, contactsOrigin, "application/json"); got.Code != 200 || calls.Load() != 2 {
		t.Fatalf("entity research: %d calls=%d", got.Code, calls.Load())
	}
	_, err = store.mutate(t.Context(), owner, parcel, "exclude", "", "not interested", after)
	if err != nil {
		t.Fatal(err)
	}
	if got := request("POST", owner, body, contactsOrigin, "application/json"); got.Code != 409 || calls.Load() != 2 {
		t.Fatalf("excluded %d calls=%d", got.Code, calls.Load())
	}
	if got := request("GET", owner, "", "", ""); got.Code != 200 || !strings.Contains(got.Body.String(), `"enabled":false`) {
		t.Fatalf("excluded availability: %d", got.Code)
	}
	c.Brave = nil
	if got := request("POST", owner, body, contactsOrigin, "application/json"); got.Code != 409 || calls.Load() != 2 {
		t.Fatalf("disabled %d calls=%d", got.Code, calls.Load())
	}
	_, err = store.mutate(t.Context(), owner, parcel, "remove", "", "", after+1)
	if err != nil {
		t.Fatal(err)
	}
	if got := request("GET", owner, "", "", ""); got.Code != 404 {
		t.Fatalf("removed read %d", got.Code)
	}
	if got := request("POST", owner, body, contactsOrigin, "application/json"); got.Code != 404 || calls.Load() != 2 {
		t.Fatalf("removed write %d calls=%d", got.Code, calls.Load())
	}
}
