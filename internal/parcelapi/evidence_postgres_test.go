//go:build postgres

package parcelapi

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/JustinMonty20/landman/internal/qualification"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestStoredEvidenceGeometry(t *testing.T) {
	dsn := os.Getenv("FEMA_API_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("FEMA_API_TEST_DATABASE_URL not set")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ConnConfig.Database != "landman_api_test_fema" || cfg.ConnConfig.Host != "127.0.0.1" || cfg.ConnConfig.Port == 5432 || len(cfg.ConnConfig.Fallbacks) != 0 {
		t.Fatal("use a disposable FEMA API database")
	}
	ctx := context.Background()
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	const parcel = "c0000000-0000-4000-8000-000000000001"
	const zoning = "c0000000-0000-4000-8000-000000000002"
	const roads = "c0000000-0000-4000-8000-000000000003"
	const flood = "c0000000-0000-4000-8000-000000000004"
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO parcels(id,county_id,county_code,source_name,source_parcel_id,shape) VALUES ($1,'union','union','union_county_gis','evidence-test',ST_GeomFromText('MULTIPOLYGON(((0 0,1000 0,1000 1000,0 1000,0 0),(200 200,200 400,400 400,400 200,200 200)),((1200 0,1300 0,1300 100,1200 100,1200 0)))',3857))`, parcel)
	exec(`INSERT INTO qualification_generations(id,source_group,completed_at) VALUES ($1,'zoning',now()),($2,'roads',now())`, zoning, roads)
	exec(`INSERT INTO qualification_heads VALUES ('zoning',$1),('roads',$2)`, zoning, roads)
	exec(`INSERT INTO qualification_zones(generation_id,layer_id,source_id,jurisdiction,district_code,source_srid,shape,raw_shape,repair_status,repair_delta_m2)
 SELECT $1,190,id,'Fixture',id::text,3857,ST_Multi(g),ST_Multi(g),'original',0 FROM (VALUES (1,ST_MakeEnvelope(-100,-100,500,1100,3857)),(2,ST_MakeEnvelope(500,-100,1400,1100,3857)),(3,ST_MakeEnvelope(2000,2000,2100,2100,3857))) x(id,g)`, zoning)
	exec(`INSERT INTO qualification_jurisdictions(generation_id,layer_id,source_id,name,source_srid,shape,raw_shape,repair_status,repair_delta_m2) SELECT $1,195,1,'Fixture',3857,shape,shape,'original',0 FROM parcels WHERE id=$2`, zoning, parcel)
	exec(`INSERT INTO qualification_roads(generation_id,source_id,name,source_srid,shape) SELECT $1,id,'Tied road',3857,ST_Multi(ST_MakeLine(ST_Point(x,-10,3857),ST_Point(x,1100,3857))) FROM (VALUES (1,-10),(2,1310),(3,3000)) r(id,x)`, roads)
	exec(`INSERT INTO qualification_assessments(parcel_id,source_group,generation_id,boundary_generation_id,geometry_fingerprint,method_version,total_acres,road_state)
 SELECT id,'zoning',$2::uuid,NULL::uuid,md5(ST_AsEWKB(shape)),$4,1,NULL FROM parcels WHERE id=$1 UNION ALL
 SELECT id,'roads',$3::uuid,$2::uuid,md5(ST_AsEWKB(shape)),$5,1,'nearest' FROM parcels WHERE id=$1`, parcel, zoning, roads, qualification.ZoningMethod, qualification.RoadsMethod)
	exec(`INSERT INTO qualification_zone_hits(parcel_id,layer_id,source_id,jurisdiction,district_code,acres,share) VALUES ($1,190,1,'Fixture','1',1,0.5),($1,190,2,'Fixture','2',1,0.5)`, parcel)
	exec(`INSERT INTO qualification_jurisdiction_hits(parcel_id,layer_id,source_id,name,acres,share) VALUES ($1,195,1,'Fixture',1,1)`, parcel)
	exec(`INSERT INTO qualification_road_ties(parcel_id,source_id,distance_feet) VALUES ($1,1,10),($1,2,10)`, parcel)
	exec(`INSERT INTO ingest_captures(id,source_name,observed_at,manifest,manifest_sha256,storage_mode) VALUES ($1,'fema_union',now(),'',decode(repeat('00',32),'hex'),'local')`, flood)
	exec(`INSERT INTO fema_releases(capture_id,study_id,product_id,issued_at,catalog_effective_at,archive_sha256,source_srid,observed_at) VALUES ($1,'37179C',1,now(),now(),'fixture',4269,now())`, flood)
	exec(`INSERT INTO fema_zones SELECT $1,source_id::text,'AE',CASE WHEN source_id=2 THEN 'FLOODWAY' ELSE '' END,'T',ST_Transform(shape,4269),false,0 FROM qualification_zones WHERE generation_id=$2`, flood, zoning)
	exec(`UPDATE fema_zones SET shape=ST_Multi(ST_Transform(ST_MakeEnvelope(100,0,300,1000,3857),4269)) WHERE capture_id=$1 AND source_id='2'`, flood)
	exec(`INSERT INTO fema_zones SELECT capture_id,'4',zone_code,zone_subtype,sfha_flag,shape,false,0 FROM fema_zones WHERE capture_id=$1 AND source_id='1'`, flood)
	exec(`INSERT INTO fema_release_head VALUES ('37179C',$1,$1,now())`, flood)
	var fingerprint string
	if err := pool.QueryRow(ctx, `SELECT md5(ST_AsEWKB(shape)) FROM parcels WHERE id=$1`, parcel).Scan(&fingerprint); err != nil {
		t.Fatal(err)
	}
	h := New(pool)
	request := func(kind, version string, layer int, ids []string, geometry string) *httptest.ResponseRecorder {
		t.Helper()
		q := url.Values{"kind": {kind}, "version": {version}, "geometry": {geometry}, "feature": ids}
		if layer > 0 {
			q.Set("layer", strconv.Itoa(layer))
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/parcels/"+parcel+"/evidence?"+q.Encode(), nil))
		return w
	}
	type result struct {
		Features    []evidenceFeature
		Version     string
		ParcelID    string `json:"parcel_id"`
		Fingerprint string `json:"geometry_fingerprint"`
	}
	for _, tc := range []struct {
		kind, version, table string
		layer                int
		ids                  []string
		count                int
	}{
		{"zoning", zoning, "qualification_zones", 190, []string{"1", "2"}, 5},
		{"jurisdiction", zoning, "qualification_jurisdictions", 195, []string{"1"}, 3},
		{"roads", roads, "qualification_roads", 0, []string{"1", "2"}, 3},
		{"flood", flood, "fema_zones", 0, []string{"1", "2", "4"}, 7},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			w := request(tc.kind, tc.version, tc.layer, tc.ids, fingerprint)
			var out result
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
				t.Fatalf("%d %s", w.Code, w.Body.String())
			}
			if out.Version != tc.version || out.Fingerprint != fingerprint || out.ParcelID != parcel || len(out.Features) != tc.count {
				t.Fatalf("wrong identity or count: %+v", out)
			}
			seen := map[string]bool{}
			for _, f := range out.Features {
				if f.Properties.Version != tc.version {
					t.Fatal("wrong feature version")
				}
				if f.Properties.Role == "parcel" {
					continue
				}
				if f.Properties.LayerID != tc.layer {
					t.Fatal("wrong layer identity")
				}
				key := f.Properties.Role + ":" + f.Properties.SourceID
				if seen[key] {
					t.Fatal("duplicate feature")
				}
				seen[key] = true
				// Compare numeric topology, not the image. JSON precision permits submillimeter coordinate error.
				expected := `s.shape`
				if f.Properties.Role == "overlap" {
					expected = `ST_CollectionExtract(ST_Intersection(s.shape,ST_Transform(p.shape,ST_SRID(s.shape))),3)`
				}
				versionColumn := "generation_id"
				if tc.kind == "flood" {
					versionColumn = "capture_id"
				}
				query := `SELECT ST_HausdorffDistance(ST_Transform(ST_SetSRID(ST_GeomFromGeoJSON($1),4326),3857),ST_Transform(` + expected + `,3857))<0.001 FROM ` + tc.table + ` s CROSS JOIN parcels p WHERE p.id=$2 AND s.` + versionColumn + `=$3 AND s.source_id::text=$4`
				var same bool
				if err := pool.QueryRow(ctx, query, string(f.Geometry), parcel, tc.version, f.Properties.SourceID).Scan(&same); err != nil || !same {
					t.Fatalf("geometry mismatch %s: %v", key, err)
				}
				if f.Properties.Role == "overlap" && tc.kind == "zoning" {
					var parts, holes int
					if err := pool.QueryRow(ctx, `SELECT ST_NumGeometries(g),ST_NumInteriorRings(ST_GeometryN(g,1)) FROM (SELECT ST_GeomFromGeoJSON($1) g) q`, string(f.Geometry)).Scan(&parts, &holes); err != nil {
						t.Fatal(err)
					}
					if (f.Properties.SourceID == "1" && holes != 1) || (f.Properties.SourceID == "2" && parts != 2) {
						t.Fatalf("hole or multipart shape lost: %s parts=%d holes=%d", key, parts, holes)
					}
				}
			}
			for _, id := range tc.ids {
				if !seen["source:"+id] || (tc.kind != "roads" && !seen["overlap:"+id]) {
					t.Fatal("contributor missing")
				}
			}
		})
	}
	zones, err := func() ([]floodZone, error) {
		tx, e := pool.Begin(ctx)
		if e != nil {
			return nil, e
		}
		defer tx.Rollback(ctx)
		return readFloodZones(ctx, tx, parcel, flood)
	}()
	if err != nil || len(zones) != 2 || strings.Join(zones[0].SourceIDs, ",") != "1,4" || strings.Join(zones[1].SourceIDs, ",") != "2" {
		t.Fatalf("flood contributor IDs: %+v %v", zones, err)
	}
	for _, kind := range []string{"zoning", "roads", "flood"} {
		version, layer := zoning, 190
		if kind == "roads" {
			version, layer = roads, 0
		}
		if kind == "flood" {
			version, layer = flood, 0
		}
		if w := request(kind, version, layer, []string{"3"}, fingerprint); w.Code != 422 {
			t.Fatalf("unrelated %s feature: %d %s", kind, w.Code, w.Body.String())
		}
		if w := request(kind, version, layer, []string{"1"}, strings.Repeat("a", 32)); w.Code != 409 {
			t.Fatalf("changed parcel: %d", w.Code)
		}
	}
	exec(`UPDATE qualification_assessments SET method_version='old' WHERE parcel_id=$1 AND source_group='zoning'`, parcel)
	if w := request("zoning", zoning, 190, []string{"1"}, fingerprint); w.Code != 409 {
		t.Fatalf("stale evidence: %d", w.Code)
	}
	exec(`UPDATE qualification_assessments SET method_version=$2 WHERE parcel_id=$1 AND source_group='zoning'`, parcel, qualification.ZoningMethod)
	exec(`UPDATE qualification_zones SET shape=NULL,raw_shape=NULL,repair_status='missing_geometry' WHERE generation_id=$1 AND source_id=1`, zoning)
	if w := request("zoning", zoning, 190, []string{"1"}, fingerprint); w.Code != 422 {
		t.Fatalf("missing source geometry: %d %s", w.Code, w.Body.String())
	}
	exec(`UPDATE qualification_zones SET shape=ST_Multi(ST_Segmentize(ST_MakeEnvelope(0,0,1000,1000,3857),0.02)),raw_shape=ST_Multi(ST_MakeEnvelope(0,0,1000,1000,3857)),repair_status='original' WHERE generation_id=$1 AND source_id=1`, zoning)
	if w := request("zoning", zoning, 190, []string{"1"}, fingerprint); w.Code != 413 {
		t.Fatalf("point limit: %d %s", w.Code, w.Body.String())
	}
	exec(`UPDATE qualification_zones SET shape=ST_Multi(ST_Segmentize(ST_MakeEnvelope(0,0,1000,1000,3857),0.05)) WHERE generation_id=$1 AND source_id=1`, zoning)
	if w := request("zoning", zoning, 190, []string{"1"}, fingerprint); w.Code != 413 || !strings.Contains(w.Body.String(), "response limit") {
		t.Fatalf("byte limit must fail without partial geometry: %d %s", w.Code, w.Body.String())
	}
	exec(`DELETE FROM qualification_heads`)
	if w := request("roads", roads, 0, []string{"1", "2"}, fingerprint); w.Code != 409 {
		t.Fatalf("changed source version: %d", w.Code)
	}
	exec(`DELETE FROM fema_release_head`)
	if w := request("flood", flood, 0, []string{"1"}, fingerprint); w.Code != 409 {
		t.Fatalf("changed flood release: %d", w.Code)
	}
	q := url.Values{"kind": {"flood"}, "version": {flood}, "geometry": {fingerprint}, "feature": {"1"}}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/parcels/"+parcel+"/evidence?"+q.Encode(), nil).WithContext(cancelled))
	if w.Code != 503 {
		t.Fatalf("failed stored read: %d", w.Code)
	}
	exec(`UPDATE parcels SET shape=NULL WHERE id=$1`, parcel)
	if w := request("flood", flood, 0, []string{"1"}, fingerprint); w.Code != 422 {
		t.Fatalf("missing parcel geometry: %d", w.Code)
	}
}
