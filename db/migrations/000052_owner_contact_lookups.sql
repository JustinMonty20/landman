-- +goose Up
CREATE TABLE user_parcel_contact_lookups (
 user_id uuid NOT NULL,
 parcel_id uuid NOT NULL,
 id uuid NOT NULL DEFAULT gen_random_uuid(),
 request_id uuid NOT NULL,
 reservation_order bigint NOT NULL CHECK (reservation_order > 0),
 status text NOT NULL CHECK (status IN ('pending','success','no_matches','failed','unknown')),
 snapshot jsonb NOT NULL,
 error_code text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 finished_at timestamptz,
 PRIMARY KEY (user_id,parcel_id,id),
 UNIQUE (user_id,parcel_id,request_id),
 UNIQUE (user_id,parcel_id,reservation_order),
 FOREIGN KEY (user_id,parcel_id) REFERENCES user_parcels(user_id,parcel_id) ON DELETE CASCADE,
 CHECK ((status='pending' AND finished_at IS NULL) OR (status<>'pending' AND finished_at IS NOT NULL))
);
CREATE UNIQUE INDEX user_parcel_contact_one_pending ON user_parcel_contact_lookups(user_id,parcel_id) WHERE status='pending';
CREATE INDEX user_parcel_contact_history ON user_parcel_contact_lookups(user_id,parcel_id,reservation_order DESC);
CREATE TABLE user_parcel_contact_candidates (
 user_id uuid NOT NULL,
 parcel_id uuid NOT NULL,
 lookup_id uuid NOT NULL,
 position integer NOT NULL CHECK (position >= 0),
 contact jsonb NOT NULL,
 PRIMARY KEY (user_id,parcel_id,lookup_id,position),
 FOREIGN KEY (user_id,parcel_id,lookup_id) REFERENCES user_parcel_contact_lookups(user_id,parcel_id,id) ON DELETE CASCADE
);
-- +goose Down
DROP TABLE user_parcel_contact_candidates;
DROP TABLE user_parcel_contact_lookups;
