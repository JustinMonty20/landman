-- +goose Up
CREATE TABLE soil_map_units (
    map_unit_key text NOT NULL,
    map_unit_symbol text,
    map_unit_name text,
    area_symbol text,
    area_name text,
    fetched_at timestamp with time zone,
    CONSTRAINT soil_map_units_key_nonempty CHECK ((map_unit_key <> ''::text)),
    CONSTRAINT soil_map_units_pkey PRIMARY KEY (map_unit_key)
);

CREATE TABLE soil_polygons (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    county_id text NOT NULL,
    source_name text NOT NULL,
    object_id text NOT NULL,
    map_unit_key text NOT NULL,
    spatial_version double precision,
    survey_saved_on date,
    shape geometry NOT NULL,
    fetched_at timestamp with time zone NOT NULL,
    CONSTRAINT soil_polygons_county_check CHECK ((county_id = 'union'::text)),
    CONSTRAINT soil_polygons_srid_check CHECK ((st_srid(shape) = 3857)),
    CONSTRAINT soil_polygons_pkey PRIMARY KEY (id),
    CONSTRAINT soil_polygons_source_unique UNIQUE (county_id, source_name, object_id),
    CONSTRAINT soil_polygons_map_unit_key_fkey FOREIGN KEY (map_unit_key) REFERENCES soil_map_units(map_unit_key)
);

CREATE TABLE soil_polygon_parcels (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    soil_polygon_id uuid NOT NULL,
    parcel_id uuid NOT NULL,
    overlap_acres numeric NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT soil_polygon_parcels_acres_check CHECK ((overlap_acres > (0)::numeric)),
    CONSTRAINT soil_polygon_parcels_pair_unique UNIQUE (soil_polygon_id, parcel_id),
    CONSTRAINT soil_polygon_parcels_pkey PRIMARY KEY (id),
    CONSTRAINT soil_polygon_parcels_parcel_id_fkey FOREIGN KEY (parcel_id) REFERENCES parcels(id) ON DELETE CASCADE,
    CONSTRAINT soil_polygon_parcels_soil_polygon_id_fkey FOREIGN KEY (soil_polygon_id) REFERENCES soil_polygons(id)
        ON DELETE CASCADE
);

CREATE TABLE soil_polygon_sets (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    county_id text NOT NULL,
    source_name text NOT NULL,
    fetched_at timestamp with time zone DEFAULT now() NOT NULL,
    fingerprint text NOT NULL,
    CONSTRAINT soil_polygon_sets_id_county_id_source_name_key UNIQUE (id, county_id, source_name),
    CONSTRAINT soil_polygon_sets_pkey PRIMARY KEY (id)
);

CREATE TABLE soil_screening_runs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    county_id text NOT NULL,
    source_name text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    source_url text NOT NULL,
    method text NOT NULL,
    soil_set_id uuid,
    assessment_method text,
    fresh_until timestamp with time zone,
    CONSTRAINT soil_screening_runs_id_county_id_source_name_key UNIQUE (id, county_id, source_name),
    CONSTRAINT soil_screening_runs_pkey PRIMARY KEY (id),
    CONSTRAINT soil_screening_runs_soil_set_id_fkey FOREIGN KEY (soil_set_id) REFERENCES soil_polygon_sets(id)
);

CREATE TABLE soil_screening_heads (
    county_id text NOT NULL,
    source_name text NOT NULL,
    run_id uuid NOT NULL,
    refresh_failed_at timestamp with time zone,
    refresh_error text,
    CONSTRAINT soil_screening_heads_pkey PRIMARY KEY (county_id, source_name),
    CONSTRAINT soil_screening_heads_run_id_fkey FOREIGN KEY (run_id) REFERENCES soil_screening_runs(id)
);

CREATE TABLE soil_screening_members (
    run_id uuid NOT NULL,
    polygon_id uuid NOT NULL,
    CONSTRAINT soil_screening_members_pkey PRIMARY KEY (run_id, polygon_id),
    CONSTRAINT soil_screening_members_polygon_id_fkey FOREIGN KEY (polygon_id) REFERENCES soil_polygons(id),
    CONSTRAINT soil_screening_members_run_id_fkey FOREIGN KEY (run_id) REFERENCES soil_screening_runs(id)
);

CREATE TABLE soil_polygon_set_members (
    set_id uuid NOT NULL,
    polygon_id uuid NOT NULL,
    map_unit_key text NOT NULL,
    shape geometry(Geometry,3857) NOT NULL,
    spatial_version double precision,
    survey_saved_on date,
    CONSTRAINT soil_polygon_set_members_pkey PRIMARY KEY (set_id, polygon_id),
    CONSTRAINT soil_polygon_set_members_map_unit_key_fkey FOREIGN KEY (map_unit_key) REFERENCES soil_map_units(map_unit_key),
    CONSTRAINT soil_polygon_set_members_polygon_id_fkey FOREIGN KEY (polygon_id) REFERENCES soil_polygons(id),
    CONSTRAINT soil_polygon_set_members_set_id_fkey FOREIGN KEY (set_id) REFERENCES soil_polygon_sets(id)
);

CREATE TABLE soil_polygon_set_heads (
    county_id text NOT NULL,
    source_name text NOT NULL,
    set_id uuid NOT NULL,
    CONSTRAINT soil_polygon_set_heads_pkey PRIMARY KEY (county_id, source_name),
    CONSTRAINT soil_polygon_set_heads_set_id_county_id_source_name_fkey FOREIGN KEY (set_id, county_id, source_name)
        REFERENCES soil_polygon_sets(id, county_id, source_name)
);

CREATE TABLE soil_interpretation_keys (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    map_unit_key text NOT NULL,
    rule_key text NOT NULL,
    aggregation text NOT NULL,
    survey_version text,
    rule_version text,
    CONSTRAINT soil_interpretation_keys_pkey PRIMARY KEY (id),
    CONSTRAINT soil_interpretation_keys_map_unit_key_fkey FOREIGN KEY (map_unit_key) REFERENCES soil_map_units(map_unit_key)
);

CREATE TABLE soil_screening_ratings (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    run_id uuid NOT NULL,
    map_unit_key text NOT NULL,
    rule_key text NOT NULL,
    aggregation text NOT NULL,
    rating text,
    availability text NOT NULL,
    components jsonb NOT NULL,
    evidence jsonb NOT NULL,
    source_query text NOT NULL,
    fetched_at timestamp with time zone NOT NULL,
    provenance jsonb DEFAULT '{}'::jsonb NOT NULL,
    interpretation_id uuid,
    CONSTRAINT soil_screening_ratings_availability_check CHECK ((availability = ANY (ARRAY['rated'::text,
        'not-rated'::text, 'unavailable'::text]))),
    CONSTRAINT soil_screening_ratings_check CHECK ((((availability = 'rated'::text) AND (rating IS NOT NULL)) OR
        ((availability <> 'rated'::text) AND (rating IS NULL)))),
    CONSTRAINT soil_screening_ratings_pkey PRIMARY KEY (id),
    CONSTRAINT soil_screening_ratings_run_id_map_unit_key_rule_key_aggrega_key UNIQUE (run_id, map_unit_key,
        rule_key, aggregation),
    CONSTRAINT soil_screening_ratings_interpretation_id_fkey FOREIGN KEY (interpretation_id) REFERENCES soil_interpretation_keys(id),
    CONSTRAINT soil_screening_ratings_map_unit_key_fkey FOREIGN KEY (map_unit_key) REFERENCES soil_map_units(map_unit_key),
    CONSTRAINT soil_screening_ratings_run_id_fkey FOREIGN KEY (run_id) REFERENCES soil_screening_runs(id)
);

CREATE TABLE soil_screening_refresh_status (
    county_id text NOT NULL,
    source_name text NOT NULL,
    failed_at timestamp with time zone NOT NULL,
    error text NOT NULL,
    CONSTRAINT soil_screening_refresh_status_pkey PRIMARY KEY (county_id, source_name)
);

CREATE TABLE soil_assessment_keys (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    parcel_id uuid NOT NULL,
    CONSTRAINT soil_assessment_keys_parcel_id_key UNIQUE (parcel_id),
    CONSTRAINT soil_assessment_keys_pkey PRIMARY KEY (id),
    CONSTRAINT soil_assessment_keys_parcel_id_fkey FOREIGN KEY (parcel_id) REFERENCES parcels(id)
);

CREATE TABLE soil_parcel_assessments (
    run_id uuid NOT NULL,
    parcel_id uuid NOT NULL,
    geometry_fingerprint text NOT NULL,
    calculated_at timestamp with time zone DEFAULT now() NOT NULL,
    total_acres double precision,
    uncovered_acres double precision NOT NULL,
    ambiguous_acres double precision NOT NULL,
    CONSTRAINT soil_parcel_assessments_ambiguous_acres_check CHECK ((ambiguous_acres >= (0)::double precision)),
    CONSTRAINT soil_parcel_assessments_total_acres_check CHECK (((total_acres IS NULL) OR (total_acres > (0)::double precision))),
    CONSTRAINT soil_parcel_assessments_uncovered_acres_check CHECK ((uncovered_acres >= (0)::double precision)),
    CONSTRAINT soil_parcel_assessments_pkey PRIMARY KEY (run_id, parcel_id),
    CONSTRAINT soil_parcel_assessments_parcel_id_fkey FOREIGN KEY (parcel_id) REFERENCES parcels(id),
    CONSTRAINT soil_parcel_assessments_run_id_fkey FOREIGN KEY (run_id) REFERENCES soil_screening_runs(id)
);

CREATE TABLE soil_assessment_map_units (
    run_id uuid NOT NULL,
    parcel_id uuid NOT NULL,
    map_unit_key text NOT NULL,
    exclusive_acres double precision NOT NULL,
    mapped_acres double precision NOT NULL,
    polygon_ids uuid[] NOT NULL,
    CONSTRAINT soil_assessment_map_units_exclusive_acres_check CHECK ((exclusive_acres >= (0)::double precision)),
    CONSTRAINT soil_assessment_map_units_mapped_acres_check CHECK ((mapped_acres > (0)::double precision)),
    CONSTRAINT soil_assessment_map_units_pkey PRIMARY KEY (run_id, parcel_id, map_unit_key),
    CONSTRAINT soil_assessment_map_units_map_unit_key_fkey FOREIGN KEY (map_unit_key) REFERENCES soil_map_units(map_unit_key),
    CONSTRAINT soil_assessment_map_units_run_id_parcel_id_fkey FOREIGN KEY (run_id, parcel_id) REFERENCES
        soil_parcel_assessments(run_id, parcel_id)
);

CREATE TABLE soil_component_facts (
    run_id uuid NOT NULL,
    interpretation_id uuid NOT NULL,
    component_key text NOT NULL,
    sequence integer NOT NULL,
    name text NOT NULL,
    percent double precision,
    availability text,
    original_rating text,
    rating text,
    reason_key text,
    reason_name text,
    reason text,
    severity double precision,
    facts jsonb DEFAULT '{}'::jsonb NOT NULL,
    CONSTRAINT soil_component_facts_availability_check CHECK ((availability = ANY (ARRAY['rated'::text,
        'not-rated'::text, 'unavailable'::text]))),
    CONSTRAINT soil_component_facts_check CHECK ((((sequence = 0) AND (availability IS NOT NULL) AND (reason_key IS
        NULL)) OR ((sequence > 0) AND (availability IS NULL) AND (reason_key IS NOT NULL)))),
    CONSTRAINT soil_component_facts_percent_check CHECK (((percent >= (0)::double precision) AND (percent <=
        (100)::double precision))),
    CONSTRAINT soil_component_facts_sequence_check CHECK ((sequence >= 0)),
    CONSTRAINT soil_component_facts_severity_check CHECK (((severity >= (0)::double precision) AND (severity <=
        (1)::double precision))),
    CONSTRAINT soil_component_facts_pkey PRIMARY KEY (run_id, interpretation_id, component_key, sequence),
    CONSTRAINT soil_component_facts_interpretation_id_fkey FOREIGN KEY (interpretation_id) REFERENCES soil_interpretation_keys(id),
    CONSTRAINT soil_component_facts_run_id_fkey FOREIGN KEY (run_id) REFERENCES soil_screening_runs(id)
);

CREATE TABLE soil_measurements (
    run_id uuid NOT NULL,
    interpretation_id uuid NOT NULL,
    component_key text NOT NULL,
    kind text NOT NULL,
    source_key text NOT NULL,
    "position" integer NOT NULL,
    payload jsonb NOT NULL,
    CONSTRAINT soil_measurements_kind_check CHECK ((kind = ANY (ARRAY['water_table_depth'::text,
        'flood_frequency'::text, 'ponding_frequency'::text, 'linear_extensibility'::text, 'restriction_depth'::text]))),
    CONSTRAINT soil_measurements_pkey PRIMARY KEY (run_id, interpretation_id, component_key, kind, source_key),
    CONSTRAINT soil_measurements_interpretation_id_fkey FOREIGN KEY (interpretation_id) REFERENCES soil_interpretation_keys(id),
    CONSTRAINT soil_measurements_run_id_fkey FOREIGN KEY (run_id) REFERENCES soil_screening_runs(id)
);

CREATE TABLE soil_ingest_publications (
    capture_id uuid NOT NULL,
    source_name text NOT NULL,
    canonical_version text NOT NULL,
    canonical_digest text NOT NULL,
    normalized_version text NOT NULL,
    normalized_digest text NOT NULL,
    geometry_version text NOT NULL,
    geometry_digest text NOT NULL,
    change_cause text NOT NULL,
    published_set_id uuid,
    published_run_id uuid,
    observed_at timestamp with time zone NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    CONSTRAINT soil_ingest_publications_change_cause_check CHECK ((change_cause = ANY
        (ARRAY['source_observation'::text, 'normalization_correction'::text, 'offline_retry'::text]))),
    CONSTRAINT soil_ingest_publications_revision_check CHECK ((revision > 0)),
    CONSTRAINT soil_ingest_publications_pkey PRIMARY KEY (capture_id, revision),
    CONSTRAINT soil_ingest_publications_capture_id_fkey FOREIGN KEY (capture_id) REFERENCES ingest_captures(id),
    CONSTRAINT soil_ingest_publications_published_run_id_fkey FOREIGN KEY (published_run_id) REFERENCES soil_screening_runs(id),
    CONSTRAINT soil_ingest_publications_published_set_id_fkey FOREIGN KEY (published_set_id) REFERENCES soil_polygon_sets(id)
);

CREATE TABLE soil_screening_survey_dates (
    run_id uuid NOT NULL,
    polygon_id uuid NOT NULL,
    survey_saved_on date NOT NULL,
    CONSTRAINT soil_screening_survey_dates_pkey PRIMARY KEY (run_id, polygon_id),
    CONSTRAINT soil_screening_survey_dates_polygon_id_fkey FOREIGN KEY (polygon_id) REFERENCES soil_polygons(id),
    CONSTRAINT soil_screening_survey_dates_run_id_fkey FOREIGN KEY (run_id) REFERENCES soil_screening_runs(id)
);

CREATE INDEX soil_ingest_publications_source_idx ON soil_ingest_publications USING btree (source_name, observed_at DESC);

CREATE UNIQUE INDEX soil_interpretation_keys_revision_idx ON soil_interpretation_keys USING btree (map_unit_key,
        rule_key, aggregation, survey_version, rule_version) NULLS NOT DISTINCT;

CREATE INDEX soil_parcel_assessments_parcel_idx ON soil_parcel_assessments USING btree (parcel_id);

CREATE INDEX soil_polygon_parcels_parcel_id_idx ON soil_polygon_parcels USING btree (parcel_id);

CREATE INDEX soil_polygon_set_members_shape_idx ON soil_polygon_set_members USING gist (shape);

CREATE INDEX soil_polygons_map_unit_key_idx ON soil_polygons USING btree (map_unit_key);

CREATE INDEX soil_polygons_shape_gist_idx ON soil_polygons USING gist (shape);

CREATE INDEX soil_screening_members_polygon_idx ON soil_screening_members USING btree (polygon_id);

CREATE INDEX soil_screening_ratings_key_idx ON soil_screening_ratings USING btree (map_unit_key, rule_key);

-- +goose Down
-- The fresh-only baseline must never discard retained records or weaken write guards.
-- +goose StatementBegin
DO $$ BEGIN
    RAISE EXCEPTION 'fresh database baseline cannot be downgraded';
END $$;
-- +goose StatementEnd
