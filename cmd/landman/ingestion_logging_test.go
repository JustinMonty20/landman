package main

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"testing"

	"github.com/JustinMonty20/landman/internal/jobs"
)

func TestJobLifecycleLogsIdentifiersAndCountsWithoutSourceRecords(t *testing.T) {
	var output bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&output)
	t.Cleanup(func() { log.SetOutput(previous) })

	const privateRecord = "private-record-12345"
	cause := errors.New(privateRecord)
	runner := loggingRunner{&executingRunner{}}
	outcome, result, err := runner.Run(context.Background(), jobs.Definition{
		ID: taxJobID,
		Run: func(context.Context) (jobs.Result, error) {
			return jobs.Result{Processed: 4, Quarantined: 1}, cause
		},
	})
	if outcome != jobs.OutcomeFailed || !errors.Is(err, cause) || result.Processed != 4 {
		t.Fatalf("runner outcome=%s result=%+v error=%v", outcome, result, err)
	}
	text := output.String()
	for _, want := range []string{taxJobID, "Started: kind=full_scan", "Finished: outcome=failed processed=4 quarantined=1"} {
		if !strings.Contains(text, want) {
			t.Errorf("job lifecycle log missing %q: %s", want, text)
		}
	}
	if strings.Contains(text, privateRecord) {
		t.Errorf("job lifecycle logged source record: %s", text)
	}
}
