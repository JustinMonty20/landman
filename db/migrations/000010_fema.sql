-- +goose Up
CREATE TABLE fema_releases (
    capture_id uuid NOT NULL,
    study_id text NOT NULL,
    product_id bigint NOT NULL,
    issued_at timestamp with time zone NOT NULL,
    catalog_effective_at timestamp with time zone NOT NULL,
    index_effective_date date,
    database_revision_date date,
    archive_sha256 text NOT NULL,
    source_srid integer NOT NULL,
    observed_at timestamp with time zone NOT NULL,
    CONSTRAINT fema_releases_source_srid_check CHECK ((source_srid = 4269)),
    CONSTRAINT fema_releases_study_id_check CHECK ((study_id = '37179C'::text)),
    CONSTRAINT fema_releases_pkey PRIMARY KEY (capture_id),
    CONSTRAINT fema_releases_capture_id_fkey FOREIGN KEY (capture_id) REFERENCES ingest_captures(id)
);

CREATE TABLE fema_release_head (
    study_id text NOT NULL,
    capture_id uuid NOT NULL,
    latest_observation_id uuid NOT NULL,
    latest_observed_at timestamp with time zone NOT NULL,
    CONSTRAINT fema_release_head_study_id_check CHECK ((study_id = '37179C'::text)),
    CONSTRAINT fema_release_head_pkey PRIMARY KEY (study_id),
    CONSTRAINT fema_release_head_capture_id_fkey FOREIGN KEY (capture_id) REFERENCES fema_releases(capture_id),
    CONSTRAINT fema_release_head_latest_observation_id_fkey FOREIGN KEY (latest_observation_id) REFERENCES ingest_captures(id)
);

CREATE TABLE fema_zones (
    capture_id uuid NOT NULL,
    source_id text NOT NULL,
    zone_code text NOT NULL,
    zone_subtype text NOT NULL,
    sfha_flag text NOT NULL,
    shape geometry(MultiPolygon,4269) NOT NULL,
    repaired boolean NOT NULL,
    repair_delta_m2 double precision NOT NULL,
    CONSTRAINT fema_zones_pkey PRIMARY KEY (capture_id, source_id),
    CONSTRAINT fema_zones_capture_id_fkey FOREIGN KEY (capture_id) REFERENCES fema_releases(capture_id)
);

CREATE TABLE fema_panels (
    capture_id uuid NOT NULL,
    source_id text NOT NULL,
    panel_number text NOT NULL,
    effective_date date,
    shape geometry(MultiPolygon,4269) NOT NULL,
    repaired boolean NOT NULL,
    repair_delta_m2 double precision NOT NULL,
    CONSTRAINT fema_panels_pkey PRIMARY KEY (capture_id, source_id),
    CONSTRAINT fema_panels_capture_id_fkey FOREIGN KEY (capture_id) REFERENCES fema_releases(capture_id)
);

CREATE TABLE fema_coverage (
    capture_id uuid NOT NULL,
    panel_extent geometry(MultiPolygon,4269) NOT NULL,
    mapped_extent geometry(MultiPolygon,4269) NOT NULL,
    panel_gap geometry(MultiPolygon,4269) NOT NULL,
    CONSTRAINT fema_coverage_pkey PRIMARY KEY (capture_id),
    CONSTRAINT fema_coverage_capture_id_fkey FOREIGN KEY (capture_id) REFERENCES fema_releases(capture_id)
);

CREATE INDEX fema_panels_shape_idx ON fema_panels USING gist (shape);

CREATE INDEX fema_zones_shape_idx ON fema_zones USING gist (shape);

-- +goose Down
-- The fresh-only baseline must never discard retained records or weaken write guards.
-- +goose StatementBegin
DO $$ BEGIN
    RAISE EXCEPTION 'fresh database baseline cannot be downgraded';
END $$;
-- +goose StatementEnd
