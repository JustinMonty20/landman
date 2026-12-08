package union

import (
	"errors"
	"net/url"
	"strings"
	"testing"
)

func TestAssessmentPlanningErrorDetails(t *testing.T) {
	// The left child's parent count precedes the right sibling's receipt.
	counts := []int64{2003, 2003, 0, 1001, 1003}
	requests := 0
	_, err := PlanAssessment(2003, func(url.Values) (int64, error) {
		if requests >= len(counts) {
			t.Fatal("unexpected count request after mismatch")
		}
		n := counts[requests]
		requests++
		return n, nil
	})
	if err == nil || requests != len(counts) {
		t.Fatalf("err=%v requests=%d", err, requests)
	}
	for _, want := range []string{
		"assessment partition sum mismatch",
		"OBJECTID range 0–4611686018427387903",
		"parent=2003 (receipt=3)",
		"left 0–2305843009213693951=1001 (receipt=5)",
		"right 2305843009213693952–4611686018427387903=1003 (receipt=6)",
		"child_sum=2004 delta=+1",
		"parcel_number=unavailable (count-only responses)",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in %v", want, err)
		}
	}
}

func TestAssessmentRootDriftErrorDetails(t *testing.T) {
	_, err := PlanAssessment(2, func(url.Values) (int64, error) { return 3, nil })
	for _, want := range []string{"partition count drift", "global=2 (receipt=1)", "root=3 (receipt=2)", "parcel_number=unavailable"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("missing %q in %v", want, err)
		}
	}
}

func TestAssessmentCountRequestErrorPreservesCause(t *testing.T) {
	cause := errors.New("fixture count failure")
	_, err := PlanAssessment(2, func(url.Values) (int64, error) { return 0, cause })
	if !errors.Is(err, cause) || !strings.Contains(err.Error(), "OBJECTID range 0–9223372036854775807 at request 2") {
		t.Fatalf("lost request identity or cause: %v", err)
	}
}

func TestAssessmentRowErrorDetails(t *testing.T) {
	cause := errors.New("fixture row failure")
	for _, tc := range []struct {
		name, feature, oid, parcel string
	}{
		{"valid", `{"attributes":{"OBJECTID":7,"parcel_number":"001A","owner":"private source field"}}`, "7", "001A"},
		{"numeric parcel", `{"attributes":{"OBJECTID":7,"parcel_number":123}}`, "7", "123"},
		{"invalid object ID", `{"attributes":{"OBJECTID":"7","parcel_number":"001"}}`, "unavailable", "001"},
		{"missing parcel", `{"attributes":{"OBJECTID":7}}`, "7", "unavailable"},
		{"unrecognized parcel case", `{"attributes":{"OBJECTID":7,"PARCEL_NUMBER":"001"}}`, "7", "unavailable"},
		{"case-conflicting parcel", `{"attributes":{"OBJECTID":7,"parcel_number":"001","PARCEL_NUMBER":"002"}}`, "7", "unavailable"},
		{"parcel whitespace", `{"attributes":{"OBJECTID":7,"parcel_number":"001 "}}`, "7", "unavailable"},
		{"attributes case", `{"ATTRIBUTES":{"OBJECTID":7,"parcel_number":"001"}}`, "7", "001"},
		{"duplicate parcel", `{"attributes":{"OBJECTID":7,"parcel_number":"001","parcel_number":"002"}}`, "7", "unavailable"},
		{"escaped duplicate parcel", `{"attributes":{"OBJECTID":7,"parcel_number":"001","\u0070arcel_number":"002"}}`, "7", "unavailable"},
		{"ambiguous attributes", `{"attributes":{"OBJECTID":7,"parcel_number":"001"},"attributes":{"OBJECTID":8,"parcel_number":"002"}}`, "unavailable", "unavailable"},
		{"unsafe parcel", `{"attributes":{"OBJECTID":7,"parcel_number":"001\nprivate source field"}}`, "7", "unavailable"},
		{"long parcel", `{"attributes":{"OBJECTID":7,"parcel_number":"` + strings.Repeat("1", 65) + `"}}`, "7", "unavailable"},
		{"malformed", `{`, "unavailable", "unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := AssessmentRowError([]byte(tc.feature), cause)
			if !errors.Is(err, cause) || !strings.Contains(err.Error(), "OBJECTID="+tc.oid+" parcel_number=\""+tc.parcel+"\"") || strings.Contains(err.Error(), "private source field") {
				t.Fatalf("unexpected diagnostic: %v", err)
			}
		})
	}
	if err := AssessmentRowError(nil, nil); err != nil {
		t.Fatalf("nil cause returned error: %v", err)
	}
}

func TestAssessmentProgramRowFailureDetails(t *testing.T) {
	program, err := PlanAssessment(1, func(url.Values) (int64, error) { return 1, nil })
	if err != nil {
		t.Fatal(err)
	}
	cause := errors.New("invalid fixture amount")
	err = ReadAssessmentProgram(program, func(url.Values) ([]byte, error) {
		return []byte(`{"features":[{"attributes":{"OBJECTID":7,"parcel_number":"001A"}}]}`), nil
	}, func(url.Values) (int64, error) {
		t.Fatal("count after failed row")
		return 0, nil
	}, func([]byte) error { return cause }, nil)
	if !errors.Is(err, cause) || !strings.Contains(err.Error(), "row 1 in OBJECTID range 0–9223372036854775807") || !strings.Contains(err.Error(), `OBJECTID=7 parcel_number="001A"`) {
		t.Fatalf("missing row identity or cause: %v", err)
	}
}

func TestAssessmentPostCaptureDriftDetails(t *testing.T) {
	program, err := PlanAssessment(1, func(url.Values) (int64, error) { return 1, nil })
	if err != nil {
		t.Fatal(err)
	}
	for _, finalDrift := range []bool{false, true} {
		calls := 0
		err := ReadAssessmentProgram(program, func(url.Values) ([]byte, error) {
			return []byte(`{"features":[{"attributes":{"OBJECTID":7}}]}`), nil
		}, func(url.Values) (int64, error) {
			calls++
			if finalDrift && calls == 1 {
				return 1, nil
			}
			return 0, nil
		}, func([]byte) error { return nil }, nil)
		want := "got 0 after capture, expected 1 from receipt 2"
		if finalDrift {
			want = "initial=1 (receipt=1), final=0"
		}
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "parcel_number=unavailable") {
			t.Fatalf("unexpected drift diagnostic: %v", err)
		}
	}
}

func TestAssessmentOutOfRangeRowDetails(t *testing.T) {
	counts := []int64{2001, 1, 2000}
	index := 0
	program, err := PlanAssessment(2001, func(url.Values) (int64, error) {
		n := counts[index]
		index++
		return n, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	err = ReadAssessmentProgram(program, func(url.Values) ([]byte, error) {
		return []byte(`{"features":[{"attributes":{"OBJECTID":9223372036854775807,"parcel_number":"001"}}]}`), nil
	}, func(url.Values) (int64, error) {
		t.Fatal("count after out-of-range row")
		return 0, nil
	}, func([]byte) error {
		t.Fatal("out-of-range row emitted")
		return nil
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "outside range 0–4611686018427387903") || !strings.Contains(err.Error(), `OBJECTID=9223372036854775807 parcel_number="001"`) {
		t.Fatalf("unexpected range diagnostic: %v", err)
	}
}
