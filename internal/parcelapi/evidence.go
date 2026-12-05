package parcelapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/JustinMonty20/landman/internal/qualification"
	"github.com/jackc/pgx/v5"
)

const evidenceFeatureLimit = 64
const evidencePointLimit = 100000

var fingerprintPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

type evidenceSelection struct {
	Kind, Version, Fingerprint string
	Layer                      int
	IDs                        []string
	CountyIDs                  []int64
}

func parseEvidence(q url.Values) (evidenceSelection, error) {
	s := evidenceSelection{Kind: q.Get("kind"), Version: q.Get("version"), Fingerprint: q.Get("geometry")}
	fail := errors.New("Invalid evidence selection")
	for key, values := range q {
		switch key {
		case "kind", "version", "geometry", "layer":
			if len(values) != 1 {
				return s, fail
			}
		case "feature":
		default:
			return s, fail
		}
	}
	if !uuidPattern.MatchString(s.Version) || !fingerprintPattern.MatchString(s.Fingerprint) {
		return s, fail
	}
	switch s.Kind {
	case "zoning", "jurisdiction":
		layer, err := strconv.Atoi(q.Get("layer"))
		if err != nil || layer <= 0 || layer > 2147483647 {
			return s, fail
		}
		s.Layer = layer
	case "roads", "flood":
		if q.Has("layer") {
			return s, fail
		}
	default:
		return s, fail
	}
	s.IDs = q["feature"]
	if len(s.IDs) == 0 || len(s.IDs) > evidenceFeatureLimit {
		return s, fail
	}
	seen := map[string]bool{}
	for _, id := range s.IDs {
		if id == "" || len(id) > 128 || !utf8.ValidString(id) || strings.ContainsRune(id, 0) || seen[id] {
			return s, fail
		}
		seen[id] = true
		if s.Kind != "flood" {
			n, err := strconv.ParseInt(id, 10, 64)
			if err != nil || n <= 0 || strconv.FormatInt(n, 10) != id {
				return s, fail
			}
			s.CountyIDs = append(s.CountyIDs, n)
		}
	}
	return s, nil
}

type evidenceProperties struct {
	Role     string `json:"role"`
	Kind     string `json:"kind"`
	SourceID string `json:"source_id,omitempty"`
	LayerID  int    `json:"layer_id,omitempty"`
	Version  string `json:"version"`
}
type evidenceFeature struct {
	Type       string             `json:"type"`
	Geometry   json.RawMessage    `json:"geometry"`
	Properties evidenceProperties `json:"properties"`
}

// evidenceGeometry reads only named contributors from a single stored snapshot.
// It never changes assessments, discovery state, or private records.
func (h *Handler) evidenceGeometry(w http.ResponseWriter, r *http.Request, id string) {
	s, err := parseEvidence(r.URL.Query())
	if err != nil {
		bad(w, err)
		return
	}
	ctx := r.Context()
	tx, err := h.tx(ctx)
	if err != nil {
		unavailable(w)
		return
	}
	defer tx.Rollback(context.Background())
	var usable bool
	var fingerprint string
	err = tx.QueryRow(ctx, `SELECT parcel_boundary_usable(shape),COALESCE(md5(ST_AsEWKB(shape)),'missing') FROM parcels WHERE id=$1 AND county_id=$2 AND source_name=$3`, id, countyID, parcelSource).Scan(&usable, &fingerprint)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		unavailable(w)
		return
	}
	if !usable {
		http.Error(w, "Parcel geometry is unavailable", http.StatusUnprocessableEntity)
		return
	}
	if fingerprint != s.Fingerprint {
		http.Error(w, "Parcel geometry changed. Select current evidence.", http.StatusConflict)
		return
	}
	valid, err := s.current(ctx, tx, id)
	if err != nil {
		unavailable(w)
		return
	}
	if !valid {
		http.Error(w, "Evidence is stale or its source version changed. Select current evidence.", http.StatusConflict)
		return
	}
	selected, args := s.sources(id)
	var count, missing, points int
	err = tx.QueryRow(ctx, `WITH selected AS MATERIALIZED (`+selected+`) SELECT count(*),count(*) FILTER (WHERE shape IS NULL OR ST_IsEmpty(shape)),COALESCE(sum(ST_NPoints(shape)),0)+(SELECT ST_NPoints(shape) FROM parcels WHERE id=$1) FROM selected`, args...).Scan(&count, &missing, &points)
	if err != nil {
		unavailable(w)
		return
	}
	if count != len(s.IDs) {
		http.Error(w, "Contributing geometry is unavailable for this result", http.StatusUnprocessableEntity)
		return
	}
	if missing > 0 {
		http.Error(w, "Contributing geometry is missing", http.StatusUnprocessableEntity)
		return
	}
	if points > evidencePointLimit {
		http.Error(w, "Evidence geometry exceeds the display limit", http.StatusRequestEntityTooLarge)
		return
	}
	// Finish polygon overlay in the source CRS. Transform only the completed shapes.
	overlap := `ST_CollectionExtract(ST_Intersection(s.shape,ST_Transform(p.shape,ST_SRID(s.shape))),3)`
	if s.Kind == "roads" {
		overlap = `NULL::geometry`
	}
	rows, err := tx.Query(ctx, `WITH selected AS MATERIALIZED (`+selected+`), pieces AS MATERIALIZED (
 SELECT s.source_id,s.shape,`+overlap+` AS overlap FROM selected s CROSS JOIN parcels p WHERE p.id=$1
 ) SELECT source_id,ST_AsGeoJSON(ST_Transform(shape,4326),9)::jsonb,
 CASE WHEN overlap IS NOT NULL AND NOT ST_IsEmpty(overlap) THEN ST_AsGeoJSON(ST_Transform(overlap,4326),9)::jsonb END FROM pieces ORDER BY source_id`, args...)
	if err != nil {
		unavailable(w)
		return
	}
	features := []evidenceFeature{}
	for rows.Next() {
		var sourceID string
		var source, overlap json.RawMessage
		if err = rows.Scan(&sourceID, &source, &overlap); err != nil {
			rows.Close()
			unavailable(w)
			return
		}
		properties := evidenceProperties{Role: "source", Kind: s.Kind, SourceID: sourceID, LayerID: s.Layer, Version: s.Version}
		features = append(features, evidenceFeature{Type: "Feature", Geometry: source, Properties: properties})
		if overlap != nil {
			properties.Role = "overlap"
			features = append(features, evidenceFeature{Type: "Feature", Geometry: overlap, Properties: properties})
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		unavailable(w)
		return
	}
	var parcel json.RawMessage
	if err = tx.QueryRow(ctx, `SELECT ST_AsGeoJSON(ST_Transform(shape,4326),9)::jsonb FROM parcels WHERE id=$1`, id).Scan(&parcel); err != nil {
		unavailable(w)
		return
	}
	features = append(features, evidenceFeature{Type: "Feature", Geometry: parcel, Properties: evidenceProperties{Role: "parcel", Kind: s.Kind, Version: s.Version}})
	if err = tx.Commit(ctx); err != nil {
		unavailable(w)
		return
	}
	respond(w, map[string]any{"type": "FeatureCollection", "features": features, "parcel_id": id, "version": s.Version, "geometry_fingerprint": fingerprint})
}

func (s evidenceSelection) current(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	var valid bool
	if s.Kind == "flood" {
		err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM fema_release_head WHERE study_id='37179C' AND capture_id=$1)`, s.Version).Scan(&valid)
		return valid, err
	}
	group, method := "zoning", qualification.ZoningMethod
	if s.Kind == "roads" {
		group, method = "roads", qualification.RoadsMethod
	}
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM qualification_assessments a
 JOIN qualification_heads h ON h.source_group=a.source_group AND h.generation_id=a.generation_id
 JOIN qualification_generations g ON g.id=a.generation_id
 WHERE a.parcel_id=$1 AND a.source_group=$2 AND a.generation_id=$3 AND a.geometry_fingerprint=$4 AND a.method_version=$5
 AND g.fetched_at>=now()-interval '90 days' AND a.total_acres IS NOT NULL
 AND NOT EXISTS(SELECT 1 FROM qualification_refresh_failures f WHERE f.source_group=a.source_group AND f.failed_at>=g.started_at)
 AND ($2<>'roads' OR (a.boundary_generation_id IS NOT DISTINCT FROM (SELECT generation_id FROM qualification_heads WHERE source_group='zoning')
 AND EXISTS(SELECT 1 FROM qualification_generations bg WHERE bg.id=a.boundary_generation_id AND bg.fetched_at>=now()-interval '90 days'
 AND NOT EXISTS(SELECT 1 FROM qualification_refresh_failures bf WHERE bf.source_group='zoning' AND bf.failed_at>=bg.started_at)))))`, id, group, s.Version, s.Fingerprint, method).Scan(&valid)
	return valid, err
}

func (s evidenceSelection) sources(id string) (string, []any) {
	args := []any{id, s.Version, s.CountyIDs}
	switch s.Kind {
	case "zoning":
		return `SELECT z.source_id::text,z.shape FROM qualification_zones z JOIN qualification_zone_hits h ON h.parcel_id=$1 AND h.layer_id=z.layer_id AND h.source_id=z.source_id WHERE z.generation_id=$2 AND z.source_id=ANY($3) AND z.layer_id=$4`, append(args, s.Layer)
	case "jurisdiction":
		return `SELECT z.source_id::text,z.shape FROM qualification_jurisdictions z JOIN qualification_jurisdiction_hits h ON h.parcel_id=$1 AND h.layer_id=z.layer_id AND h.source_id=z.source_id WHERE z.generation_id=$2 AND z.source_id=ANY($3) AND z.layer_id=$4`, append(args, s.Layer)
	case "roads":
		return `SELECT z.source_id::text,z.shape FROM qualification_roads z JOIN qualification_road_ties h ON h.parcel_id=$1 AND h.source_id=z.source_id WHERE z.generation_id=$2 AND z.source_id=ANY($3)`, args
	default:
		return `SELECT z.source_id,z.shape FROM fema_zones z CROSS JOIN parcels p WHERE p.id=$1 AND z.capture_id=$2 AND z.source_id=ANY($3) AND ST_Area(ST_CollectionExtract(ST_Intersection(z.shape,ST_Transform(p.shape,4269)),3))>0`, []any{id, s.Version, s.IDs}
	}
}
