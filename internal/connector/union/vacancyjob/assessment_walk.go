package vacancyjob

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"

	"github.com/JustinMonty20/landman/internal/connector/union"
	"github.com/JustinMonty20/landman/internal/ingest"
	"github.com/tidwall/gjson"
)

func (p *publisher) prepareWalkAssessment(ctx context.Context, capture ingest.VerifiedCapture) error {
	m := capture.Manifest()
	if len(m.Receipts) > union.AssessmentRangeLimit {
		return errors.New("assessment receipt limit")
	}
	index := 0
	var bytesRead int64
	var endpoint string
	request := func(q url.Values) ([]byte, error) {
		if index >= len(m.Receipts) {
			return nil, fmt.Errorf("missing assessment receipt %d", index+1)
		}
		r := m.Receipts[index]
		u, err := url.Parse(r.Request)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || !strings.HasSuffix(u.Path, "/Property_Tax_Live/Assessed_Value/MapServer/0/query") || u.RawQuery != q.Encode() || r.Revision != union.AssessmentRangeRevision || r.CRS != 0 || r.HTTPStatus < 200 || r.HTTPStatus >= 300 || !r.ResponseComplete {
			return nil, fmt.Errorf("invalid assessment receipt %d for range %q", index+1, q.Get("where"))
		}
		target := u.Scheme + "://" + u.Host + u.Path
		if endpoint == "" {
			endpoint = target
			p.sourceURL = target
		} else if endpoint != target {
			return nil, fmt.Errorf("assessment target drift at receipt %d", index+1)
		}
		body, err := capture.Open(ctx, index)
		if err != nil {
			return nil, fmt.Errorf("open assessment receipt %d: %w", index+1, err)
		}
		raw, readErr := io.ReadAll(io.LimitReader(body, 32<<20+1))
		if err = errors.Join(readErr, body.Close()); err != nil {
			return nil, fmt.Errorf("read assessment receipt %d: %w", index+1, err)
		}
		index++
		bytesRead += int64(len(raw))
		if len(raw) > 32<<20 || bytesRead > union.VacancyCaptureByteLimit || !gjson.ValidBytes(raw) || gjson.GetBytes(raw, "error").Exists() {
			return nil, fmt.Errorf("invalid assessment response at receipt %d", index)
		}
		return raw, nil
	}
	result, err := union.WalkAssessmentRanges(ctx, request, func(feature []byte) error {
		oid, e := union.AssessmentObjectID(feature)
		if e != nil {
			return e
		}
		row, e := parseAssessment(feature)
		if e != nil {
			return fmt.Errorf("decode assessment OBJECTID %d: %w", oid, e)
		}
		if row.ObjectID != strconv.FormatInt(oid, 10) {
			return errors.New("assessment published OBJECTID differs from range identity")
		}
		p.assessments = append(p.assessments, row)
		return nil
	}, nil)
	if err != nil {
		return err
	}
	if index != len(m.Receipts) || int64(len(p.assessments)) != result.Rows || int64(m.Count) != result.Rows {
		return errors.New("incomplete assessment capture")
	}
	p.count = int(result.Rows)
	p.temporalUncertain = result.Uncertain
	return nil
}
