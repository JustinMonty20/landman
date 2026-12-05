package parcelapi

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestEvidenceSelectionBounds(t *testing.T) {
	base := "kind=zoning&version=a0000000-0000-4000-8000-000000000001&geometry=" + strings.Repeat("a", 32) + "&layer=190&feature=1"
	tests := []struct {
		query string
		valid bool
	}{
		{base, true},
		{strings.Replace(base, "kind=zoning", "kind=jurisdiction", 1), true},
		{strings.Replace(strings.Replace(base, "kind=zoning", "kind=roads", 1), "&layer=190", "", 1), true},
		{strings.Replace(strings.Replace(strings.Replace(base, "kind=zoning", "kind=flood", 1), "&layer=190", "", 1), "feature=1", "feature=FEMA_001", 1), true},
		{base + "&feature=2", true},
		{base + "&feature=1", false},
		{base + "&kind=roads", false},
		{base + "&point=1,2", false},
		{strings.Replace(base, "layer=190", "layer=0", 1), false},
		{strings.Replace(base, "feature=1", "feature=01", 1), false},
		{strings.Replace(base, "feature=1", "feature=-1", 1), false},
		{strings.Replace(base, "feature=1", "feature=9223372036854775808", 1), false},
		{strings.Replace(base, "kind=zoning", "kind=soil", 1), false},
		{strings.Replace(base, strings.Repeat("a", 32), "missing", 1), false},
		{base + strings.Repeat("&feature=2", 64), false},
	}
	for _, tt := range tests {
		q, err := url.ParseQuery(tt.query)
		if err != nil {
			t.Fatal(err)
		}
		_, err = parseEvidence(q)
		if (err == nil) != tt.valid {
			t.Errorf("query %s: %v", tt.query, err)
		}
	}
}

func TestEvidenceRouteRejectsBeforeDatabaseRead(t *testing.T) {
	h := New(nil)
	for _, path := range []string{
		"/api/v1/parcels/not-a-uuid/evidence?kind=roads",
		"/api/v1/parcels/a0000000-0000-4000-8000-000000000001/evidence",
		"/api/v1/parcels/a0000000-0000-4000-8000-000000000001/evidence?kind=soil",
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 400 && w.Code != 404 {
			t.Fatalf("%s: %d", path, w.Code)
		}
	}
}
