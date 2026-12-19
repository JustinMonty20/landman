package union

import (
	"context"
	"net/url"
	"strings"
)

// Historical tapes keep their original grammar after the live writer changes.
func captureStatisticsFixture(ctx context.Context, source *GISSource) (int64, error) {
	base, err := url.Parse(source.baseURL)
	if err != nil {
		return 0, err
	}
	base.Path = strings.Replace(base.Path, "/OperationalLayers/MapServer/215/query", "/Property_Tax_Live/Assessed_Value/MapServer/0/query", 1)
	request := func(q url.Values) ([]byte, error) {
		base.RawQuery = q.Encode()
		raw, _, err := source.getVacancy(ctx, base.String())
		return raw, err
	}
	raw, err := request(url.Values{"f": {"json"}, "where": {"1=1"}, "returnCountOnly": {"true"}})
	if err != nil {
		return 0, err
	}
	total, err := AssessmentInitialCount(raw)
	if err != nil {
		return 0, err
	}
	program, err := PlanAssessmentStatistics(total, request)
	if err != nil {
		return total, err
	}
	err = ReadAssessmentStatistics(program, request, func([]byte) error { return nil }, nil)
	return total, err
}
