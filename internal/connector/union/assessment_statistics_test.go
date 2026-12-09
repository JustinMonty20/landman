package union

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"strings"
	"testing"
)

func statisticsFixture(total, lo, hi int64, branch *assessmentRange, left, right int64) []byte {
	bounds := fmt.Sprintf(`"min_objectid":%d,"max_objectid":%d`, lo, hi)
	if total == 0 {
		bounds = `"min_objectid":null,"max_objectid":null`
	}
	extra := ""
	if branch != nil {
		extra = fmt.Sprintf(`,"parent_count":%d,"left_count":%d,"right_count":%d`, branch.count, left, right)
	}
	return []byte(fmt.Sprintf(`{"features":[{"attributes":{"row_count":%d,%s%s}}]}`, total, bounds, extra))
}
func TestAssessmentStatisticsAdmissionAndReads(t *testing.T) {
	for _, tc := range []struct {
		name string
		ids  []int64
		want int
	}{
		{"empty", nil, 2}, {"duplicate rows", []int64{7, 7}, 4}, {"signed upper bound", []int64{math.MaxInt64}, 4}, {"narrow split", appendIDs(4900676, 5144602, 1001), 7},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := int64(len(tc.ids))
			lo, hi := int64(0), int64(0)
			if n > 0 {
				lo, hi = tc.ids[0], tc.ids[len(tc.ids)-1]
			}
			calls := 0
			pages := 0
			request := func(q url.Values) ([]byte, error) {
				calls++
				if q.Get("outStatistics") != "" {
					if strings.Contains(q.Get("outStatistics"), "parent_count") {
						mid := lo + (hi-lo)/2
						left := int64(0)
						for _, id := range tc.ids {
							if id <= mid {
								left++
							}
						}
						r := assessmentRange{low: lo, high: hi, count: n}
						return statisticsFixture(n, lo, hi, &r, left, n-left), nil
					}
					return statisticsFixture(n, lo, hi, nil, 0, 0), nil
				}
				if q.Get("returnCountOnly") == "true" {
					count := int64(0)
					for _, id := range tc.ids {
						if id >= rangeLow(q.Get("where")) && id <= rangeHigh(q.Get("where")) {
							count++
						}
					}
					return []byte(fmt.Sprintf(`{"count":%d}`, count)), nil
				}
				pages++
				a, b := rangeLow(q.Get("where")), rangeHigh(q.Get("where"))
				out := `{"features":[`
				first := true
				for _, id := range tc.ids {
					if id >= a && id <= b {
						if !first {
							out += ","
						}
						first = false
						out += fmt.Sprintf(`{"attributes":{"OBJECTID":%d}}`, id)
					}
				}
				return []byte(out + `]}`), nil
			}
			p, err := PlanAssessmentStatistics(n, request)
			if err != nil {
				t.Fatal(err)
			}
			emitted := 0
			err = ReadAssessmentStatistics(p, request, func([]byte) error { emitted++; return nil }, nil)
			if err != nil || emitted != int(n) || calls != tc.want || pages != map[bool]int{true: 2, false: map[bool]int{true: 0, false: 1}[n == 0]}[n > 2000] {
				t.Fatalf("read=%v rows=%d calls=%d pages=%d", err, emitted, calls, pages)
			}
		})
	}
}
func appendIDs(a, b int64, count int) []int64 {
	ids := make([]int64, count*2)
	for i := 0; i < count; i++ {
		ids[i] = a
		ids[i+count] = b
	}
	return ids
}
func rangeLow(where string) int64 {
	var lo, hi int64
	fmt.Sscanf(where, "OBJECTID >= %d AND OBJECTID <= %d", &lo, &hi)
	return lo
}
func rangeHigh(where string) int64 {
	var lo, hi int64
	fmt.Sscanf(where, "OBJECTID >= %d AND OBJECTID <= %d", &lo, &hi)
	return hi
}
func TestAssessmentStatisticsRejectsMalformedAndMovingSource(t *testing.T) {
	bad := []string{
		`{"features":[{"attributes":{"row_count":1,"min_objectid":2,"max_objectid":1}}]}`,
		`{"features":[{"attributes":{"row_count":1.0,"min_objectid":1,"max_objectid":1}}]}`,
		`{"features":[{"attributes":{"row_count":1,"row_count":1,"min_objectid":1,"max_objectid":1}}]}`,
		`{"features":[{"attributes":{"row_count":0,"min_objectid":1,"max_objectid":null}}]}`,
		`{"features":[{"attributes":{"row_count":1,"min_objectid":null,"max_objectid":1}}]}`,
		`{"features":[{"attributes":{"row_count":1,"min_objectid":1,"max_objectid":1}}],"exceededTransferLimit":true}`,
		`{"features":[{"attributes":{"row_count":1,"min_objectid":1,"max_objectid":1}}],"\u0066eatures":[]}`,
	}
	for _, raw := range bad {
		if _, err := decodeAssessmentStatistics([]byte(raw), false); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	if _, err := AssessmentInitialCount([]byte(`{"count":1,"\u0063ount":1}`)); err == nil {
		t.Error("duplicate initial count accepted")
	}
	cause := errors.New("transport")
	_, err := PlanAssessmentStatistics(2001, func(q url.Values) ([]byte, error) {
		if strings.Contains(q.Get("outStatistics"), "parent_count") {
			return nil, cause
		}
		return statisticsFixture(2001, 1, 2, nil, 0, 0), nil
	})
	if !errors.Is(err, cause) {
		t.Fatalf("lost cause: %v", err)
	}
	for _, change := range []string{"after paging", "after paging count"} {
		t.Run(change, func(t *testing.T) {
			requests := 0
			pages := 0
			req := func(q url.Values) ([]byte, error) {
				requests++
				if q.Get("outStatistics") != "" {
					if pages > 0 {
						if change == "after paging count" {
							return statisticsFixture(2, 1, 3, nil, 0, 0), nil
						}
						return statisticsFixture(1, 2, 2, nil, 0, 0), nil
					}
					return statisticsFixture(1, 1, 1, nil, 0, 0), nil
				}
				if q.Get("returnCountOnly") == "true" {
					return []byte(`{"count":1}`), nil
				}
				pages++
				return []byte(`{"features":[{"attributes":{"OBJECTID":1}}]}`), nil
			}
			p, err := PlanAssessmentStatistics(1, req)
			if err != nil {
				t.Fatal(err)
			}
			err = ReadAssessmentStatistics(p, req, func([]byte) error { return nil }, nil)
			if err == nil || !strings.Contains(err.Error(), "statistics drift") {
				t.Fatalf("accepted movement: %v", err)
			}
		})
	}
}
func TestAssessmentStatisticsRejectsIndivisibleAndChildDrift(t *testing.T) {
	for _, mode := range []string{"singleton", "parent", "children", "global"} {
		t.Run(mode, func(t *testing.T) {
			pages := 0
			req := func(q url.Values) ([]byte, error) {
				if q.Get("outStatistics") == "" {
					pages++
					return nil, errors.New("unexpected page")
				}
				if strings.Contains(q.Get("outStatistics"), "parent_count") {
					r := assessmentRange{low: 1, high: 3, count: 2001}
					switch mode {
					case "parent":
						r.count = 2000
					case "children":
						return statisticsFixture(2001, 1, 3, &r, 2000, 0), nil
					case "global":
						return statisticsFixture(2000, 1, 3, &r, 2000, 1), nil
					}
					return statisticsFixture(2001, 1, 3, &r, 2000, 1), nil
				}
				if mode == "singleton" {
					return statisticsFixture(2001, 1, 1, nil, 0, 0), nil
				}
				return statisticsFixture(2001, 1, 3, nil, 0, 0), nil
			}
			_, err := PlanAssessmentStatistics(2001, req)
			if err == nil || pages != 0 {
				t.Fatalf("accepted %s: %v pages=%d", mode, err, pages)
			}
		})
	}
}
func TestAssessmentStatisticsRequestCountComparedToCountFirst(t *testing.T) {
	ids := appendIDs(4900676, 5144602, 1001)
	count := func(where string) int64 {
		n := int64(0)
		for _, id := range ids {
			if id >= rangeLow(where) && id <= rangeHigh(where) {
				n++
			}
		}
		return n
	}
	old := 0
	_, err := PlanAssessment(int64(len(ids)), func(q url.Values) (int64, error) { old++; return count(q.Get("where")), nil })
	if err != nil {
		t.Fatal(err)
	}
	newer := 0
	_, err = PlanAssessmentStatistics(int64(len(ids)), func(q url.Values) ([]byte, error) {
		newer++
		if strings.Contains(q.Get("outStatistics"), "parent_count") {
			r := assessmentRange{low: ids[0], high: ids[len(ids)-1], count: int64(len(ids))}
			mid := r.low + (r.high-r.low)/2
			return statisticsFixture(int64(len(ids)), r.low, r.high, &r, count(AssessmentWhere(r.low, mid)), count(AssessmentWhere(mid+1, r.high))), nil
		}
		return statisticsFixture(int64(len(ids)), ids[0], ids[len(ids)-1], nil, 0, 0), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("narrow-ID planning requests: old count-first=%d plus initial global, new statistics=%d plus initial global", old, newer)
	if newer != 2 || old <= newer {
		t.Fatal("planning request comparison incorrect")
	}
}

func TestAssessmentStatisticsRejectsImpossibleSingletonAtEveryReceipt(t *testing.T) {
	impossible := statisticsFixture(1, 1, 2, nil, 0, 0)
	for _, branch := range []bool{false, true} {
		body := impossible
		if branch {
			body = statisticsFixture(1, 1, 2, &assessmentRange{low: 1, high: 2, count: 1}, 1, 0)
		}
		if _, err := decodeAssessmentStatistics(body, branch); err == nil || !strings.Contains(err.Error(), "bounds") {
			t.Fatalf("impossible singleton branch=%t: %v", branch, err)
		}
	}
	if _, err := PlanAssessmentStatistics(1, func(url.Values) ([]byte, error) { return impossible, nil }); err == nil || !strings.Contains(err.Error(), "bounds") {
		t.Fatalf("root singleton admitted: %v", err)
	}
	call := 0
	request := func(q url.Values) ([]byte, error) {
		if q.Get("outStatistics") != "" {
			call++
			if call == 2 {
				return impossible, nil
			}
			return statisticsFixture(1, 1, 1, nil, 0, 0), nil
		}
		if q.Get("returnCountOnly") != "" {
			return []byte(`{"count":1}`), nil
		}
		return []byte(`{"features":[{"attributes":{"OBJECTID":1}}]}`), nil
	}
	program, err := PlanAssessmentStatistics(1, request)
	if err != nil {
		t.Fatal(err)
	}
	if err := ReadAssessmentStatistics(program, request, func([]byte) error { return nil }, nil); err == nil || !strings.Contains(err.Error(), "bounds") {
		t.Fatalf("final singleton admitted: %v", err)
	}
}

func TestAssessmentStatisticsRejectsDownloadedExtremaMismatch(t *testing.T) {
	for _, tc := range []struct {
		name        string
		count       int64
		low, high   int64
		page        string
		wantFailure bool
	}{
		{"missing max", 2, 1, 2, `{"features":[{"attributes":{"OBJECTID":1}},{"attributes":{"OBJECTID":1}}]}`, true},
		{"missing signed upper max", 2, 1, math.MaxInt64, `{"features":[{"attributes":{"OBJECTID":1}},{"attributes":{"OBJECTID":1}}]}`, true},
		{"signed upper max present", 2, 1, math.MaxInt64, fmt.Sprintf(`{"features":[{"attributes":{"OBJECTID":1}},{"attributes":{"OBJECTID":%d}}]}`, int64(math.MaxInt64)), false},
		{"empty", 0, 0, 0, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pages := 0
			request := func(q url.Values) ([]byte, error) {
				if q.Get("outStatistics") != "" {
					return statisticsFixture(tc.count, tc.low, tc.high, nil, 0, 0), nil
				}
				if q.Get("returnCountOnly") != "" {
					return []byte(fmt.Sprintf(`{"count":%d}`, tc.count)), nil
				}
				pages++
				return []byte(tc.page), nil
			}
			program, err := PlanAssessmentStatistics(tc.count, request)
			if err != nil {
				t.Fatal(err)
			}
			err = ReadAssessmentStatistics(program, request, func([]byte) error { return nil }, nil)
			if (err != nil) != tc.wantFailure || tc.wantFailure && !strings.Contains(err.Error(), "observed OBJECTID bounds mismatch") {
				t.Fatalf("rows=%d bounds=%d–%d: %v", tc.count, tc.low, tc.high, err)
			}
			if tc.count == 0 && pages != 0 {
				t.Fatal("empty capture requested a page")
			}
		})
	}
}
