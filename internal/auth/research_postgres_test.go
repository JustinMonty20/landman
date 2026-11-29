//go:build postgres

package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/JustinMonty20/landman/internal/bravesearch"
	"github.com/JustinMonty20/landman/internal/parcelcrm"
)

func TestResearchAuthenticatedRoute(t *testing.T) {
	f := setup(t)
	buyer := f.login(t, nil)
	var parcel string
	if err := f.pool.QueryRow(t.Context(), `INSERT INTO parcels(county_id,county_code,source_name,source_parcel_id,current_name_1) VALUES('union','37179','union_county_gis',$1,'EXAMPLE LLC') RETURNING id::text`, fmt.Sprintf("research-auth-%d", time.Now().UnixNano())).Scan(&parcel); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.pool.Exec(context.Background(), `DELETE FROM parcels WHERE id=$1`, parcel) })
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		fmt.Fprint(w, `{"query":{"more_results_available":false},"web":{"results":[]}}`)
	}))
	defer provider.Close()
	client, err := bravesearch.NewClient(bravesearch.Config{BaseURL: provider.URL, APIKey: "synthetic-key"}, provider.Client())
	if err != nil {
		t.Fatal(err)
	}
	f.handler.contacts = &parcelcrm.Contacts{DB: f.pool, Brave: client}
	path := testOrigin + "/api/me/favorites/" + parcel + "/research"
	call := func(method, host, origin, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = host
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		f.handler.ServeHTTP(w, r)
		return w
	}
	if got := call("POST", "127.0.0.1:5173", testOrigin, `{"query":"example","source_fingerprint":"`+strings.Repeat("0", 64)+`"}`, buyer); got.Code != 404 {
		t.Fatalf("unsaved %d", got.Code)
	}
	favorite := httptest.NewRequest("PUT", testOrigin+"/api/me/favorites/"+parcel, strings.NewReader(`{}`))
	favorite.Header.Set("Origin", testOrigin)
	favorite.Header.Set("Content-Type", "application/json")
	favorite.AddCookie(buyer)
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, favorite)
	if w.Code != 200 {
		t.Fatalf("favorite %d", w.Code)
	}
	for _, tc := range []struct {
		name, method, host, origin string
		cookie                     *http.Cookie
		status                     int
	}{
		{"anonymous", "GET", "127.0.0.1:5173", "", nil, 401},
		{"invalid host", "GET", "evil.example", "", buyer, 400},
		{"availability", "GET", "127.0.0.1:5173", "", buyer, 200},
		{"invalid origin", "POST", "127.0.0.1:5173", "https://evil.example", buyer, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := call(tc.method, tc.host, tc.origin, `{}`, tc.cookie)
			if got.Code != tc.status || got.Header().Get("Cache-Control") != "no-store" || calls.Load() != 0 {
				t.Fatalf("route %d calls %d", got.Code, calls.Load())
			}
		})
	}
	contacts := httptest.NewRequest("GET", testOrigin+"/api/me/favorites/"+parcel+"/contacts", nil)
	contacts.AddCookie(buyer)
	read := httptest.NewRecorder()
	f.handler.ServeHTTP(read, contacts)
	var source struct {
		Source struct {
			Fingerprint string `json:"fingerprint"`
		} `json:"source"`
	}
	if read.Code != 200 || json.Unmarshal(read.Body.Bytes(), &source) != nil || len(source.Source.Fingerprint) != 64 {
		t.Fatalf("source read %d", read.Code)
	}
	body := fmt.Sprintf(`{"query":"Example LLC contact","source_fingerprint":%q}`, source.Source.Fingerprint)
	got := call("POST", "127.0.0.1:5173", testOrigin, body, buyer)
	if got.Code != 200 || calls.Load() != 1 || got.Header().Get("Cache-Control") != "no-store" || got.Body.String() != "{\"results\":[],\"more_results_available\":false,\"provider\":\"brave\"}\n" {
		t.Fatalf("authenticated search %d %s calls=%d", got.Code, got.Body.String(), calls.Load())
	}
}
