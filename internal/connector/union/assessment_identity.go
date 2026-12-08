package union

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// DecodeAssessmentPage rejects ambiguous feature arrays before capture or replay selects rows.
func DecodeAssessmentPage(body []byte) ([]json.RawMessage, error) {
	d := json.NewDecoder(bytes.NewReader(body))
	start, err := d.Token()
	if err != nil || start != json.Delim('{') {
		return nil, errors.New("invalid assessment page")
	}
	var features []json.RawMessage
	seen := false
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return nil, err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return nil, err
		}
		if key == "features" {
			if seen {
				return nil, errors.New("duplicate assessment features")
			}
			seen = true
			if err := json.Unmarshal(value, &features); err != nil || features == nil {
				return nil, errors.New("invalid assessment features")
			}
		}
	}
	if _, err := d.Token(); err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF || !seen {
		return nil, errors.New("invalid assessment page ending or missing features")
	}
	return features, nil
}

// AssessmentRowError adds bounded record identifiers without logging the source row.
// Missing, ambiguous, or unsafe identifiers are reported as unavailable.
func AssessmentRowError(feature []byte, cause error) error {
	if cause == nil {
		return nil
	}
	objectID := "unavailable"
	if id, err := AssessmentObjectID(feature); err == nil {
		objectID = strconv.FormatInt(id, 10)
	}
	parcel := "unavailable"
	attrs := assessmentDiagnosticMember(feature, "attributes", true)
	raw := assessmentDiagnosticMember(attrs, "parcel_number", false)
	var value string
	if json.Unmarshal(raw, &value) == nil {
		if len(value) > 0 && len(value) <= 64 && strings.IndexFunc(value, func(r rune) bool {
			return !(r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r == '-' || r == '_' || r == '.' || r == '/')
		}) == -1 {
			parcel = value
		}
	} else if id, err := strconv.ParseInt(string(raw), 10, 64); err == nil && id >= 0 && string(raw) == strconv.FormatInt(id, 10) {
		parcel = strconv.FormatInt(id, 10)
	}
	return fmt.Errorf("assessment row OBJECTID=%s parcel_number=%q: %w", objectID, parcel, cause)
}

func assessmentDiagnosticMember(raw []byte, name string, foldCase bool) json.RawMessage {
	if !json.Valid(raw) {
		return nil
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	start, err := d.Token()
	if err != nil || start != json.Delim('{') {
		return nil
	}
	var member json.RawMessage
	seen := false
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return nil
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return nil
		}
		if strings.EqualFold(key.(string), name) {
			if seen {
				return nil
			}
			seen = true
			if foldCase || key == name {
				member = value
			}
		}
	}
	return member
}

// AssessmentObjectID reads the same decoded identity that publication uses, rejecting
// ambiguous attribute envelopes and identity members before range membership checks.
func AssessmentObjectID(feature []byte) (int64, error) {
	d := json.NewDecoder(bytes.NewReader(feature))
	start, err := d.Token()
	if err != nil || start != json.Delim('{') {
		return 0, errors.New("invalid assessment feature")
	}
	var attrs json.RawMessage
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return 0, err
		}
		var value json.RawMessage
		if err = d.Decode(&value); err != nil {
			return 0, err
		}
		if strings.EqualFold(key.(string), "attributes") {
			if attrs != nil {
				return 0, errors.New("duplicate assessment attributes")
			}
			attrs = value
		}
	}
	if _, err = d.Token(); err != nil || len(attrs) == 0 {
		return 0, errors.New("missing assessment attributes")
	}
	a := json.NewDecoder(bytes.NewReader(attrs))
	start, err = a.Token()
	if err != nil || start != json.Delim('{') {
		return 0, errors.New("invalid assessment attributes")
	}
	var raw json.RawMessage
	for a.More() {
		key, err := a.Token()
		if err != nil {
			return 0, err
		}
		var value json.RawMessage
		if err = a.Decode(&value); err != nil {
			return 0, err
		}
		if key == "OBJECTID" {
			if raw != nil {
				return 0, errors.New("duplicate assessment OBJECTID")
			}
			raw = value
		}
	}
	if _, err = a.Token(); err != nil || len(raw) == 0 {
		return 0, errors.New("missing assessment OBJECTID")
	}
	id, err := strconv.ParseInt(string(raw), 10, 64)
	if err != nil || id < 0 || string(raw) != strconv.FormatInt(id, 10) {
		return 0, errors.New("invalid assessment OBJECTID")
	}
	return id, nil
}
