package vacancyjob

import (
	"context"
	"math"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/JustinMonty20/landman/internal/connector/union"
	"github.com/JustinMonty20/landman/internal/ingest"
	"github.com/JustinMonty20/landman/internal/taxartifact"
)

func TestAssessmentCountFirstV1ReplayOffline(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	store, err := taxartifact.NewLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	base := "https://offline.invalid/Property_Tax_Live/Assessed_Value/MapServer/0/query?"
	count := func(where string) url.Values {
		return url.Values{"f": {"json"}, "where": {where}, "returnCountOnly": {"true"}}
	}
	page := func(where string) url.Values {
		return url.Values{"f": {"json"}, "where": {where}, "returnGeometry": {"false"}, "outFields": {"*"}, "resultRecordCount": {"2000"}}
	}
	root := union.AssessmentWhere(0, math.MaxInt64)
	sequence := []struct {
		q    url.Values
		body string
	}{
		{count("1=1"), `{"count":2}`}, {count(root), `{"count":2}`}, {page(root), `{"features":[{"attributes":{"OBJECTID":7,"parcel_number":"001"}},{"attributes":{"OBJECTID":7,"parcel_number":"001"}}]}`}, {count(root), `{"count":2}`}, {count("1=1"), `{"count":2}`},
	}
	for _, variant := range []struct {
		name     string
		mutation func(int, string) string
		valid    bool
	}{
		{"successful v1", func(_ int, v string) string { return v }, true},
		{"rejected v1", func(i int, v string) string {
			if i == 3 {
				return `{"count":1}`
			}
			return v
		}, false},
	} {
		t.Run(variant.name, func(t *testing.T) {
			r, err := ingest.NewRecorder(store, "union_assessed_value_0", time.Now())
			if err != nil {
				t.Fatal(err)
			}
			for i, item := range sequence {
				if err := r.RecordHTTP(ctx, base+item.q.Encode(), union.AssessmentProtocolRevision, 0, 200, true, strings.NewReader(variant.mutation(i, item.body))); err != nil {
					t.Fatal(err)
				}
			}
			if err := r.BindAttempt(AssessedValueID, "00000000-0000-0000-0000-000000000001", "full_scan", 0); err != nil {
				t.Fatal(err)
			}
			capture, err := r.Verify(ctx)
			if err != nil {
				t.Fatal(err)
			}
			pub := &publisher{layer: union.AssessedValueLayer}
			err = pub.Prepare(ctx, capture)
			if (err == nil) != variant.valid || variant.valid && (pub.count != 2 || len(pub.assessments) != 2) {
				t.Fatalf("v1 replay=%v count=%d", err, pub.count)
			}
		})
	}
}
