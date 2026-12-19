package vacancyjob

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/JustinMonty20/landman/internal/connector/union"
)

// Construct historical fixture tapes without retaining an obsolete live writer.
func captureStatisticsTape(ctx context.Context, client *http.Client, endpoint string, save func(string, []byte, int, int, bool) error) error {
	request := func(q url.Values) ([]byte, error) {
		target := endpoint + "?" + q.Encode()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return nil, err
		}
		response, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		raw, err := io.ReadAll(response.Body)
		err = errors.Join(err, response.Body.Close())
		if saveErr := save(target, raw, 0, response.StatusCode, err == nil); saveErr != nil {
			return nil, saveErr
		}
		if response.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("fixture HTTP status %d", response.StatusCode)
		}
		return raw, err
	}
	raw, err := request(url.Values{"f": {"json"}, "returnCountOnly": {"true"}, "where": {"1=1"}})
	if err != nil {
		return err
	}
	total, err := union.AssessmentInitialCount(raw)
	if err != nil {
		return err
	}
	program, err := union.PlanAssessmentStatistics(total, request)
	if err != nil {
		return err
	}
	return union.ReadAssessmentStatistics(program, request, func([]byte) error { return nil }, nil)
}
