package vacancy

import (
	"encoding/json"
	"testing"

	"github.com/JustinMonty20/landman/internal/ingest"
)

func TestCaptureSourceURLChecksOfficialLayerForEveryReceipt(t *testing.T) {
	const structures = "https://atlas.unioncountync.gov/server/rest/services/OperationalLayers/MapServer/171/query"
	const appraisal = "https://atlas.unioncountync.gov/server/rest/services/Property_Tax_Live/Assessed_Value/MapServer/0/query"
	const foreign = "https://example.test/server/rest/services/OperationalLayers/MapServer/171/query"
	for _, tc := range []struct{ name, source, first, second, want string }{
		{"structures", "union_structures_171", structures, structures, structures},
		{"appraisal", "union_assessed_value_0", appraisal, appraisal, appraisal},
		{"other County layer", "union_structures_171", appraisal, appraisal, ""},
		{"mixed endpoints", "union_structures_171", structures, appraisal, ""},
		{"other host", "union_structures_171", foreign, foreign, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(ingest.Manifest{Source: tc.source, Kind: "full_scan", Count: 1, Receipts: []ingest.Receipt{
				{Request: tc.first + "?f=json", HTTPStatus: 200, ResponseComplete: true},
				{Request: tc.second + "?f=json", HTTPStatus: 200, ResponseComplete: true},
			}})
			if err != nil {
				t.Fatal(err)
			}
			if got := captureSourceURL(raw, tc.source, 1); got != tc.want {
				t.Fatalf("capture source = %q, want %q", got, tc.want)
			}
		})
	}
}
