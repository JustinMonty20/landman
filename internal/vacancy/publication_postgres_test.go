//go:build postgres

package vacancy

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/JustinMonty20/landman/internal/parcelapi"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPublicationAndGenerationInvalidation(t *testing.T) {
	ctx := context.Background()
	dsn := os.Getenv("API_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("API_TEST_DATABASE_URL not set")
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var db string
	if err = pool.QueryRow(ctx, `SELECT current_database()`).Scan(&db); err != nil || !strings.HasPrefix(db, "landman_api_test_") {
		t.Fatal("requires disposable database", err)
	}
	if err = Publish(ctx, pool); err != nil {
		t.Fatal("publish without eligible live generations: ", err)
	}
	raw, err := os.ReadFile("testdata/publication.sql")
	if err != nil {
		t.Fatal(err)
	}
	threeReceipts := regexp.MustCompile(`"receipts":\[[^]]+\]`)
	spans := threeReceipts.FindAllStringIndex(string(raw), -1)
	if len(spans) != 4 {
		t.Fatal("expected both fixture receipt tapes and their digests")
	}
	impossible := string(raw[:spans[2][0]]) + `"receipts":[{"http_status":200,"response_complete":true,"revision":"assessment-count-first-v1","request":"https://atlas.unioncountync.gov/server/rest/services/Property_Tax_Live/Assessed_Value/MapServer/0/query?f=json&returnCountOnly=true&where=1%3D1"},{"http_status":200,"response_complete":true,"revision":"assessment-count-first-v1","request":"https://atlas.unioncountync.gov/server/rest/services/Property_Tax_Live/Assessed_Value/MapServer/0/query?f=json&returnCountOnly=true&where=OBJECTID"},{"http_status":200,"response_complete":true,"revision":"assessment-count-first-v1","request":"https://atlas.unioncountync.gov/server/rest/services/Property_Tax_Live/Assessed_Value/MapServer/0/query?f=json&outFields=%2A&where=OBJECTID"}]` + string(raw[spans[2][1]:])
	denied, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer denied.Rollback(ctx)
	if _, err := denied.Exec(ctx, impossible); err == nil || !strings.Contains(err.Error(), "current capture protocol") {
		t.Fatalf("impossible count-first tape admitted: %v", err)
	}
	if err := denied.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	wrongSource := strings.Replace(string(raw), "'https://atlas.unioncountync.gov/server/rest/services/OperationalLayers/MapServer/171/query','synthetic terms'", "'https://example.test/wrong/query','synthetic terms'", 1)
	if wrongSource == string(raw) {
		t.Fatal("source URL rejection fixture was not changed")
	}
	refusal, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer refusal.Rollback(ctx)
	if _, err = refusal.Exec(ctx, wrongSource); err == nil || !strings.Contains(err.Error(), "current capture protocol and complete live HTTP receipts") {
		t.Fatal("wrong live source URL admitted: ", err)
	}
	if err = refusal.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	outOfRange := strings.Replace(string(raw), "current_date,2026 FROM vacancy_test_g", "current_date,10000 FROM vacancy_test_g", 1)
	if outOfRange == string(raw) {
		t.Fatal("out-of-range year fixture not changed")
	}
	refusal, err = pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer refusal.Rollback(ctx)
	if _, err = refusal.Exec(ctx, outOfRange); err == nil {
		t.Fatal("out-of-range reported year admitted")
	}
	if err = refusal.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	legacy := string(raw)
	receipts := regexp.MustCompile(`"receipts":\[[^]]+\]`)
	location := receipts.FindStringIndex(legacy)
	if location == nil {
		t.Fatal("no retained receipt fixture")
	}
	legacy = legacy[:location[0]] + `"receipts":[{"http_status":200,"response_complete":true,"request":"https://atlas.unioncountync.gov/server/rest/services/OperationalLayers/MapServer/171/query?where=1%3D1"},{"http_status":200,"response_complete":true,"request":"https://atlas.unioncountync.gov/server/rest/services/OperationalLayers/MapServer/171/query?where=1%3D1"}]` + legacy[location[1]:]
	refusal, err = pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer refusal.Rollback(ctx)
	if _, err = refusal.Exec(ctx, legacy); err == nil || !strings.Contains(err.Error(), "current capture protocol") {
		t.Fatalf("legacy bounded capture admitted: %v", err)
	}
	if err = refusal.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, string(raw)); err != nil {
		tx.Rollback(ctx)
		t.Fatal("seed public synthetic source: ", err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal("commit synthetic source: ", err)
	}
	if err = Publish(ctx, pool); err != nil {
		t.Fatal("publish synthetic source: ", err)
	}
	// Exercise the public publisher with admitted synthetic generations. Clearing
	// only the derived cache simulates the first publish after a shape upgrade.
	type footprint struct {
		name, rings  string
		crs          int
		parcel, tier string
		parts        int
		usable       bool
	}
	samples := []footprint{
		{"web mercator alias", `[[[10,1],[15,1],[15,5],[10,5],[10,1]]]`, 102100, "vacancy-test-b", "low", 1, true},
		{"null ordinate", `[[[null,1],[15,1],[15,5],[0,5],[null,1]]]`, 3857, "vacancy-test-a", "high", 0, false},
		{"false ordinate", `[[[false,1],[15,1],[15,5],[0,5],[false,1]]]`, 3857, "vacancy-test-a", "high", 0, false},
		{"string ordinate", `[[["bad",1],[15,1],[15,5],[0,5],["bad",1]]]`, 3857, "vacancy-test-a", "high", 0, false},
		{"non-numeric y", `[[[0,"bad"],[15,0],[15,5],[0,5],[0,"bad"]]]`, 3857, "vacancy-test-a", "high", 0, false},
		{"extra ordinate", `[[[0,0,9],[15,0],[15,5],[0,5],[0,0,9]]]`, 3857, "vacancy-test-a", "high", 0, false},
		{"hole does not cover parcel", `[[[-1,-1],[11,-1],[11,11],[-1,11],[-1,-1]],[[0,0],[0,10],[10,10],[10,0],[0,0]]]`, 102100, "vacancy-test-a", "high", 1, true},
		{"detached shell overlaps", `[[[10,1],[15,1],[15,5],[10,5],[10,1]],[[21,1],[24,1],[24,4],[21,4],[21,1]]]`, 3857, "vacancy-test-c", "medium", 2, true},
		{"nested island", `[[[10,0],[20,0],[20,10],[10,10],[10,0]],[[11,1],[11,9],[19,9],[19,1],[11,1]],[[12,2],[18,2],[18,8],[12,8],[12,2]]]`, 3857, "vacancy-test-b", "low", 2, true},
		{"self crossing", `[[[10,1],[15,5],[10,5],[15,1],[10,1]]]`, 3857, "vacancy-test-a", "high", 0, false},
		{"overlapping shells", `[[[10,0],[15,0],[15,5],[10,5],[10,0]],[[14,1],[18,1],[18,6],[14,6],[14,1]]]`, 3857, "vacancy-test-a", "high", 0, false},
		{"concave crossing hole", `[[[10,0],[20,0],[20,10],[17,10],[17,3],[13,3],[13,10],[10,10],[10,0]],[[12,8],[18,8],[18,9],[12,9],[12,8]]]`, 3857, "vacancy-test-a", "high", 0, false},
		{"touching rings", `[[[10,0],[20,0],[20,10],[10,10],[10,0]],[[10,2],[12,2],[12,4],[10,4],[10,2]]]`, 3857, "vacancy-test-a", "high", 0, false},
		{"open ring", `[[[10,1],[15,1],[15,5],[10,5]]]`, 3857, "vacancy-test-a", "high", 0, false},
		{"empty rings", `[]`, 3857, "vacancy-test-a", "high", 0, false},
		{"parcel boundary contact", `[[[30,0],[32,0],[32,10],[30,10],[30,0]]]`, 3857, "vacancy-test-c", "medium", 1, true},
		{"unknown crs", `[[[10,1],[15,1],[15,5],[10,5],[10,1]]]`, 4326, "vacancy-test-a", "high", 0, false},
	}
	for _, depth := range []int{1, 4, 7} {
		// All four corners are inside. Both horizontal edges cross the notch.
		rings := fmt.Sprintf(`[[[10,0],[20,0],[20,10],[17,10],[17,%d],[13,%d],[13,10],[10,10],[10,0]],[[12,8],[18,8],[18,9],[12,9],[12,8]]]`, depth, depth)
		samples = append(samples, footprint{fmt.Sprintf("crossing at %d", depth), rings, 3857, "vacancy-test-a", "high", 0, false})
	}
	for _, sample := range samples {
		t.Run(sample.name, func(t *testing.T) {
			_, err := pool.Exec(ctx, `UPDATE vacancy_live_structures SET geometry=jsonb_build_object('rings',$1::jsonb),source_crs=$2
 WHERE generation_id=(SELECT id FROM vacancy_live_generations WHERE capture_id=(SELECT capture_id FROM vacancy_latest_observations WHERE source_name='union_structures_171'))`, sample.rings, sample.crs)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = pool.Exec(ctx, `DELETE FROM vacancy_live_shapes`); err != nil {
				t.Fatal(err)
			}
			if err = Publish(ctx, pool); err != nil {
				t.Fatal(err)
			}
			var tier string
			if err = pool.QueryRow(ctx, `SELECT a.tier FROM vacancy_assessments a JOIN parcels p ON p.id=a.parcel_id WHERE p.source_parcel_id=$1`, sample.parcel).Scan(&tier); err != nil || tier != sample.tier {
				t.Fatalf("parcel %s tier=%s want %s: %v", sample.parcel, tier, sample.tier, err)
			}
			if sample.name == "web mercator alias" {
				if err = pool.QueryRow(ctx, `SELECT a.tier FROM vacancy_assessments a JOIN parcels p ON p.id=a.parcel_id WHERE p.source_parcel_id='vacancy-test-a'`).Scan(&tier); err != nil || tier != "high" {
					t.Fatalf("unrelated eligible parcel tier=%s want high: %v", tier, err)
				}
			}
			var parts int
			var usable bool
			if err = pool.QueryRow(ctx, `SELECT COALESCE(ST_NumGeometries(shape),0),shape IS NOT NULL FROM vacancy_live_shapes LIMIT 1`).Scan(&parts, &usable); err != nil || parts != sample.parts || usable != sample.usable {
				t.Fatalf("shape parts=%d usable=%v want %d/%v: %v", parts, usable, sample.parts, sample.usable, err)
			}
			if err = Publish(ctx, pool); err != nil {
				t.Fatalf("repeat publication: %v", err)
			}
		})
	}
	if _, err = pool.Exec(ctx, `UPDATE vacancy_live_structures SET source_crs=3857,geometry='{"rings":[[[10,1],[15,1],[15,5],[10,5],[10,1]]]}'::jsonb`); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `DELETE FROM vacancy_live_shapes`); err != nil {
		t.Fatal(err)
	}
	if err = Publish(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var first, second time.Time
	if err = pool.QueryRow(ctx, `SELECT assessed_at FROM vacancy_assessments a JOIN parcels p ON p.id=a.parcel_id WHERE p.source_parcel_id='vacancy-test-a'`).Scan(&first); err != nil {
		t.Fatal(err)
	}
	if err = Publish(ctx, pool); err != nil {
		t.Fatal("repeat identical publication: ", err)
	}
	if err = pool.QueryRow(ctx, `SELECT assessed_at FROM vacancy_assessments a JOIN parcels p ON p.id=a.parcel_id WHERE p.source_parcel_id='vacancy-test-a'`).Scan(&second); err != nil || !second.Equal(first) {
		t.Fatalf("repeat rewrote unchanged assessment: %v / %v: %v", first, second, err)
	}
	if _, err = pool.Exec(ctx, `UPDATE vacancy_live_validation SET effective_av_year=2027 WHERE source_name='union_assessed_value_0'`); err == nil {
		t.Fatal("allowed in-place change to approved effective AV year")
	}
	for _, want := range []struct{ pid, tier string }{{"vacancy-test-a", "high"}, {"vacancy-test-b", "low"}, {"vacancy-test-c", "medium"}} {
		var got string
		err = pool.QueryRow(ctx, `SELECT a.tier FROM vacancy_assessments a JOIN parcels p ON p.id=a.parcel_id WHERE p.source_parcel_id=$1`, want.pid).Scan(&got)
		if err != nil || got != want.tier {
			t.Fatalf("%s tier=%q, want %q: %v", want.pid, got, want.tier, err)
		}
	}
	handler := parcelapi.New(pool)
	request := func(path string) map[string]any {
		t.Helper()
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 {
			t.Fatalf("GET %s status %d: %s", path, w.Code, w.Body.String())
		}
		var result map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	var id string
	if err = pool.QueryRow(ctx, `SELECT id::text FROM parcels WHERE source_parcel_id='vacancy-test-a'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	box := "bbox=-0.00001,-0.00001,0.0003,0.0002"
	checkMatches := func(filter string, want float64) {
		t.Helper()
		for path, field := range map[string]string{"/api/v1/parcels?": "count", "/api/v1/parcels/map?zoom=14&": "match_count", "/api/v1/parcels/map?zoom=8&": "match_count"} {
			if got := request(path + box + "&" + filter); got[field] != want {
				t.Fatalf("%s %s: want %v, got %v", path, filter, want, got)
			}
		}
	}
	checkMatches("no_reported_dwelling=true", 3)
	checkMatches("no_mapped_structures=true", 2)
	checkMatches("no_mapped_structures=false&no_reported_dwelling=true", 1)
	var building string
	if err = pool.QueryRow(ctx, `SELECT id::text FROM parcels WHERE source_parcel_id='vacancy-test-b'`).Scan(&building); err != nil {
		t.Fatal(err)
	}
	detail := request("/api/v1/parcels/" + building + "/vacancy")
	if detail["dwelling_reported"] != false || detail["footprint_count"] != float64(1) || detail["footprint_area_sqft"].(float64) <= 0 || detail["facts"].(map[string]any)["building_value"] != float64(100) {
		t.Fatalf("unidentified building: %v", detail)
	}
	for _, housing := range []string{"Site Built Housing", "Manufactured Housing"} {
		if _, err = pool.Exec(ctx, `UPDATE parcel_evidence_current SET source_features=source_features ||
 jsonb_build_array(jsonb_build_object('attributes',jsonb_build_object('STRUCTTYPE',$1::text))) WHERE source_parcel_id='vacancy-test-b'`, housing); err != nil {
			t.Fatal(err)
		}
		checkMatches("no_reported_dwelling=true", 2)
		if request("/api/v1/parcels/" + building + "/vacancy")["dwelling_reported"] != true {
			t.Fatalf("missed %s on another part", housing)
		}
		if _, err = pool.Exec(ctx, `UPDATE parcel_evidence_current SET source_features=source_features - 1 WHERE source_parcel_id='vacancy-test-b'`); err != nil {
			t.Fatal(err)
		}
	}
	if got := request("/api/v1/parcels?" + box + "&vacancy_tier=high"); got["count"] != float64(1) {
		t.Fatalf("strong list: %v", got)
	}
	if got := request("/api/v1/parcels/map?" + box + "&zoom=14&vacancy_tier=high"); got["match_count"] != float64(1) {
		t.Fatalf("strong map: %v", got)
	}
	for _, tier := range []string{"low", "medium"} {
		if got := request("/api/v1/parcels?" + box + "&vacancy_tier=" + tier); got["count"] != float64(1) {
			t.Fatalf("%s list: %v", tier, got)
		}
		if got := request("/api/v1/parcels/map?" + box + "&zoom=14&vacancy_tier=" + tier); got["match_count"] != float64(1) {
			t.Fatalf("%s map: %v", tier, got)
		}
	}
	if got := request("/api/v1/parcels/" + id + "/vacancy"); got["tier"] != "high" || got["available"] != true || got["assessment_source_as_of"] != nil || got["structure_source_as_of"] != nil || got["facts"].(map[string]any)["reported_av_year"] != float64(2026) {
		t.Fatalf("strong detail or provenance: %v", got)
	}
	// Neither a fallback OBJECTID nor an earlier multipart building report
	// may be interpreted as an unambiguous empty parcel.
	for _, sample := range []struct{ raw, signal string }{
		{`[{"attributes":{"PID":"vacancy-test-a","YEARBLT":" 0 ","SQFT":"0"}}]`, "supports"},
		{`[{"attributes":{"PID":"vacancy-test-a","YEARBLT":0,"SQFT":0,"STRUCTTYPE":"Garage","STRUCTSTYLE":"Ranch"}}]`, "supports"},
		{`[{"attributes":{"PID":"vacancy-test-a","YEARBLT":" ","SQFT":0}}]`, "unused"},
		{`[{"attributes":{"PID":"vacancy-test-a","YEARBLT":"\t\n\r\u000b\u000c\u00a0\u2003","SQFT":0}}]`, "unused"},
		{`[{"attributes":{"PID":"vacancy-test-a","YEARBLT":"0x0p0","SQFT":0}}]`, "unused"},
		{`[{"attributes":{"PID":"vacancy-test-a","YEARBLT":"1e9999999","SQFT":0}}]`, "unused"},
		{`[{"attributes":{"PID":"vacancy-test-a","YEARBLT":"0e9999999","SQFT":0}}]`, "supports"},
		{`[{"attributes":{"PID":"vacancy-test-a","YEARBLT":null,"SQFT":0}}]`, "unused"},
	} {
		if _, err := pool.Exec(ctx, `UPDATE parcel_evidence_current SET source_features=$1::jsonb WHERE source_parcel_id='vacancy-test-a'`, sample.raw); err != nil {
			t.Fatal(err)
		}
		if err := Publish(ctx, pool); err != nil {
			t.Fatal("accepted numeric spelling aborted publication: ", err)
		}
		want := "high"
		if sample.signal == "unused" {
			want = "medium"
		}
		if got := request("/api/v1/parcels/" + id + "/vacancy"); got["tier"] != want || got["facts"].(map[string]any)["parcel_signal"] != sample.signal {
			t.Fatalf("source %s want %s with parcel signal %s, got %v", sample.raw, want, sample.signal, got)
		}
	}
	for _, sample := range []struct{ features, tier string }{
		{`[{"attributes":{"OBJECTID":1,"PID":"","YEARBLT":0,"SQFT":0}}]`, "unknown"},
		{`[]`, "unknown"},
	} {
		if _, err = pool.Exec(ctx, `UPDATE parcel_evidence_current SET source_features=$1::jsonb WHERE source_parcel_id='vacancy-test-a'`, sample.features); err != nil {
			t.Fatal(err)
		}
		if err = Publish(ctx, pool); err != nil {
			t.Fatal(err)
		}
		if got := request("/api/v1/parcels/" + id + "/vacancy"); got["tier"] != sample.tier || got["facts"].(map[string]any)["parcel_signal"] != "unused" {
			t.Fatalf("ambiguous source affected other categories: %v", got)
		}
	}
	if _, err = pool.Exec(ctx, `UPDATE parcel_evidence_current SET source_features=jsonb_build_array(jsonb_build_object('attributes',jsonb_build_object('PID','vacancy-test-a','YEARBLT',0,'SQFT',0))) WHERE source_parcel_id='vacancy-test-a'`); err != nil {
		t.Fatal(err)
	}
	if err = Publish(ctx, pool); err != nil {
		t.Fatal(err)
	}
	// The projection follows the last source part. Vacancy must not depend on it.
	for _, positiveLast := range []bool{false, true} {
		year, sqft := 0, 0
		parts := `[{"attributes":{"OBJECTID":1,"PID":"vacancy-test-a","YEARBLT":2001,"SQFT":100}},{"attributes":{"OBJECTID":2,"PID":"vacancy-test-a","YEARBLT":0,"SQFT":0}}]`
		if positiveLast {
			year, sqft = 2001, 100
			parts = `[{"attributes":{"OBJECTID":1,"PID":"vacancy-test-a","YEARBLT":0,"SQFT":0}},{"attributes":{"OBJECTID":2,"PID":"vacancy-test-a","YEARBLT":2001,"SQFT":100}}]`
		}
		if _, err = pool.Exec(ctx, `UPDATE parcels SET year_built=$1,sqft=$2 WHERE id=$3::uuid`, year, sqft, id); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, `UPDATE parcel_evidence_current c SET source_features=$1::jsonb,parcel_row_version=p.xmin::text FROM parcels p WHERE p.id=$2::uuid AND c.source_parcel_id=p.source_parcel_id`, parts, id); err != nil {
			t.Fatal(err)
		}
		if err = Publish(ctx, pool); err != nil {
			t.Fatal(err)
		}
		got := request("/api/v1/parcels/" + id + "/vacancy")
		facts := got["facts"].(map[string]any)
		if got["tier"] != "medium" || facts["parcel_signal"] != "opposes" || facts["year_built"] != float64(2001) || facts["sqft"] != float64(100) {
			t.Fatalf("multipart positive last=%t: %v", positiveLast, got)
		}
	}
	var savedEvidence []byte
	if err = pool.QueryRow(ctx, `SELECT to_jsonb(c) FROM parcel_evidence_current c WHERE source_parcel_id='vacancy-test-a'`).Scan(&savedEvidence); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `DELETE FROM parcel_evidence_current WHERE source_parcel_id='vacancy-test-a'`); err != nil {
		t.Fatal(err)
	}
	if err = Publish(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if got := request("/api/v1/parcels/" + id + "/vacancy"); got["tier"] != "unknown" || got["facts"].(map[string]any)["assessment_reason"] != "parcel_identity_ambiguous" || got["facts"].(map[string]any)["structure_reason"] != "parcel_identity_ambiguous" {
		t.Fatalf("missing identity evidence matched other sources: %v", got)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO parcel_evidence_current SELECT * FROM jsonb_populate_record(NULL::parcel_evidence_current,$1::jsonb)`, savedEvidence); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `UPDATE parcels SET year_built=0,sqft=0 WHERE id=$1::uuid`, id); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `UPDATE parcel_evidence_current c SET source_features='[{"attributes":{"PID":"vacancy-test-a","YEARBLT":0,"SQFT":0}}]',parcel_row_version=p.xmin::text FROM parcels p WHERE p.id=$1::uuid AND c.source_parcel_id=p.source_parcel_id`, id); err != nil {
		t.Fatal(err)
	}
	if err = Publish(ctx, pool); err != nil {
		t.Fatal(err)
	}
	// A footprint shared by a newly inserted neighbor withdraws the unchanged
	// assessed parcel. Rollbacks must not advance the transactional revision.
	var neighborID, assessedID string
	var assessedRowBefore, assessedRowAfter string
	if err = pool.QueryRow(ctx, `SELECT id::text,xmin::text FROM parcels WHERE source_parcel_id='vacancy-test-b'`).Scan(&assessedID, &assessedRowBefore); err != nil {
		t.Fatal(err)
	}
	checkB := func(tier string, available bool) {
		t.Helper()
		if got := request("/api/v1/parcels/" + assessedID + "/vacancy"); got["tier"] != tier || got["available"] != available {
			t.Fatalf("neighbor detail want %s/%v: %v", tier, available, got)
		}
		for _, path := range []string{"/api/v1/parcels?" + box + "&vacancy_tier=low", "/api/v1/parcels/map?" + box + "&zoom=14&vacancy_tier=low"} {
			got := request(path)
			key := "count"
			if strings.Contains(path, "/map?") {
				key = "match_count"
			}
			expected := float64(0)
			if tier == "low" {
				expected = 1
			}
			if got[key] != expected {
				t.Fatalf("neighbor %s want %v: %v", path, expected, got)
			}
		}
	}
	insertNeighbor := `INSERT INTO parcels(county_id,county_code,source_name,source_parcel_id,parcel_number,shape) VALUES ('union','179','union_county_gis','vacancy-topology-neighbor','vacancy-topology-neighbor',ST_MakeEnvelope(11,2,14,4,3857)) RETURNING id::text`
	rollback, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer rollback.Rollback(ctx)
	if err = rollback.QueryRow(ctx, insertNeighbor).Scan(&neighborID); err != nil {
		t.Fatal(err)
	}
	if err = rollback.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	checkB("low", true)
	if err = pool.QueryRow(ctx, insertNeighbor).Scan(&neighborID); err != nil {
		t.Fatal(err)
	}
	checkB("unknown", false)
	if err = Publish(ctx, pool); err != nil {
		t.Fatal(err)
	}
	checkB("low", true)
	rollback, err = pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer rollback.Rollback(ctx)
	if _, err = rollback.Exec(ctx, `UPDATE parcels SET shape=ST_MakeEnvelope(40,0,41,1,3857) WHERE id=$1::uuid`, neighborID); err != nil {
		t.Fatal(err)
	}
	if err = rollback.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	checkB("low", true)
	if _, err = pool.Exec(ctx, `UPDATE parcels SET shape=ST_MakeEnvelope(40,0,41,1,3857) WHERE id=$1::uuid`, neighborID); err != nil {
		t.Fatal(err)
	}
	checkB("unknown", false)
	if err = Publish(ctx, pool); err != nil {
		t.Fatal(err)
	}
	checkB("low", true)
	// An idempotent neighbor geometry update does not withdraw the assessment.
	if _, err = pool.Exec(ctx, `UPDATE parcels SET shape=ST_MakeEnvelope(40,0,41,1,3857) WHERE id=$1::uuid`, neighborID); err != nil {
		t.Fatal(err)
	}
	checkB("low", true)
	rollback, err = pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer rollback.Rollback(ctx)
	if _, err = rollback.Exec(ctx, `DELETE FROM parcels WHERE id=$1::uuid`, neighborID); err != nil {
		t.Fatal(err)
	}
	if err = rollback.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	checkB("low", true)
	if _, err = pool.Exec(ctx, `UPDATE parcels SET shape=ST_MakeEnvelope(11,2,14,4,3857) WHERE id=$1::uuid`, neighborID); err != nil {
		t.Fatal(err)
	}
	if err = Publish(ctx, pool); err != nil {
		t.Fatal(err)
	}
	checkB("low", true)
	if _, err = pool.Exec(ctx, `DELETE FROM parcels WHERE id=$1::uuid`, neighborID); err != nil {
		t.Fatal(err)
	}
	checkB("unknown", false)
	if err = Publish(ctx, pool); err != nil {
		t.Fatal(err)
	}
	checkB("low", true)
	if err = pool.QueryRow(ctx, `SELECT xmin::text FROM parcels WHERE id=$1::uuid`, assessedID).Scan(&assessedRowAfter); err != nil || assessedRowAfter != assessedRowBefore {
		t.Fatalf("assessed parcel changed while neighbor changed: %s / %s: %v", assessedRowBefore, assessedRowAfter, err)
	}
	// Appraisal refresh invalidates the tier, not the independent footprint facts.
	var priorAssessment, newerAssessment string
	if err = pool.QueryRow(ctx, `SELECT capture_id::text FROM vacancy_latest_observations WHERE source_name='union_assessed_value_0'`).Scan(&priorAssessment); err != nil {
		t.Fatal(err)
	}
	if err = pool.QueryRow(ctx, `INSERT INTO ingest_captures(source_name,observed_at,manifest,manifest_sha256,storage_mode,published_at)
 VALUES('union_assessed_value_0',now(),convert_to('{}','UTF8'),decode(repeat('a',64),'hex'),'local',now()) RETURNING id::text`).Scan(&newerAssessment); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `UPDATE vacancy_latest_observations SET capture_id=$1::uuid,observed_at=now() WHERE source_name='union_assessed_value_0'`, newerAssessment); err != nil {
		t.Fatal(err)
	}
	checkMatches("no_mapped_structures=true", 2)
	checkMatches("no_mapped_structures=false", 1)
	checkMatches("vacancy_tier=unknown", 3)
	for parcel, want := range map[string]float64{id: 0, building: 1} {
		wantArea := float64(0)
		if parcel == building {
			wantArea = detail["footprint_area_sqft"].(float64)
		}
		got := request("/api/v1/parcels/" + parcel + "/vacancy")
		if got["available"] != false || got["tier"] != "unknown" || got["facts"] != nil || got["footprint_count"] != want || got["footprint_area_sqft"] != wantArea || got["structure_generation"] == nil || got["structures_retrieved_at"] == nil || got["assessment_generation"] != nil {
			t.Fatalf("appraisal refresh lost independent footprints or retained stale tier: %v", got)
		}
	}
	if _, err = pool.Exec(ctx, `UPDATE vacancy_latest_observations SET capture_id=$1::uuid WHERE source_name='union_assessed_value_0'`, priorAssessment); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `DELETE FROM ingest_captures WHERE id=$1::uuid`, newerAssessment); err != nil {
		t.Fatal(err)
	}
	var priorCapture, newerCapture string
	if err = pool.QueryRow(ctx, `SELECT capture_id::text FROM vacancy_latest_observations WHERE source_name='union_structures_171'`).Scan(&priorCapture); err != nil {
		t.Fatal(err)
	}
	if err = pool.QueryRow(ctx, `INSERT INTO ingest_captures(source_name,observed_at,manifest,manifest_sha256,storage_mode,published_at)
 VALUES('union_structures_171',now(),convert_to('{}','UTF8'),decode(repeat('a',64),'hex'),'local',now()) RETURNING id::text`).Scan(&newerCapture); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `UPDATE vacancy_latest_observations SET capture_id=$1::uuid,observed_at=now() WHERE source_name='union_structures_171'`, newerCapture); err != nil {
		t.Fatal(err)
	}
	if got := request("/api/v1/parcels?" + box + "&vacancy_tier=high"); got["count"] != float64(0) {
		t.Fatalf("unvalidated source refresh still serves strong: %v", got)
	}
	if got := request("/api/v1/parcels/" + id + "/vacancy"); got["tier"] != "unknown" || got["available"] != false {
		t.Fatalf("unvalidated source detail: %v", got)
	}
	checkMatches("no_mapped_structures=true", 0)
	checkMatches("no_mapped_structures=false", 0)
	if got := request("/api/v1/parcels/" + building + "/vacancy"); got["footprint_count"] != nil || got["footprint_area_sqft"] != nil || got["dwelling_reported"] != false {
		t.Fatalf("stale footprints or lost parcel evidence: %v", got)
	}
	if _, err = pool.Exec(ctx, `UPDATE vacancy_latest_observations SET capture_id=$1::uuid WHERE source_name='union_structures_171'`, priorCapture); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `UPDATE parcel_evidence_current SET source_features=
 '[{"attributes":{"STRUCTTYPE":"Site Built Housing"}}]'::jsonb || source_features
 WHERE source_parcel_id='vacancy-test-a'`); err != nil {
		t.Fatal(err)
	}
	before := request("/api/v1/parcels?no_reported_dwelling=true")["count"]
	if _, err = pool.Exec(ctx, `UPDATE parcels SET shape=NULL WHERE id=$1::uuid`, id); err != nil {
		t.Fatal(err)
	}
	if got := request("/api/v1/parcels/" + id + "/vacancy"); got["tier"] != "unknown" || got["available"] != false || got["dwelling_reported"] != true || got["footprint_count"] != nil {
		t.Fatalf("boundary refusal lost housing or retained footprints: %v", got)
	}
	if got := request("/api/v1/parcels?no_reported_dwelling=true")["count"]; got != before {
		t.Fatalf("boundary refusal changed dwelling matches from %v to %v", before, got)
	}
	if _, err = pool.Exec(ctx, `UPDATE parcel_evidence_current SET source_features=source_features - 0 WHERE source_parcel_id='vacancy-test-a'`); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `UPDATE parcels SET shape=ST_MakeEnvelope(0,0,10,10,3857) WHERE id=$1::uuid`, id); err != nil {
		t.Fatal(err)
	}
	if err = Publish(ctx, pool); err != nil {
		t.Fatal("reassess changed parcel without a new parcel observation: ", err)
	}
	if got := request("/api/v1/parcels/" + id + "/vacancy"); got["tier"] != "medium" || got["facts"].(map[string]any)["parcel_signal"] != "unused" {
		t.Fatalf("changed parcel must not vote until a new parcel observation: %v", got)
	}
	if _, err = pool.Exec(ctx, `UPDATE parcel_evidence_current c SET parcel_row_version=p.xmin::text FROM parcels p WHERE c.source_parcel_id=p.source_parcel_id AND p.id=$1::uuid`, id); err != nil {
		t.Fatal(err)
	}
	if err = Publish(ctx, pool); err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `UPDATE parcel_evidence_current SET normalized_hash=repeat('f',64) WHERE source_parcel_id='vacancy-test-a'`)
	if err != nil {
		t.Fatal(err)
	}
	if got := request("/api/v1/parcels?" + box + "&vacancy_tier=unknown"); got["count"] != float64(1) {
		t.Fatalf("stale list unknown: %v", got)
	}
	if got := request("/api/v1/parcels/map?" + box + "&zoom=14&vacancy_tier=high"); got["match_count"] != float64(0) {
		t.Fatalf("stale map still strong: %v", got)
	}
	if got := request("/api/v1/parcels/" + id + "/vacancy"); got["tier"] != "unknown" || got["available"] != false {
		t.Fatalf("stale detail: %v", got)
	}
	// A corrected replay under the identical generation ID must withdraw both
	// the validation and all assessments before typed rows can be rewritten.
	_, err = pool.Exec(ctx, `UPDATE vacancy_live_generations SET normalized_sha256=repeat('f',64) WHERE capture_id=(SELECT capture_id FROM vacancy_latest_observations WHERE source_name='union_structures_171')`)
	if err != nil {
		t.Fatal("corrected replay invalidation: ", err)
	}
	var n int
	err = pool.QueryRow(ctx, `SELECT count(*) FROM vacancy_assessments a JOIN parcels p ON p.id=a.parcel_id WHERE p.source_parcel_id IN ('vacancy-test-a','vacancy-test-b')`).Scan(&n)
	if err != nil || n != 0 {
		t.Fatalf("stale assessments remain: %d %v", n, err)
	}
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM vacancy_live_shapes WHERE generation_id=(SELECT id FROM vacancy_live_generations WHERE capture_id=(SELECT capture_id FROM vacancy_latest_observations WHERE source_name='union_structures_171'))`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("stale shapes remain: %d %v", n, err)
	}
	if err = Publish(ctx, pool); err != nil {
		t.Fatal("failed to publish without the invalidated generation: ", err)
	}
	if got := request("/api/v1/parcels/" + id + "/vacancy"); got["tier"] != "high" || got["structure_generation"] != nil {
		t.Fatalf("invalidated generation affected available votes: %v", got)
	}
	crossing := strings.ReplaceAll(string(raw), "vacancy-test-a", "vacancy-cross-a")
	crossing = strings.ReplaceAll(crossing, "vacancy-test-b", "vacancy-cross-b")
	crossing = strings.ReplaceAll(crossing, "vacancy-test-c", "vacancy-cross-c")
	crossing = strings.ReplaceAll(crossing, "vacancy-publication-test", "vacancy-cross-publication-test")
	crossing = strings.Replace(crossing, `[[[10,1],[15,1],[15,5],[10,5],[10,1]]]`, `[[[5,1],[15,1],[15,5],[5,5],[5,1]]]`, 1)
	if crossing == string(raw) {
		t.Fatal("cross-boundary fixture unchanged")
	}
	tx, err = pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, crossing); err != nil {
		tx.Rollback(ctx)
		t.Fatal("seed crossing fixture: ", err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err = Publish(ctx, pool); err != nil {
		t.Fatal("publish crossing fixture: ", err)
	}
	for _, want := range []struct{ pid, tier string }{{"vacancy-cross-a", "high"}, {"vacancy-cross-b", "low"}} {
		var tier string
		if err = pool.QueryRow(ctx, `SELECT a.tier FROM vacancy_assessments a JOIN parcels p ON p.id=a.parcel_id WHERE p.source_parcel_id=$1`, want.pid).Scan(&tier); err != nil || tier != want.tier {
			t.Fatalf("crossing %s tier=%s want %s: %v", want.pid, tier, want.tier, err)
		}
	}
	statusCase := strings.ReplaceAll(string(raw), "vacancy-test-", "vacancy-status-")
	statusCase = strings.ReplaceAll(statusCase, "vacancy-publication-test", "vacancy-status-publication-test")
	statusCase = strings.Replace(statusCase, `'existing',3857`, `'retired',3857`, 1)
	tx, err = pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, statusCase); err != nil {
		tx.Rollback(ctx)
		t.Fatal("seed retired-status fixture: ", err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err = Publish(ctx, pool); err != nil {
		t.Fatal("publish retired-status fixture: ", err)
	}
	var retiredTier string
	if err = pool.QueryRow(ctx, `SELECT a.tier FROM vacancy_assessments a JOIN parcels p ON p.id=a.parcel_id WHERE p.source_parcel_id='vacancy-status-b'`).Scan(&retiredTier); err != nil || retiredTier != "low" {
		t.Fatalf("unapproved structure status became %s: %v", retiredTier, err)
	}
	// Model the retained weak approval after migration: it remains recorded,
	// but automation must revalidate it before it supplies evidence.
	var formerID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM parcels WHERE source_parcel_id='vacancy-status-a'`).Scan(&formerID); err != nil {
		t.Fatal(err)
	}
	if got := request("/api/v1/parcels/" + formerID + "/vacancy"); got["tier"] != "high" {
		t.Fatalf("fixture lacks formerly approved tier: %v", got)
	}
	weak, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer weak.Rollback(ctx)
	if _, err := weak.Exec(ctx, `ALTER TABLE vacancy_live_validation DISABLE TRIGGER vacancy_admit_capture_receipts_trigger`); err != nil {
		t.Fatal(err)
	}
	if _, err := weak.Exec(ctx, `UPDATE vacancy_live_validation SET capture_contract_version=0 WHERE capture_id=(SELECT capture_id FROM vacancy_latest_observations WHERE source_name='union_assessed_value_0')`); err != nil {
		t.Fatal(err)
	}
	if _, err := weak.Exec(ctx, `ALTER TABLE vacancy_live_validation ENABLE TRIGGER vacancy_admit_capture_receipts_trigger`); err != nil {
		t.Fatal(err)
	}
	if err := weak.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := Publish(ctx, pool); err != nil {
		t.Fatal("machine revalidation of weak approval: ", err)
	}
	if got := request("/api/v1/parcels/" + formerID + "/vacancy"); got["tier"] != "high" || got["available"] != true {
		t.Fatalf("weak approval not replaced by automatic validation: %v", got)
	}
	checkAssessmentParcelLockOrder(t, pool)
	if _, err = pool.Exec(ctx, `UPDATE vacancy_live_assessments SET market_building=500
 WHERE generation_id=(SELECT generation_id FROM vacancy_current_validation WHERE source_name='union_assessed_value_0')
 AND ordinal=3`); err != nil {
		t.Fatal("seed competing latest AV values: ", err)
	}
	if err = Publish(ctx, pool); err != nil {
		t.Fatal(err)
	}
	got := request("/api/v1/parcels/" + formerID + "/vacancy")
	facts := got["facts"].(map[string]any)
	if got["tier"] != "medium" || facts["building_value"] != nil || facts["assessment_signal"] != "unused" || facts["assessment_reason"] != "reported_av_values_ambiguous" {
		t.Fatalf("competing latest AV values must not vote or present a selected value: %v", got)
	}
	for _, missing := range []string{
		`UPDATE vacancy_live_assessments SET market_building=NULL WHERE parcel_number='vacancy-status-a'`,
		`UPDATE vacancy_live_assessments SET parcel_number='vacancy-unmatched' WHERE parcel_number='vacancy-status-a'`,
	} {
		if _, err = pool.Exec(ctx, missing); err != nil {
			t.Fatal(err)
		}
		if err = Publish(ctx, pool); err != nil {
			t.Fatal(err)
		}
		got := request("/api/v1/parcels/" + formerID + "/vacancy")
		facts := got["facts"].(map[string]any)
		if facts["assessment_signal"] != "unused" || facts["assessment_reason"] != "usable_reported_av_value_missing" || facts["building_value"] != nil {
			t.Fatalf("missing appraisal values became ambiguous or zero: %v", got)
		}
	}
	var assessedCapture, structureCapture string
	if err = pool.QueryRow(ctx, `SELECT
 (SELECT capture_id::text FROM vacancy_latest_observations WHERE source_name='union_assessed_value_0'),
 (SELECT capture_id::text FROM vacancy_latest_observations WHERE source_name='union_structures_171')`).Scan(&assessedCapture, &structureCapture); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `DELETE FROM vacancy_latest_observations WHERE source_name='union_assessed_value_0'`); err != nil {
		t.Fatal(err)
	}
	if err = Publish(ctx, pool); err != nil {
		t.Fatal(err)
	}
	got = request("/api/v1/parcels/" + formerID + "/vacancy")
	facts = got["facts"].(map[string]any)
	if got["tier"] != "medium" || got["assessment_generation"] != nil || facts["structure_signal"] != "unused" ||
		facts["structure_reason"] != "structure_coverage_unverified" || facts["overlapping_footprint"] != false || got["footprint_count"] != float64(0) {
		t.Fatalf("a map without verified coverage must show the observation without raising likelihood: %v", got)
	}
	if _, err = pool.Exec(ctx, `DELETE FROM vacancy_latest_observations WHERE source_name='union_structures_171'`); err != nil {
		t.Fatal(err)
	}
	if err = Publish(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if got := request("/api/v1/parcels/" + formerID + "/vacancy"); got["tier"] != "medium" || got["assessment_generation"] != nil || got["structure_generation"] != nil {
		t.Fatalf("parcel evidence alone must be able to publish: %v", got)
	}
	checkMultiBatchPublish(t, pool)
	if _, err = pool.Exec(ctx, `INSERT INTO vacancy_latest_observations(source_name,capture_id,observed_at)
 SELECT source_name,id,observed_at FROM ingest_captures WHERE id IN ($1::uuid,$2::uuid)`, assessedCapture, structureCapture); err != nil {
		t.Fatal("restore fixture heads: ", err)
	}
}

func checkMultiBatchPublish(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO parcels(county_id,county_code,source_name,source_parcel_id,parcel_number)
 SELECT 'union','179','union_county_gis','vacancy-batch-'||n,'vacancy-batch-'||n FROM generate_series(1,$1::int) n`, publicationBatchSize+1); err != nil {
		t.Fatal("seed more than one page of parcels: ", err)
	}
	defer func() {
		if _, err := pool.Exec(ctx, `DELETE FROM parcels WHERE source_parcel_id LIKE 'vacancy-batch-%'`); err != nil {
			t.Error("delete multi-batch fixture parcels: ", err)
		}
	}()
	var total, classified int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM parcels WHERE county_id='union' AND source_name='union_county_gis'`).Scan(&total); err != nil {
		t.Fatal(err)
	}
	result, err := Run(ctx, pool)
	if err != nil || result.Processed != total {
		t.Fatalf("processed %d/%d parcels: %v", result.Processed, total, err)
	}
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM vacancy_assessments a JOIN parcels p ON p.id=a.parcel_id
 WHERE p.source_parcel_id LIKE 'vacancy-batch-%' AND a.tier='unknown' AND a.rule_version=$1
 AND a.structure_generation IS NULL AND a.assessment_generation IS NULL
 AND a.facts @> '{"parcel_signal":"unused","assessment_signal":"unused","structure_signal":"unused"}'`, RuleVersion).Scan(&classified); err != nil || classified != publicationBatchSize+1 {
		t.Fatalf("published %d/%d unknown fixture parcels: %v", classified, publicationBatchSize+1, err)
	}
}
