-- +goose Up
CREATE TABLE job_attempts (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    job_id text NOT NULL,
    started_at timestamp with time zone DEFAULT now() NOT NULL,
    finished_at timestamp with time zone,
    outcome text NOT NULL,
    processed_count integer DEFAULT 0 NOT NULL,
    quarantined_count integer DEFAULT 0 NOT NULL,
    error_text text,
    attempt_kind text DEFAULT 'full_scan'::text NOT NULL,
    CONSTRAINT job_attempts_attempt_kind_check CHECK ((attempt_kind = ANY (ARRAY['full_scan'::text,
        'reprocess'::text, 'replay'::text]))),
    CONSTRAINT job_attempts_outcome_check CHECK ((outcome = ANY (ARRAY['running'::text, 'success'::text,
        'success_with_quarantine'::text, 'failed'::text, 'interrupted'::text, 'skipped_overlap'::text, 'pending'::text]))),
    CONSTRAINT job_attempts_processed_count_check CHECK ((processed_count >= 0)),
    CONSTRAINT job_attempts_quarantined_count_check CHECK ((quarantined_count >= 0)),
    CONSTRAINT job_attempts_pkey PRIMARY KEY (id)
);

CREATE TABLE quarantined_records (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    job_id text NOT NULL,
    county_id text NOT NULL,
    source_name text NOT NULL,
    raw_record_key text NOT NULL,
    payload jsonb,
    payload_reference text,
    reason text NOT NULL,
    first_seen_at timestamp with time zone DEFAULT now() NOT NULL,
    last_seen_at timestamp with time zone DEFAULT now() NOT NULL,
    occurrence_count integer DEFAULT 1 NOT NULL,
    reprocessed_at timestamp with time zone,
    attempt_id uuid,
    source_parcel_id text,
    CONSTRAINT quarantined_records_occurrence_count_check CHECK ((occurrence_count > 0)),
    CONSTRAINT quarantined_records_payload_check CHECK (((payload IS NOT NULL) OR (payload_reference IS NOT NULL))),
    CONSTRAINT quarantined_records_payload_size_check CHECK (((payload IS NULL) OR (octet_length((payload)::text) <= 65536))),
    CONSTRAINT quarantined_records_identity_unique UNIQUE (job_id, raw_record_key, reason),
    CONSTRAINT quarantined_records_pkey PRIMARY KEY (id),
    CONSTRAINT quarantined_records_attempt_id_fkey FOREIGN KEY (attempt_id) REFERENCES job_attempts(id)
);

CREATE INDEX job_attempts_clean_full_idx ON job_attempts USING btree (job_id, finished_at DESC) WHERE ((outcome =
        'success'::text) AND (attempt_kind = 'full_scan'::text));

CREATE INDEX job_attempts_job_started_idx ON job_attempts USING btree (job_id, started_at DESC);

CREATE INDEX quarantined_records_pending_idx ON quarantined_records USING btree (job_id, last_seen_at DESC) WHERE
        (reprocessed_at IS NULL);

-- +goose Down
-- The fresh-only baseline must never discard retained records or weaken write guards.
-- +goose StatementBegin
DO $$ BEGIN
    RAISE EXCEPTION 'fresh database baseline cannot be downgraded';
END $$;
-- +goose StatementEnd
