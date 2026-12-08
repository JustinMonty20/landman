package union

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"strconv"
	"strings"
)

// AssessmentStatisticsRevision identifies captures planned from observed ID bounds and combined branch statistics.
const AssessmentStatisticsRevision = "assessment-statistics-v2"

type assessmentStatistics struct{ count, low, high, parent, left, right int64 }

type statisticDefinition struct {
	Field string `json:"onStatisticField"`
	Name  string `json:"outStatisticFieldName"`
	Type  string `json:"statisticType"`
}

func assessmentStatisticsQuery(r *assessmentRange) url.Values {
	defs := []statisticDefinition{{"OBJECTID", "row_count", "count"}, {"OBJECTID", "min_objectid", "min"}, {"OBJECTID", "max_objectid", "max"}}
	if r != nil {
		mid := r.low + (r.high-r.low)/2
		for _, part := range []struct {
			name      string
			low, high int64
		}{{"parent_count", r.low, r.high}, {"left_count", r.low, mid}, {"right_count", mid + 1, r.high}} {
			defs = append(defs, statisticDefinition{"CASE WHEN " + AssessmentWhere(part.low, part.high) + " THEN 1 ELSE 0 END", part.name, "sum"})
		}
	}
	encoded, _ := json.Marshal(defs)
	return url.Values{"f": {"json"}, "where": {"1=1"}, "returnGeometry": {"false"}, "outStatistics": {string(encoded)}}
}

// uniqueAssessmentObject rejects duplicate keys (including JSON-escaped keys) before selecting evidence.
func uniqueAssessmentObject(raw []byte) (map[string]json.RawMessage, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	start, err := d.Token()
	if err != nil || start != json.Delim('{') {
		return nil, errors.New("invalid statistics object")
	}
	values := make(map[string]json.RawMessage)
	seen := make(map[string]bool)
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return nil, err
		}
		key := token.(string)
		folded := strings.ToLower(key)
		if seen[folded] {
			return nil, errors.New("duplicate assessment object key")
		}
		seen[folded] = true
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return nil, err
		}
		values[key] = value
	}
	if _, err := d.Token(); err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, errors.New("invalid statistics object ending")
	}
	return values, nil
}

func decodeAssessmentStatistics(raw []byte, branch bool) (assessmentStatistics, error) {
	var result assessmentStatistics
	outer, err := uniqueAssessmentObject(raw)
	if err != nil {
		return result, err
	}
	if _, ok := outer["error"]; ok {
		return result, errors.New("statistics service error")
	}
	if flag, ok := outer["exceededTransferLimit"]; ok && string(flag) != "false" {
		return result, errors.New("statistics transfer limit")
	}
	var features []json.RawMessage
	if err := json.Unmarshal(outer["features"], &features); err != nil || len(features) != 1 {
		return result, errors.New("statistics require one feature")
	}
	feature, err := uniqueAssessmentObject(features[0])
	if err != nil {
		return result, err
	}
	attrs, err := uniqueAssessmentObject(feature["attributes"])
	if err != nil {
		return result, err
	}
	required := []string{"row_count", "min_objectid", "max_objectid"}
	if branch {
		required = append(required, "parent_count", "left_count", "right_count")
	}
	if len(attrs) != len(required) {
		return result, errors.New("unexpected statistics attributes")
	}
	values := make(map[string]int64)
	for _, key := range required {
		raw, ok := attrs[key]
		if !ok {
			return result, fmt.Errorf("missing statistic %s", key)
		}
		if string(raw) == "null" && (key == "min_objectid" || key == "max_objectid") {
			continue
		}
		n, err := strconv.ParseInt(string(raw), 10, 64)
		if err != nil || n < 0 || string(raw) != strconv.FormatInt(n, 10) {
			return result, fmt.Errorf("invalid statistic %s", key)
		}
		values[key] = n
	}
	result = assessmentStatistics{count: values["row_count"], low: values["min_objectid"], high: values["max_objectid"], parent: values["parent_count"], left: values["left_count"], right: values["right_count"]}
	if result.count > AssessmentRowLimit || result.parent > AssessmentRowLimit || result.left > AssessmentRowLimit || result.right > AssessmentRowLimit {
		return result, errors.New("statistics exceed row limit")
	}
	if result.count == 0 {
		if string(attrs["min_objectid"]) != "null" || string(attrs["max_objectid"]) != "null" {
			return result, errors.New("empty statistics require null bounds")
		}
	} else if string(attrs["min_objectid"]) == "null" || string(attrs["max_objectid"]) == "null" || result.high < result.low || result.count == 1 && result.low != result.high {
		return result, errors.New("invalid statistics bounds")
	}
	return result, nil
}

func sameAssessmentBounds(a, b assessmentStatistics) bool {
	return a.count == b.count && a.low == b.low && a.high == b.high
}

// PlanAssessmentStatistics admits every range before paging, including empty leaves.
func PlanAssessmentStatistics(total int64, request func(url.Values) ([]byte, error)) (AssessmentProgram, error) {
	return planAssessmentStatistics(total, request, nil)
}

func planAssessmentStatistics(total int64, request func(url.Values) ([]byte, error), report func(assessmentPlanningProgress)) (AssessmentProgram, error) {
	if total < 0 || total > AssessmentRowLimit {
		return AssessmentProgram{}, errors.New("assessment count exceeds safe gate")
	}
	receipts := 1
	progress := assessmentPlanningProgress{requests: 1}
	fetch := func(r *assessmentRange) (assessmentStatistics, error) {
		if receipts >= AssessmentRangeLimit {
			return assessmentStatistics{}, fmt.Errorf("assessment partition receipt limit before range %+v: receipts=%d", r, receipts)
		}
		scope := "whole source"
		if r != nil {
			scope = fmt.Sprintf("OBJECTID range %d–%d", r.low, r.high)
		}
		raw, err := request(assessmentStatisticsQuery(r))
		if err != nil {
			return assessmentStatistics{}, fmt.Errorf("read assessment statistics %s at receipt %d: %w", scope, receipts+1, err)
		}
		receipts++
		progress.requests++
		s, err := decodeAssessmentStatistics(raw, r != nil)
		if err != nil {
			return s, fmt.Errorf("decode assessment statistics %s at receipt %d: %w", scope, receipts, err)
		}
		return s, nil
	}
	root, err := fetch(nil)
	if err != nil {
		return AssessmentProgram{}, err
	}
	if root.count != total {
		return AssessmentProgram{}, fmt.Errorf("assessment statistics count drift: global=%d (receipt=1), root=%d (receipt=%d); parcel_number=unavailable (statistics response)", total, root.count, receipts)
	}
	if report != nil {
		report(progress)
	}
	var build func(assessmentRange) (*assessmentNode, error)
	build = func(r assessmentRange) (*assessmentNode, error) {
		node := &assessmentNode{rangeEvidence: r}
		if r.count <= 2000 {
			if r.count > 0 {
				progress.resolvedLeaves++
				progress.resolvedRows += r.count
			}
			if report != nil {
				report(progress)
			}
			return node, nil
		}
		if r.low == r.high {
			return nil, fmt.Errorf("indivisible assessment range exceeds page limit: OBJECTID=%d count=%d receipt=%d; parcel_number=unavailable (statistics response)", r.low, r.count, r.receipt)
		}
		s, err := fetch(&r)
		if err != nil {
			return nil, err
		}
		mid := r.low + (r.high-r.low)/2
		if !sameAssessmentBounds(root, s) {
			return nil, fmt.Errorf("assessment global statistics drift in range %d–%d at receipt %d: root count=%d bounds=%d–%d, observed count=%d bounds=%d–%d", r.low, r.high, receipts, root.count, root.low, root.high, s.count, s.low, s.high)
		}
		if s.parent != r.count || s.left > r.count || s.right > r.count || s.left+s.right != r.count {
			return nil, fmt.Errorf("assessment partition sum mismatch: OBJECTID range %d–%d: expected parent=%d (receipt=%d), observed parent=%d left %d–%d=%d right %d–%d=%d (receipt=%d); parcel_number=unavailable (statistics response)", r.low, r.high, r.count, r.receipt, s.parent, r.low, mid, s.left, mid+1, r.high, s.right, receipts)
		}
		if report != nil {
			report(progress)
		}
		branchReceipt := receipts
		node.left, err = build(assessmentRange{low: r.low, high: mid, count: s.left, receipt: branchReceipt})
		if err != nil {
			return nil, err
		}
		node.right, err = build(assessmentRange{low: mid + 1, high: r.high, count: s.right, receipt: branchReceipt})
		if err != nil {
			return nil, err
		}
		return node, nil
	}
	low, high := root.low, root.high
	if root.count == 0 {
		low, high = 0, math.MaxInt64
	}
	tree, err := build(assessmentRange{low: low, high: high, count: total, receipt: receipts})
	if err != nil {
		return AssessmentProgram{}, err
	}
	pages := progress.resolvedLeaves
	required := receipts + 2*pages + 1
	if required > AssessmentRangeLimit {
		return AssessmentProgram{}, fmt.Errorf("assessment partition receipt limit: need %d, limit %d", required, AssessmentRangeLimit)
	}
	return AssessmentProgram{root: tree, total: total, receipts: required}, nil
}

// ReadAssessmentStatistics reuses the admitted page and post-page count gates, then checks final whole-source bounds.
func ReadAssessmentStatistics(program AssessmentProgram, request func(url.Values) ([]byte, error), emit func([]byte) error, verified func(int64)) error {
	if program.root == nil {
		return errors.New("assessment program not admitted")
	}
	if emit == nil {
		return errors.New("assessment feature callback required")
	}
	root := program.root.rangeEvidence
	initial := assessmentStatistics{count: program.total, low: root.low, high: root.high}
	var observedMin, observedMax int64
	var observedRows int64
	checkedEmit := func(feature []byte) error {
		id, err := AssessmentObjectID(feature)
		if err != nil {
			return AssessmentRowError(feature, err)
		}
		if observedRows == 0 || id < observedMin {
			observedMin = id
		}
		if observedRows == 0 || id > observedMax {
			observedMax = id
		}
		observedRows++
		return emit(feature)
	}
	if program.total == 0 {
		initial.low, initial.high = 0, 0
	}
	leaves := 0
	var countLeaves func(*assessmentNode)
	countLeaves = func(n *assessmentNode) {
		if n.left != nil {
			countLeaves(n.left)
			countLeaves(n.right)
		} else if n.rangeEvidence.count > 0 {
			leaves++
		}
	}
	countLeaves(program.root)
	receipt := program.receipts - 2*leaves - 1
	tracked := func(q url.Values) ([]byte, error) { receipt++; return request(q) }
	count := func(q url.Values) (int64, error) {
		raw, err := tracked(q)
		if err != nil {
			return 0, err
		}
		return strictAssessmentCount(raw)
	}
	// The existing reader issues the final count; translate only that request into a whole-source statistics receipt.
	page := func(q url.Values) ([]byte, error) {
		raw, err := tracked(q)
		if err != nil {
			return nil, err
		}
		outer, err := uniqueAssessmentObject(raw)
		if err != nil {
			return nil, err
		}
		if flag, ok := outer["exceededTransferLimit"]; ok && string(flag) != "false" {
			return nil, errors.New("assessment page transfer limit")
		}
		features, err := DecodeAssessmentPage(raw)
		if err != nil {
			return nil, err
		}
		for i, feature := range features {
			envelope, err := uniqueAssessmentObject(feature)
			if err != nil {
				return nil, AssessmentRowError(feature, fmt.Errorf("assessment page feature %d: %w", i+1, err))
			}
			if _, err := uniqueAssessmentObject(envelope["attributes"]); err != nil {
				return nil, AssessmentRowError(feature, fmt.Errorf("assessment page feature %d attributes: %w", i+1, err))
			}
		}
		return raw, nil
	}
	countWithFinal := func(q url.Values) (int64, error) {
		if q.Get("where") != "1=1" {
			return count(q)
		}
		raw, err := tracked(assessmentStatisticsQuery(nil))
		if err != nil {
			return 0, err
		}
		final, err := decodeAssessmentStatistics(raw, false)
		if err != nil {
			return 0, err
		}
		if !sameAssessmentBounds(initial, final) {
			return 0, fmt.Errorf("assessment final statistics drift: initial count=%d bounds=%d–%d, final count=%d bounds=%d–%d; parcel_number=unavailable (statistics response)", initial.count, initial.low, initial.high, final.count, final.low, final.high)
		}
		return final.count, nil
	}
	if err := ReadAssessmentProgram(program, page, countWithFinal, checkedEmit, verified); err != nil {
		return fmt.Errorf("assessment receipt %d: %w", receipt, err)
	}
	if observedRows != program.total || observedRows > 0 && (observedMin != initial.low || observedMax != initial.high) {
		return fmt.Errorf("assessment observed OBJECTID bounds mismatch after receipt %d: root count=%d bounds=%d–%d, downloaded rows=%d bounds=%d–%d; parcel_number=unavailable (capture-level check)", receipt, program.total, initial.low, initial.high, observedRows, observedMin, observedMax)
	}
	return nil
}

func strictAssessmentCount(raw []byte) (int64, error) {
	values, err := uniqueAssessmentObject(raw)
	if err != nil {
		return 0, err
	}
	if _, ok := values["error"]; ok {
		return 0, errors.New("assessment count service error")
	}
	if flag, ok := values["exceededTransferLimit"]; ok && string(flag) != "false" {
		return 0, errors.New("assessment count transfer limit")
	}
	if len(values) != 1 && !(len(values) == 2 && values["exceededTransferLimit"] != nil) {
		return 0, errors.New("invalid assessment count fields")
	}
	return AssessmentCount(raw)
}

// AssessmentInitialCount rejects ambiguous global receipts before planning or replay.
func AssessmentInitialCount(raw []byte) (int64, error) { return strictAssessmentCount(raw) }
