package union

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestAssessmentStatisticsAdmissionAndDrift(t *testing.T) {
	for _, tc := range []struct {
		name               string
		total, post, final int
		want               string
		pages              int
	}{
		{"empty", 0, 0, 0, "", 0}, {"duplicate rows", 2, 2, 2, "", 1}, {"post-page drift", 2, 1, 2, "partition", 1}, {"final drift", 2, 2, 1, "statistics drift", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var pages, stats int
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				switch {
				case q.Has("resultRecordCount"):
					pages++
					fmt.Fprint(w, `{"features":[{"attributes":{"OBJECTID":1}},{"attributes":{"OBJECTID":1}}]}`)
				case q.Has("outStatistics"):
					stats++
					n := tc.total
					if stats == 2 {
						n = tc.final
					}
					if n == 0 {
						fmt.Fprint(w, `{"features":[{"attributes":{"row_count":0,"min_objectid":null,"max_objectid":null}}]}`)
					} else {
						fmt.Fprintf(w, `{"features":[{"attributes":{"row_count":%d,"min_objectid":1,"max_objectid":1}}]}`, n)
					}
				case q.Get("where") == "1=1":
					fmt.Fprintf(w, `{"count":%d}`, tc.total)
				default:
					fmt.Fprintf(w, `{"count":%d}`, tc.post)
				}
			}))
			defer server.Close()
			source, err := NewGISSource(GISSourceConfig{BaseURL: server.URL + "/server/rest/services/OperationalLayers/MapServer/215/query", RateLimit: 1000})
			if err != nil {
				t.Fatal(err)
			}
			_, err = captureStatisticsFixture(context.Background(), source)
			if (err == nil) != (tc.want == "") || err != nil && !strings.Contains(err.Error(), tc.want) || pages != tc.pages {
				t.Fatalf("err=%v pages=%d", err, pages)
			}
		})
	}
}
func TestAssessmentVerifiedProgress(t *testing.T) {
	for _, fail := range []string{"", "page", "post-count"} {
		t.Run(fail, func(t *testing.T) {
			var output bytes.Buffer
			previous := log.Writer()
			log.SetOutput(&output)
			defer log.SetOutput(previous)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				if q.Get("where") == AssessmentWhere(0, 0) || q.Get("where") == assessmentInvalidIdentityWhere {
					if q.Has("returnCountOnly") {
						writeWalkResponse(t, w, `{"count":0}`)
					} else {
						writeWalkResponse(t, w, `{"features":[]}`)
					}
					return
				}
				right := q.Get("where") == AssessmentWhere(math.MaxInt64/2+2, math.MaxInt64)
				switch {
				case q.Has("outStatistics"):
					if strings.Contains(q.Get("outStatistics"), "parent_count") {
						w.Write(statisticsFixture(2002, 1, math.MaxInt64, &assessmentRange{low: 1, high: math.MaxInt64, count: 2002}, 1001, 1001))
					} else {
						w.Write(statisticsFixture(2002, 1, math.MaxInt64, nil, 0, 0))
					}
				case q.Has("resultRecordCount"):
					if right && fail == "page" {
						http.Error(w, "failed", http.StatusBadGateway)
						return
					}
					oid := int64(1)
					if right {
						oid = math.MaxInt64
					}
					fmt.Fprint(w, `{"features":[`)
					for i := 0; i < 1001; i++ {
						if i > 0 {
							fmt.Fprint(w, ",")
						}
						fmt.Fprintf(w, `{"attributes":{"OBJECTID":%d}}`, oid)
					}
					fmt.Fprint(w, `]}`)
				case q.Get("where") == "1=1":
					fmt.Fprint(w, `{"count":2002}`)
				default:
					n := 1001
					if q.Get("where") == AssessmentWhere(1, math.MaxInt64) {
						n = 2002
					}
					if right && fail == "post-count" {
						n = 1000
					}
					fmt.Fprintf(w, `{"count":%d}`, n)
				}
			}))
			defer server.Close()
			source, err := NewGISSource(GISSourceConfig{BaseURL: server.URL + "/server/rest/services/OperationalLayers/MapServer/215/query", RateLimit: 1000})
			if err != nil {
				t.Fatal(err)
			}
			_, err = source.CaptureVacancyLayer(context.Background(), AssessedValueLayer, func(string, []byte, int, int, bool) error { return nil })
			if (err == nil) != (fail == "") {
				t.Fatalf("capture=%v", err)
			}
			logs := output.String()
			for _, want := range []string{"Capture progress: rows=0", "Capture progress: rows=1001"} {
				if !strings.Contains(logs, want) {
					t.Errorf("missing %q: %s", want, logs)
				}
			}
			if fail != "" && strings.Contains(logs, "Capture complete") {
				t.Fatalf("failure claimed completion: %s", logs)
			}
		})
	}
}
func TestAssessmentOverBudgetNeverPages(t *testing.T) {
	pages := 0
	calls := 0
	ids := make([]int64, 0, 498)
	for i := int64(0); i < 249; i++ {
		ids = append(ids, i*1000000000+1, i*1000000000+2)
	}
	request := func(q url.Values) ([]byte, error) {
		calls++
		if q.Get("outStatistics") == "" {
			pages++
			return nil, fmt.Errorf("unexpected page")
		}
		if !strings.Contains(q.Get("outStatistics"), "parent_count") {
			return statisticsFixture(249*2001, ids[0], ids[len(ids)-1], nil, 0, 0), nil
		}
		var lo, hi int64
		var mid int64
		var definitions []statisticDefinition
		if err := json.Unmarshal([]byte(q.Get("outStatistics")), &definitions); err != nil {
			return nil, err
		}
		if _, err := fmt.Sscanf(definitions[3].Field, "CASE WHEN OBJECTID >= %d AND OBJECTID <= %d THEN 1 ELSE 0 END", &lo, &hi); err != nil {
			return nil, err
		}
		mid = lo + (hi-lo)/2
		count := func(a, b int64) int64 {
			var n int64
			for i := int64(0); i < 249; i++ {
				if id := i*1000000000 + 1; id >= a && id <= b {
					n += 2000
				}
				if id := i*1000000000 + 2; id >= a && id <= b {
					n++
				}
			}
			return n
		}
		return statisticsFixture(249*2001, ids[0], ids[len(ids)-1], &assessmentRange{low: lo, high: hi, count: count(lo, hi)}, count(lo, mid), count(mid+1, hi)), nil
	}
	_, err := PlanAssessmentStatistics(249*2001, request)
	if err == nil || !strings.Contains(err.Error(), "receipt limit") || pages != 0 {
		t.Fatalf("admission=%v calls=%d pages=%d", err, calls, pages)
	}
}
func TestAssessmentProgramAdmissionBoundary(t *testing.T) {
	for _, tc := range []struct {
		name     string
		groups   int64
		spacing  int64
		want     int
		admitted bool
	}{
		{"largest exact fit", 53, 100000, 2047, true},
		{"first slot over", 215, 10, 2049, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls int
			plan, err := PlanAssessment(tc.groups*2001, func(q url.Values) (int64, error) {
				calls++
				var lo, hi int64
				if _, e := fmt.Sscanf(q.Get("where"), "OBJECTID >= %d AND OBJECTID <= %d", &lo, &hi); e != nil {
					return 0, e
				}
				var n int64
				for i := int64(0); i < tc.groups; i++ {
					oid := i*tc.spacing + 1
					if lo <= oid && oid <= hi {
						n += 2000
					}
					if lo <= oid+1 && oid+1 <= hi {
						n++
					}
				}
				return n, nil
			})
			if tc.admitted {
				if err != nil || plan.receipts != tc.want {
					t.Fatalf("admission=%+v err=%v", plan, err)
				}
			} else if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("need %d", tc.want)) {
				t.Fatalf("expected exact rejection: %v", err)
			}
			if calls >= AssessmentRangeLimit {
				t.Fatalf("census exceeded receipt limit: %d", calls)
			}
		})
	}
}

func TestAssessmentProgramReceiptAccounting(t *testing.T) {
	counts := map[string]int64{AssessmentWhere(0, math.MaxInt64): 2002, AssessmentWhere(0, math.MaxInt64/2): 1001, AssessmentWhere(math.MaxInt64/2+1, math.MaxInt64): 1001}
	plan, err := PlanAssessment(2002, func(q url.Values) (int64, error) { return counts[q.Get("where")], nil })
	if err != nil || plan.receipts != 9 {
		t.Fatalf("plan=%+v err=%v", plan, err)
	}
}

func TestAssessmentCountProgressBeforeAdmission(t *testing.T) {
	var requests int
	_, err := PlanAssessmentStatistics(2001, func(q url.Values) ([]byte, error) { requests++; return statisticsFixture(2001, 7, 7, nil, 0, 0), nil })
	if err == nil || !strings.Contains(err.Error(), "indivisible") || requests != 1 {
		t.Fatalf("singleton admitted: %v requests=%d", err, requests)
	}
}
func TestAssessmentInvalidTenthCountReportsValidatedProgress(t *testing.T) {
	var requests int
	_, err := PlanAssessmentStatistics(2001, func(q url.Values) ([]byte, error) {
		requests++
		if requests == 2 {
			return []byte(`{"features":[{"attributes":{"row_count":2001.5}}]}`), nil
		}
		return statisticsFixture(2001, 1, 3, nil, 0, 0), nil
	})
	if err == nil || !strings.Contains(err.Error(), "receipt 3") || requests != 2 {
		t.Fatalf("malformed branch admitted: %v requests=%d", err, requests)
	}
}
func TestAssessmentRejectedSplitDoesNotCreditRows(t *testing.T) {
	var progress assessmentPlanningProgress
	_, err := planAssessmentStatistics(2001, func(q url.Values) ([]byte, error) {
		if strings.Contains(q.Get("outStatistics"), "parent_count") {
			return statisticsFixture(2001, 1, 3, &assessmentRange{low: 1, high: 3, count: 2001}, 1, 1), nil
		}
		return statisticsFixture(2001, 1, 3, nil, 0, 0), nil
	}, func(p assessmentPlanningProgress) { progress = p })
	if err == nil || !strings.Contains(err.Error(), "partition sum mismatch") || progress.resolvedRows != 0 {
		t.Fatalf("split=%v progress=%+v", err, progress)
	}
}
