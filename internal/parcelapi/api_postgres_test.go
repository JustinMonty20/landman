//go:build postgres

package parcelapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestHTTPPostGIS(t *testing.T) {
	dsn := os.Getenv("API_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("API_TEST_DATABASE_URL not set")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var db string
	if err := pool.QueryRow(context.Background(), "SELECT current_database()").Scan(&db); err != nil || !strings.HasPrefix(db, "landman_api_test_") {
		t.Fatal("refusing non-disposable API database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	ids := make([]string, 3)
	for i := range ids {
		err = pool.QueryRow(ctx, `INSERT INTO parcels(county_id,county_code,source_name,source_parcel_id,parcel_number,situs_line_1,mapped_acres,shape) VALUES('union','union','union_county_gis',$1,$2,'API TEST ROAD',$3,ST_Transform(ST_MakeEnvelope($4,33.1,$5,33.101,4326),3857)) RETURNING id::text`, fmt.Sprintf("api-fixture-%d-%d", time.Now().UnixNano(), i), fmt.Sprintf("APITEST%d", i), 2.5+float64(i), -79.9+float64(i)*.002, -79.899+float64(i)*.002).Scan(&ids[i])
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Exec(context.Background(), "DELETE FROM parcels WHERE id=$1", ids[i])
	}
	h := New(pool)
	request := func(path string) (int, map[string]any) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		var body map[string]any
		if w.Code == 200 && json.Unmarshal(w.Body.Bytes(), &body) != nil {
			t.Fatalf("invalid JSON on %s", path)
		}
		return w.Code, body
	}
	if _, err := pool.Exec(ctx, `UPDATE parcels SET valuation_land=123000,valuation_improvement=0,valuation_total=123000,valuation_assessed=NULL,situs_line_2='Unit 2',situs_city='Monroe',situs_state='NC',situs_postal_code='28112',mailing_city='Different city' WHERE id=$1`, ids[0]); err != nil {
		t.Fatal(err)
	}
	if code, body := request("/api/v1/parcels/" + ids[0]); code != 200 {
		t.Fatalf("parcel detail status %d", code)
	} else {
		address := body["site_address"].(map[string]any)
		if address["line_1"] != "API TEST ROAD" || address["line_2"] != "Unit 2" || address["city"] != "Monroe" || address["state"] != "NC" || address["postal_code"] != "28112" {
			t.Fatalf("physical address: %v", address)
		}
		values := body["valuation"].(map[string]any)
		if values["land"] != "123000.00" || values["improvement"] != "0.00" || values["total"] != "123000.00" || values["assessed"] != nil {
			t.Fatalf("parcel valuations (null and zero distinct): %v", values)
		}
	}
	if code, body := request("/api/v1/parcels/" + ids[0] + "/vacancy"); code != 200 || body["tier"] != "unknown" || body["available"] != false {
		t.Fatalf("unverified vacancy %d %v", code, body)
	}
	bbox := "-79.901,33.099,-79.894,33.102"
	filter := "bbox=" + bbox + "&vacancy_tier=unknown"
	code, list := request("/api/v1/parcels?" + filter + "&page_size=1")
	if code != 200 || list["count"] != float64(3) || len(list["items"].([]any)) != 1 {
		t.Fatalf("first page %d %v", code, list)
	}
	cursor := list["next_cursor"].(string)
	if cursor == "" {
		t.Fatal("missing next cursor")
	}
	code, later := request("/api/v1/parcels?" + filter + "&page_size=1&cursor=" + url.QueryEscape(cursor))
	if code != 200 || later["count"] != float64(3) || later["items"].([]any)[0].(map[string]any)["id"] == list["items"].([]any)[0].(map[string]any)["id"] {
		t.Fatalf("later page %d %v", code, later)
	}
	priorityFilter := "discovery=browse&bbox=" + bbox + "&viewport_bbox=-79.8985,33.099,-79.8965,33.102&page_size=1"
	seen := map[string]bool{}
	priorityCursor := ""
	for i := 0; i < 3; i++ {
		path := "/api/v1/parcels?" + priorityFilter
		if priorityCursor != "" {
			path += "&cursor=" + url.QueryEscape(priorityCursor)
		}
		status, page := request(path)
		if status != 200 || page["count"] != float64(3) || len(page["items"].([]any)) != 1 {
			t.Fatalf("viewport page %d: %d %v", i, status, page)
		}
		id := page["items"].([]any)[0].(map[string]any)["id"].(string)
		if (i == 0 && id != ids[1]) || seen[id] {
			t.Fatalf("viewport priority or duplicate on page %d: %s", i, id)
		}
		seen[id] = true
		if i < 2 {
			priorityCursor = page["next_cursor"].(string)
		} else if page["next_cursor"] != nil {
			t.Fatalf("extra viewport page: %v", page)
		}
	}
	if len(seen) != 3 {
		t.Fatalf("county results lost: %v", seen)
	}
	status, first := request("/api/v1/parcels?discovery=browse&bbox=" + bbox + "&viewport_bbox=-79.901,33.099,-79.8965,33.102&page_size=1")
	if status != 200 {
		t.Fatalf("multi-view first page: %d", status)
	}
	firstID := first["items"].([]any)[0].(map[string]any)["id"].(string)
	if firstID != ids[0] && firstID != ids[1] {
		t.Fatalf("out-of-view parcel first: %s", firstID)
	}
	status, second := request("/api/v1/parcels?discovery=browse&bbox=" + bbox + "&viewport_bbox=-79.901,33.099,-79.8965,33.102&page_size=1&cursor=" + url.QueryEscape(first["next_cursor"].(string)))
	if status != 200 {
		t.Fatalf("multi-view second page: %d", status)
	}
	secondID := second["items"].([]any)[0].(map[string]any)["id"].(string)
	if secondID == firstID || (secondID != ids[0] && secondID != ids[1]) {
		t.Fatalf("view parcel omitted across pages: %s then %s", firstID, secondID)
	}
	status, third := request("/api/v1/parcels?discovery=browse&bbox=" + bbox + "&viewport_bbox=-79.901,33.099,-79.8965,33.102&page_size=1&cursor=" + url.QueryEscape(second["next_cursor"].(string)))
	if status != 200 || third["items"].([]any)[0].(map[string]any)["id"] != ids[2] {
		t.Fatalf("county tail after view pages: %d %v", status, third)
	}
	if code, _ := request("/api/v1/parcels?discovery=browse&bbox=" + bbox + "&viewport_bbox=-79.901,33.099,-79.899,33.102&page_size=1&cursor=" + url.QueryEscape(priorityCursor)); code != 400 {
		t.Fatalf("old viewport cursor accepted after pan: %d", code)
	}
	if _, err = pool.Exec(ctx, `UPDATE parcels SET year_built=year_built WHERE id=$1`, ids[0]); err != nil {
		t.Fatal(err)
	}
	if code, _ := request("/api/v1/parcels?" + filter + "&page_size=1&cursor=" + url.QueryEscape(cursor)); code != 400 {
		t.Fatalf("no-op tuple rewrite accepted stale cursor: %d", code)
	}
	code, list = request("/api/v1/parcels?" + filter + "&page_size=1")
	if code != 200 {
		t.Fatal(code)
	}
	cursor = list["next_cursor"].(string)
	if _, err = pool.Exec(ctx, `UPDATE parcels SET valuation_improvement=1 WHERE id=$1`, ids[0]); err != nil {
		t.Fatal(err)
	}
	if code, _ := request("/api/v1/parcels?" + filter + "&page_size=1&cursor=" + url.QueryEscape(cursor)); code != 400 {
		t.Fatalf("serving row edit accepted stale cursor: %d", code)
	}
	code, list = request("/api/v1/parcels?" + filter + "&page_size=1")
	if code != 200 {
		t.Fatal(code)
	}
	cursor = list["next_cursor"].(string)
	if _, err = pool.Exec(ctx, `UPDATE parcels SET shape=ST_Translate(shape,0.01,0) WHERE id=$1`, ids[0]); err != nil {
		t.Fatal(err)
	}
	if code, _ := request("/api/v1/parcels?" + filter + "&page_size=1&cursor=" + url.QueryEscape(cursor)); code != 400 {
		t.Fatalf("topology edit accepted stale cursor: %d", code)
	}
	code, list = request("/api/v1/parcels?" + filter + "&page_size=1")
	if code != 200 {
		t.Fatal(code)
	}
	cursor = list["next_cursor"].(string)
	if _, err = pool.Exec(ctx, `UPDATE parcels SET updated_at=now()+interval '1 hour' WHERE id=$1`, ids[0]); err != nil {
		t.Fatal(err)
	}
	if code, _ := request("/api/v1/parcels?" + filter + "&page_size=1&cursor=" + url.QueryEscape(cursor)); code != 400 {
		t.Fatalf("stale cursor returned %d", code)
	}
	// Simulate the import window after publication commits but before Runner
	// finishes its attempt. Evidence changes must invalidate the old cursor.
	var running string
	if err := pool.QueryRow(ctx, `INSERT INTO job_attempts(job_id,outcome,attempt_kind) VALUES('union.gis.parcels','running','full_scan') RETURNING id::text`).Scan(&running); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(context.Background(), `DELETE FROM job_attempts WHERE id=$1::uuid`, running)
	if code, list = request("/api/v1/parcels?" + filter + "&page_size=1"); code != 200 {
		t.Fatal(code)
	}
	cursor = list["next_cursor"].(string)
	var observation string
	if err := pool.QueryRow(ctx, `INSERT INTO parcel_evidence_observations(artifact_id,observed_at,attempt_kind,manifest) VALUES($1,now(),'full_scan','{}') RETURNING id::text`, "api-cursor-"+running).Scan(&observation); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(context.Background(), `DELETE FROM parcel_evidence_observations WHERE id=$1::uuid`, observation)
	if _, err := pool.Exec(ctx, `INSERT INTO parcel_evidence_current(county_id,source_name,source_parcel_id,observation_id,source_hash,source_hash_version,normalized_hash,normalizer_version,normalized_hash_version,geometry_hash,geometry_hash_version,source_features)
      SELECT county_id,source_name,source_parcel_id,$2::uuid,repeat('a',64),'test',repeat('b',64),'test','test',repeat('c',64),'test','[]'::jsonb FROM parcels WHERE id=$1::uuid`, ids[0], observation); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(context.Background(), `DELETE FROM parcel_evidence_current WHERE observation_id=$1::uuid`, observation)
	if code, _ := request("/api/v1/parcels?" + filter + "&page_size=1&cursor=" + url.QueryEscape(cursor)); code != 400 {
		t.Fatalf("evidence-only commit under running attempt accepted cursor: %d", code)
	}
	var initialRevision, afterRevision int64
	if err := pool.QueryRow(ctx, `SELECT revision FROM vacancy_source_revision WHERE county_id='union'`).Scan(&initialRevision); err != nil {
		t.Fatal(err)
	}
	for _, commit := range []bool{false, true} {
		change, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range ids[:2] {
			if _, err := change.Exec(ctx, `UPDATE parcels SET valuation_improvement=coalesce(valuation_improvement,0)+1 WHERE id=$1::uuid`, id); err != nil {
				change.Rollback(ctx)
				t.Fatal(err)
			}
		}
		if commit {
			err = change.Commit(ctx)
		} else {
			err = change.Rollback(ctx)
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `SELECT revision FROM vacancy_source_revision WHERE county_id='union'`).Scan(&afterRevision); err != nil {
			t.Fatal(err)
		}
		expected := initialRevision
		if commit {
			expected++
		}
		if afterRevision != expected {
			t.Fatalf("transactional source revision commit=%v: got %d want %d", commit, afterRevision, expected)
		}
	}
	for _, path := range []string{"/api/v1/parcels?bbox=" + bbox + "&vacancy_tier=medium&cursor=" + url.QueryEscape(cursor), "/api/v1/parcels?" + filter + "&cursor=bad", "/api/v1/parcels?likely_vacant=true", "/api/v1/parcels?zoom=14", "/api/v1/parcels/map?bbox=" + bbox + "&zoom=14&page_size=1", "/api/v1/parcels/map?bbox=" + bbox + "&zoom=23", "/api/v1/parcels/map?bbox=0,86,1,87&zoom=8"} {
		if code, _ := request(path); code != 400 {
			t.Errorf("invalid %s returned %d", path, code)
		}
	}
	if code, body := request("/api/v1/parcels"); code != 200 || body["count"] != float64(0) {
		t.Fatalf("no filter %d %v", code, body)
	}
	if code, body := request("/api/v1/parcels/lookup?q=APITEST"); code != 200 || len(body["items"].([]any)) != 3 {
		t.Fatalf("lookup %d %v", code, body)
	}
	for _, zoom := range []int{8, 14} {
		code, body := request(fmt.Sprintf("/api/v1/parcels/map?bbox=%s&zoom=%d&vacancy_tier=unknown", bbox, zoom))
		if code != 200 || body["context_count"] != float64(3) || body["match_count"] != float64(3) {
			t.Fatalf("map %d %d %v", zoom, code, body)
		}
		var contexts, matches float64
		if zoom == 8 {
			for _, v := range body["cells"].([]any) {
				c := v.(map[string]any)
				contexts += c["count"].(float64)
				matches += c["matches"].(float64)
			}
		} else {
			for _, v := range body["features"].([]any) {
				contexts++
				if v.(map[string]any)["match"].(bool) {
					matches++
				}
			}
		}
		if contexts != 3 || matches != 3 {
			t.Fatalf("map %d aggregate %v %v", zoom, contexts, matches)
		}
	}
	if _, err := pool.Exec(ctx, `UPDATE parcels SET shape=ST_Transform(ST_Collect(ST_MakeEnvelope(-79.9,33.1,-79.8997,33.1003,4326),ST_MakeEnvelope(-79.8996,33.1004,-79.8993,33.1007,4326)),3857) WHERE id=$1`, ids[0]); err != nil {
		t.Fatal(err)
	}
	if code, body := request("/api/v1/parcels/map?bbox=" + bbox + "&zoom=14&vacancy_tier=unknown"); code != 200 {
		t.Fatalf("multipart map status=%d", code)
	} else {
		found := false
		for _, value := range body["features"].([]any) {
			feature := value.(map[string]any)
			if feature["id"] == ids[0] {
				found = true
				geometry := feature["geometry"].(map[string]any)
				if geometry["type"] != "MultiPolygon" || len(geometry["coordinates"].([]any)) != 2 {
					t.Fatalf("multipart geometry lost: %v", geometry["type"])
				}
			}
		}
		if !found {
			t.Fatal("multipart parcel omitted from map")
		}
	}
	if _, err := pool.Exec(ctx, `UPDATE parcels SET mapped_acres=NULL WHERE id=$1`, ids[2]); err != nil {
		t.Fatal(err)
	}
	if code, body := request("/api/v1/parcels/map?bbox=" + bbox + "&zoom=14&min_acres=1"); code != 200 || body["context_count"] != float64(3) || body["match_count"] != float64(2) {
		t.Fatalf("null acreage map %d %v", code, body)
	}
	for _, path := range []string{"/api/v1/parcels/" + ids[0], "/api/v1/parcels/" + ids[0] + "/tax", "/api/v1/parcels/" + ids[0] + "/soil", "/api/v1/sources"} {
		if code, _ := request(path); code != 200 {
			t.Errorf("%s: %d", path, code)
		}
	}
	for _, layer := range []string{"zoning", "roads"} {
		if code, body := request("/api/v1/parcels/" + ids[0] + "/" + layer); code != 200 || body["available"] != false || body["freshness"] == nil {
			t.Fatalf("%s unavailable: %d %v", layer, code, body)
		}
		if code, _ := request("/api/v1/parcels/00000000-0000-0000-0000-000000000000/" + layer); code != 404 {
			t.Fatalf("%s missing parcel: %d", layer, code)
		}
		if code, _ := request("/api/v1/parcels/" + ids[0] + "/" + layer + "?bad=1"); code != 400 {
			t.Fatalf("%s invalid query: %d", layer, code)
		}
	}
	code, tax := request("/api/v1/parcels/" + ids[0] + "/tax")
	if code != 200 || tax["reported_delinquent_total"] != nil || tax["delinquent_year_count"] != float64(0) {
		t.Fatalf("missing tax %d %v", code, tax)
	}
	code, soil := request("/api/v1/parcels/" + ids[0] + "/soil")
	if code != 200 || soil["available"] != false {
		t.Fatalf("missing soil %d %v", code, soil)
	}
	vacancyPath := "/api/v1/parcels/" + ids[0] + "/vacancy"
	if _, err := pool.Exec(ctx, `UPDATE parcel_evidence_current c SET parcel_row_version=p.xmin::text
 FROM parcels p WHERE p.id=$1 AND c.observation_id=$2`, ids[0], observation); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO vacancy_assessments (parcel_id,tier,rule_version,parcel_generation,topology_revision,facts,reason)
 SELECT p.id,'medium',2,c.observation_id::text || ':' || c.normalized_hash || ':' || c.geometry_hash || ':' || p.xmin::text,t.revision,
 '{"parcel_signal":"supports","parcel_reason":"zero_year_built_and_sqft","year_built":0,"sqft":0,
   "structure_signal":"unused","structure_reason":"structure_source_or_parcel_boundary_unavailable","overlapping_footprint":null,
   "assessment_signal":"unused","assessment_reason":"assessment_source_unavailable","building_value":null}',
 'one_supporting_category_without_opposition'
 FROM parcels p JOIN parcel_evidence_current c ON c.observation_id=$2
 JOIN vacancy_parcel_topology t ON t.county_id=p.county_id WHERE p.id=$1`, ids[0], observation); err != nil {
		t.Fatal(err)
	}
	if code, body := request(vacancyPath); code != 200 || body["available"] != true || body["tier"] != "medium" {
		t.Fatalf("parcel-only vacancy %d %v", code, body)
	} else {
		for _, field := range []string{"structure_generation", "assessment_generation", "structures_retrieved_at", "assessment_retrieved_at", "structure_source_as_of", "assessment_source_as_of", "footprint_count", "footprint_area_sqft"} {
			if value, present := body[field]; !present || value != nil {
				t.Errorf("missing evidence field %s: %v (present %t)", field, value, present)
			}
		}
		facts := body["facts"].(map[string]any)
		if facts["parcel_signal"] != "supports" || facts["parcel_reason"] != "zero_year_built_and_sqft" || facts["year_built"] != float64(0) || facts["sqft"] != float64(0) ||
			facts["assessment_signal"] != "unused" || facts["assessment_reason"] != "assessment_source_unavailable" || facts["building_value"] != nil ||
			facts["structure_signal"] != "unused" || facts["structure_reason"] != "structure_source_or_parcel_boundary_unavailable" || facts["overlapping_footprint"] != nil {
			t.Fatalf("parcel-only raw facts: %v", facts)
		}
	}
	for _, route := range []struct{ path, count string }{{"/api/v1/parcels?", "count"}, {"/api/v1/parcels/map?zoom=8&", "match_count"}, {"/api/v1/parcels/map?zoom=14&", "match_count"}} {
		for filter, want := range map[string]float64{"vacancy_tier=medium": 1, "vacancy_tier=unknown": 2, "no_mapped_structures=true": 0, "no_mapped_structures=false": 0} {
			if code, body := request(route.path + "bbox=" + bbox + "&" + filter); code != 200 || body[route.count] != want {
				t.Errorf("partial vacancy %s %s: got %d %v, want %v", route.path, filter, code, body, want)
			}
		}
	}
	if _, err := pool.Exec(ctx, `UPDATE parcel_evidence_current SET parcel_row_version=NULL WHERE observation_id=$1`, observation); err != nil {
		t.Fatal(err)
	}
	if code, body := request(vacancyPath); code != 200 || body["available"] != false || body["tier"] != "unknown" {
		t.Fatalf("stale parcel vacancy %d %v", code, body)
	}
	for _, shape := range []string{"POLYGON((-79.9 33.1,-79.899 33.101,-79.9 33.101,-79.899 33.1,-79.9 33.1))", ""} {
		if _, err := pool.Exec(ctx, `UPDATE parcels SET shape=ST_Transform(ST_GeomFromText(NULLIF($1,''),4326),3857) WHERE id=$2`, shape, ids[0]); err != nil {
			t.Fatal(err)
		}
		if code, b := request("/api/v1/parcels/" + ids[0]); code != 200 || b["geometry_available"] != false || b["location"] != nil {
			t.Fatal(code, b)
		}
		if code, b := request("/api/v1/parcels/map?bbox=" + bbox + "&zoom=14"); code != 200 || b["context_count"] != float64(2) {
			t.Fatal(code, b)
		}
	}
	if _, err := pool.Exec(ctx, `UPDATE parcels SET situs_line_1=$1 WHERE id=$2`, strings.Repeat("x", 2<<20), ids[0]); err != nil {
		t.Fatal(err)
	}
	if code, _ := request("/api/v1/parcels/" + ids[0]); code != 413 {
		t.Fatalf("oversized response status=%d", code)
	}
	if code, _ := request("/api/v1/parcels/lookup?q=" + strings.Repeat("x", 80)); code != 413 {
		t.Fatalf("long address prefix status=%d", code)
	}
	canceled, cancelRequest := context.WithCancel(context.Background())
	cancelRequest()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/parcels?vacancy_tier=unknown", nil).WithContext(canceled))
	if w.Code == 200 {
		t.Fatal("canceled request returned data")
	}
}
