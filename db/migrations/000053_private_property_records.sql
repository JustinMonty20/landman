-- +goose Up
CREATE TABLE user_parcel_record_settings (
 user_id uuid NOT NULL, parcel_id uuid NOT NULL,
 enabled boolean NOT NULL DEFAULT false,
 interval_minutes integer CHECK (interval_minutes BETWEEN 1440 AND 129600),
 next_due_at timestamptz,
 revision bigint NOT NULL DEFAULT 1,
 spatialest_paused boolean NOT NULL DEFAULT false,
 devnet_paused boolean NOT NULL DEFAULT false,
 spatialest_last_success_at timestamptz,
 devnet_last_success_at timestamptz,
 reviewed_change_id bigint NOT NULL DEFAULT 0,
 PRIMARY KEY (user_id,parcel_id),
 FOREIGN KEY (user_id,parcel_id) REFERENCES user_parcels(user_id,parcel_id) ON DELETE CASCADE,
 CHECK ((enabled AND interval_minutes IS NOT NULL AND next_due_at IS NOT NULL) OR (NOT enabled AND next_due_at IS NULL))
);
CREATE INDEX user_parcel_record_due ON user_parcel_record_settings(next_due_at) WHERE enabled;
CREATE TABLE user_parcel_record_operations (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 user_id uuid NOT NULL, parcel_id uuid NOT NULL,
 favorite_revision bigint NOT NULL,
 trigger text NOT NULL CHECK (trigger IN ('manual','schedule')),
 status text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','running','complete','partial','stale')),
 lease_token uuid,
 lease_version bigint NOT NULL DEFAULT 0,
 lease_until timestamptz,
 created_at timestamptz NOT NULL DEFAULT now(), finished_at timestamptz,
 FOREIGN KEY (user_id,parcel_id) REFERENCES user_parcels(user_id,parcel_id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX user_parcel_record_active ON user_parcel_record_operations(user_id,parcel_id) WHERE status IN ('queued','running');
CREATE INDEX user_parcel_record_queue ON user_parcel_record_operations(created_at) WHERE status IN ('queued','running');
CREATE TABLE user_parcel_record_attempts (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 operation_id uuid NOT NULL REFERENCES user_parcel_record_operations(id) ON DELETE CASCADE,
 user_id uuid NOT NULL, parcel_id uuid NOT NULL,
 source text NOT NULL CHECK (source IN ('spatialest','devnet')),
 source_year integer CHECK (source_year BETWEEN 1800 AND 2200),
 claim_version bigint NOT NULL,
 status text NOT NULL CHECK (status IN ('success','failed','denied','incomplete')),
 stage text NOT NULL, safe_error text NOT NULL DEFAULT '',
 attempted_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE NULLS NOT DISTINCT (operation_id,source,source_year),
 FOREIGN KEY (user_id,parcel_id) REFERENCES user_parcels(user_id,parcel_id) ON DELETE CASCADE
);
CREATE TABLE user_parcel_record_snapshots (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 user_id uuid NOT NULL, parcel_id uuid NOT NULL,
 source text NOT NULL CHECK (source IN ('spatialest','devnet','devnet_history')),
 source_year integer CHECK (source_year BETWEEN 1800 AND 2200),
 observed_at timestamptz NOT NULL DEFAULT now(),
 source_date text NOT NULL DEFAULT '', parser_version integer NOT NULL,
 fingerprint bytea NOT NULL CHECK (octet_length(fingerprint)=32),
 facts jsonb NOT NULL,
 evidence bytea NOT NULL CHECK (octet_length(evidence) BETWEEN 1 AND 2097152),
 evidence_sha256 bytea NOT NULL CHECK (octet_length(evidence_sha256)=32),
 FOREIGN KEY (user_id,parcel_id) REFERENCES user_parcels(user_id,parcel_id) ON DELETE CASCADE
);
CREATE INDEX user_parcel_record_latest ON user_parcel_record_snapshots(user_id,parcel_id,source,source_year,id DESC);
CREATE TABLE user_parcel_record_changes (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 user_id uuid NOT NULL, parcel_id uuid NOT NULL,
 snapshot_id bigint NOT NULL REFERENCES user_parcel_record_snapshots(id) ON DELETE CASCADE,
 source text NOT NULL CHECK (source IN ('spatialest','devnet','devnet_history')),
 source_year integer CHECK (source_year BETWEEN 1800 AND 2200),
 field text NOT NULL,
 old_value jsonb NOT NULL, new_value jsonb NOT NULL,
 changed_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY (user_id,parcel_id) REFERENCES user_parcels(user_id,parcel_id) ON DELETE CASCADE
);
CREATE INDEX user_parcel_record_change_page ON user_parcel_record_changes(user_id,parcel_id,id DESC);
-- +goose Down
DROP TABLE user_parcel_record_changes;
DROP TABLE user_parcel_record_snapshots;
DROP TABLE user_parcel_record_attempts;
DROP TABLE user_parcel_record_operations;
DROP TABLE user_parcel_record_settings;
