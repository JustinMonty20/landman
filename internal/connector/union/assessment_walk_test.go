package union

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"strings"
	"testing"
)

func writeWalkResponse(t *testing.T, w io.Writer, raw string) {
	t.Helper()
	if _, err := io.WriteString(w, raw); err != nil {
		t.Errorf("write fixture response: %v", err)
	}
}

type assessmentWalkFixture struct {
	ids      []int64
	requests []url.Values
	before   func(url.Values)
	alter    func(url.Values, []byte) ([]byte, error)
}

func (f *assessmentWalkFixture) request(q url.Values) ([]byte, error) {
	f.requests = append(f.requests, q)
	if f.before != nil {
		f.before(q)
	}
	if q.Get("where") == assessmentInvalidIdentityWhere {
		raw := []byte(`{"features":[]}`)
		if f.alter != nil {
			return f.alter(q, raw)
		}
		return raw, nil
	}
	var value any
	if q.Has("outStatistics") {
		attrs := map[string]any{"row_count": len(f.ids), "min_objectid": nil, "max_objectid": nil}
		for _, id := range f.ids {
			if attrs["min_objectid"] == nil || id < attrs["min_objectid"].(int64) {
				attrs["min_objectid"] = id
			}
			if attrs["max_objectid"] == nil || id > attrs["max_objectid"].(int64) {
				attrs["max_objectid"] = id
			}
		}
		value = map[string]any{"features": []any{map[string]any{"attributes": attrs}}}
	} else {
		var lo, hi int64
		if n, err := fmt.Sscanf(q.Get("where"), "OBJECTID >= %d AND OBJECTID <= %d", &lo, &hi); err != nil || n != 2 {
			return nil, fmt.Errorf("unexpected range query %q", q.Get("where"))
		}
		var matching []int64
		for _, id := range f.ids {
			if id >= lo && id <= hi {
				matching = append(matching, id)
			}
		}
		if q.Has("returnCountOnly") {
			value = map[string]any{"count": len(matching)}
		} else {
			more := len(matching) > 2000
			if more {
				matching = matching[:2000]
			}
			features := make([]any, 0, len(matching))
			for _, id := range matching {
				features = append(features, map[string]any{"attributes": map[string]any{"OBJECTID": id, "parcel_number": "001", "parcel_year": 2026, "assess_category": "AV", "market_building": 0}})
			}
			value = map[string]any{"features": features, "exceededTransferLimit": more}
		}
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	if f.alter != nil {
		return f.alter(q, raw)
	}
	return raw, nil
}

func runAssessmentWalk(t *testing.T, fixture *assessmentWalkFixture) (AssessmentWalkResult, []int64, error) {
	t.Helper()
	var ids []int64
	result, err := WalkAssessmentRanges(context.Background(), fixture.request, func(raw []byte) error {
		id, err := AssessmentObjectID(raw)
		if err == nil {
			ids = append(ids, id)
		}
		return err
	}, nil)
	return result, ids, err
}

func TestAssessmentRangeWalkStable(t *testing.T) {
	for _, n := range []int{0, 2, 2000, 6001} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			fixture := &assessmentWalkFixture{}
			for i := 0; i < n; i++ {
				fixture.ids = append(fixture.ids, int64(4900000+i/2))
			}
			result, ids, err := runAssessmentWalk(t, fixture)
			if err != nil || result.Rows != int64(n) || len(ids) != n || result.Uncertain {
				t.Fatalf("result=%+v rows=%d error=%v", result, len(ids), err)
			}
			for i, id := range ids {
				if id != fixture.ids[i] {
					t.Fatalf("row %d got %d want %d", i, id, fixture.ids[i])
				}
			}
			if result.Requests > 100 {
				t.Fatalf("unexpected request overhead: %d", result.Requests)
			}
		})
	}
}

func TestAssessmentRangeWalkGrowthBeyondInitialBounds(t *testing.T) {
	fixture := &assessmentWalkFixture{ids: []int64{10, 10}}
	added := false
	fixture.before = func(q url.Values) {
		if q.Has("outFields") && q.Get("where") == AssessmentWhere(10, 10) && !added {
			fixture.ids = append(fixture.ids, 11)
			added = true
		}
	}
	result, ids, err := runAssessmentWalk(t, fixture)
	if err != nil || result.Rows != 3 || len(ids) != 3 || !result.Uncertain {
		t.Fatalf("result=%+v ids=%v error=%v", result, ids, err)
	}
}

func TestAssessmentRangeWalkResolvesTransferLimit(t *testing.T) {
	fixture := &assessmentWalkFixture{ids: []int64{1, 2}}
	fixture.alter = func(q url.Values, raw []byte) ([]byte, error) {
		if q.Has("outFields") && q.Get("where") == AssessmentWhere(1, 2) {
			return []byte(`{"features":[{"attributes":{"OBJECTID":1}}],"exceededTransferLimit":true}`), nil
		}
		return raw, nil
	}
	result, ids, err := runAssessmentWalk(t, fixture)
	if err != nil || len(ids) != 2 || result.Uncertain {
		t.Fatalf("result=%+v ids=%v error=%v", result, ids, err)
	}
}

func TestAssessmentRangeWalkObservedBoundsDisagreement(t *testing.T) {
	for _, moved := range [][]int64{{12, 20}, {10, 18}} {
		t.Run(fmt.Sprint(moved), func(t *testing.T) {
			fixture := &assessmentWalkFixture{ids: []int64{10, 20}}
			statistics := 0
			fixture.before = func(q url.Values) {
				if q.Has("outStatistics") {
					statistics++
					if statistics == 2 {
						fixture.ids = []int64{10, 20}
					}
				}
				if q.Has("outFields") && q.Get("where") == AssessmentWhere(10, 20) {
					fixture.ids = moved
				}
			}
			result, ids, err := runAssessmentWalk(t, fixture)
			if err != nil || len(ids) != 2 || !result.Uncertain {
				t.Fatalf("downloaded bounds contradicted statistics: result=%+v ids=%v error=%v", result, ids, err)
			}
		})
	}
}

func TestAssessmentRangeWalkFlaggedPageProvesDrift(t *testing.T) {
	fixture := &assessmentWalkFixture{ids: []int64{1, 2}}
	fixture.alter = func(q url.Values, raw []byte) ([]byte, error) {
		if q.Has("outFields") && q.Get("where") == AssessmentWhere(1, 2) {
			return []byte(`{"features":[{"attributes":{"OBJECTID":1}},{"attributes":{"OBJECTID":1}},{"attributes":{"OBJECTID":2}}],"exceededTransferLimit":true}`), nil
		}
		return raw, nil
	}
	result, ids, err := runAssessmentWalk(t, fixture)
	if err != nil || len(ids) != 2 || !result.Uncertain {
		t.Fatalf("flagged page contradicted counts: result=%+v ids=%v error=%v", result, ids, err)
	}
}

func TestAssessmentRangeWalkResolvesLocalChanges(t *testing.T) {
	fixture := &assessmentWalkFixture{ids: []int64{1, 2}}
	changed := false
	fixture.before = func(q url.Values) {
		if q.Has("outFields") && q.Get("where") == AssessmentWhere(1, 2) && !changed {
			fixture.ids = append(fixture.ids, 2)
			changed = true
		}
	}
	result, ids, err := runAssessmentWalk(t, fixture)
	if err != nil || len(ids) != 3 || !result.Uncertain {
		t.Fatalf("result=%+v ids=%v error=%v", result, ids, err)
	}
}

func TestAssessmentRangeWalkRejectsInvalidPages(t *testing.T) {
	for name, body := range map[string]string{
		"malformed":            `{`,
		"service error":        `{"error":{"code":500}}`,
		"duplicate features":   `{"features":[],"features":[]}`,
		"duplicate attributes": `{"features":[{"attributes":{"OBJECTID":1},"attributes":{"OBJECTID":1}}]}`,
		"duplicate identity":   `{"features":[{"attributes":{"OBJECTID":1,"OBJECTID":1}}]}`,
		"invalid flag":         `{"features":[],"exceededTransferLimit":"false"}`,
		"wrong identity":       `{"features":[{"attributes":{"OBJECTID":2}}]}`,
		"missing identity":     `{"features":[{"attributes":{}}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			fixture := &assessmentWalkFixture{ids: []int64{1}}
			fixture.alter = func(q url.Values, raw []byte) ([]byte, error) {
				if q.Has("outFields") && q.Get("where") == AssessmentWhere(1, 1) {
					return []byte(body), nil
				}
				return raw, nil
			}
			_, _, err := runAssessmentWalk(t, fixture)
			if err == nil {
				t.Fatal("invalid page accepted")
			}
		})
	}
}

func TestAssessmentRangeWalkRejectsInvalidIdentityDomain(t *testing.T) {
	for _, phase := range []int{1, 2} {
		t.Run(fmt.Sprint(phase), func(t *testing.T) {
			fixture := &assessmentWalkFixture{ids: []int64{1}}
			checks := 0
			fixture.alter = func(q url.Values, raw []byte) ([]byte, error) {
				if q.Get("where") == assessmentInvalidIdentityWhere {
					checks++
					if checks == phase {
						return []byte(`{"features":[{"attributes":{"OBJECTID":null,"parcel_number":"invalid-id"}}]}`), nil
					}
				}
				return raw, nil
			}
			_, _, err := runAssessmentWalk(t, fixture)
			if err == nil || !strings.Contains(err.Error(), "missing or negative OBJECTID") {
				t.Fatalf("missing identity accepted: %v", err)
			}
		})
	}
}

func TestAssessmentRangeWalkRejectsUnsplittableCapture(t *testing.T) {
	fixture := &assessmentWalkFixture{ids: make([]int64, 2001)}
	_, _, err := runAssessmentWalk(t, fixture)
	if err == nil || !strings.Contains(err.Error(), "indivisible") {
		t.Fatalf("error=%v", err)
	}
}

func TestAssessmentRangeWalkCancellationAndRequestFailure(t *testing.T) {
	t.Run("cancel", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		result, err := WalkAssessmentRanges(ctx, func(url.Values) ([]byte, error) { t.Fatal("request after cancellation"); return nil, nil }, func([]byte) error { return nil }, nil)
		if !errors.Is(err, context.Canceled) || result.Requests != 0 {
			t.Fatalf("result=%+v error=%v", result, err)
		}
	})
	t.Run("request failure", func(t *testing.T) {
		cause := errors.New("fixture connection failed")
		_, err := WalkAssessmentRanges(context.Background(), func(url.Values) ([]byte, error) { return nil, cause }, func([]byte) error { return nil }, nil)
		if !errors.Is(err, cause) {
			t.Fatalf("lost cause: %v", err)
		}
	})
}

func TestAssessmentRangeWalkSignedUpperBoundary(t *testing.T) {
	fixture := &assessmentWalkFixture{ids: []int64{0, math.MaxInt64}}
	result, ids, err := runAssessmentWalk(t, fixture)
	if err != nil || len(ids) != 2 || result.Uncertain {
		t.Fatalf("result=%+v ids=%v error=%v", result, ids, err)
	}
}

func TestAssessmentRangeWalkSingletonRetry(t *testing.T) {
	for _, tc := range []struct {
		name     string
		drifts   int
		wantRows int64
		wantErr  bool
	}{
		{"succeeds on first retry", 1, 2, false},
		{"succeeds on second retry", 2, 3, false},
		{"exhausts retries", 3, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := &assessmentWalkFixture{ids: []int64{7}}
			seen := 0
			fixture.before = func(q url.Values) {
				if q.Has("outFields") && q.Get("where") == AssessmentWhere(7, 7) {
					seen++
					if seen <= tc.drifts {
						fixture.ids = append(fixture.ids, 7)
					}
				}
			}
			result, ids, err := runAssessmentWalk(t, fixture)
			if tc.wantErr {
				if err == nil || !strings.Contains(err.Error(), "indivisible assessment range 7 incomplete") || !strings.Contains(err.Error(), "transfer_limit=false") {
					t.Fatalf("expected retry exhaustion, got result=%+v err=%v", result, err)
				}
				return
			}
			if err != nil || result.Rows != tc.wantRows || int64(len(ids)) != tc.wantRows || !result.Uncertain {
				t.Fatalf("result=%+v ids=%v err=%v", result, ids, err)
			}
		})
	}

	t.Run("transfer limit rejects immediately", func(t *testing.T) {
		fixture := &assessmentWalkFixture{ids: []int64{7}}
		pages := 0
		fixture.alter = func(q url.Values, raw []byte) ([]byte, error) {
			if q.Has("outFields") && q.Get("where") == AssessmentWhere(7, 7) {
				pages++
				return []byte(`{"features":[{"attributes":{"OBJECTID":7}}],"exceededTransferLimit":true}`), nil
			}
			return raw, nil
		}
		_, _, err := runAssessmentWalk(t, fixture)
		if err == nil || !strings.Contains(err.Error(), "indivisible assessment range 7 incomplete") || !strings.Contains(err.Error(), "transfer_limit=true") || pages != 1 {
			t.Fatalf("pages=%d err=%v", pages, err)
		}
	})
}

func TestAssessmentRangeWalkSkipsEmptySplitHalves(t *testing.T) {
	fixture := &assessmentWalkFixture{}
	for id := int64(1); id <= 2001; id++ {
		fixture.ids = append(fixture.ids, id)
	}
	fixture.ids = append(fixture.ids, 1<<20)

	result, ids, err := runAssessmentWalk(t, fixture)
	if err != nil || result.Rows != 2002 || len(ids) != 2002 || result.Uncertain {
		t.Fatalf("result=%+v len=%d err=%v", result, len(ids), err)
	}
	emptySplit := AssessmentWhere(262145, 524288)
	var counts, pages int
	for _, q := range fixture.requests {
		if q.Get("where") != emptySplit {
			continue
		}
		if q.Has("returnCountOnly") {
			counts++
		} else if q.Has("outFields") {
			pages++
		}
	}
	if counts != 1 || pages != 0 {
		t.Fatalf("empty split %q counts=%d pages=%d, want 1 count and 0 pages", emptySplit, counts, pages)
	}

	emptyFixture := &assessmentWalkFixture{}
	emptyResult, _, err := runAssessmentWalk(t, emptyFixture)
	if err != nil || emptyResult.Requests < 7 {
		t.Fatalf("empty walk requests=%d err=%v, want >= 7 for range-walk admission", emptyResult.Requests, err)
	}
}
