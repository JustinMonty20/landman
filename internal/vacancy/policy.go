package vacancy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type sourcePolicy struct {
	Source      string   `json:"source"`
	Version     int      `json:"version"`
	URL         string   `json:"source_url"`
	AsOf        string   `json:"source_as_of"`
	From        string   `json:"valid_from"`
	Until       string   `json:"valid_until"`
	Coverage    string   `json:"coverage_evidence"`
	CoverageURL string   `json:"coverage_reference"`
	Terms       string   `json:"terms_evidence"`
	TermsURL    string   `json:"terms_reference"`
	Snapshot    string   `json:"snapshot_evidence"`
	SnapshotURL string   `json:"snapshot_reference"`
	Status      string   `json:"status_evidence"`
	Current     []string `json:"current_statuses"`
	Other       []string `json:"other_statuses"`
	// LegacyYear keeps existing policy files readable. Screening ignores it.
	LegacyYear *int `json:"effective_av_year"`
}

func policyURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil
}

func loadPolicies() ([]sourcePolicy, error) {
	path := os.Getenv("VACANCY_SOURCE_POLICY_PATH")
	if path == "" {
		return nil, errors.New("VACANCY_SOURCE_POLICY_PATH is required for automatic vacancy validation")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("vacancy source policy: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var policies []sourcePolicy
	if err = decoder.Decode(&policies); err != nil {
		return nil, fmt.Errorf("vacancy source policy JSON: %w", err)
	}
	var trailing any
	if err = decoder.Decode(&trailing); err != io.EOF {
		return nil, fmt.Errorf("vacancy source policy has trailing JSON: %v", err)
	}
	if len(policies) != 2 {
		return nil, errors.New("vacancy source policy must contain both independent sources")
	}
	seen := map[string]bool{}
	for _, p := range policies {
		if seen[p.Source] || p.Source != "union_structures_171" && p.Source != "union_assessed_value_0" {
			return nil, fmt.Errorf("vacancy source policy duplicate or unknown source %q", p.Source)
		}
		seen[p.Source] = true
		asOf, e1 := time.Parse("2006-01-02", p.AsOf)
		from, e2 := time.Parse(time.RFC3339, p.From)
		until, e3 := time.Parse(time.RFC3339, p.Until)
		if e1 != nil || e2 != nil || e3 != nil || p.Version < 1 || !from.Before(until) || asOf.After(from) ||
			!policyURL(p.URL) || strings.ContainsAny(p.URL, "?#") || !policyURL(p.CoverageURL) || !policyURL(p.TermsURL) || !policyURL(p.SnapshotURL) ||
			strings.TrimSpace(p.Coverage) == "" || strings.TrimSpace(p.Terms) == "" || strings.TrimSpace(p.Snapshot) == "" {
			return nil, fmt.Errorf("%s: incomplete dated source-policy evidence", p.Source)
		}
		if p.Source == "union_structures_171" && (p.LegacyYear != nil || strings.TrimSpace(p.Status) == "" || len(p.Current) == 0) ||
			p.Source == "union_assessed_value_0" && (p.LegacyYear != nil && (*p.LegacyYear < 1900 || *p.LegacyYear > asOf.Year()) || p.Status != "" || len(p.Current) != 0 || len(p.Other) != 0) {
			return nil, fmt.Errorf("%s: source status or legacy appraisal-year metadata invalid", p.Source)
		}
		statuses := map[string]bool{}
		for _, s := range append(append([]string{}, p.Current...), p.Other...) {
			if strings.TrimSpace(s) == "" || statuses[s] {
				return nil, fmt.Errorf("%s: missing or overlapping status meaning", p.Source)
			}
			statuses[s] = true
		}
	}
	return policies, nil
}

func applyPolicies(ctx context.Context, tx pgx.Tx, policies []sourcePolicy) error {
	for _, p := range policies {
		if p.Current == nil {
			p.Current = []string{}
		}
		if p.Other == nil {
			p.Other = []string{}
		}
		var id int64
		err := tx.QueryRow(ctx, `INSERT INTO vacancy_source_policy(source_name,version,source_url,source_as_of,valid_from,valid_until,
  coverage_evidence,coverage_reference,terms_evidence,terms_reference,snapshot_evidence,snapshot_reference,status_evidence,current_statuses,other_statuses,effective_av_year)
  VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,NULLIF($13,''),$14,$15,$16)
  ON CONFLICT(source_name,version) DO NOTHING RETURNING id`, p.Source, p.Version, p.URL, p.AsOf, p.From, p.Until, p.Coverage, p.CoverageURL, p.Terms, p.TermsURL, p.Snapshot, p.SnapshotURL, p.Status, p.Current, p.Other, p.LegacyYear).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			err = tx.QueryRow(ctx, `SELECT id FROM vacancy_source_policy WHERE source_name=$1 AND version=$2
   AND source_url=$3 AND source_as_of=$4::date AND valid_from=$5::timestamptz AND valid_until=$6::timestamptz
   AND coverage_evidence=$7 AND coverage_reference=$8 AND terms_evidence=$9 AND terms_reference=$10
   AND snapshot_evidence=$11 AND snapshot_reference=$12 AND status_evidence IS NOT DISTINCT FROM NULLIF($13::text,'')
   AND current_statuses=$14 AND other_statuses=$15 AND effective_av_year IS NOT DISTINCT FROM $16`, p.Source, p.Version, p.URL, p.AsOf, p.From, p.Until, p.Coverage, p.CoverageURL, p.Terms, p.TermsURL, p.Snapshot, p.SnapshotURL, p.Status, p.Current, p.Other, p.LegacyYear).Scan(&id)
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%s: changed same-version source policy refused", p.Source)
			}
		}
		if err != nil {
			return fmt.Errorf("%s: source policy import: %w", p.Source, err)
		}
		var newest int
		if err = tx.QueryRow(ctx, `SELECT max(version) FROM vacancy_source_policy WHERE source_name=$1`, p.Source).Scan(&newest); err != nil {
			return err
		}
		if newest != p.Version {
			return fmt.Errorf("%s: obsolete source policy version", p.Source)
		}
	}
	return nil
}
