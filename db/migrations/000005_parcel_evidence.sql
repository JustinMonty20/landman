-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION parcel_boundary_usable(g geometry) RETURNS boolean
    LANGUAGE sql IMMUTABLE PARALLEL SAFE
    AS $$
 SELECT g IS NOT NULL AND ST_SRID(g)=3857 AND ST_NDims(g)=2
 AND ST_GeometryType(g) IN ('ST_Polygon','ST_MultiPolygon')
 AND NOT ST_IsEmpty(g) AND ST_IsValid(g,0)$$;
-- +goose StatementEnd

CREATE TABLE parcel_evidence_captures (
    artifact_id text NOT NULL,
    artifact_hash text NOT NULL,
    manifest jsonb NOT NULL,
    attempt_id uuid NOT NULL,
    attempt_kind text NOT NULL,
    registered_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    CONSTRAINT parcel_evidence_captures_artifact_hash_check CHECK ((artifact_hash ~ '^[0-9a-f]{64}$'::text)),
    CONSTRAINT parcel_evidence_captures_attempt_kind_check CHECK ((attempt_kind = ANY (ARRAY['full_scan'::text, 'reprocess'::text]))),
    CONSTRAINT parcel_evidence_captures_pkey PRIMARY KEY (artifact_id),
    CONSTRAINT parcel_evidence_captures_attempt_id_fkey FOREIGN KEY (attempt_id) REFERENCES job_attempts(id)
);

CREATE TABLE parcel_evidence_observations (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    county_id text DEFAULT 'union'::text NOT NULL,
    source_name text DEFAULT 'union_county_gis'::text NOT NULL,
    artifact_id text NOT NULL,
    observed_at timestamp with time zone NOT NULL,
    published_at timestamp with time zone DEFAULT now() NOT NULL,
    attempt_kind text NOT NULL,
    manifest jsonb NOT NULL,
    publication_kind text DEFAULT 'observed'::text NOT NULL,
    attempt_id uuid,
    CONSTRAINT parcel_evidence_observations_attempt_kind_check CHECK ((attempt_kind = ANY (ARRAY['full_scan'::text, 'reprocess'::text]))),
    CONSTRAINT parcel_evidence_observations_publication_kind_check CHECK ((publication_kind = ANY
        (ARRAY['observed'::text, 'offline_rebuild'::text, 'offline_retry'::text]))),
    CONSTRAINT parcel_evidence_observations_artifact_id_key UNIQUE (artifact_id),
    CONSTRAINT parcel_evidence_observations_pkey PRIMARY KEY (id),
    CONSTRAINT parcel_evidence_observations_attempt_id_fkey FOREIGN KEY (attempt_id) REFERENCES job_attempts(id)
);

CREATE TABLE parcel_evidence_current (
    county_id text NOT NULL,
    source_name text NOT NULL,
    source_parcel_id text NOT NULL,
    observation_id uuid NOT NULL,
    source_hash text NOT NULL,
    source_hash_version text NOT NULL,
    normalized_hash text NOT NULL,
    normalizer_version text NOT NULL,
    normalized_hash_version text NOT NULL,
    geometry_hash text NOT NULL,
    geometry_hash_version text NOT NULL,
    source_features jsonb NOT NULL,
    parcel_row_version text,
    CONSTRAINT parcel_evidence_current_geometry_hash_check CHECK ((geometry_hash ~ '^[0-9a-f]{64}$'::text)),
    CONSTRAINT parcel_evidence_current_normalized_hash_check CHECK ((normalized_hash ~ '^[0-9a-f]{64}$'::text)),
    CONSTRAINT parcel_evidence_current_source_hash_check CHECK ((source_hash ~ '^[0-9a-f]{64}$'::text)),
    CONSTRAINT parcel_evidence_current_pkey PRIMARY KEY (county_id, source_name, source_parcel_id),
    CONSTRAINT parcel_evidence_current_observation_id_fkey FOREIGN KEY (observation_id) REFERENCES parcel_evidence_observations(id)
);

CREATE TABLE parcel_evidence_history (
    id bigint GENERATED ALWAYS AS IDENTITY NOT NULL,
    county_id text NOT NULL,
    source_name text NOT NULL,
    source_parcel_id text NOT NULL,
    old_observation_id uuid,
    new_observation_id uuid NOT NULL,
    cause text NOT NULL,
    attempt_id uuid,
    normalized_hash_version text NOT NULL,
    old_normalized_hash_version text,
    geometry_hash_version text NOT NULL,
    old_geometry_hash_version text,
    source_hash_version text NOT NULL,
    old_source_hash_version text,
    normalizer_version text NOT NULL,
    old_normalizer_version text,
    old_source_hash text,
    new_source_hash text NOT NULL,
    old_normalized_hash text,
    new_normalized_hash text NOT NULL,
    old_geometry_hash text,
    new_geometry_hash text NOT NULL,
    old_fields jsonb,
    new_fields jsonb NOT NULL,
    changed_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT parcel_evidence_history_cause_check CHECK ((cause = ANY (ARRAY['source_observation'::text,
        'normalization_correction'::text, 'offline_rebuild'::text, 'offline_retry'::text]))),
    CONSTRAINT parcel_evidence_history_pkey PRIMARY KEY (id),
    CONSTRAINT parcel_evidence_history_attempt_id_fkey FOREIGN KEY (attempt_id) REFERENCES job_attempts(id),
    CONSTRAINT parcel_evidence_history_new_observation_id_fkey FOREIGN KEY (new_observation_id) REFERENCES parcel_evidence_observations(id),
    CONSTRAINT parcel_evidence_history_old_observation_id_fkey FOREIGN KEY (old_observation_id) REFERENCES parcel_evidence_observations(id)
);

CREATE TABLE parcel_derived_handoff (
    artifact_id text NOT NULL,
    requested_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    request_generation bigint DEFAULT 1 NOT NULL,
    screening_pending boolean DEFAULT true NOT NULL,
    qualification_pending boolean DEFAULT true NOT NULL,
    CONSTRAINT parcel_derived_handoff_pkey PRIMARY KEY (artifact_id),
    CONSTRAINT parcel_derived_handoff_artifact_id_fkey FOREIGN KEY (artifact_id) REFERENCES parcel_evidence_observations(artifact_id)
);

CREATE TABLE parcel_geometry_decisions (
    artifact_id text NOT NULL,
    source_parcel_id text NOT NULL,
    policy_version text NOT NULL,
    outcome text NOT NULL,
    object_ids bigint[] NOT NULL,
    geometry_hash text,
    prior_valid_shape geometry(Geometry,3857),
    prior_shape_at timestamp with time zone,
    CONSTRAINT parcel_geometry_decisions_check CHECK (((outcome = 'repaired'::text) = (geometry_hash IS NOT NULL))),
    CONSTRAINT parcel_geometry_decisions_check1 CHECK (((prior_valid_shape IS NULL) = (prior_shape_at IS NULL))),
    CONSTRAINT parcel_geometry_decisions_check2 CHECK (((outcome <> 'repaired'::text) OR (prior_valid_shape IS NULL))),
    CONSTRAINT parcel_geometry_decisions_geometry_hash_check CHECK ((geometry_hash ~ '^[0-9a-f]{64}$'::text)),
    CONSTRAINT parcel_geometry_decisions_object_ids_check CHECK ((cardinality(object_ids) > 0)),
    CONSTRAINT parcel_geometry_decisions_outcome_check CHECK ((outcome = ANY (ARRAY['repaired'::text,
        'invalid_geometry'::text, 'zero_movement_refused'::text]))),
    CONSTRAINT parcel_geometry_decisions_prior_valid_shape_check CHECK (((prior_valid_shape IS NULL) OR parcel_boundary_usable(prior_valid_shape))),
    CONSTRAINT parcel_geometry_decisions_pkey PRIMARY KEY (artifact_id, source_parcel_id, policy_version),
    CONSTRAINT parcel_geometry_decisions_artifact_id_fkey FOREIGN KEY (artifact_id) REFERENCES parcel_evidence_observations(artifact_id)
);

CREATE TABLE parcel_evidence_rejection_cutoff (
    county_id text NOT NULL,
    source_name text NOT NULL,
    source_parcel_id text NOT NULL,
    observed_at timestamp with time zone NOT NULL,
    artifact_id text NOT NULL,
    CONSTRAINT parcel_evidence_rejection_cutoff_pkey PRIMARY KEY (county_id, source_name, source_parcel_id)
);

CREATE TABLE parcel_source_object_identity (
    county_id text NOT NULL,
    source_name text NOT NULL,
    raw_key text NOT NULL,
    source_parcel_id text NOT NULL,
    observed_at timestamp with time zone NOT NULL,
    CONSTRAINT parcel_source_object_identity_pkey PRIMARY KEY (county_id, source_name, raw_key)
);

CREATE INDEX parcel_evidence_history_pid_idx ON parcel_evidence_history USING btree (county_id, source_name,
        source_parcel_id, changed_at);

CREATE INDEX parcel_geometry_decisions_source_parcel_id_idx ON parcel_geometry_decisions USING btree
        (source_parcel_id) WHERE (outcome <> 'repaired'::text);

-- +goose Down
-- The fresh-only baseline must never discard retained records or weaken write guards.
-- +goose StatementBegin
DO $$ BEGIN
    RAISE EXCEPTION 'fresh database baseline cannot be downgraded';
END $$;
-- +goose StatementEnd
