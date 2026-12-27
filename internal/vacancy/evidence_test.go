package vacancy

import (
	"strings"
	"testing"
)

func TestSnapshotRejectsPartialAndDuplicates(t *testing.T) {
	fixture := `{"manifest":{"structure_url":"https://example.test/171","assessment_url":"https://example.test/0","retrieved_at":"2026-11-15T00:00:00Z","geometry_srid":4326,"expected_count":1,"validation_note":"unverified fixture","provenance":"unverified_fixture"},"structures":[{"id":"1","pin":"001","status":"existing","geometry":{"type":"Polygon","coordinates":[[[0,0],[1,0],[1,1],[0,0]]]}}],"assessments":[]}`
	if _, hash, err := ReadSnapshot(strings.NewReader(fixture)); err != nil || len(hash) != 64 {
		t.Fatalf("valid snapshot: %v %q", err, hash)
	}
	for _, bad := range []string{strings.Replace(fixture, `"expected_count":1`, `"expected_count":2`, 1), fixture + `{}`, strings.Replace(fixture, `"structures":[`, `"structures":[{"id":"1","geometry":{"type":"Polygon"}},`, 1), strings.Replace(fixture, `"unverified_fixture"`, `"union_structures"`, 1), strings.Replace(fixture, `,"provenance":"unverified_fixture"`, ``, 1)} {
		if _, _, err := ReadSnapshot(strings.NewReader(bad)); err == nil {
			t.Fatalf("accepted invalid snapshot %s", bad)
		}
	}
}
