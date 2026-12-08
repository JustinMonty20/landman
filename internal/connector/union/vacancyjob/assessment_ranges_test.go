package vacancyjob

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/JustinMonty20/landman/internal/connector/union"
	"github.com/JustinMonty20/landman/internal/ingest"
	"github.com/JustinMonty20/landman/internal/taxartifact"
)

func TestAssessmentRangeCaptureReplay(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	store, err := taxartifact.NewLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	mode := "valid"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		q := r.URL.Query()
		where := q.Get("where")
		left := where == "1=1" || where == union.AssessmentWhere(1, math.MaxInt64) || where == union.AssessmentWhere(1, math.MaxInt64/2+1)
		right := where == "1=1" || where == union.AssessmentWhere(1, math.MaxInt64) || where == union.AssessmentWhere(math.MaxInt64/2+2, math.MaxInt64)
		if !left && !right {
			http.Error(w, "unsupported predicate", 400)
			return
		}
		n := 0
		if left {
			n += 1001
		}
		if right {
			n += 1001
		}
		if q.Get("outStatistics") != "" {
			if strings.Contains(q.Get("outStatistics"), "parent_count") {
				fmt.Fprint(w, `{"features":[{"attributes":{"row_count":2002,"min_objectid":1,"max_objectid":9223372036854775807,"parent_count":2002,"left_count":1001,"right_count":1001}}]}`)
			} else {
				fmt.Fprint(w, `{"features":[{"attributes":{"row_count":2002,"min_objectid":1,"max_objectid":9223372036854775807}}]}`)
			}
			return
		}
		if q.Get("returnCountOnly") == "true" {
			fmt.Fprintf(w, `{"count":%d}`, n)
			return
		}
		if q.Get("returnGeometry") != "false" || q.Get("outFields") != "*" || q.Get("resultRecordCount") != "2000" {
			http.Error(w, "unsupported query", 400)
			return
		}
		fmt.Fprint(w, `{"features":[`)
		for i := 0; i < n; i++ {
			if i > 0 {
				fmt.Fprint(w, ",")
			}
			oid := int64(1)
			if right && !left {
				oid = math.MaxInt64
			}
			if right && !left && i == 0 {
				switch mode {
				case "wrong OID":
					oid = 1
				case "duplicate OID":
					fmt.Fprintf(w, `{"attributes":{"OBJECTID":%d,"\u004fBJECTID":1,"parcel_number":"001"}}`, oid)
					continue
				case "duplicate envelope":
					fmt.Fprintf(w, `{"attributes":{"OBJECTID":%d},"\u0061ttributes":{"OBJECTID":1,"parcel_number":"001"}}`, oid)
					continue
				case "quoted OID":
					fmt.Fprintf(w, `{"attributes":{"OBJECTID":"%d","parcel_number":"001"}}`, oid)
					continue
				case "duplicate field":
					fmt.Fprintf(w, `{"attributes":{"OBJECTID":%d,"parcel_number":"001","assess_category":"AV","\u0061ssess_category":"AV"}}`, oid)
					continue
				}
			}
			fmt.Fprintf(w, `{"attributes":{"OBJECTID":%d,"parcel_number":"001","assess_category":"AV","market_building":0}}`, oid)
		}
		fmt.Fprint(w, `]`)
		if mode == "conflicting arrays" {
			fmt.Fprint(w, `,"\u0066eatures":[]`)
		}
		fmt.Fprint(w, `}`)
	}))
	defer server.Close()
	source, err := union.NewGISSource(union.GISSourceConfig{BaseURL: server.URL + "/server/rest/services/OperationalLayers/MapServer/215/query", RateLimit: 1000})
	if err != nil {
		t.Fatal(err)
	}
	capture := func() (ingest.VerifiedCapture, error) {
		r, err := ingest.NewRecorder(store, "union_assessed_value_0", time.Now())
		if err != nil {
			return ingest.VerifiedCapture{}, err
		}
		_, err = source.CaptureVacancyLayer(ctx, union.AssessedValueLayer, func(u string, b []byte, crs, status int, complete bool) error {
			return r.RecordHTTP(ctx, u, union.AssessmentStatisticsRevision, crs, status, complete, strings.NewReader(string(b)))
		})
		if err != nil {
			return ingest.VerifiedCapture{}, err
		}
		if err = r.BindAttempt(AssessedValueID, "00000000-0000-0000-0000-000000000001", "full_scan", 0); err != nil {
			return ingest.VerifiedCapture{}, err
		}
		return r.Verify(ctx)
	}
	v, err := capture()
	if err != nil {
		t.Fatal(err)
	}
	pub := &publisher{layer: union.AssessedValueLayer}
	if err := pub.Prepare(ctx, v); err != nil || len(pub.assessments) != 2002 || len(v.Manifest().Receipts) != 8 {
		t.Fatalf("partition replay: %v rows=%d receipts=%d", err, len(pub.assessments), len(v.Manifest().Receipts))
	}
	for _, row := range pub.assessments {
		if _, err := strconv.ParseInt(row.ObjectID, 10, 64); err != nil {
			t.Fatal(err)
		}
	}
	requests := calls
	if err := (&publisher{layer: union.AssessedValueLayer}).Prepare(ctx, v); err != nil || calls != requests {
		t.Fatalf("offline replay: %v requests=%d", err, calls-requests)
	}
	for _, tc := range []struct {
		name   string
		change func(int, string, []byte) (string, []byte, bool)
	}{
		{"missing later page", func(i int, u string, b []byte) (string, []byte, bool) { return u, b, i != 5 }},
		{"extra receipt", func(i int, u string, b []byte) (string, []byte, bool) { return u, b, true }},
		{"wrong revision", func(i int, u string, b []byte) (string, []byte, bool) { return u, b, true }},
		{"malformed statistics", func(i int, u string, b []byte) (string, []byte, bool) {
			if i == 2 {
				b = []byte(strings.Replace(string(b), `"left_count":1001`, `"left_count":1001.5`, 1))
			}
			return u, b, true
		}},
		{"duplicate statistics key", func(i int, u string, b []byte) (string, []byte, bool) {
			if i == 2 {
				b = []byte(strings.Replace(string(b), `"left_count":1001`, `"left_count":1001,"\u006ceft_count":1001`, 1))
			}
			return u, b, true
		}},
		{"parent drift", func(i int, u string, b []byte) (string, []byte, bool) {
			if i == 2 {
				b = []byte(strings.Replace(string(b), `"parent_count":2002`, `"parent_count":2001`, 1))
			}
			return u, b, true
		}},
		{"child drift", func(i int, u string, b []byte) (string, []byte, bool) {
			if i == 2 {
				b = []byte(strings.Replace(string(b), `"right_count":1001`, `"right_count":1000`, 1))
			}
			return u, b, true
		}},
		{"branch global drift", func(i int, u string, b []byte) (string, []byte, bool) {
			if i == 2 {
				b = []byte(strings.Replace(string(b), `"min_objectid":1`, `"min_objectid":2`, 1))
			}
			return u, b, true
		}},
		{"final same-count bound drift", func(i int, u string, b []byte) (string, []byte, bool) {
			if i == 7 {
				b = []byte(strings.Replace(string(b), `"max_objectid":9223372036854775807`, `"max_objectid":9223372036854775806`, 1))
			}
			return u, b, true
		}},
		{"partial page", func(i int, u string, b []byte) (string, []byte, bool) {
			if i == 5 {
				b = []byte(`{"features":[]}`)
			}
			return u, b, true
		}},
		{"reordered child counts", func(i int, u string, b []byte) (string, []byte, bool) {
			if i == 2 {
				u = v.Manifest().Receipts[3].Request
			}
			return u, b, true
		}},
		{"mixed revision", func(i int, u string, b []byte) (string, []byte, bool) { return u, b, true }},
		{"duplicate identity replay", func(i int, u string, b []byte) (string, []byte, bool) {
			if i == 5 {
				b = []byte(strings.Replace(string(b), `"OBJECTID":9223372036854775807`, `"OBJECTID":9223372036854775807,"\u004fBJECTID":1`, 1))
			}
			return u, b, true
		}},
		{"duplicate envelope replay", func(i int, u string, b []byte) (string, []byte, bool) {
			if i == 5 {
				b = []byte(strings.Replace(string(b), `{"attributes":{"OBJECTID":9223372036854775807,"parcel_number":"001","assess_category":"AV","market_building":0}}`, `{"attributes":{"OBJECTID":9223372036854775807,"parcel_number":"001"},"\u0061ttributes":{"OBJECTID":1,"parcel_number":"001"}}`, 1))
			}
			return u, b, true
		}},
		{"conflicting arrays replay", func(i int, u string, b []byte) (string, []byte, bool) {
			if i == 5 {
				b = []byte(strings.TrimSuffix(string(b), `}`) + `,"\u0066eatures":[]}`)
			}
			return u, b, true
		}},
		{"quoted OID replay", func(i int, u string, b []byte) (string, []byte, bool) {
			if i == 5 {
				b = []byte(strings.Replace(string(b), `"OBJECTID":9223372036854775807`, `"OBJECTID":"9223372036854775807"`, 1))
			}
			return u, b, true
		}},
		{"changed partition count", func(i int, u string, b []byte) (string, []byte, bool) {
			if i == 6 {
				b = []byte(`{"count":1000}`)
			}
			return u, b, true
		}},
		{"unsupported query", func(i int, u string, b []byte) (string, []byte, bool) {
			if i == 5 {
				u += "&resultOffset=1"
			}
			return u, b, true
		}},
		{"partition predicate drift", func(i int, u string, b []byte) (string, []byte, bool) {
			if i == 5 {
				parsed, _ := url.Parse(u)
				q := parsed.Query()
				q.Set("where", "OBJECTID >= 0")
				parsed.RawQuery = q.Encode()
				u = parsed.String()
			}
			return u, b, true
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := ingest.NewRecorder(store, "union_assessed_value_0", time.Now())
			if err != nil {
				t.Fatal(err)
			}
			for i, receipt := range v.Manifest().Receipts {
				body, err := v.Open(ctx, i)
				if err != nil {
					t.Fatal(err)
				}
				raw, err := io.ReadAll(body)
				if err != nil {
					t.Fatal(err)
				}
				if err = body.Close(); err != nil {
					t.Fatal(err)
				}
				u, b, keep := tc.change(i, receipt.Request, raw)
				if keep {
					revision := union.AssessmentStatisticsRevision
					if tc.name == "mixed revision" && i == 3 || tc.name == "wrong revision" && i == 0 {
						revision = ""
					}
					if err = r.RecordHTTP(ctx, u, revision, 0, 200, true, strings.NewReader(string(b))); err != nil {
						t.Fatal(err)
					}
				}
			}
			if tc.name == "extra receipt" {
				receipt := v.Manifest().Receipts[7]
				body, err := v.Open(ctx, 7)
				if err != nil {
					t.Fatal(err)
				}
				raw, err := io.ReadAll(body)
				if err != nil {
					t.Fatal(err)
				}
				if err := body.Close(); err != nil {
					t.Fatal(err)
				}
				if err := r.RecordHTTP(ctx, receipt.Request, union.AssessmentStatisticsRevision, 0, 200, true, strings.NewReader(string(raw))); err != nil {
					t.Fatal(err)
				}
			}
			if err = r.BindAttempt(AssessedValueID, "00000000-0000-0000-0000-000000000001", "full_scan", 0); err != nil {
				t.Fatal(err)
			}
			modified, err := r.Verify(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if err = (&publisher{layer: union.AssessedValueLayer}).Prepare(ctx, modified); err == nil {
				t.Fatal("invalid partition replay accepted")
			}
		})
	}
	for _, mode = range []string{"wrong OID", "duplicate OID", "duplicate envelope", "conflicting arrays", "quoted OID", "duplicate field"} {
		if _, err := capture(); err == nil {
			t.Fatalf("%s accepted during capture", mode)
		} else if mode == "duplicate field" && (!strings.Contains(err.Error(), "OBJECTID=9223372036854775807") || !strings.Contains(err.Error(), `parcel_number="001"`)) {
			t.Fatalf("known row identifiers omitted from duplicate-field failure: %v", err)
		}
	}
}

func TestAssessmentStatisticsCaptureReplayBounds(t *testing.T) {
	for _, tc := range []struct {
		name         string
		total        int
		min, max     int64
		page         string
		invalidRoot  bool
		invalidFinal bool
		wantError    string
		wantReceipts int
	}{
		{"singleton root", 1, 1, 2, `{"features":[{"attributes":{"OBJECTID":1,"parcel_number":"001"}}]}`, true, false, "invalid statistics bounds", 2},
		{"singleton final", 1, 1, 1, `{"features":[{"attributes":{"OBJECTID":1,"parcel_number":"001"}}]}`, false, true, "invalid statistics bounds", 5},
		{"missing observed max", 2, 1, 2, `{"features":[{"attributes":{"OBJECTID":1,"parcel_number":"001"}},{"attributes":{"OBJECTID":1,"parcel_number":"001"}}]}`, false, false, "observed OBJECTID bounds mismatch", 5},
		{"missing signed upper max", 2, 1, math.MaxInt64, `{"features":[{"attributes":{"OBJECTID":1,"parcel_number":"001"}},{"attributes":{"OBJECTID":1,"parcel_number":"001"}}]}`, false, false, "observed OBJECTID bounds mismatch", 5},
		{"signed upper max present", 2, 1, math.MaxInt64, fmt.Sprintf(`{"features":[{"attributes":{"OBJECTID":1,"parcel_number":"001"}},{"attributes":{"OBJECTID":%d,"parcel_number":"001"}}]}`, int64(math.MaxInt64)), false, false, "", 5},
		{"empty", 0, 0, 0, "", false, false, "", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			dir := t.TempDir()
			if err := os.Chmod(dir, 0700); err != nil {
				t.Fatal(err)
			}
			store, err := taxartifact.NewLocal(dir)
			if err != nil {
				t.Fatal(err)
			}
			statisticsCalls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				switch {
				case q.Get("outStatistics") != "":
					statisticsCalls++
					lo, hi := tc.min, tc.max
					if tc.invalidRoot && statisticsCalls == 1 || tc.invalidFinal && statisticsCalls == 2 {
						hi++
					}
					if tc.total == 0 {
						fmt.Fprint(w, `{"features":[{"attributes":{"row_count":0,"min_objectid":null,"max_objectid":null}}]}`)
					} else {
						fmt.Fprintf(w, `{"features":[{"attributes":{"row_count":%d,"min_objectid":%d,"max_objectid":%d}}]}`, tc.total, lo, hi)
					}
				case q.Get("returnCountOnly") == "true":
					fmt.Fprintf(w, `{"count":%d}`, tc.total)
				default:
					fmt.Fprint(w, tc.page)
				}
			}))
			defer server.Close()
			source, err := union.NewGISSource(union.GISSourceConfig{BaseURL: server.URL + "/server/rest/services/OperationalLayers/MapServer/215/query", RateLimit: 1000})
			if err != nil {
				t.Fatal(err)
			}
			recorder, err := ingest.NewRecorder(store, "union_assessed_value_0", time.Now())
			if err != nil {
				t.Fatal(err)
			}
			_, liveErr := source.CaptureVacancyLayer(ctx, union.AssessedValueLayer, func(u string, b []byte, crs, status int, complete bool) error {
				return recorder.RecordHTTP(ctx, u, union.AssessmentStatisticsRevision, crs, status, complete, strings.NewReader(string(b)))
			})
			if (liveErr != nil) != (tc.wantError != "") || liveErr != nil && !strings.Contains(liveErr.Error(), tc.wantError) {
				t.Fatalf("live capture: %v", liveErr)
			}
			if err := recorder.BindAttempt(AssessedValueID, "00000000-0000-0000-0000-000000000001", "full_scan", 0); err != nil {
				t.Fatal(err)
			}
			verified, err := recorder.Verify(ctx)
			if err != nil {
				t.Fatal(err)
			}
			beforeReplay := statisticsCalls
			pub := &publisher{layer: union.AssessedValueLayer}
			replayErr := pub.Prepare(ctx, verified)
			if (replayErr != nil) != (tc.wantError != "") || replayErr != nil && !strings.Contains(replayErr.Error(), tc.wantError) || statisticsCalls != beforeReplay || len(verified.Manifest().Receipts) != tc.wantReceipts {
				t.Fatalf("replay=%v requests=%d receipts=%d", replayErr, statisticsCalls-beforeReplay, len(verified.Manifest().Receipts))
			}
			if tc.wantError == "" && len(pub.assessments) != tc.total {
				t.Fatalf("retained %d rows, want %d", len(pub.assessments), tc.total)
			}
		})
	}
}
