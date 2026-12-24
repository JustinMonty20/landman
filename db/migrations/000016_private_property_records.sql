-- +goose Up
CREATE TABLE user_parcel_contact_lookups (
    user_id uuid NOT NULL,
    parcel_id uuid NOT NULL,
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    request_id uuid NOT NULL,
    reservation_order bigint NOT NULL,
    status text NOT NULL,
    snapshot jsonb NOT NULL,
    error_code text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    finished_at timestamp with time zone,
    CONSTRAINT user_parcel_contact_lookups_check CHECK ((((status = 'pending'::text) AND (finished_at IS NULL)) OR
        ((status <> 'pending'::text) AND (finished_at IS NOT NULL)))),
    CONSTRAINT user_parcel_contact_lookups_reservation_order_check CHECK ((reservation_order > 0)),
    CONSTRAINT user_parcel_contact_lookups_status_check CHECK ((status = ANY (ARRAY['pending'::text,
        'success'::text, 'no_matches'::text, 'failed'::text, 'unknown'::text]))),
    CONSTRAINT user_parcel_contact_lookups_pkey PRIMARY KEY (user_id, parcel_id, id),
    CONSTRAINT user_parcel_contact_lookups_user_id_parcel_id_request_id_key UNIQUE (user_id, parcel_id, request_id),
    CONSTRAINT user_parcel_contact_lookups_user_id_parcel_id_reservation_o_key UNIQUE (user_id, parcel_id, reservation_order),
    CONSTRAINT user_parcel_contact_lookups_user_id_parcel_id_fkey FOREIGN KEY (user_id, parcel_id) REFERENCES
        user_parcels(user_id, parcel_id) ON DELETE CASCADE
);

CREATE TABLE user_parcel_contact_candidates (
    user_id uuid NOT NULL,
    parcel_id uuid NOT NULL,
    lookup_id uuid NOT NULL,
    "position" integer NOT NULL,
    contact jsonb NOT NULL,
    CONSTRAINT user_parcel_contact_candidates_position_check CHECK (("position" >= 0)),
    CONSTRAINT user_parcel_contact_candidates_pkey PRIMARY KEY (user_id, parcel_id, lookup_id, "position"),
    CONSTRAINT user_parcel_contact_candidates_user_id_parcel_id_lookup_id_fkey FOREIGN KEY (user_id, parcel_id,
        lookup_id) REFERENCES user_parcel_contact_lookups(user_id, parcel_id, id) ON DELETE CASCADE
);

CREATE TABLE user_parcel_record_settings (
    user_id uuid NOT NULL,
    parcel_id uuid NOT NULL,
    enabled boolean DEFAULT false NOT NULL,
    interval_minutes integer,
    next_due_at timestamp with time zone,
    revision bigint DEFAULT 1 NOT NULL,
    spatialest_paused boolean DEFAULT false NOT NULL,
    devnet_paused boolean DEFAULT false NOT NULL,
    spatialest_last_success_at timestamp with time zone,
    devnet_last_success_at timestamp with time zone,
    reviewed_change_id bigint DEFAULT 0 NOT NULL,
    CONSTRAINT user_parcel_record_settings_check CHECK (((enabled AND (interval_minutes IS NOT NULL) AND
        (next_due_at IS NOT NULL)) OR ((NOT enabled) AND (next_due_at IS NULL)))),
    CONSTRAINT user_parcel_record_settings_interval_minutes_check CHECK (((interval_minutes >= 1440) AND
        (interval_minutes <= 129600))),
    CONSTRAINT user_parcel_record_settings_pkey PRIMARY KEY (user_id, parcel_id),
    CONSTRAINT user_parcel_record_settings_user_id_parcel_id_fkey FOREIGN KEY (user_id, parcel_id) REFERENCES
        user_parcels(user_id, parcel_id) ON DELETE CASCADE
);

CREATE TABLE user_parcel_record_operations (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    parcel_id uuid NOT NULL,
    favorite_revision bigint NOT NULL,
    trigger text NOT NULL,
    status text DEFAULT 'queued'::text NOT NULL,
    lease_token uuid,
    lease_version bigint DEFAULT 0 NOT NULL,
    lease_until timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    finished_at timestamp with time zone,
    devnet_history_fingerprint bytea,
    CONSTRAINT user_parcel_record_operations_devnet_history_fingerprint_check CHECK (((devnet_history_fingerprint IS
        NULL) OR (octet_length(devnet_history_fingerprint) = 32))),
    CONSTRAINT user_parcel_record_operations_status_check CHECK ((status = ANY (ARRAY['queued'::text,
        'running'::text, 'complete'::text, 'partial'::text, 'stale'::text]))),
    CONSTRAINT user_parcel_record_operations_trigger_check CHECK ((trigger = ANY (ARRAY['manual'::text, 'schedule'::text]))),
    CONSTRAINT user_parcel_record_operations_pkey PRIMARY KEY (id),
    CONSTRAINT user_parcel_record_operations_user_id_parcel_id_fkey FOREIGN KEY (user_id, parcel_id) REFERENCES
        user_parcels(user_id, parcel_id) ON DELETE CASCADE
);

CREATE TABLE user_parcel_record_attempts (
    id bigint GENERATED ALWAYS AS IDENTITY NOT NULL,
    operation_id uuid NOT NULL,
    user_id uuid NOT NULL,
    parcel_id uuid NOT NULL,
    source text NOT NULL,
    source_year integer,
    claim_version bigint NOT NULL,
    status text NOT NULL,
    stage text NOT NULL,
    safe_error text DEFAULT ''::text NOT NULL,
    attempted_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT user_parcel_record_attempts_source_check CHECK ((source = ANY (ARRAY['spatialest'::text, 'devnet'::text]))),
    CONSTRAINT user_parcel_record_attempts_source_year_check CHECK (((source_year >= 1800) AND (source_year <= 2200))),
    CONSTRAINT user_parcel_record_attempts_status_check CHECK ((status = ANY (ARRAY['success'::text, 'failed'::text,
        'denied'::text, 'incomplete'::text]))),
    CONSTRAINT user_parcel_record_attempts_operation_id_source_source_year_key UNIQUE NULLS NOT DISTINCT
        (operation_id, source, source_year),
    CONSTRAINT user_parcel_record_attempts_pkey PRIMARY KEY (id),
    CONSTRAINT user_parcel_record_attempts_operation_id_fkey FOREIGN KEY (operation_id) REFERENCES
        user_parcel_record_operations(id) ON DELETE CASCADE,
    CONSTRAINT user_parcel_record_attempts_user_id_parcel_id_fkey FOREIGN KEY (user_id, parcel_id) REFERENCES
        user_parcels(user_id, parcel_id) ON DELETE CASCADE
);

CREATE TABLE user_parcel_record_snapshots (
    id bigint GENERATED ALWAYS AS IDENTITY NOT NULL,
    user_id uuid NOT NULL,
    parcel_id uuid NOT NULL,
    source text NOT NULL,
    source_year integer,
    observed_at timestamp with time zone DEFAULT now() NOT NULL,
    source_date text DEFAULT ''::text NOT NULL,
    parser_version integer NOT NULL,
    fingerprint bytea NOT NULL,
    facts jsonb NOT NULL,
    evidence bytea NOT NULL,
    evidence_sha256 bytea NOT NULL,
    CONSTRAINT user_parcel_record_snapshots_evidence_check CHECK (((octet_length(evidence) >= 1) AND
        (octet_length(evidence) <= 2097152))),
    CONSTRAINT user_parcel_record_snapshots_evidence_sha256_check CHECK ((octet_length(evidence_sha256) = 32)),
    CONSTRAINT user_parcel_record_snapshots_fingerprint_check CHECK ((octet_length(fingerprint) = 32)),
    CONSTRAINT user_parcel_record_snapshots_source_check CHECK ((source = ANY (ARRAY['spatialest'::text,
        'devnet'::text, 'devnet_history'::text]))),
    CONSTRAINT user_parcel_record_snapshots_source_year_check CHECK (((source_year >= 1800) AND (source_year <= 2200))),
    CONSTRAINT user_parcel_record_snapshots_pkey PRIMARY KEY (id),
    CONSTRAINT user_parcel_record_snapshots_user_id_parcel_id_fkey FOREIGN KEY (user_id, parcel_id) REFERENCES
        user_parcels(user_id, parcel_id) ON DELETE CASCADE
);

CREATE TABLE user_parcel_record_changes (
    id bigint GENERATED ALWAYS AS IDENTITY NOT NULL,
    user_id uuid NOT NULL,
    parcel_id uuid NOT NULL,
    snapshot_id bigint NOT NULL,
    source text NOT NULL,
    source_year integer,
    field text NOT NULL,
    old_value jsonb NOT NULL,
    new_value jsonb NOT NULL,
    changed_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT user_parcel_record_changes_source_check CHECK ((source = ANY (ARRAY['spatialest'::text,
        'devnet'::text, 'devnet_history'::text]))),
    CONSTRAINT user_parcel_record_changes_source_year_check CHECK (((source_year >= 1800) AND (source_year <= 2200))),
    CONSTRAINT user_parcel_record_changes_pkey PRIMARY KEY (id),
    CONSTRAINT user_parcel_record_changes_snapshot_id_fkey FOREIGN KEY (snapshot_id) REFERENCES
        user_parcel_record_snapshots(id) ON DELETE CASCADE,
    CONSTRAINT user_parcel_record_changes_user_id_parcel_id_fkey FOREIGN KEY (user_id, parcel_id) REFERENCES
        user_parcels(user_id, parcel_id) ON DELETE CASCADE
);

CREATE INDEX user_parcel_contact_history ON user_parcel_contact_lookups USING btree (user_id, parcel_id,
        reservation_order DESC);

CREATE UNIQUE INDEX user_parcel_contact_one_pending ON user_parcel_contact_lookups USING btree (user_id, parcel_id)
        WHERE (status = 'pending'::text);

CREATE UNIQUE INDEX user_parcel_record_active ON user_parcel_record_operations USING btree (user_id, parcel_id)
        WHERE (status = ANY (ARRAY['queued'::text, 'running'::text]));

CREATE INDEX user_parcel_record_change_page ON user_parcel_record_changes USING btree (user_id, parcel_id, id DESC);

CREATE INDEX user_parcel_record_due ON user_parcel_record_settings USING btree (next_due_at) WHERE enabled;

CREATE INDEX user_parcel_record_latest ON user_parcel_record_snapshots USING btree (user_id, parcel_id, source,
        source_year, id DESC);

CREATE INDEX user_parcel_record_queue ON user_parcel_record_operations USING btree (created_at) WHERE (status = ANY
        (ARRAY['queued'::text, 'running'::text]));

-- +goose Down
-- The fresh-only baseline must never discard retained records or weaken write guards.
-- +goose StatementBegin
DO $$ BEGIN
    RAISE EXCEPTION 'fresh database baseline cannot be downgraded';
END $$;
-- +goose StatementEnd
