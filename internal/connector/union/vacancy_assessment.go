package union

import (
	"context"
	"fmt"
	"log"
	"net/url"

	"github.com/JustinMonty20/landman/internal/jobs"
)

const AssessmentRangeLimit = 2048
const AssessmentRowLimit int64 = 500000
const AssessmentCategoryAppraisal = "AV"

type ReportedAssessmentYear struct {
	Year     *int
	Category string
}

// LatestReportedAppraisalYear selects one countywide reported year before
// parcel matching. Prior-year rows and unusable labels cannot supply it.
func LatestReportedAppraisalYear(rows []ReportedAssessmentYear) (int, bool) {
	latest := 0
	for _, row := range rows {
		if row.Category != AssessmentCategoryAppraisal || row.Year == nil || *row.Year < 1900 || *row.Year > 9999 {
			continue
		}
		if *row.Year > latest {
			latest = *row.Year
		}
	}
	return latest, latest != 0
}

func AssessmentWhere(lo, hi int64) string {
	return fmt.Sprintf("OBJECTID >= %d AND OBJECTID <= %d", lo, hi)
}

func (s *GISSource) CaptureAssessmentRanges(ctx context.Context, base *url.URL, save func(string, []byte, int, int, bool) error) (AssessmentWalkResult, error) {
	label := "[union.gis.assessed_value] Assessed Value (layer 0)"
	if attempt, ok := jobs.AttemptID(ctx); ok {
		label += " attempt=" + attempt
	}
	var loggedRows int64
	result, err := WalkAssessmentRanges(ctx, func(q url.Values) ([]byte, error) {
		base.RawQuery = q.Encode()
		request := base.String()
		body, status, fetchErr := s.getVacancy(ctx, request)
		if len(body) > 0 {
			if e := save(request, body, 0, status, fetchErr == nil); e != nil {
				return nil, fmt.Errorf("save assessment receipt %s: %w", q.Get("where"), e)
			}
		}
		return body, fetchErr
	}, func([]byte) error { return nil }, func(p AssessmentWalkResult) {
		if p.Rows != loggedRows || p.Requests%10 == 0 || p.Requests == 1 {
			loggedRows = p.Rows
			log.Printf("%s: Capture progress: rows=%d requests=%d/%d uncertain=%t", label, p.Rows, p.Requests, AssessmentRangeLimit, p.Uncertain)
		}
	})
	if err != nil {
		return result, fmt.Errorf("%s: capture range: %w", label, err)
	}
	if result.Uncertain {
		log.Printf("%s: Warning: source changed during capture; observation cannot establish absence", label)
	}
	log.Printf("%s: Capture complete: rows=%d requests=%d/%d uncertain=%t", label, result.Rows, result.Requests, AssessmentRangeLimit, result.Uncertain)
	return result, nil
}
