package vacancy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	unionconnector "github.com/JustinMonty20/landman/internal/connector/union"
	"github.com/JustinMonty20/landman/internal/ingest"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const automaticValidationVersion = 2

func validateSources(ctx context.Context, pool *pgxpool.Pool) error {
	return errors.Join(
		validateSource(ctx, pool, "union_structures_171"),
		validateSource(ctx, pool, "union_assessed_value_0"),
	)
}

type validationResult struct {
	source, generation, capture, hash string
	refusal                           string
}

func validateSource(ctx context.Context, pool *pgxpool.Pool, source string) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return fmt.Errorf("begin %s validation: %w", source, err)
	}
	defer tx.Rollback(ctx)
	if err = lockSourceRevision(ctx, tx); err != nil {
		return fmt.Errorf("lock %s validation: %w", source, err)
	}
	result := validationResult{source: source}
	if err = result.validate(ctx, tx); err != nil {
		return fmt.Errorf("validate %s capture: %w", source, err)
	}
	if result.refusal != "" {
		if err = result.recordRefusal(ctx, tx); err != nil {
			return fmt.Errorf("store %s validation refusal: %w", source, err)
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit %s validation: %w", source, err)
	}
	return nil
}

func (r *validationResult) validate(ctx context.Context, tx pgx.Tx) error {
	var validIntegrity bool
	var count int
	var manifest []byte
	err := tx.QueryRow(ctx, `SELECT g.id::text,g.capture_id::text,g.normalized_sha256,g.observed_count,c.manifest,
 coalesce(g.normalizer_version='vacancy-rows-v1' AND g.observed_count>0
 AND g.normalized_sha256 ~ '^[0-9a-f]{64}$' AND c.published_at IS NOT NULL
 AND digest(c.manifest,'sha256')=c.manifest_sha256 AND g.parser_manifest_sha256=c.manifest_sha256
 AND NOT g.temporal_uncertain AND (g.source_name='union_structures_171' OR g.parser_admission_verified),false)
 FROM vacancy_latest_observations h JOIN vacancy_live_generations g ON g.capture_id=h.capture_id AND g.source_name=h.source_name
 JOIN ingest_captures c ON c.id=g.capture_id AND c.source_name=g.source_name
 WHERE h.source_name=$1`, r.source).Scan(&r.generation, &r.capture, &r.hash, &count, &manifest, &validIntegrity)
	if errors.Is(err, pgx.ErrNoRows) {
		r.refusal = "no current normalized capture"
		return nil
	}
	if err != nil {
		return fmt.Errorf("read current capture integrity: %w", err)
	}
	if !validIntegrity {
		r.refusal = "incomplete capture, parser integrity proof, or unbounded temporal uncertainty"
		return nil
	}
	sourceURL := captureSourceURL(manifest, r.source, count)
	if sourceURL == "" {
		r.refusal = "invalid capture manifest or incomplete HTTP receipts"
		return nil
	}
	var changedProof, existing, current bool
	err = tx.QueryRow(ctx, `SELECT
 EXISTS(SELECT 1 FROM vacancy_validation_result WHERE generation_id=$1::uuid AND accepted AND normalized_sha256<>$2),
 EXISTS(SELECT 1 FROM vacancy_live_validation WHERE generation_id=$1::uuid),
 EXISTS(SELECT 1 FROM vacancy_current_validation WHERE generation_id=$1::uuid AND normalized_sha256=$2)`, r.generation, r.hash).Scan(&changedProof, &existing, &current)
	if err != nil {
		return fmt.Errorf("read capture validation history: %w", err)
	}
	if changedProof {
		r.refusal = "replay changed previously validated normalized proof; fresh capture required"
		return nil
	}
	if current {
		return nil
	}
	var normalizedCount int
	if r.source == "union_structures_171" {
		err = tx.QueryRow(ctx, `SELECT count(*) FROM vacancy_live_structures WHERE generation_id=$1::uuid`, r.generation).Scan(&normalizedCount)
	} else {
		err = tx.QueryRow(ctx, `SELECT count(*) FROM vacancy_live_assessments WHERE generation_id=$1::uuid`, r.generation).Scan(&normalizedCount)
	}
	if err != nil {
		return fmt.Errorf("count normalized capture rows: %w", err)
	}
	if normalizedCount != count {
		r.refusal = fmt.Sprintf("normalized rows %d do not match retained capture count %d", normalizedCount, count)
		return nil
	}
	var reportedAVYear *int
	var statusEvidence *string
	statuses := []string{}
	if r.source == "union_structures_171" {
		note := "Only the observed existing status supplies current footprint evidence; other statuses remain uncertain"
		statusEvidence = &note
		statuses = append(statuses, unionconnector.StructureStatusExisting)
	} else {
		year, err := latestReportedAVYear(ctx, tx, r.generation)
		if err != nil {
			return err
		}
		if year == 0 {
			r.refusal = "no usable reported AV year in current retained generation"
			return nil
		}
		reportedAVYear = &year
	}

	// A source validation refusal can be audited without committing any deletion of
	// the obsolete admission or losing the other source's validation.
	admission, err := tx.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin capture admission: %w", err)
	}
	if existing {
		if _, err = admission.Exec(ctx, `DELETE FROM vacancy_assessments WHERE structure_generation=$1::uuid OR assessment_generation=$1::uuid`, r.generation); err != nil {
			return fmt.Errorf("withdraw dependent assessments: %w", err)
		}
		if _, err = admission.Exec(ctx, `DELETE FROM vacancy_live_validation WHERE generation_id=$1::uuid`, r.generation); err != nil {
			return fmt.Errorf("withdraw obsolete admission: %w", err)
		}
	}
	_, err = admission.Exec(ctx, `INSERT INTO vacancy_live_validation
 (generation_id,capture_id,source_name,normalized_sha256,source_url,terms_evidence,coverage_evidence,count_evidence,snapshot_evidence,status_evidence,current_statuses,selected_reported_av_year)
 VALUES($1::uuid,$2::uuid,$3,$4,$5,'Terms not established by capture',
 'Capture reconciles exposed layer rows, not coverage of all properties or structures',$6,
 'Retained capture is an observation, not proof of a dated source snapshot',$7,$8,$9)`,
		r.generation, r.capture, r.source, r.hash, sourceURL, fmt.Sprintf("normalized and retained capture row count: %d", count), statusEvidence, statuses, reportedAVYear)
	if err == nil {
		_, err = admission.Exec(ctx, `SET CONSTRAINTS vacancy_validate_reported_av_year_trigger IMMEDIATE`)
	}
	if err != nil {
		if reason := captureValidationRefusal(err); reason != "" {
			r.refusal = reason
			if err = admission.Rollback(ctx); err == nil {
				return nil
			}
			return fmt.Errorf("roll back refused capture admission: %w", err)
		}
		return fmt.Errorf("admit capture validation: %w", err)
	}
	_, err = admission.Exec(ctx, `INSERT INTO vacancy_validation_result(source_name,generation_id,capture_id,normalized_sha256,policy_version,accepted,reason,proof)
 VALUES($1,$2::uuid,$3::uuid,$4,$5,true,'accepted',jsonb_strip_nulls(jsonb_build_object('observed_count',$6::int,'contract_version',1,'selected_reported_av_year',$7::int)))`,
		r.source, r.generation, r.capture, r.hash, automaticValidationVersion, count, reportedAVYear)
	if err != nil {
		return fmt.Errorf("store capture acceptance: %w", err)
	}
	if err = admission.Commit(ctx); err != nil {
		return fmt.Errorf("finish capture admission: %w", err)
	}
	return nil
}

func captureValidationRefusal(err error) string {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "P0001" {
		return ""
	}
	switch pgErr.Message {
	case "vacancy admission requires current capture protocol and complete live HTTP receipts",
		"vacancy validation must bind an unchanged live generation",
		"vacancy validation requires latest accepted capture",
		"vacancy validation requires published complete live HTTP receipts",
		"assessment admission requires parser proof bound to the exact retained capture",
		"selected reported AV year must be the newest usable AV year in the retained generation",
		"future assessment year cannot be admitted":
		return pgErr.Message
	default:
		return ""
	}
}

func captureSourceURL(raw []byte, source string, count int) string {
	var manifest ingest.Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil || manifest.Source != source || manifest.Kind != "full_scan" || manifest.Count != count || len(manifest.Receipts) == 0 {
		return ""
	}
	base := unionconnector.VacancySourceQueryURL(source)
	if base == "" {
		return ""
	}
	for _, receipt := range manifest.Receipts {
		requestBase, _, _ := strings.Cut(receipt.Request, "?")
		if requestBase != base || receipt.HTTPStatus != 200 || !receipt.ResponseComplete {
			return ""
		}
	}
	return base
}

func latestReportedAVYear(ctx context.Context, tx pgx.Tx, generation string) (int, error) {
	rows, err := tx.Query(ctx, `SELECT DISTINCT parcel_year,assess_category
FROM vacancy_live_assessments WHERE generation_id=$1::uuid AND assess_category=$2`, generation, unionconnector.AssessmentCategoryAppraisal)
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
	year, _ := unionconnector.LatestReportedAppraisalYear(reported)
	return year, nil
}

func (r validationResult) recordRefusal(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `INSERT INTO vacancy_validation_result(source_name,generation_id,capture_id,normalized_sha256,policy_version,accepted,reason)
 SELECT $1,NULLIF($2,'')::uuid,NULLIF($3,'')::uuid,NULLIF($4,''),$5,false,$6
 WHERE NOT coalesce((SELECT NOT accepted AND policy_version=$5 AND reason=$6
   AND generation_id IS NOT DISTINCT FROM NULLIF($2,'')::uuid
   AND capture_id IS NOT DISTINCT FROM NULLIF($3,'')::uuid
   AND normalized_sha256 IS NOT DISTINCT FROM NULLIF($4,'')
  FROM vacancy_validation_result WHERE source_name=$1
  ORDER BY id DESC LIMIT 1),false)`, r.source, r.generation, r.capture, r.hash, automaticValidationVersion, r.refusal)
	return err
}
