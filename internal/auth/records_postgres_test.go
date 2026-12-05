//go:build postgres

package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/JustinMonty20/landman/internal/parcelcrm"
	"github.com/JustinMonty20/landman/internal/parcelrecords"
)

func TestPrivateRecordsHTTPAuthOriginAndIsolation(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	first := f.login(t, nil)
	second := f.login(t, map[string]any{"sub": "records-second", "email": "second@example.test"})
	var a, b User
	if e := json.Unmarshal(f.request("GET", "/api/me", first).Body.Bytes(), &a); e != nil {
		t.Fatal(e)
	}
	if e := json.Unmarshal(f.request("GET", "/api/me", second).Body.Bytes(), &b); e != nil {
		t.Fatal(e)
	}
	stamp := fmt.Sprint(time.Now().UnixNano())
	var p string
	if e := f.pool.QueryRow(ctx, `INSERT INTO parcels(county_id,county_code,source_name,source_parcel_id,parcel_number) VALUES('union','union','union_county_gis',$1,'00012345') RETURNING id::text`, stamp).Scan(&p); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { f.pool.Exec(ctx, `DELETE FROM parcels WHERE id=$1`, p) })
	for _, u := range []User{a, b} {
		var st string
		if e := f.pool.QueryRow(ctx, `INSERT INTO user_lead_states(user_id,name,position) VALUES($1,'Fixture',0) RETURNING id::text`, u.ID).Scan(&st); e != nil {
			t.Fatal(e)
		}
		if _, e := f.pool.Exec(ctx, `INSERT INTO user_parcels(user_id,parcel_id,state_id) VALUES($1,$2,$3)`, u.ID, p, st); e != nil {
			t.Fatal(e)
		}
	}
	f.handler.contacts = &parcelcrm.Contacts{DB: f.pool}
	f.handler.records = &parcelrecords.Service{DB: f.pool}
	endpoint := "/api/me/favorites/" + p + "/records"
	request := func(method, path, body, origin string, cookie *http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, testOrigin+path, strings.NewReader(body))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		r.Header.Set("Content-Type", "application/json")
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		f.handler.ServeHTTP(w, r)
		return w
	}
	if r := request("GET", endpoint, "", "", nil); r.Code != 401 {
		t.Fatalf("anonymous read %d", r.Code)
	}
	if r := request("GET", "/api/me/favorites/"+p+"/contacts", "", "", first); r.Code != 200 {
		t.Fatalf("contact route with records mounted %d %s", r.Code, r.Body.String())
	}
	for _, method := range []string{"POST", "PUT"} {
		path := endpoint
		if method == "PUT" {
			path += "/settings"
		}
		if r := request(method, path, `{}`, "https://other.test", first); r.Code != 403 {
			t.Fatalf("foreign origin %s %d", method, r.Code)
		}
	}
	for _, body := range []string{`{"user_id":"` + b.ID + `"}`, `{} {}`, `{`, strings.Repeat(" ", 513) + `{}`} {
		if r := request("POST", endpoint, body, testOrigin, first); r.Code != 400 {
			t.Fatalf("invalid JSON accepted %d", r.Code)
		}
	}
	if r := request("GET", "/api/me/records/checks", "", "", first); r.Code != 200 || strings.Contains(r.Body.String(), p) {
		t.Fatalf("off check listed %d %s", r.Code, r.Body.String())
	}
	if r := request("GET", "/api/me/records/checks?after=unsafe", "", "", first); r.Code != 400 {
		t.Fatalf("unsafe list cursor %d", r.Code)
	}
	if r := request("POST", endpoint, `{}`, testOrigin, first); r.Code != 202 {
		t.Fatalf("accepted action %d %s", r.Code, r.Body.String())
	}
	if r := request("GET", "/api/me/records/checks", "", "", first); r.Code != 200 || strings.Contains(r.Body.String(), p) {
		t.Fatalf("manual check listed as schedule %d %s", r.Code, r.Body.String())
	}
	if r := request("GET", "/api/me/records/checks", "", "", second); r.Code != 200 || strings.Contains(r.Body.String(), p) {
		t.Fatalf("cross-account list %d %s", r.Code, r.Body.String())
	}
	if r := request("GET", endpoint, "", "", second); r.Code != 200 || strings.Contains(r.Body.String(), `"operation":{"id"`) {
		t.Fatalf("other account sees operation %d %s", r.Code, r.Body.String())
	}
	if r := request("GET", endpoint, "", "", first); r.Code != 200 || !strings.Contains(r.Body.String(), `"queued"`) {
		t.Fatalf("own pending %d %s", r.Code, r.Body.String())
	}
	if r := request("GET", endpoint+"?before=-1", "", "", first); r.Code != 400 {
		t.Fatalf("invalid cursor %d", r.Code)
	}
	if r := request("PUT", endpoint+"/settings", `{"enabled":true,"interval_minutes":1440,"revision":1}`, testOrigin, first); r.Code != 200 {
		t.Fatalf("schedule %d %s", r.Code, r.Body.String())
	}
	if r := request("GET", "/api/me/records/checks", "", "", first); r.Code != 200 || !strings.Contains(r.Body.String(), p) || !strings.Contains(r.Body.String(), `"revision":2`) || strings.Contains(r.Body.String(), `"snapshots"`) {
		t.Fatalf("enabled summary missing or leaked facts %d %s", r.Code, r.Body.String())
	}
	if r := request("PUT", endpoint+"/settings", `{"enabled":true,"interval_minutes":1440,"revision":1}`, testOrigin, first); r.Code != 409 {
		t.Fatalf("stale revision %d", r.Code)
	}
	var snapshot int64
	if e := f.pool.QueryRow(ctx, `INSERT INTO user_parcel_record_snapshots(user_id,parcel_id,source,source_date,parser_version,fingerprint,facts,evidence,evidence_sha256) VALUES($1,$2,'spatialest','',1,decode(repeat('01',32),'hex'),'{}'::jsonb,decode('7b7d','hex'),decode(repeat('02',32),'hex')) RETURNING id`, a.ID, p).Scan(&snapshot); e != nil {
		t.Fatal(e)
	}
	if _, e := f.pool.Exec(ctx, `INSERT INTO user_parcel_record_changes(user_id,parcel_id,snapshot_id,source,field,old_value,new_value) VALUES($1,$2,$3,'spatialest','identity.PHYSSTRADD','"Old"'::jsonb,'"New"'::jsonb)`, a.ID, p, snapshot); e != nil {
		t.Fatal(e)
	}
	if r := request("GET", "/api/me/records/checks", "", "", first); r.Code != 200 || !strings.Contains(r.Body.String(), `"unreviewed_changes":1`) {
		t.Fatalf("own change missing %d %s", r.Code, r.Body.String())
	}
	if r := request("GET", "/api/me/records/checks", "", "", second); r.Code != 200 || strings.Contains(r.Body.String(), `"unreviewed_changes":1`) {
		t.Fatalf("foreign change leaked %d %s", r.Code, r.Body.String())
	}
	if r := request("GET", endpoint, "", "", second); r.Code != 200 || strings.Contains(r.Body.String(), `"identity.PHYSSTRADD"`) {
		t.Fatalf("foreign change leaked in detail %d %s", r.Code, r.Body.String())
	}
	var change int64
	if e := f.pool.QueryRow(ctx, `SELECT id FROM user_parcel_record_changes WHERE snapshot_id=$1`, snapshot).Scan(&change); e != nil {
		t.Fatal(e)
	}
	review := fmt.Sprintf(`{"through":%d,"revision":2}`, change)
	if r := request("POST", endpoint+"/changes/review", review, "https://other.test", first); r.Code != 403 {
		t.Fatalf("review origin %d", r.Code)
	}
	if r := request("POST", endpoint+"/changes/review", review, testOrigin, second); r.Code != 400 {
		t.Fatalf("foreign review %d", r.Code)
	}
	if r := request("POST", endpoint+"/changes/review", review, testOrigin, first); r.Code != 200 {
		t.Fatalf("own review %d %s", r.Code, r.Body.String())
	}
	if r := request("POST", endpoint+"/changes/review", review, testOrigin, first); r.Code != 409 {
		t.Fatalf("stale review %d", r.Code)
	}
	if r := request("PUT", endpoint+"/settings", `{"enabled":false,"revision":3}`, testOrigin, first); r.Code != 200 {
		t.Fatalf("disable schedule %d %s", r.Code, r.Body.String())
	}
	if r := request("GET", "/api/me/records/checks", "", "", first); r.Code != 200 || strings.Contains(r.Body.String(), p) {
		t.Fatalf("disabled schedule listed %d %s", r.Code, r.Body.String())
	}
	if r := request("GET", endpoint, "", "", first); r.Code != 200 || !strings.Contains(r.Body.String(), `"identity.PHYSSTRADD"`) || !strings.Contains(r.Body.String(), `"revision":4`) {
		t.Fatalf("saved observations missing after disable %d %s", r.Code, r.Body.String())
	}
	// Removing access must not disclose saved metadata through a previously known parcel UUID.
	if _, e := f.pool.Exec(ctx, `UPDATE user_parcels SET favorite=false,revision=revision+1 WHERE user_id=$1 AND parcel_id=$2`, a.ID, p); e != nil {
		t.Fatal(e)
	}
	if r := request("GET", endpoint, "", "", first); r.Code != 404 {
		t.Fatalf("removed favorite %d", r.Code)
	}
}
