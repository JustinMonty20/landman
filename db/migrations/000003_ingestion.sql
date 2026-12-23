-- +goose Up
CREATE TABLE ingest_captures (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    source_name text NOT NULL,
    observed_at timestamp with time zone NOT NULL,
    manifest bytea NOT NULL,
    manifest_sha256 bytea NOT NULL,
    storage_mode text NOT NULL,
    registered_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    published_at timestamp with time zone,
    attempt_id uuid,
    attempt_kind text,
    CONSTRAINT ingest_capture_attempt_pair CHECK (((attempt_id IS NULL) = (attempt_kind IS NULL))),
    CONSTRAINT ingest_captures_manifest_sha256_check CHECK ((octet_length(manifest_sha256) = 32)),
    CONSTRAINT ingest_captures_storage_mode_check CHECK ((storage_mode = ANY (ARRAY['local'::text, 's3'::text]))),
    CONSTRAINT ingest_captures_pkey PRIMARY KEY (id),
    CONSTRAINT ingest_captures_attempt_id_fkey FOREIGN KEY (attempt_id) REFERENCES job_attempts(id)
);

CREATE TABLE ingest_replay_attempts (
    capture_id uuid NOT NULL,
    attempt_id uuid NOT NULL,
    CONSTRAINT ingest_replay_attempts_pkey PRIMARY KEY (capture_id, attempt_id),
    CONSTRAINT ingest_replay_attempts_attempt_id_fkey FOREIGN KEY (attempt_id) REFERENCES job_attempts(id),
    CONSTRAINT ingest_replay_attempts_capture_id_fkey FOREIGN KEY (capture_id) REFERENCES ingest_captures(id)
);

-- +goose StatementBegin
CREATE FUNCTION refuse_ingest_manifest_rewrite() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
 IF OLD.manifest IS DISTINCT FROM NEW.manifest OR OLD.manifest_sha256 IS DISTINCT FROM NEW.manifest_sha256 THEN
  RAISE EXCEPTION 'sealed capture manifest and digest are immutable';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd

CREATE INDEX ingest_captures_source_idx ON ingest_captures USING btree (source_name, observed_at DESC) WHERE
        (published_at IS NOT NULL);

CREATE TRIGGER ingest_manifest_immutable BEFORE UPDATE OF manifest, manifest_sha256 ON ingest_captures FOR EACH ROW
        EXECUTE FUNCTION refuse_ingest_manifest_rewrite();

-- +goose Down
-- The fresh-only baseline must never discard retained records or weaken write guards.
-- +goose StatementBegin
DO $$ BEGIN
    RAISE EXCEPTION 'fresh database baseline cannot be downgraded';
END $$;
-- +goose StatementEnd
