package union

import "testing"

func TestLatestReportedAppraisalYear(t *testing.T) {
	year := func(value int) *int { return &value }
	for _, test := range []struct {
		name string
		rows []ReportedAssessmentYear
		want int
		ok   bool
	}{
		{
			name: "future labeled AV excludes higher PY",
			rows: []ReportedAssessmentYear{
				{Year: year(2026), Category: AssessmentCategoryAppraisal},
				{Year: year(2027), Category: AssessmentCategoryAppraisal},
				{Year: year(2028), Category: "PY"},
			},
			want: 2027,
			ok:   true,
		},
		{
			name: "missing and invalid years are unusable",
			rows: []ReportedAssessmentYear{
				{Category: AssessmentCategoryAppraisal},
				{Year: year(0), Category: AssessmentCategoryAppraisal},
				{Year: year(1899), Category: AssessmentCategoryAppraisal},
				{Year: year(10000), Category: AssessmentCategoryAppraisal},
				{Year: year(2028), Category: "PY"},
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, ok := LatestReportedAppraisalYear(test.rows)
			if got != test.want || ok != test.ok {
				t.Fatalf("LatestReportedAppraisalYear() = %d, %t; want %d, %t", got, ok, test.want, test.ok)
			}
		})
	}
}
