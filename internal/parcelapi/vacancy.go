package parcelapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

// The published tier is usable only while its parcel fingerprint, both live
// generations, validation attestations and latest accepted source heads match.
// A stale result is unknown, even if an old row says strong_candidate.
const vacancyFresh = `parcel_boundary_usable(p.shape) AND a.topology_revision=(SELECT revision FROM vacancy_parcel_topology WHERE county_id='union')
AND c.parcel_row_version=p.xmin::text
 AND a.parcel_generation=c.observation_id::text || ':' || c.normalized_hash || ':' || c.geometry_hash || ':' || p.xmin::text
 AND sv.capture_contract_version=1 AND av.capture_contract_version=1
 AND a.structure_generation=sv.generation_id AND a.assessment_generation=av.generation_id
 AND sv.normalized_sha256=sg.normalized_sha256 AND av.normalized_sha256=ag.normalized_sha256
 AND sg.capture_id=sh.capture_id AND ag.capture_id=ah.capture_id`

// A building outline or a dollar amount does not identify a home. Check every
// parcel part because the summary can contain only the last part's type.
const dwellingReportedSQL = `lower(trim(coalesce(p.structure,''))) IN ('site built housing','manufactured housing')
 OR EXISTS (SELECT 1 FROM parcel_evidence_current d
 CROSS JOIN LATERAL jsonb_array_elements(d.source_features) part
 WHERE d.county_id=p.county_id AND d.source_name=p.source_name AND d.source_parcel_id=p.source_parcel_id
 AND d.parcel_row_version=p.xmin::text
 AND lower(trim(part->'attributes'->>'STRUCTTYPE')) IN ('site built housing','manufactured housing'))`

const currentVacancySQL = ` FROM vacancy_assessments a
 JOIN parcel_evidence_current c ON c.county_id=p.county_id AND c.source_name=p.source_name AND c.source_parcel_id=p.source_parcel_id
 JOIN vacancy_current_validation sv ON sv.generation_id=a.structure_generation AND sv.source_name='union_structures_171'
 JOIN vacancy_live_generations sg ON sg.id=sv.generation_id
 JOIN vacancy_latest_observations sh ON sh.source_name=sg.source_name
 JOIN vacancy_current_validation av ON av.generation_id=a.assessment_generation AND av.source_name='union_assessed_value_0'
 JOIN vacancy_live_generations ag ON ag.id=av.generation_id
 JOIN vacancy_latest_observations ah ON ah.source_name=ag.source_name
 WHERE a.parcel_id=p.id AND ` + vacancyFresh

const vacancyTierSQL = `COALESCE((SELECT a.tier` + currentVacancySQL + `),'unknown')`

const clearFootprintsSQL = `a.facts @> '{"uncertain_footprint": false, "source_shape_incomplete": false}'`
const noMappedStructuresSQL = `SELECT NOT (a.facts->>'overlapping_footprint')::boolean` + currentVacancySQL + `
 AND ` + clearFootprintsSQL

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
	var tier, reason, parcelGeneration, structureGeneration, assessmentGeneration string
	var structureAsOf, assessmentAsOf string
	var structureRetrieved, assessmentRetrieved time.Time
	var facts []byte
	var count *int
	var area *float64
	var ruleVersion int
	err = tx.QueryRow(r.Context(), `SELECT a.tier,a.reason,a.rule_version,a.parcel_generation,
 a.structure_generation::text,a.assessment_generation::text,
 a.facts || jsonb_build_object('building_value', (
   SELECT CASE WHEN count(*)=count(r.market_building) AND min(r.market_building)=max(r.market_building)
     THEN min(r.market_building) END
   FROM vacancy_live_assessments r WHERE r.generation_id=a.assessment_generation
   AND r.parcel_number=p.source_parcel_id AND r.parcel_year=av.effective_av_year AND r.assess_category='AV'
 )),
 sv.source_as_of::text,av.source_as_of::text,sg.retrieved_at,ag.retrieved_at,
 mapped.n, mapped.sqft
 FROM vacancy_assessments a JOIN parcels p ON p.id=a.parcel_id
 JOIN parcel_evidence_current c ON c.county_id=p.county_id AND c.source_name=p.source_name AND c.source_parcel_id=p.source_parcel_id
 JOIN vacancy_current_validation sv ON sv.generation_id=a.structure_generation AND sv.source_name='union_structures_171'
 JOIN vacancy_live_generations sg ON sg.id=sv.generation_id
 JOIN vacancy_latest_observations sh ON sh.source_name=sg.source_name
 JOIN vacancy_current_validation av ON av.generation_id=a.assessment_generation AND av.source_name='union_assessed_value_0'
 JOIN vacancy_live_generations ag ON ag.id=av.generation_id
 JOIN vacancy_latest_observations ah ON ah.source_name=ag.source_name
 LEFT JOIN LATERAL (
   SELECT count(*) AS n, coalesce(ST_Area(ST_Transform(ST_Intersection(p.shape,ST_Union(sh.shape)),2264)),0) AS sqft
   FROM vacancy_live_shapes sh WHERE sh.generation_id=a.structure_generation AND sh.shape && p.shape
   AND CASE WHEN parcel_boundary_usable(p.shape) THEN ST_Relate(p.shape,sh.shape,'2********') ELSE false END
 ) mapped ON `+clearFootprintsSQL+` AND (mapped.n>0)=(a.facts->>'overlapping_footprint')::boolean
 WHERE a.parcel_id=$1 AND `+vacancyFresh, id).Scan(&tier, &reason, &ruleVersion, &parcelGeneration, &structureGeneration, &assessmentGeneration, &facts, &structureAsOf, &assessmentAsOf, &structureRetrieved, &assessmentRetrieved, &count, &area)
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
	respond(w, map[string]any{"dwelling_reported": dwelling, "footprint_count": count, "footprint_area_sqft": area, "tier": tier, "reason": reason, "available": true, "rule_version": ruleVersion, "parcel_generation": parcelGeneration, "structure_generation": structureGeneration, "assessment_generation": assessmentGeneration, "structure_source_as_of": structureAsOf, "assessment_source_as_of": assessmentAsOf, "structures_retrieved_at": structureRetrieved, "assessment_retrieved_at": assessmentRetrieved, "facts": json.RawMessage(facts)})
}
