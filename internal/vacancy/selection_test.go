package vacancy

import (
	"math"
	"testing"
)

func TestSelectBuildingValue(t *testing.T) {
	zero, positive, nan := 0.0, 123.0, math.NaN()
	for _, test := range []struct {
		name      string
		rows      []ValueRow
		year      int
		want      *bool
		ambiguous bool
	}{
		{"duplicate zero", []ValueRow{{2026, "AV", &zero}, {2026, "AV", &zero}}, 2026, new(false), false},
		{"positive with prior year", []ValueRow{{2026, "AV", &positive}, {2026, "PY", &zero}}, 2026, new(true), false},
		{"competing appraisal", []ValueRow{{2026, "AV", &zero}, {2026, "AV", &positive}}, 2026, nil, true},
		{"not a numeric value", []ValueRow{{2026, "AV", &nan}}, 2026, nil, true},
		{"missing value", []ValueRow{{2026, "AV", nil}}, 2026, nil, true},
		{"different appraisal year", []ValueRow{{2027, "AV", &zero}}, 2026, nil, true},
		{"no selected appraisal year", []ValueRow{{2027, "AV", &zero}}, 0, nil, true},
		{"prior year only", []ValueRow{{2026, "PY", &zero}}, 2026, nil, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, ambiguous := SelectBuildingValue(test.rows, test.year)
			if ambiguous != test.ambiguous || (got == nil) != (test.want == nil) || got != nil && *got != *test.want {
				t.Fatalf("got %v ambiguous %v", got, ambiguous)
			}
		})
	}
}
