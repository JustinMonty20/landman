//go:build postgres

package vacancyjob

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/JustinMonty20/landman/internal/connector/union"
	"github.com/JustinMonty20/landman/internal/ingest"
	"github.com/JustinMonty20/landman/internal/jobs"
	"github.com/JustinMonty20/landman/internal/taxartifact"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
	"time"
)

func importStatisticsFixture(ctx context.Context, pool *pgxpool.Pool, store taxartifact.Store, client *http.Client, endpoint string) (jobs.Result, error) {
	recorder, err := ingest.NewRecorder(store, "union_assessed_value_0", time.Now())
	if err != nil {
		return jobs.Result{}, err
	}
	attempt, ok := jobs.AttemptID(ctx)
	if !ok {
		return jobs.Result{}, errors.New("fixture requires runner attempt")
	}
	if err = recorder.BindAttempt(AssessedValueID, attempt, "full_scan", 0); err != nil {
		return jobs.Result{}, err
	}
	var total int64
	err = captureStatisticsTape(ctx, client, endpoint, func(target string, raw []byte, crs, status int, complete bool) error {
		if err := recorder.RecordHTTP(ctx, target, union.AssessmentStatisticsRevision, crs, status, complete, bytes.NewReader(raw)); err != nil {
			return err
		}
		if len(recorder.Manifest().Receipts) == 1 {
			var err error
			total, err = union.AssessmentInitialCount(raw)
			return err
		}
		return nil
	})
	engine := ingest.Engine{Pool: pool, Store: store}
	if err != nil {
		id, sealErr := engine.Seal(ctx, recorder)
		return jobs.Result{}, errors.Join(fmt.Errorf("job=%s attempt=%s source=union_assessed_value_0 retained_capture=%s receipts=%d: %w", AssessedValueID, attempt, id, len(recorder.Manifest().Receipts), err), sealErr)
	}
	if err := recorder.SetCount(int(total)); err != nil {
		return jobs.Result{}, err
	}
	_, err = engine.Ingest(ctx, recorder, &publisher{layer: union.AssessedValueLayer})
	return jobs.Result{Processed: int(total)}, err
}
