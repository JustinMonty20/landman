package vacancy

import (
	"context"
	"errors"
	"fmt"
	"time"

	unionconnector "github.com/JustinMonty20/landman/internal/connector/union"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const machinePolicyVersion = 1

type validationResult struct {
	source, generation, capture, hash string
	policyID                          int64
	policyVersion                     int
	reportedAVYear                    *int
}

func checkSource(ctx context.Context, pool *pgxpool.Pool, policy sourcePolicy) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return fmt.Errorf("begin %s validation: %w", policy.Source, err)
	}
	defer tx.Rollback(ctx)
	result, err := validateAndAdmit(ctx, tx, policy.Source)
	if err != nil {
		_ = tx.Rollback(ctx)
		if auditErr := recordValidationFailure(ctx, pool, result, err); auditErr != nil {
			return errors.Join(err, fmt.Errorf("store %s refusal: %w", policy.Source, auditErr))
		}
		return err
	}
	if result.policyVersion != policy.Version {
		return fmt.Errorf("%s: policy changed during validation", policy.Source)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit %s validation: %w", policy.Source, err)
	}
	return nil
}

// validateAndAdmit checks retained capture evidence against the source policy.
// It can replace an obsolete validation, remove dependent tiers and record acceptance
// in the source transaction.
func validateAndAdmit(ctx context.Context, tx pgx.Tx, source string) (validationResult, error) {
	r := validationResult{source: source}
	var retrieved, from, until time.Time
	var sourceURL, terms, coverage, snapshot, status string
	var statuses []string
	var count int
	err := tx.QueryRow(ctx, `SELECT g.id::text,g.capture_id::text,g.normalized_sha256,g.retrieved_at,g.observed_count,
 p.id,p.version,p.valid_from,p.valid_until,p.source_url,p.terms_evidence||' ['||p.terms_reference||']',
 p.coverage_evidence||' ['||p.coverage_reference||']',p.snapshot_evidence||' ['||p.snapshot_reference||']',
 coalesce(p.status_evidence,''),p.current_statuses
 FROM vacancy_latest_observations h JOIN vacancy_live_generations g ON g.capture_id=h.capture_id AND g.source_name=h.source_name
 JOIN LATERAL (SELECT * FROM vacancy_source_policy WHERE source_name=h.source_name ORDER BY version DESC LIMIT 1) p ON true
 WHERE h.source_name=$1`, source).Scan(&r.generation, &r.capture, &r.hash, &retrieved, &count, &r.policyID, &r.policyVersion, &from, &until, &sourceURL, &terms, &coverage, &snapshot, &status, &statuses)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, fmt.Errorf("%s: no current normalized capture", source)
	}
	if err != nil {
		return r, fmt.Errorf("%s: source policy missing or invalid: %w", source, err)
	}
	if retrieved.Before(from) || !retrieved.Before(until) || !time.Now().Before(until) {
		return r, fmt.Errorf("%s: source policy does not cover capture time", source)
	}
	var admitted bool
	var policyDate time.Time
	err = tx.QueryRow(ctx, `SELECT p.source_as_of,g.normalizer_version='vacancy-rows-v1' AND g.observed_count>0
 AND g.normalized_sha256 ~ '^[0-9a-f]{64}$'
 AND c.published_at IS NOT NULL AND digest(c.manifest,'sha256')=c.manifest_sha256
 AND g.parser_manifest_sha256 IS NOT DISTINCT FROM c.manifest_sha256
 AND (g.source_name<>'union_assessed_value_0' OR (g.parser_admission_verified AND NOT g.temporal_uncertain))
 FROM vacancy_live_generations g JOIN ingest_captures c ON c.id=g.capture_id
 JOIN vacancy_source_policy p ON p.id=$2 WHERE g.id=$1::uuid`, r.generation, r.policyID).Scan(&policyDate, &admitted)
	if err != nil {
		return r, fmt.Errorf("%s: capture integrity: %w", source, err)
	}
	if !admitted {
		return r, fmt.Errorf("%s: incomplete capture, parser integrity proof, or unbounded temporal uncertainty", source)
	}
	var changedProof bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM vacancy_validation_result WHERE generation_id=$1::uuid AND accepted AND normalized_sha256<>$2)`, r.generation, r.hash).Scan(&changedProof); err != nil {
		return r, err
	}
	if changedProof {
		return r, fmt.Errorf("%s: replay changed previously validated normalized proof; fresh capture required", source)
	}
	if policyDate.After(retrieved) {
		return r, fmt.Errorf("%s: declared source date is after capture", source)
	}
	var existing, current bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM vacancy_live_validation WHERE generation_id=$1::uuid),
 EXISTS(SELECT 1 FROM vacancy_current_validation WHERE generation_id=$1::uuid AND normalized_sha256=$2)`, r.generation, r.hash).Scan(&existing, &current)
	if err != nil || current {
		return r, err
	}
	var normalizedCount int
	if source == "union_structures_171" {
		err = tx.QueryRow(ctx, `SELECT count(*) FROM vacancy_live_structures WHERE generation_id=$1::uuid`, r.generation).Scan(&normalizedCount)
	} else {
		err = tx.QueryRow(ctx, `SELECT count(*) FROM vacancy_live_assessments WHERE generation_id=$1::uuid`, r.generation).Scan(&normalizedCount)
	}
	if err != nil {
		return r, err
	}
	if normalizedCount != count {
		return r, fmt.Errorf("%s: normalized rows %d do not match retained capture count %d", source, normalizedCount, count)
	}
	if source == "union_structures_171" {
		var unknown int
		err = tx.QueryRow(ctx, `SELECT count(*) FROM vacancy_live_structures s
  JOIN vacancy_source_policy p ON p.id=$2 WHERE s.generation_id=$1::uuid
  AND (s.status IS NULL OR NOT (s.status=ANY(p.current_statuses) OR s.status=ANY(p.other_statuses)))`, r.generation, r.policyID).Scan(&unknown)
		if err != nil {
			return r, err
		}
		if unknown > 0 {
			return r, fmt.Errorf("%s: %d unmapped or missing status meanings in capture", source, unknown)
		}
	} else {
		year, err := latestReportedAVYear(ctx, tx, r.generation)
		if err != nil {
			return r, err
		}
		if year == 0 {
			return r, fmt.Errorf("%s: no usable reported AV year in current retained generation", source)
		}
		r.reportedAVYear = &year
	}
	if existing {
		if _, err = tx.Exec(ctx, `DELETE FROM vacancy_assessments WHERE structure_generation=$1::uuid OR assessment_generation=$1::uuid`, r.generation); err != nil {
			return r, err
		}
		if _, err = tx.Exec(ctx, `DELETE FROM vacancy_live_validation WHERE generation_id=$1::uuid`, r.generation); err != nil {
			return r, err
		}
	}
	err = tx.QueryRow(ctx, `INSERT INTO vacancy_live_validation
 (generation_id,capture_id,source_name,normalized_sha256,source_url,terms_evidence,coverage_evidence,count_evidence,snapshot_evidence,source_as_of,status_evidence,current_statuses,selected_reported_av_year,machine_policy_id)
 SELECT g.id,g.capture_id,g.source_name,g.normalized_sha256,$2,$3,$4,$5,$6,p.source_as_of,
 CASE WHEN g.source_name='union_structures_171' THEN $7 ELSE NULL END,$8,$9,p.id
 FROM vacancy_live_generations g JOIN vacancy_source_policy p ON p.id=$10 WHERE g.id=$1::uuid
 RETURNING generation_id::text`, r.generation, sourceURL, terms, coverage, fmt.Sprintf("normalized rows and retained complete capture: %d", count), snapshot, status, statuses, r.reportedAVYear, r.policyID).Scan(&r.generation)
	if err != nil {
		return r, fmt.Errorf("%s: capture receipt admission: %w", source, err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO vacancy_validation_result(source_name,generation_id,capture_id,normalized_sha256,policy_id,policy_version,accepted,reason,proof)
 VALUES($1,$2::uuid,$3::uuid,$4,$5,$6,true,'accepted',jsonb_strip_nulls(jsonb_build_object('observed_count',$7::int,'contract_version',$8::int,'selected_reported_av_year',$9::int)))`, source, r.generation, r.capture, r.hash, r.policyID, r.policyVersion, count, machinePolicyVersion, r.reportedAVYear)
	return r, err
}

func latestReportedAVYear(ctx context.Context, tx pgx.Tx, generation string) (int, error) {
	rows, err := tx.Query(ctx, `SELECT DISTINCT parcel_year,assess_category
FROM vacancy_live_assessments WHERE generation_id=$1::uuid AND assess_category='AV'`, generation)
	if err != nil {
		return 0, fmt.Errorf("select reported assessment years: %w", err)
	}
	defer rows.Close()
	var reported []unionconnector.ReportedAssessmentYear
	for rows.Next() {
		var row unionconnector.ReportedAssessmentYear
		if err = rows.Scan(&row.Year, &row.Category); err != nil {
			return 0, fmt.Errorf("scan reported assessment year: %w", err)
		}
		reported = append(reported, row)
	}
	if err = rows.Err(); err != nil {
		return 0, fmt.Errorf("read reported assessment years: %w", err)
	}
	year, ok := unionconnector.LatestReportedAppraisalYear(reported)
	if !ok {
		return 0, nil
	}
	return year, nil
}

func recordValidationFailure(ctx context.Context, pool *pgxpool.Pool, r validationResult, cause error) error {
	_, err := pool.Exec(ctx, `INSERT INTO vacancy_validation_result(source_name,generation_id,capture_id,normalized_sha256,policy_id,policy_version,accepted,reason)
 VALUES($1,NULLIF($2,'')::uuid,NULLIF($3,'')::uuid,$4,NULLIF($5,0),NULLIF($6,0),false,$7)`, r.source, r.generation, r.capture, r.hash, r.policyID, r.policyVersion, cause.Error())
	return err
}
