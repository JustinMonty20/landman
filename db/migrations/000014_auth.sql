-- +goose Up
CREATE TABLE app_users (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    google_subject text NOT NULL,
    email text NOT NULL,
    display_name text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    last_login_at timestamp with time zone DEFAULT now() NOT NULL,
    parcel_detail_fields text[] DEFAULT ARRAY['mapped_acres'::text, 'valuation_land'::text,
        'valuation_improvement'::text, 'valuation_total'::text, 'valuation_assessed'::text, 'owner_name'::text,
        'owner_mailing'::text, 'entity_indicator'::text, 'sale_count'::text, 'delinquent_total'::text,
        'tax_bill_count'::text, 'foreclosure_count'::text, 'vacancy_tier'::text, 'vacancy_reason'::text,
        'dwelling_reported'::text, 'footprint_count'::text, 'footprint_area_sqft'::text, 'building_value'::text,
        'soil_acres'::text, 'soil_septic'::text, 'soil_dwelling_without'::text, 'soil_dwelling_with'::text,
        'zoning_district'::text, 'zoning_jurisdiction'::text, 'zoning_unmapped'::text, 'road_distance'::text,
        'road_name'::text, 'road_status'::text, 'flood_unknown'::text, 'floodway_acres'::text, 'flood_zones'::text] NOT NULL,
    profile_image_url text DEFAULT ''::text NOT NULL,
    CONSTRAINT app_users_email_check CHECK (((email <> ''::text) AND (email = lower(email)))),
    CONSTRAINT app_users_google_subject_check CHECK ((google_subject <> ''::text)),
    CONSTRAINT app_users_parcel_detail_fields_check CHECK (((parcel_detail_fields <@ ARRAY['mapped_acres'::text,
        'valuation_land'::text, 'valuation_improvement'::text, 'valuation_total'::text, 'valuation_assessed'::text,
        'owner_name'::text, 'owner_mailing'::text, 'entity_indicator'::text, 'sale_count'::text, 'delinquent_total'::text,
        'tax_bill_count'::text, 'foreclosure_count'::text, 'vacancy_tier'::text, 'vacancy_reason'::text,
        'dwelling_reported'::text, 'footprint_count'::text, 'footprint_area_sqft'::text, 'building_value'::text,
        'soil_acres'::text, 'soil_septic'::text, 'soil_dwelling_without'::text, 'soil_dwelling_with'::text,
        'zoning_district'::text, 'zoning_jurisdiction'::text, 'zoning_unmapped'::text, 'road_distance'::text,
        'road_name'::text, 'road_status'::text, 'flood_unknown'::text, 'floodway_acres'::text, 'flood_zones'::text]) AND
        (array_position(parcel_detail_fields, NULL::text) IS NULL))),
    CONSTRAINT app_users_google_subject_key UNIQUE (google_subject),
    CONSTRAINT app_users_pkey PRIMARY KEY (id)
);

CREATE TABLE auth_login_attempts (
    state_hash bytea NOT NULL,
    nonce_hash bytea NOT NULL,
    pkce_verifier text NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    CONSTRAINT auth_login_attempts_nonce_hash_check CHECK ((octet_length(nonce_hash) = 32)),
    CONSTRAINT auth_login_attempts_state_hash_check CHECK ((octet_length(state_hash) = 32)),
    CONSTRAINT auth_login_attempts_pkey PRIMARY KEY (state_hash)
);

CREATE TABLE auth_sessions (
    token_hash bytea NOT NULL,
    user_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    CONSTRAINT auth_sessions_check CHECK ((expires_at > created_at)),
    CONSTRAINT auth_sessions_token_hash_check CHECK ((octet_length(token_hash) = 32)),
    CONSTRAINT auth_sessions_pkey PRIMARY KEY (token_hash),
    CONSTRAINT auth_sessions_user_id_fkey FOREIGN KEY (user_id) REFERENCES app_users(id) ON DELETE CASCADE
);

CREATE INDEX auth_login_attempts_expiry_idx ON auth_login_attempts USING btree (expires_at);

CREATE INDEX auth_sessions_expiry_idx ON auth_sessions USING btree (expires_at);

CREATE INDEX auth_sessions_user_idx ON auth_sessions USING btree (user_id);

-- +goose Down
-- The fresh-only baseline must never discard retained records or weaken write guards.
-- +goose StatementBegin
DO $$ BEGIN
    RAISE EXCEPTION 'fresh database baseline cannot be downgraded';
END $$;
-- +goose StatementEnd
