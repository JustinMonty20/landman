//go:build postgres

package auth

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/JustinMonty20/landman/internal/parcelcrm"
)

func TestContactRouteSessionHostAndOrigin(t *testing.T) {
	f := setup(t)
	buyer := f.login(t, nil)
	other := f.login(t, map[string]any{"sub": "contact-other", "email": "second@example.test"})
	var parcel string
	if err := f.pool.QueryRow(t.Context(), `INSERT INTO parcels(county_id,county_code,source_name,source_parcel_id,current_name_1,mailing_line_1,mailing_city,mailing_state) VALUES('union','37179','union_county_gis',$1,'ADA ONE','1 Main St','Monroe','NC') RETURNING id::text`, fmt.Sprintf("contact-auth-%d", time.Now().UnixNano())).Scan(&parcel); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		f.pool.Exec(context.Background(), `DELETE FROM user_parcels WHERE parcel_id=$1`, parcel)
		f.pool.Exec(context.Background(), `DELETE FROM parcels WHERE id=$1`, parcel)
	})
	// Use the public favorite route so the test exercises the auth to CRM boundary.
	favorite := httptest.NewRequest("PUT", testOrigin+"/api/me/favorites/"+parcel, strings.NewReader(`{}`))
	favorite.Header.Set("Origin", testOrigin)
	favorite.Header.Set("Content-Type", "application/json")
	favorite.AddCookie(buyer)
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, favorite)
	if response.Code != 200 {
		t.Fatalf("favorite %d %s", response.Code, response.Body.String())
	}
	f.handler.contacts = &parcelcrm.Contacts{DB: f.pool}
	path := "/api/me/favorites/" + parcel + "/contacts"
	for _, tc := range []struct {
		name, method, host, origin, body string
		cookie                           *http.Cookie
		want                             int
	}{
		{"anonymous", "GET", "127.0.0.1:5173", "", "", nil, 401},
		{"other user", "GET", "127.0.0.1:5173", "", "", other, 404},
		{"valid read", "GET", "127.0.0.1:5173", "", "", buyer, 200},
		{"bad host", "GET", "evil.example", "", "", buyer, 400},
		{"bad origin", "POST", "127.0.0.1:5173", "https://evil.example", `{}`, buyer, 403},
		{"oversized JSON", "POST", "127.0.0.1:5173", testOrigin, strings.Repeat("x", 3000), buyer, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, testOrigin+path, strings.NewReader(tc.body))
			r.Host = tc.host
			if tc.method == "POST" {
				r.Header.Set("Origin", tc.origin)
				r.Header.Set("Content-Type", "application/json")
			}
			if tc.cookie != nil {
				r.AddCookie(tc.cookie)
			}
			w := httptest.NewRecorder()
			f.handler.ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("status %d want %d: %s", w.Code, tc.want, w.Body.String())
			}
		})
	}
}
