-- +goose Up
CREATE TABLE qualification_generations (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    source_group text NOT NULL,
    fetched_at timestamp with time zone DEFAULT now() NOT NULL,
    completed_at timestamp with time zone,
    started_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT qualification_generations_check CHECK (((completed_at IS NULL) OR (completed_at >= fetched_at))),
    CONSTRAINT qualification_generations_source_group_check CHECK ((source_group = ANY (ARRAY['zoning'::text, 'roads'::text]))),
    CONSTRAINT qualification_generations_pkey PRIMARY KEY (id)
);

CREATE TABLE qualification_heads (
    source_group text NOT NULL,
    generation_id uuid NOT NULL,
    CONSTRAINT qualification_heads_source_group_check CHECK ((source_group = ANY (ARRAY['zoning'::text, 'roads'::text]))),
    CONSTRAINT qualification_heads_pkey PRIMARY KEY (source_group),
    CONSTRAINT qualification_heads_generation_id_fkey FOREIGN KEY (generation_id) REFERENCES qualification_generations(id)
);

CREATE TABLE qualification_refresh_failures (
    source_group text NOT NULL,
    failed_at timestamp with time zone DEFAULT now() NOT NULL,
    error text NOT NULL,
    CONSTRAINT qualification_refresh_failures_source_group_check CHECK ((source_group = ANY (ARRAY['zoning'::text, 'roads'::text]))),
    CONSTRAINT qualification_refresh_failures_pkey PRIMARY KEY (source_group)
);

CREATE TABLE qualification_zones (
    generation_id uuid NOT NULL,
    layer_id integer NOT NULL,
    source_id bigint NOT NULL,
    jurisdiction text NOT NULL,
    district_code text,
    district_description text,
    case_reference text,
    official_url text,
    source_date text,
    source_srid integer NOT NULL,
    shape geometry(MultiPolygon,3857),
    raw_shape geometry(MultiPolygon,3857),
    repair_status text NOT NULL,
    repair_delta_m2 double precision NOT NULL,
    CONSTRAINT qualification_zones_repair_delta_m2_check CHECK (((repair_delta_m2 >= (0)::double precision) AND
        (repair_delta_m2 <= (0.01)::double precision))),
    CONSTRAINT qualification_zones_repair_status_check CHECK ((((repair_status = 'missing_geometry'::text) AND
        (shape IS NULL) AND (raw_shape IS NULL) AND (repair_delta_m2 = (0)::double precision)) OR ((repair_status = ANY
        (ARRAY['original'::text, 'repaired'::text])) AND (shape IS NOT NULL) AND (raw_shape IS NOT NULL)))),
    CONSTRAINT qualification_zones_shape_check CHECK ((st_isvalid(shape) AND (NOT st_isempty(shape)))),
    CONSTRAINT qualification_zones_pkey PRIMARY KEY (generation_id, layer_id, source_id),
    CONSTRAINT qualification_zones_generation_id_fkey FOREIGN KEY (generation_id) REFERENCES qualification_generations(id)
);

CREATE TABLE qualification_jurisdictions (
    generation_id uuid NOT NULL,
    layer_id integer NOT NULL,
    source_id bigint NOT NULL,
    name text NOT NULL,
    source_date text,
    source_srid integer NOT NULL,
    shape geometry(MultiPolygon,3857),
    raw_shape geometry(MultiPolygon,3857),
    repair_status text NOT NULL,
    repair_delta_m2 double precision NOT NULL,
    CONSTRAINT qualification_jurisdictions_layer_id_check CHECK ((layer_id = ANY (ARRAY[194, 195]))),
    CONSTRAINT qualification_jurisdictions_repair_delta_m2_check CHECK (((repair_delta_m2 >= (0)::double precision)
        AND (repair_delta_m2 <= (0.01)::double precision))),
    CONSTRAINT qualification_jurisdictions_repair_status_check CHECK ((((repair_status = 'missing_geometry'::text)
        AND (shape IS NULL) AND (raw_shape IS NULL) AND (repair_delta_m2 = (0)::double precision)) OR ((repair_status = ANY
        (ARRAY['original'::text, 'repaired'::text])) AND (shape IS NOT NULL) AND (raw_shape IS NOT NULL)))),
    CONSTRAINT qualification_jurisdictions_shape_check CHECK ((st_isvalid(shape) AND (NOT st_isempty(shape)))),
    CONSTRAINT qualification_jurisdictions_pkey PRIMARY KEY (generation_id, layer_id, source_id),
    CONSTRAINT qualification_jurisdictions_generation_id_fkey FOREIGN KEY (generation_id) REFERENCES qualification_generations(id)
);

CREATE TABLE qualification_boundaries (
    generation_id uuid NOT NULL,
    layer_id integer DEFAULT 221 NOT NULL,
    source_id bigint NOT NULL,
    source_srid integer NOT NULL,
    shape geometry(MultiPolygon,3857) NOT NULL,
    raw_shape geometry(MultiPolygon,3857) NOT NULL,
    repair_status text NOT NULL,
    repair_delta_m2 double precision NOT NULL,
    CONSTRAINT qualification_boundaries_layer_id_check CHECK ((layer_id = 221)),
    CONSTRAINT qualification_boundaries_repair_delta_m2_check CHECK (((repair_delta_m2 >= (0)::double precision) AND
        (repair_delta_m2 <= (0.01)::double precision))),
    CONSTRAINT qualification_boundaries_repair_status_check CHECK ((repair_status = ANY (ARRAY['original'::text, 'repaired'::text]))),
    CONSTRAINT qualification_boundaries_shape_check CHECK ((st_isvalid(shape) AND (NOT st_isempty(shape)))),
    CONSTRAINT qualification_boundaries_pkey PRIMARY KEY (generation_id, layer_id, source_id),
    CONSTRAINT qualification_boundaries_generation_id_fkey FOREIGN KEY (generation_id) REFERENCES qualification_generations(id)
);

CREATE TABLE qualification_roads (
    generation_id uuid NOT NULL,
    layer_id integer DEFAULT 170 NOT NULL,
    source_id bigint NOT NULL,
    name text,
    road_class text,
    status text,
    source_date timestamp with time zone,
    source_srid integer NOT NULL,
    shape geometry(MultiLineString,3857) NOT NULL,
    CONSTRAINT qualification_roads_layer_id_check CHECK ((layer_id = 170)),
    CONSTRAINT qualification_roads_shape_check CHECK ((st_isvalid(shape) AND (NOT st_isempty(shape)))),
    CONSTRAINT qualification_roads_pkey PRIMARY KEY (generation_id, layer_id, source_id),
    CONSTRAINT qualification_roads_generation_id_fkey FOREIGN KEY (generation_id) REFERENCES qualification_generations(id)
);

CREATE TABLE qualification_layer_receipts (
    generation_id uuid NOT NULL,
    layer_id integer NOT NULL,
    feature_count integer NOT NULL,
    source_srid integer NOT NULL,
    service_url text NOT NULL,
    source_metadata jsonb NOT NULL,
    missing_geometry_count integer DEFAULT 0 NOT NULL,
    CONSTRAINT qualification_layer_receipts_check CHECK (((missing_geometry_count >= 0) AND (missing_geometry_count
        <= feature_count))),
    CONSTRAINT qualification_layer_receipts_feature_count_check CHECK ((feature_count >= 0)),
    CONSTRAINT qualification_layer_receipts_pkey PRIMARY KEY (generation_id, layer_id),
    CONSTRAINT qualification_layer_receipts_generation_id_fkey FOREIGN KEY (generation_id) REFERENCES qualification_generations(id)
);

CREATE TABLE qualification_assessments (
    parcel_id uuid NOT NULL,
    source_group text NOT NULL,
    generation_id uuid NOT NULL,
    boundary_generation_id uuid,
    geometry_fingerprint text NOT NULL,
    method_version text NOT NULL,
    calculated_at timestamp with time zone DEFAULT now() NOT NULL,
    total_acres double precision,
    unmapped_acres double precision DEFAULT 0 NOT NULL,
    ambiguous_acres double precision DEFAULT 0 NOT NULL,
    jurisdiction_unmapped_acres double precision DEFAULT 0 NOT NULL,
    jurisdiction_ambiguous_acres double precision DEFAULT 0 NOT NULL,
    road_state text,
    road_distance_feet double precision,
    road_search_radius_feet integer,
    county_edge_warning boolean DEFAULT false NOT NULL,
    has_zone_conflict boolean DEFAULT false NOT NULL,
    CONSTRAINT qualification_assessments_check CHECK (((unmapped_acres >= (0)::double precision) AND
        (ambiguous_acres >= (0)::double precision) AND (jurisdiction_unmapped_acres >= (0)::double precision) AND
        (jurisdiction_ambiguous_acres >= (0)::double precision))),
    CONSTRAINT qualification_assessments_check1 CHECK ((((source_group = 'zoning'::text) AND (road_state IS NULL))
        OR ((source_group = 'roads'::text) AND (road_state IS NOT NULL)))),
    CONSTRAINT qualification_assessments_road_state_check CHECK ((road_state = ANY (ARRAY['nearest'::text,
        'none_within_radius'::text, 'missing_parcel_geometry'::text, 'source_unavailable'::text]))),
    CONSTRAINT qualification_assessments_source_group_check CHECK ((source_group = ANY (ARRAY['zoning'::text, 'roads'::text]))),
    CONSTRAINT qualification_assessments_pkey PRIMARY KEY (parcel_id, source_group),
    CONSTRAINT qualification_assessments_boundary_generation_id_fkey FOREIGN KEY (boundary_generation_id) REFERENCES qualification_generations(id),
    CONSTRAINT qualification_assessments_generation_id_fkey FOREIGN KEY (generation_id) REFERENCES qualification_generations(id),
    CONSTRAINT qualification_assessments_parcel_id_fkey FOREIGN KEY (parcel_id) REFERENCES parcels(id)
);

CREATE TABLE qualification_zone_hits (
    parcel_id uuid NOT NULL,
    source_group text DEFAULT 'zoning'::text NOT NULL,
    layer_id integer NOT NULL,
    source_id bigint NOT NULL,
    jurisdiction text NOT NULL,
    district_code text,
    acres double precision NOT NULL,
    share double precision NOT NULL,
    CONSTRAINT qualification_zone_hits_acres_check CHECK ((acres > (0)::double precision)),
    CONSTRAINT qualification_zone_hits_share_check CHECK ((share > (0)::double precision)),
    CONSTRAINT qualification_zone_hits_source_group_check CHECK ((source_group = 'zoning'::text)),
    CONSTRAINT qualification_zone_hits_pkey PRIMARY KEY (parcel_id, layer_id, source_id),
    CONSTRAINT qualification_zone_hits_parcel_id_source_group_fkey FOREIGN KEY (parcel_id, source_group) REFERENCES
        qualification_assessments(parcel_id, source_group) ON DELETE CASCADE
);

CREATE TABLE qualification_jurisdiction_hits (
    parcel_id uuid NOT NULL,
    source_group text DEFAULT 'zoning'::text NOT NULL,
    layer_id integer NOT NULL,
    source_id bigint NOT NULL,
    name text NOT NULL,
    acres double precision NOT NULL,
    share double precision NOT NULL,
    CONSTRAINT qualification_jurisdiction_hits_acres_check CHECK ((acres > (0)::double precision)),
    CONSTRAINT qualification_jurisdiction_hits_share_check CHECK ((share > (0)::double precision)),
    CONSTRAINT qualification_jurisdiction_hits_source_group_check CHECK ((source_group = 'zoning'::text)),
    CONSTRAINT qualification_jurisdiction_hits_pkey PRIMARY KEY (parcel_id, layer_id, source_id),
    CONSTRAINT qualification_jurisdiction_hits_parcel_id_source_group_fkey FOREIGN KEY (parcel_id, source_group)
        REFERENCES qualification_assessments(parcel_id, source_group) ON DELETE CASCADE
);

CREATE TABLE qualification_road_ties (
    parcel_id uuid NOT NULL,
    source_group text DEFAULT 'roads'::text NOT NULL,
    source_id bigint NOT NULL,
    name text,
    road_class text,
    status text,
    distance_feet double precision NOT NULL,
    CONSTRAINT qualification_road_ties_distance_feet_check CHECK ((distance_feet >= (0)::double precision)),
    CONSTRAINT qualification_road_ties_source_group_check CHECK ((source_group = 'roads'::text)),
    CONSTRAINT qualification_road_ties_pkey PRIMARY KEY (parcel_id, source_id),
    CONSTRAINT qualification_road_ties_parcel_id_source_group_fkey FOREIGN KEY (parcel_id, source_group) REFERENCES
        qualification_assessments(parcel_id, source_group) ON DELETE CASCADE
);

CREATE INDEX qualification_assessments_generation_idx ON qualification_assessments USING btree (generation_id);

CREATE INDEX qualification_boundaries_shape_idx ON qualification_boundaries USING gist (shape);

CREATE INDEX qualification_jurisdictions_shape_idx ON qualification_jurisdictions USING gist (shape);

CREATE INDEX qualification_roads_shape_idx ON qualification_roads USING gist (shape);

CREATE INDEX qualification_zones_shape_idx ON qualification_zones USING gist (shape);

-- +goose Down
-- The fresh-only baseline must never discard retained records or weaken write guards.
-- +goose StatementBegin
DO $$ BEGIN
    RAISE EXCEPTION 'fresh database baseline cannot be downgraded';
END $$;
-- +goose StatementEnd
