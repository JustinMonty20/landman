package union

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"

	"github.com/tidwall/gjson"
)

// AssessmentRangeRevision marks bounded range observations, not a source snapshot.
const AssessmentRangeRevision = "assessment-range-walk-v3"

const assessmentInvalidIdentityWhere = "OBJECTID IS NULL OR OBJECTID < 0"

type AssessmentWalkResult struct {
	Rows      int64
	Uncertain bool
	Requests  int
}

// WalkAssessmentRanges executes the same bounded request grammar during capture and replay.
// Count evidence is local to a range; global statistics are diagnostics, not a snapshot fence.
func WalkAssessmentRanges(ctx context.Context, request func(url.Values) ([]byte, error), emit func([]byte) error, progress func(AssessmentWalkResult)) (AssessmentWalkResult, error) {
	var result AssessmentWalkResult
	if request == nil || emit == nil {
		return result, errors.New("assessment request and emission required")
	}
	next := func(q url.Values) ([]byte, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if result.Requests >= AssessmentRangeLimit {
			return nil, errors.New("assessment partition receipt limit")
		}
		result.Requests++
		raw, err := request(q)
		if err != nil {
			return nil, fmt.Errorf("assessment request %d where=%q: %w", result.Requests, q.Get("where"), err)
		}
		if progress != nil {
			progress(result)
		}
		return raw, nil
	}
	statistics := func() (assessmentStatistics, error) {
		raw, err := next(assessmentStatisticsQuery(nil))
		if err != nil {
			return assessmentStatistics{}, err
		}
		s, err := decodeAssessmentStatistics(raw, false)
		if err != nil {
			return s, fmt.Errorf("decode assessment statistics request %d: %w", result.Requests, err)
		}
		return s, nil
	}
	count := func(lo, hi int64) (int64, error) {
		raw, err := next(assessmentCountQuery(AssessmentWhere(lo, hi)))
		if err != nil {
			return 0, err
		}
		n, err := strictAssessmentCount(raw)
		if err != nil {
			return 0, fmt.Errorf("assessment count range %d–%d request=%d: %w", lo, hi, result.Requests, err)
		}
		return n, nil
	}
	checkIdentityDomain := func() error {
		raw, err := next(assessmentPageQuery(assessmentInvalidIdentityWhere))
		if err != nil {
			return err
		}
		outer, err := uniqueAssessmentObject(raw)
		if err != nil {
			return fmt.Errorf("check assessment identity domain at request %d: %w", result.Requests, err)
		}
		if _, bad := outer["error"]; bad {
			return fmt.Errorf("assessment identity-domain service error at request %d", result.Requests)
		}
		features, err := DecodeAssessmentPage(raw)
		if err != nil {
			return fmt.Errorf("decode assessment identity domain at request %d: %w", result.Requests, err)
		}
		flag := gjson.GetBytes(raw, "exceededTransferLimit")
		if flag.Exists() && flag.Raw != "true" && flag.Raw != "false" {
			return fmt.Errorf("invalid assessment identity-domain transfer flag at request %d", result.Requests)
		}
		if len(features) > 0 {
			return AssessmentRowError(features[0], errors.New("assessment source contains a missing or negative OBJECTID"))
		}
		if flag.Bool() {
			return fmt.Errorf("assessment identity domain incomplete at request %d", result.Requests)
		}
		return nil
	}
	initial, err := statistics()
	if err != nil {
		return result, err
	}
	if err := checkIdentityDomain(); err != nil {
		return result, err
	}
	var observedMin, observedMax int64
	var scan func(int64, int64, int64, int, bool) error
	scan = func(lo, hi, expected int64, retries int, fromSplit bool) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		// Empty split halves cannot reduce receipt count below migration 78's 7-receipt minimum.
		if fromSplit && retries == 0 && expected == 0 {
			return nil
		}
		if expected > 2000 {
			if lo == hi {
				return fmt.Errorf("indivisible assessment range OBJECTID=%d count=%d", lo, expected)
			}
			mid := lo + (hi-lo)/2
			left, err := count(lo, mid)
			if err != nil {
				return err
			}
			right, err := count(mid+1, hi)
			if err != nil {
				return err
			}
			if left+right != expected {
				result.Uncertain = true
			}
			if err := scan(lo, mid, left, 0, true); err != nil {
				return err
			}
			return scan(mid+1, hi, right, 0, true)
		}
		where := AssessmentWhere(lo, hi)
		raw, err := next(assessmentPageQuery(where))
		if err != nil {
			return err
		}
		features, err := DecodeAssessmentPage(raw)
		if err != nil {
			return fmt.Errorf("decode assessment page %d–%d request=%d: %w", lo, hi, result.Requests, err)
		}
		outer, err := uniqueAssessmentObject(raw)
		if err != nil {
			return fmt.Errorf("assessment page %d–%d request=%d: %w", lo, hi, result.Requests, err)
		}
		if _, bad := outer["error"]; bad {
			return fmt.Errorf("assessment service error in range %d–%d request=%d", lo, hi, result.Requests)
		}
		flag := gjson.GetBytes(raw, "exceededTransferLimit")
		if flag.Exists() && flag.Raw != "true" && flag.Raw != "false" {
			return fmt.Errorf("invalid assessment transfer flag at request %d", result.Requests)
		}
		var pageMin, pageMax int64
		for i, feature := range features {
			envelope, e := uniqueAssessmentObject(feature)
			if e != nil {
				return AssessmentRowError(feature, fmt.Errorf("decode assessment feature: %w", e))
			}
			if _, e = uniqueAssessmentObject(envelope["attributes"]); e != nil {
				return AssessmentRowError(feature, fmt.Errorf("decode assessment attributes: %w", e))
			}
			oid, e := AssessmentObjectID(feature)
			if e != nil {
				return fmt.Errorf("assessment range %d–%d row %d: %w", lo, hi, i+1, AssessmentRowError(feature, e))
			}
			if oid < lo || oid > hi {
				return AssessmentRowError(feature, fmt.Errorf("OBJECTID %d outside range %d–%d", oid, lo, hi))
			}
			if i == 0 || oid < pageMin {
				pageMin = oid
			}
			if i == 0 || oid > pageMax {
				pageMax = oid
			}
		}
		after, err := count(lo, hi)
		if err != nil {
			return err
		}
		if after != expected {
			result.Uncertain = true
		}
		if flag.Bool() || int64(len(features)) != expected || after != expected {
			if int64(len(features)) > expected || !flag.Bool() && int64(len(features)) != expected {
				result.Uncertain = true
			}
			if lo != hi {
				mid := lo + (hi-lo)/2
				left, err := count(lo, mid)
				if err != nil {
					return err
				}
				right, err := count(mid+1, hi)
				if err != nil {
					return err
				}
				if left+right != after {
					result.Uncertain = true
				}
				if err := scan(lo, mid, left, 0, true); err != nil {
					return err
				}
				return scan(mid+1, hi, right, 0, true)
			}
			if flag.Bool() || retries >= 2 {
				return fmt.Errorf("indivisible assessment range %d incomplete: page=%d count=%d transfer_limit=%t", lo, len(features), after, flag.Bool())
			}
			return scan(lo, hi, after, retries+1, fromSplit)
		}
		if result.Rows+int64(len(features)) > AssessmentRowLimit {
			return errors.New("assessment observed row limit")
		}
		for i, feature := range features {
			if err := emit(feature); err != nil {
				return fmt.Errorf("process assessment row %d in OBJECTID range %d–%d: %w", i+1, lo, hi, AssessmentRowError(feature, err))
			}
		}
		if len(features) > 0 {
			if result.Rows == 0 || pageMin < observedMin {
				observedMin = pageMin
			}
			if result.Rows == 0 || pageMax > observedMax {
				observedMax = pageMax
			}
		}
		result.Rows += int64(len(features))
		if progress != nil {
			progress(result)
		}
		return nil
	}
	// Bounds are hints only. The tails cover every nonnegative OBJECTID even if
	// rows appear outside the initial statistics before the range is read.
	ranges := [][2]int64{{0, math.MaxInt64}}
	if initial.count > 0 {
		ranges = nil
		if initial.low > 0 {
			ranges = append(ranges, [2]int64{0, initial.low - 1})
		}
		ranges = append(ranges, [2]int64{initial.low, initial.high})
		if initial.high < math.MaxInt64 {
			ranges = append(ranges, [2]int64{initial.high + 1, math.MaxInt64})
		}
	}
	for _, r := range ranges {
		n, err := count(r[0], r[1])
		if err != nil {
			return result, err
		}
		if err := scan(r[0], r[1], n, 0, false); err != nil {
			return result, err
		}
	}
	if err := checkIdentityDomain(); err != nil {
		return result, err
	}
	final, err := statistics()
	if err != nil {
		return result, err
	}
	if !sameAssessmentBounds(initial, final) || result.Rows != initial.count || result.Rows != final.count {
		result.Uncertain = true
	}
	if result.Rows > 0 && (observedMin != initial.low || observedMax != initial.high || observedMin != final.low || observedMax != final.high) {
		result.Uncertain = true
	}
	if progress != nil {
		progress(result)
	}
	return result, nil
}
