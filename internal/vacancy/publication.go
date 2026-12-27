package vacancy

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/JustinMonty20/landman/internal/jobs"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const AssessmentJobID = "union.gis.vacancy_assessments"
const publicationBatchSize = 2000

// Publish refreshes vacancy assessments for callers that do not need job counts.
func Publish(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := Run(ctx, pool)
	return err
}

// Run revalidates each source and atomically publishes the tier supported by
// the evidence currently eligible for each parcel.
func Run(ctx context.Context, pool *pgxpool.Pool) (jobs.Result, error) {
	attempt, running := jobs.AttemptID(ctx)
	if running {
		slog.InfoContext(ctx, "validating vacancy sources", "job_id", AssessmentJobID, "attempt_id", attempt)
	}
	if err := validateSources(ctx, pool); err != nil {
		return jobs.Result{}, fmt.Errorf("validate vacancy sources: %w", err)
	}
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return jobs.Result{}, fmt.Errorf("begin vacancy publication: %w", err)
	}
	defer tx.Rollback(ctx)
	if err := lockSourceRevision(ctx, tx); err != nil {
		return jobs.Result{}, fmt.Errorf("lock vacancy source revision: %w", err)
	}
	var topology int64
	if err := tx.QueryRow(ctx, `SELECT revision FROM vacancy_parcel_topology WHERE county_id='union'`).Scan(&topology); err != nil {
		return jobs.Result{}, fmt.Errorf("read vacancy parcel topology revision: %w", err)
	}
	sources, err := loadPublicationSources(ctx, tx)
	if err != nil {
		return jobs.Result{}, err
	}
	if running {
		slog.InfoContext(ctx, "preparing vacancy footprints", "job_id", AssessmentJobID, "attempt_id", attempt,
			"structure_generation", sources.structures, "structure_count", sources.observedStructures,
			"assessment_generation", sources.assessments, "assessment_count", sources.observedAssessments)
	}
	if err := sources.prepareShapes(ctx, tx); err != nil {
		return jobs.Result{}, err
	}
	if running {
		slog.InfoContext(ctx, "prepared vacancy footprints", "job_id", AssessmentJobID, "attempt_id", attempt,
			"structure_generation", sources.structures, "structure_count", sources.observedStructures, "structure_shapes_incomplete", sources.incompleteShapes)
	}
	published := 0
	var after *string
	for {
		last, count, err := publishBatch(ctx, tx, sources, topology, after)
		if err != nil {
			return jobs.Result{}, err
		}
		published += count
		if running && ((count != 0 && published%10000 == 0) || count < publicationBatchSize) {
			slog.InfoContext(ctx, "classified vacancy parcels", "job_id", AssessmentJobID, "attempt_id", attempt, "parcel_count", published)
		}
		if count < publicationBatchSize {
			break
		}
		after = &last
	}
	if err := tx.Commit(ctx); err != nil {
		return jobs.Result{}, fmt.Errorf("commit vacancy publication: %w", err)
	}
	if running {
		slog.InfoContext(ctx, "published vacancy assessments", "job_id", AssessmentJobID, "attempt_id", attempt, "parcel_count", published)
	}
	return jobs.Result{Processed: published}, nil
}

// Match the lock order of parcel and source writers before reading evidence.
func lockSourceRevision(ctx context.Context, tx pgx.Tx) error {
	var revision int64
	if err := tx.QueryRow(ctx, `SELECT revision FROM vacancy_source_revision WHERE county_id='union' FOR UPDATE`).Scan(&revision); err != nil {
		return fmt.Errorf("lock Union source revision: %w", err)
	}
	return nil
}

type publicationSources struct {
	structures, assessments *string
	reportedYear            *int
	currentStatuses         []string
	observedStructures      int
	observedAssessments     int
	incompleteShapes        bool
}

func loadPublicationSources(ctx context.Context, tx pgx.Tx) (publicationSources, error) {
	var sources publicationSources
	rows, err := tx.Query(ctx, `SELECT v.source_name,v.generation_id::text,v.selected_reported_av_year,v.current_statuses,g.observed_count
 FROM vacancy_current_validation v
 JOIN vacancy_live_generations g ON g.id=v.generation_id AND g.source_name=v.source_name
 JOIN vacancy_latest_observations h ON h.source_name=g.source_name AND h.capture_id=g.capture_id
 WHERE v.source_name IN ('union_structures_171','union_assessed_value_0') AND v.capture_contract_version=1
 AND v.normalized_sha256=g.normalized_sha256 AND g.normalizer_version='vacancy-rows-v1'`)
	if err != nil {
		return sources, fmt.Errorf("select current vacancy source generations: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var name, generation string
		var year *int
		var statuses []string
		var observed int
		if err := rows.Scan(&name, &generation, &year, &statuses, &observed); err != nil {
			return sources, fmt.Errorf("scan current vacancy source generation: %w", err)
		}
		switch name {
		case "union_structures_171":
			sources.structures, sources.currentStatuses, sources.observedStructures = &generation, statuses, observed
		case "union_assessed_value_0":
			if year != nil {
				sources.assessments, sources.reportedYear, sources.observedAssessments = &generation, year, observed
			}
		}
	}
	if err := rows.Err(); err != nil {
		return sources, fmt.Errorf("read current vacancy source generations: %w", err)
	}
	return sources, nil
}

func (s *publicationSources) prepareShapes(ctx context.Context, tx pgx.Tx) error {
	if s.structures == nil {
		return nil
	}
	var retained int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM vacancy_live_shapes WHERE generation_id=$1::uuid`, s.structures).Scan(&retained); err != nil {
		return fmt.Errorf("count retained vacancy shapes for generation %s: %w", *s.structures, err)
	}
	if retained == 0 {
		// Missing or malformed outlines remain unknown evidence, not absence.
		tag, err := tx.Exec(ctx, `INSERT INTO vacancy_live_shapes(generation_id,ordinal,shape)
 SELECT generation_id,ordinal,vacancy_arcgis_polygon(geometry->'rings',source_crs)
 FROM vacancy_live_structures WHERE generation_id=$1::uuid`, s.structures)
		if err != nil {
			return fmt.Errorf("prepare vacancy shapes for generation %s: %w", *s.structures, err)
		}
		retained = int(tag.RowsAffected())
	}
	if retained != s.observedStructures {
		return fmt.Errorf("incomplete retained vacancy shapes for generation %s: got %d, expected %d", *s.structures, retained, s.observedStructures)
	}
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM vacancy_live_shapes WHERE generation_id=$1::uuid AND shape IS NULL)`, s.structures).Scan(&s.incompleteShapes); err != nil {
		return fmt.Errorf("check for unusable vacancy shapes for generation %s: %w", *s.structures, err)
	}
	return nil
}

type publicationFacts struct {
	YearBuilt              *int           `json:"year_built"`
	Sqft                   pgtype.Numeric `json:"sqft"`
	StructureType          *string        `json:"structure_type"`
	StructureStyle         *string        `json:"structure_style"`
	BuildingValue          pgtype.Numeric `json:"building_value"`
	ReportedAVYear         *int           `json:"reported_av_year"`
	Footprint              *bool          `json:"overlapping_footprint"`
	UncertainFootprint     bool           `json:"uncertain_footprint"`
	SourceShapeIncomplete  bool           `json:"source_shape_incomplete"`
	ParcelReportsStructure *bool          `json:"parcel_reports_structure"`
	ParcelSignal           Signal         `json:"parcel_signal"`
	AssessmentSignal       Signal         `json:"assessment_signal"`
	StructureSignal        Signal         `json:"structure_signal"`
	ParcelReason           string         `json:"parcel_reason"`
	AssessmentReason       string         `json:"assessment_reason"`
	StructureReason        string         `json:"structure_reason"`
}

func numericValue(n pgtype.Numeric) (*float64, error) {
	v, err := n.Float64Value()
	if err != nil || !v.Valid {
		return nil, err
	}
	return &v.Float64, nil
}

func (f *publicationFacts) decide(s publicationSources, current, identitySafe, zerosConfirmed, assessmentAmbiguous bool) (Result, error) {
	sqft, err := numericValue(f.Sqft)
	if err != nil {
		return Result{}, fmt.Errorf("read parcel square footage: %w", err)
	}
	value, err := numericValue(f.BuildingValue)
	if err != nil {
		return Result{}, fmt.Errorf("read assessed building value: %w", err)
	}
	result := Assess(Evidence{
		Parcel:     ParcelEvidence{YearBuilt: f.YearBuilt, Sqft: sqft, Current: current, IdentitySafe: identitySafe, ZerosConfirmed: zerosConfirmed},
		Assessment: AssessmentEvidence{BuildingValue: value, Available: s.assessments != nil, IdentitySafe: identitySafe, Ambiguous: assessmentAmbiguous},
		Structure:  StructureEvidence{Footprint: f.Footprint, IdentitySafe: identitySafe, Uncertain: f.UncertainFootprint, Incomplete: s.incompleteShapes},
	})
	f.ReportedAVYear, f.SourceShapeIncomplete = s.reportedYear, s.incompleteShapes
	if result.Parcel.Signal != Unused {
		reported := result.Parcel.Signal == Opposes
		f.ParcelReportsStructure = &reported
	}
	f.ParcelSignal, f.ParcelReason = result.Parcel.Signal, result.Parcel.Reason
	f.AssessmentSignal, f.AssessmentReason = result.Assessment.Signal, result.Assessment.Reason
	f.StructureSignal, f.StructureReason = result.Structure.Signal, result.Structure.Reason
	return result, nil
}

func publishBatch(ctx context.Context, tx pgx.Tx, s publicationSources, topology int64, after *string) (string, int, error) {
	rows, err := tx.Query(ctx, parcelEvidenceSQL, s.structures, s.assessments, s.reportedYear, after, publicationBatchSize, s.currentStatuses)
	if err != nil {
		return "", 0, fmt.Errorf("select vacancy parcel evidence batch: %w", err)
	}
	defer rows.Close()
	ids, tiers, generations, reasons := make([]string, 0, publicationBatchSize), make([]string, 0, publicationBatchSize), make([]string, 0, publicationBatchSize), make([]string, 0, publicationBatchSize)
	facts := make([]publicationFacts, 0, publicationBatchSize)
	for rows.Next() {
		var id, generation string
		var current, identitySafe, zerosConfirmed, assessmentAmbiguous bool
		var f publicationFacts
		if err := rows.Scan(&id, &generation, &current, &identitySafe, &zerosConfirmed, &assessmentAmbiguous,
			&f.YearBuilt, &f.Sqft, &f.StructureType, &f.StructureStyle, &f.BuildingValue, &f.Footprint, &f.UncertainFootprint); err != nil {
			return "", 0, fmt.Errorf("scan vacancy parcel evidence for %s: %w", id, err)
		}
		d, err := f.decide(s, current, identitySafe, zerosConfirmed, assessmentAmbiguous)
		if err != nil {
			return "", 0, fmt.Errorf("classify vacancy parcel %s: %w", id, err)
		}
		ids, tiers, generations, reasons = append(ids, id), append(tiers, string(d.Tier)), append(generations, generation), append(reasons, d.Reason)
		facts = append(facts, f)
	}
	if err := rows.Err(); err != nil {
		return "", 0, fmt.Errorf("read vacancy parcel evidence batch: %w", err)
	}
	if len(ids) == 0 {
		return "", 0, nil
	}
	if _, err := tx.Exec(ctx, upsertVacancySQL, ids, tiers, generations, facts, reasons, s.structures, s.assessments, topology, RuleVersion); err != nil {
		return "", 0, fmt.Errorf("publish vacancy parcel batch beginning at %s: %w", ids[0], err)
	}
	return ids[len(ids)-1], len(ids), nil
}

const parcelEvidenceSQL = `WITH page AS MATERIALIZED (
 SELECT id,source_parcel_id,shape,structure,structure_style,xmin::text AS row_version
 FROM parcels WHERE county_id='union' AND source_name='union_county_gis'
 AND id>=coalesce($4::uuid,'00000000-0000-0000-0000-000000000000') AND id IS DISTINCT FROM $4::uuid
 ORDER BY id LIMIT $5
), evidence AS (
 SELECT p.*,building.year_built AS evidence_year_built,building.sqft AS evidence_sqft,
 parcel_boundary_usable(p.shape) AS boundary_usable,
 coalesce(c.parcel_row_version=p.row_version,false) AS parcel_current,
 coalesce(CASE WHEN c.parcel_row_version=p.row_version THEN
 c.observation_id::text || ':' || c.normalized_hash || ':' || c.geometry_hash || ':' || p.row_version END,
 'missing:' || p.row_version) AS parcel_generation,
 coalesce(jsonb_array_length(c.source_features)>0,false) AND NOT (EXISTS (SELECT 1 FROM parcels other WHERE other.id<>p.id AND other.county_id='union'
 AND other.source_name='union_county_gis' AND other.source_parcel_id=p.source_parcel_id)
 OR EXISTS (SELECT 1 FROM jsonb_array_elements(c.source_features) part
 WHERE nullif(part->'attributes'->>'PID','') IS DISTINCT FROM p.source_parcel_id)) AS identity_safe,
 coalesce(jsonb_array_length(c.source_features)>0,false) AND NOT EXISTS (
 SELECT 1 FROM jsonb_array_elements(c.source_features) part
 -- Match known zero spellings without casting untrusted source text.
 WHERE part->'attributes'->>'YEARBLT' IS NULL OR part->'attributes'->>'SQFT' IS NULL
 OR (part->'attributes'->>'YEARBLT') !~ '^[[:space:]]*[+-]?(0+(\.0*)?|\.0+)([eE][+-]?[0-9]+)?[[:space:]]*$'
 OR (part->'attributes'->>'SQFT') !~ '^[[:space:]]*[+-]?(0+(\.0*)?|\.0+)([eE][+-]?[0-9]+)?[[:space:]]*$') AS zeros_confirmed
 FROM page p LEFT JOIN parcel_evidence_current c ON c.county_id='union' AND c.source_name='union_county_gis'
 AND c.source_parcel_id=p.source_parcel_id
 -- Any retained part can report building evidence; the last-part projection cannot decide the vote.
 CROSS JOIN LATERAL (
 SELECT (max(parsed.value) FILTER (WHERE name='YEARBLT' AND (parsed.value=0 OR
 (parsed.value>=1600 AND parsed.value<2201 AND trunc(parsed.value)=parsed.value))))::int AS year_built,
 max(parsed.value) FILTER (WHERE name='SQFT' AND parsed.value>=0 AND parsed.value<999999999999.995) AS sqft
 FROM jsonb_array_elements(c.source_features) part
 CROSS JOIN LATERAL (VALUES ('YEARBLT',part->'attributes'->>'YEARBLT'),
 ('SQFT',part->'attributes'->>'SQFT')) raw(name,text)
 CROSS JOIN LATERAL (SELECT CASE
 WHEN raw.text ~ '^[[:space:]]*[+-]?(0+(\.0*)?|\.0+)([eE][+-]?[0-9]+)?[[:space:]]*$' THEN 0
 WHEN raw.text ~ '^[[:space:]]*[+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+)([eE][+-]?[0-9]+)?[[:space:]]*$'
 AND pg_input_is_valid(raw.text,'numeric') THEN raw.text::numeric END AS value) parsed
 ) building
)
 SELECT p.id::text,p.parcel_generation,p.parcel_current,p.identity_safe,p.zeros_confirmed,a.ambiguous,
 p.evidence_year_built,p.evidence_sqft,p.structure,p.structure_style,CASE WHEN p.identity_safe THEN a.building_value END,
 CASE WHEN $1::uuid IS NOT NULL AND p.boundary_usable THEN EXISTS (
 SELECT 1 FROM vacancy_live_shapes sh WHERE sh.generation_id=$1::uuid AND p.shape && sh.shape
 AND ST_Relate(p.shape,sh.shape,'2********')) END AS footprint,
 CASE WHEN $1::uuid IS NOT NULL AND p.boundary_usable THEN (
 EXISTS (SELECT 1 FROM vacancy_live_structures r JOIN vacancy_live_shapes sh
 ON sh.generation_id=r.generation_id AND sh.ordinal=r.ordinal
 WHERE r.generation_id=$1::uuid AND r.pin=p.source_parcel_id
 AND (sh.shape IS NULL OR NOT (p.shape && sh.shape AND ST_Relate(p.shape,sh.shape,'2********'))
 OR r.status IS NULL OR NOT (r.status=ANY($6::text[]))))
 OR EXISTS (SELECT 1 FROM vacancy_live_shapes sh JOIN vacancy_live_structures r
 ON r.generation_id=sh.generation_id AND r.ordinal=sh.ordinal
 WHERE sh.generation_id=$1::uuid AND sh.shape && p.shape AND ST_Relate(p.shape,sh.shape,'2********')
 AND (r.pin IS DISTINCT FROM p.source_parcel_id OR r.status IS NULL OR NOT (r.status=ANY($6::text[]))
 OR EXISTS (SELECT 1 FROM parcels other WHERE other.id<>p.id AND other.county_id='union' AND other.source_name='union_county_gis'
 AND other.shape && sh.shape AND CASE WHEN parcel_boundary_usable(other.shape) THEN ST_Relate(other.shape,sh.shape,'2********') ELSE false END))))
 ELSE false END AS uncertain_footprint
 FROM evidence p CROSS JOIN LATERAL (
 SELECT CASE WHEN count(DISTINCT market_building)=1 AND count(market_building)=count(*)
 AND min(market_building)>=0 AND min(market_building)<>'NaN'::numeric THEN min(market_building) END AS building_value,
 count(DISTINCT market_building)>1 OR (count(market_building)>0 AND count(market_building)<>count(*)) AS ambiguous
 FROM vacancy_live_assessments r WHERE r.generation_id=$2::uuid AND r.parcel_number=p.source_parcel_id
 AND r.parcel_year=$3 AND r.assess_category='AV'
 ) a ORDER BY p.id`

const upsertVacancySQL = `INSERT INTO vacancy_assessments AS current
 (parcel_id,tier,rule_version,parcel_generation,structure_generation,assessment_generation,topology_revision,facts,reason,assessed_at)
 SELECT parcel_id::uuid,tier,$9,parcel_generation,$6::uuid,$7::uuid,$8,facts,reason,now()
 FROM unnest($1::text[],$2::text[],$3::text[],$4::jsonb[],$5::text[]) AS c(parcel_id,tier,parcel_generation,facts,reason)
 ON CONFLICT(parcel_id) DO UPDATE SET tier=EXCLUDED.tier,rule_version=EXCLUDED.rule_version,
 parcel_generation=EXCLUDED.parcel_generation,structure_generation=EXCLUDED.structure_generation,
 assessment_generation=EXCLUDED.assessment_generation,topology_revision=EXCLUDED.topology_revision,facts=EXCLUDED.facts,reason=EXCLUDED.reason,assessed_at=EXCLUDED.assessed_at
 WHERE (current.tier,current.rule_version,current.parcel_generation,current.structure_generation,current.assessment_generation,current.topology_revision,current.facts,current.reason)
 IS DISTINCT FROM (EXCLUDED.tier,EXCLUDED.rule_version,EXCLUDED.parcel_generation,EXCLUDED.structure_generation,EXCLUDED.assessment_generation,EXCLUDED.topology_revision,EXCLUDED.facts,EXCLUDED.reason)`
