package parcelapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

const vacancyParcelJoinSQL = ` LEFT JOIN parcel_evidence_current c
 ON c.county_id=p.county_id AND c.source_name=p.source_name AND c.source_parcel_id=p.source_parcel_id
 AND c.parcel_row_version=p.xmin::text`

const vacancyParcelFreshSQL = `a.parcel_id=p.id
 AND a.topology_revision=(SELECT revision FROM vacancy_parcel_topology WHERE county_id=p.county_id)
 AND a.parcel_generation=COALESCE(c.observation_id::text || ':' || c.normalized_hash || ':' || c.geometry_hash || ':' || p.xmin::text,
 'missing:' || p.xmin::text)`

const vacancyStructureJoinSQL = ` LEFT JOIN vacancy_current_validation sv
 ON sv.generation_id=a.structure_generation AND sv.source_name='union_structures_171' AND sv.capture_contract_version=1
 LEFT JOIN vacancy_live_generations sg ON sg.id=sv.generation_id
 AND sg.normalized_sha256=sv.normalized_sha256 AND sg.normalizer_version='vacancy-rows-v1'
 LEFT JOIN vacancy_latest_observations sh ON sh.source_name=sg.source_name AND sh.capture_id=sg.capture_id`

const vacancyAssessmentJoinSQL = ` LEFT JOIN vacancy_current_validation av
 ON av.generation_id=a.assessment_generation AND av.source_name='union_assessed_value_0' AND av.capture_contract_version=1
 LEFT JOIN vacancy_live_generations ag ON ag.id=av.generation_id
 AND ag.normalized_sha256=av.normalized_sha256 AND ag.normalizer_version='vacancy-rows-v1'
 LEFT JOIN vacancy_latest_observations ah ON ah.source_name=ag.source_name AND ah.capture_id=ag.capture_id`

// A missing generation was not used; a stale generation invalidates a tier that used it.
const vacancyFreshSQL = vacancyParcelFreshSQL + `
 AND (a.structure_generation IS NULL OR sh.capture_id IS NOT NULL)
 AND (a.assessment_generation IS NULL OR ah.capture_id IS NOT NULL)`

// A building outline or a dollar amount does not identify a home. Check every
// accepted part. A boundary refusal changes the row version, not the report.
const dwellingReportedSQL = `lower(trim(coalesce(p.structure,''))) IN ('site built housing','manufactured housing')
 OR EXISTS (SELECT 1 FROM parcel_evidence_current d
 CROSS JOIN LATERAL jsonb_array_elements(d.source_features) part
 WHERE d.county_id=p.county_id AND d.source_name=p.source_name AND d.source_parcel_id=p.source_parcel_id
 AND lower(trim(part->'attributes'->>'STRUCTTYPE')) IN ('site built housing','manufactured housing'))`

const vacancyTierSQL = `COALESCE((SELECT a.tier FROM vacancy_assessments a` + vacancyParcelJoinSQL + vacancyStructureJoinSQL + vacancyAssessmentJoinSQL + `
 WHERE ` + vacancyFreshSQL + `),'unknown')`

const reliableFootprintsSQL = `sh.capture_id IS NOT NULL AND parcel_boundary_usable(p.shape)
 AND (a.facts->>'structure_signal' IN ('supports','opposes')
      OR a.facts @> '{"structure_reason":"structure_coverage_unverified","overlapping_footprint":false}')
 AND a.facts @> '{"uncertain_footprint": false, "source_shape_incomplete": false}'`
const noMappedStructuresSQL = `SELECT NOT (a.facts->>'overlapping_footprint')::boolean
 FROM vacancy_assessments a` + vacancyParcelJoinSQL + vacancyStructureJoinSQL + `
 WHERE ` + vacancyParcelFreshSQL + ` AND ` + reliableFootprintsSQL

func (h *Handler) vacancy(w http.ResponseWriter, r *http.Request, id string) {
	tx, err := h.tx(r.Context())
	if err != nil {
		unavailable(w)
		return
	}
	defer tx.Rollback(context.Background())
	var dwelling bool
	err = tx.QueryRow(r.Context(), `SELECT `+dwellingReportedSQL+` FROM parcels p WHERE p.id=$1 AND p.county_id=$2 AND p.source_name=$3`, id, countyID, parcelSource).Scan(&dwelling)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		unavailable(w)
		return
	}
	var tier, reason, parcelGeneration string
	var structureGeneration, assessmentGeneration, structureAsOf, assessmentAsOf *string
	var structureRetrieved, assessmentRetrieved *time.Time
	var facts []byte
	var count *int
	var area *float64
	var ruleVersion int
	var fresh bool
	err = tx.QueryRow(r.Context(), `SELECT `+vacancyFreshSQL+`,a.tier,a.reason,a.rule_version,a.parcel_generation,
 a.structure_generation::text,a.assessment_generation::text,a.facts,
 sv.source_as_of::text,av.source_as_of::text,sg.retrieved_at,ag.retrieved_at,mapped.n,mapped.sqft
 FROM vacancy_assessments a JOIN parcels p ON p.id=a.parcel_id`+vacancyParcelJoinSQL+vacancyStructureJoinSQL+vacancyAssessmentJoinSQL+`
 LEFT JOIN LATERAL (
   SELECT count(*) AS n, coalesce(ST_Area(ST_Transform(ST_Intersection(p.shape,ST_Union(s.shape)),2264)),0) AS sqft
   FROM vacancy_live_shapes s WHERE s.generation_id=a.structure_generation AND s.shape && p.shape
   AND CASE WHEN parcel_boundary_usable(p.shape) THEN ST_Relate(p.shape,s.shape,'2********') ELSE false END
 ) mapped ON `+reliableFootprintsSQL+` AND (mapped.n>0)=(a.facts->>'overlapping_footprint')::boolean
 WHERE p.id=$1 AND `+vacancyParcelFreshSQL, id).Scan(&fresh, &tier, &reason, &ruleVersion, &parcelGeneration, &structureGeneration, &assessmentGeneration, &facts, &structureAsOf, &assessmentAsOf, &structureRetrieved, &assessmentRetrieved, &count, &area)
	if errors.Is(err, pgx.ErrNoRows) {
		if err = tx.Commit(r.Context()); err != nil {
			unavailable(w)
			return
		}
		respond(w, map[string]any{"dwelling_reported": dwelling, "tier": "unknown", "reason": "validated_evidence_not_published", "available": false})
		return
	}
	if err != nil {
		unavailable(w)
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		unavailable(w)
		return
	}
	if !fresh {
		partial := map[string]any{"dwelling_reported": dwelling, "footprint_count": count, "footprint_area_sqft": area, "tier": "unknown", "reason": "validated_evidence_not_published", "available": false}
		if count != nil {
			partial["structure_generation"], partial["structure_source_as_of"], partial["structures_retrieved_at"] = structureGeneration, structureAsOf, structureRetrieved
		}
		respond(w, partial)
		return
	}
	respond(w, map[string]any{"dwelling_reported": dwelling, "footprint_count": count, "footprint_area_sqft": area, "tier": tier, "reason": reason, "available": true, "rule_version": ruleVersion, "parcel_generation": parcelGeneration, "structure_generation": structureGeneration, "assessment_generation": assessmentGeneration, "structure_source_as_of": structureAsOf, "assessment_source_as_of": assessmentAsOf, "structures_retrieved_at": structureRetrieved, "assessment_retrieved_at": assessmentRetrieved, "facts": json.RawMessage(facts)})
}
