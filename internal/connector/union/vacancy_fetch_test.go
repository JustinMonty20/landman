package union

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestVacancyCaptureCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	source, err := NewGISSource(GISSourceConfig{BaseURL: "http://127.0.0.1:1/server/rest/services/OperationalLayers/MapServer/215/query"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = source.CaptureVacancyLayer(ctx, StructuresLayer, func(string, []byte, int, int, bool) error { t.Fatal("captured after cancellation"); return nil })
	if err == nil {
		t.Fatal("cancelled request accepted")
	}
}

func TestVacancyCaptureFailClosed(t *testing.T) {
	for _, tt := range []struct {
		name, count, page string
		want              int
		fail              bool
	}{
		{"complete", `{"count":2}`, `{"features":[{"attributes":{"OBJECTID":1}},{"attributes":{"OBJECTID":1}}]}`, 13, false},
		{"unsupported range", `{"count":2001}`, `{}`, 6, true},
		{"over row gate", `{"count":500001}`, `{}`, 1, true},
		{"partial", `{"count":2}`, `{"features":[{}]}`, 7, true},
		{"transfer limit", `{"count":1}`, `{"features":[{}],"exceededTransferLimit":true}`, 7, true},
		{"server error", `{"error":{"message":"denied"}}`, ``, 1, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if !strings.HasSuffix(r.URL.Path, "/0/query") {
					t.Errorf("wrong path %s", r.URL.Path)
				}
				q := r.URL.Query()
				if tt.name == "server error" {
					writeWalkResponse(t, w, tt.count)
					return
				}
				bound := int64(1)
				if tt.name == "unsupported range" {
					bound = 7
				}
				if !q.Has("outStatistics") && q.Get("where") != AssessmentWhere(bound, bound) {
					if q.Has("returnCountOnly") {
						writeWalkResponse(t, w, `{"count":0}`)
					} else {
						writeWalkResponse(t, w, `{"features":[]}`)
					}
					return
				}
				if q.Get("returnCountOnly") == "true" {
					fmt.Fprint(w, tt.count)
					return
				}
				if q.Get("outStatistics") != "" {
					if tt.name == "unsupported range" {
						fmt.Fprint(w, `{"features":[{"attributes":{"row_count":2001,"min_objectid":7,"max_objectid":7}}]}`)
					} else {
						n := int64(0)
						if _, err := fmt.Sscanf(tt.count, `{"count":%d}`, &n); err != nil {
							t.Errorf("fixture count: %v", err)
						}
						if n == 0 {
							fmt.Fprint(w, `{"features":[{"attributes":{"row_count":0,"min_objectid":null,"max_objectid":null}}]}`)
						} else {
							fmt.Fprintf(w, `{"features":[{"attributes":{"row_count":%d,"min_objectid":1,"max_objectid":1}}]}`, n)
						}
					}
					return
				}
				fmt.Fprint(w, tt.page)
			}))
			defer server.Close()
			source, err := NewGISSource(GISSourceConfig{BaseURL: server.URL + "/server/rest/services/OperationalLayers/MapServer/215/query", RateLimit: 100})
			if err != nil {
				t.Fatal(err)
			}
			captured := 0
			_, err = source.CaptureVacancyLayer(context.Background(), AssessedValueLayer, func(_ string, _ []byte, _, _ int, _ bool) error { captured++; return nil })
			if (err != nil) != tt.fail || calls != tt.want || captured != calls {
				t.Fatalf("err=%v calls=%d captured=%d", err, calls, captured)
			}
		})
	}
}

func TestAssessmentRangeLogsProgressBeforeRows(t *testing.T) {
	var output bytes.Buffer
	logger := log.Default()
	previous := logger.Writer()
	logger.SetOutput(&output)
	t.Cleanup(func() { logger.SetOutput(previous) })

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"count":2001}`)
	}))
	defer server.Close()
	source, err := NewGISSource(GISSourceConfig{BaseURL: server.URL + "/server/rest/services/OperationalLayers/MapServer/215/query", RateLimit: 100})
	if err != nil {
		t.Fatal(err)
	}
	_, err = source.CaptureVacancyLayer(context.Background(), AssessedValueLayer, func(string, []byte, int, int, bool) error { return nil })
	if err == nil || !strings.Contains(output.String(), "Capture progress: rows=0 requests=1/2048") {
		t.Fatalf("missing progress before first page: err=%v logs=%s", err, output.String())
	}
}

func TestAssessmentCountAboveOldGateReachesPartitionCheck(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Query().Get("where") == AssessmentWhere(0, 0) || r.URL.Query().Get("where") == assessmentInvalidIdentityWhere {
			if r.URL.Query().Has("returnCountOnly") {
				writeWalkResponse(t, w, `{"count":0}`)
			} else {
				writeWalkResponse(t, w, `{"features":[]}`)
			}
		} else if r.URL.Query().Get("returnCountOnly") == "true" {
			fmt.Fprint(w, `{"count":490180}`)
		} else {
			fmt.Fprint(w, `{"features":[{"attributes":{"row_count":490181,"min_objectid":1,"max_objectid":1}}]}`)
		}
	}))
	defer server.Close()
	source, err := NewGISSource(GISSourceConfig{BaseURL: server.URL + "/server/rest/services/OperationalLayers/MapServer/215/query", RateLimit: 1000})
	if err != nil {
		t.Fatal(err)
	}
	_, err = source.CaptureVacancyLayer(context.Background(), AssessedValueLayer, func(string, []byte, int, int, bool) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "indivisible") || calls != 6 {
		t.Fatalf("drift=%v calls=%d", err, calls)
	}
}
func TestAssessmentCaptureReportsPageAndRowFailures(t *testing.T) {
	for _, tc := range []struct{ name, page, want string }{
		{"decoder", `{"features":[],"features":[]}`, "duplicate assessment"},
		{"identity", `{"features":[{"attributes":{}}]}`, "missing assessment OBJECTID"},
		{"outside range", `{"features":[{"attributes":{"OBJECTID":2}}]}`, "outside range 1–1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				if !q.Has("outStatistics") && q.Get("where") != AssessmentWhere(1, 1) {
					if q.Has("returnCountOnly") {
						writeWalkResponse(t, w, `{"count":0}`)
					} else {
						writeWalkResponse(t, w, `{"features":[]}`)
					}
					return
				}
				switch {
				case r.URL.Query().Get("outStatistics") != "":
					fmt.Fprint(w, `{"features":[{"attributes":{"row_count":1,"min_objectid":1,"max_objectid":1}}]}`)
				case r.URL.Query().Get("returnCountOnly") == "true":
					fmt.Fprint(w, `{"count":1}`)
				default:
					writeWalkResponse(t, w, tc.page)
				}
			}))
			defer server.Close()
			source, err := NewGISSource(GISSourceConfig{BaseURL: server.URL + "/server/rest/services/OperationalLayers/MapServer/215/query", RateLimit: 1000})
			if err != nil {
				t.Fatal(err)
			}
			_, err = source.CaptureVacancyLayer(context.Background(), AssessedValueLayer, func(string, []byte, int, int, bool) error { return nil })
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error=%v want=%q", err, tc.want)
			}
		})
	}
}
func TestVacancyRejectedPageRetainedBeforeValidation(t *testing.T) {
	for _, tc := range []struct {
		name, page string
		status     int
	}{
		{"invalid CRS", `{"spatialReference":{"wkid":4326},"features":[]}`, 200},
		{"malformed JSON", `{broken`, 200},
		{"refusal", `{"error":"access denied"}`, 403},
		{"oversize", strings.Repeat("x", (32<<20)+1), 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("returnCountOnly") == "true" {
					fmt.Fprint(w, `{"count":0}`)
					return
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.page)
			}))
			defer server.Close()
			source, err := NewGISSource(GISSourceConfig{BaseURL: server.URL + "/server/rest/services/OperationalLayers/MapServer/215/query", RateLimit: 100})
			if err != nil {
				t.Fatal(err)
			}
			var receipts [][]byte
			_, err = source.CaptureVacancyLayer(context.Background(), StructuresLayer, func(_ string, b []byte, _, _ int, _ bool) error {
				receipts = append(receipts, append([]byte(nil), b...))
				return nil
			})
			if err == nil || len(receipts) != 2 || string(receipts[1]) != tc.page {
				t.Fatalf("rejected page not retained: %v; receipts %d", err, len(receipts))
			}
		})
	}
}

func TestVacancyAggregateCaptureLimit(t *testing.T) {
	padding := strings.Repeat(" ", 29<<20)
	var calls, retained int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		q := r.URL.Query()
		if q.Get("returnCountOnly") == "true" {
			fmt.Fprint(w, `{"count":18000}`)
			return
		}
		if q.Get("returnIdsOnly") == "true" {
			fmt.Fprint(w, `{"objectIdFieldName":"OBJECTID","objectIds":[`)
			for i := 1; i <= 18000; i++ {
				if i > 1 {
					fmt.Fprint(w, ",")
				}
				fmt.Fprint(w, i)
			}
			fmt.Fprint(w, `]}`)
			return
		}
		offset, _ := strconv.Atoi(q.Get("resultOffset"))
		fmt.Fprint(w, `{"spatialReference":{"wkid":3857},"features":[`)
		for i := offset + 1; i <= offset+2000; i++ {
			if i > offset+1 {
				fmt.Fprint(w, ",")
			}
			fmt.Fprintf(w, `{"attributes":{"OBJECTID":%d}}`, i)
		}
		fmt.Fprint(w, `]}`)
		fmt.Fprint(w, padding)
	}))
	defer server.Close()
	source, err := NewGISSource(GISSourceConfig{BaseURL: server.URL + "/server/rest/services/OperationalLayers/MapServer/215/query", RateLimit: 1000})
	if err != nil {
		t.Fatal(err)
	}
	_, err = source.CaptureVacancyLayer(context.Background(), StructuresLayer, func(_ string, _ []byte, _ int, _ int, _ bool) error { retained++; return nil })
	if err == nil || !strings.Contains(err.Error(), "aggregate byte limit") || retained != 10 || calls != 11 {
		t.Fatalf("aggregate gate: %v; retained=%d requests=%d", err, retained, calls)
	}
}
