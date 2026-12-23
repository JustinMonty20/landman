-- +goose Up
CREATE TABLE tax_delinquent_balances (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    county_id text NOT NULL,
    source_name text NOT NULL,
    parcel_id uuid NOT NULL,
    tax_year smallint NOT NULL,
    balance_due numeric(14,2) NOT NULL,
    primary_source text NOT NULL,
    source_url text NOT NULL,
    file_sha256 bytea NOT NULL,
    fetched_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT tax_delinquent_balances_balance_due_check CHECK ((balance_due >= (0)::numeric)),
    CONSTRAINT tax_delinquent_balances_county_id_check CHECK ((county_id = 'union'::text)),
    CONSTRAINT tax_delinquent_balances_primary_source_check CHECK ((primary_source = 'RE'::text)),
    CONSTRAINT tax_delinquent_balances_tax_year_check CHECK (((tax_year >= 1900) AND (tax_year <= 2200))),
    CONSTRAINT tax_delinquent_balances_county_id_source_name_parcel_id_tax_key UNIQUE (county_id, source_name,
        parcel_id, tax_year),
    CONSTRAINT tax_delinquent_balances_pkey PRIMARY KEY (id),
    CONSTRAINT tax_delinquent_balances_parcel_id_fkey FOREIGN KEY (parcel_id) REFERENCES parcels(id) ON DELETE CASCADE
);

CREATE TABLE tax_bills (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    county_id text NOT NULL,
    source_name text NOT NULL,
    parcel_id uuid NOT NULL,
    tax_year smallint NOT NULL,
    total_taxes numeric(14,2) NOT NULL,
    property_address text,
    taxpayer_name text,
    mailing_line text,
    mailing_city text,
    mailing_state text,
    mailing_postal_code text,
    source_url text NOT NULL,
    file_sha256 bytea NOT NULL,
    fetched_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT tax_bills_county_id_check CHECK ((county_id = 'union'::text)),
    CONSTRAINT tax_bills_tax_year_check CHECK (((tax_year >= 1900) AND (tax_year <= 2200))),
    CONSTRAINT tax_bills_total_taxes_check CHECK ((total_taxes >= (0)::numeric)),
    CONSTRAINT tax_bills_county_id_source_name_parcel_id_tax_year_key UNIQUE (county_id, source_name, parcel_id, tax_year),
    CONSTRAINT tax_bills_pkey PRIMARY KEY (id),
    CONSTRAINT tax_bills_parcel_id_fkey FOREIGN KEY (parcel_id) REFERENCES parcels(id) ON DELETE CASCADE
);

CREATE TABLE tax_foreclosure_cases (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    county_id text NOT NULL,
    source_name text NOT NULL,
    case_number text,
    parcel_set_sha256 bytea NOT NULL,
    legal_sha256 bytea NOT NULL,
    owner_name text,
    sale_on date,
    tax_year smallint,
    opening_bid numeric(14,2),
    current_bid numeric(14,2),
    upset_bid numeric(14,2),
    status text,
    redeemed boolean DEFAULT false NOT NULL,
    bidding_closed boolean DEFAULT false NOT NULL,
    source_url text NOT NULL,
    file_sha256 bytea NOT NULL,
    fetched_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    active boolean DEFAULT false NOT NULL,
    CONSTRAINT tax_foreclosure_cases_county_id_check CHECK ((county_id = 'union'::text)),
    CONSTRAINT tax_foreclosure_cases_current_bid_check CHECK ((current_bid >= (0)::numeric)),
    CONSTRAINT tax_foreclosure_cases_opening_bid_check CHECK ((opening_bid >= (0)::numeric)),
    CONSTRAINT tax_foreclosure_cases_tax_year_check CHECK (((tax_year >= 1900) AND (tax_year <= 2200))),
    CONSTRAINT tax_foreclosure_cases_upset_bid_check CHECK ((upset_bid >= (0)::numeric)),
    CONSTRAINT tax_foreclosure_cases_pkey PRIMARY KEY (id)
);

CREATE TABLE tax_foreclosure_parcels (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    case_id uuid NOT NULL,
    parcel_id uuid NOT NULL,
    tax_value numeric(14,2),
    situs_line text,
    legal_description text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT tax_foreclosure_parcels_tax_value_check CHECK ((tax_value >= (0)::numeric)),
    CONSTRAINT tax_foreclosure_parcels_case_id_parcel_id_key UNIQUE (case_id, parcel_id),
    CONSTRAINT tax_foreclosure_parcels_pkey PRIMARY KEY (id),
    CONSTRAINT tax_foreclosure_parcels_case_id_fkey FOREIGN KEY (case_id) REFERENCES tax_foreclosure_cases(id) ON
        DELETE CASCADE,
    CONSTRAINT tax_foreclosure_parcels_parcel_id_fkey FOREIGN KEY (parcel_id) REFERENCES parcels(id) ON DELETE CASCADE
);

CREATE TABLE tax_foreclosure_pipeline (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    county_id text NOT NULL,
    source_name text NOT NULL,
    parcel_id uuid NOT NULL,
    owner_name text,
    situs_line text,
    township text,
    acreage text,
    tax_value numeric(14,2),
    case_number text,
    sale_on date,
    schedule_text text,
    status text,
    redeemed boolean DEFAULT false NOT NULL,
    source_url text NOT NULL,
    file_sha256 bytea NOT NULL,
    fetched_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT tax_foreclosure_pipeline_county_id_check CHECK ((county_id = 'union'::text)),
    CONSTRAINT tax_foreclosure_pipeline_tax_value_check CHECK ((tax_value >= (0)::numeric)),
    CONSTRAINT tax_foreclosure_pipeline_county_id_source_name_parcel_id_key UNIQUE (county_id, source_name, parcel_id),
    CONSTRAINT tax_foreclosure_pipeline_pkey PRIMARY KEY (id),
    CONSTRAINT tax_foreclosure_pipeline_parcel_id_fkey FOREIGN KEY (parcel_id) REFERENCES parcels(id) ON DELETE CASCADE
);

CREATE TABLE tax_file_imports (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    county_id text NOT NULL,
    source_name text NOT NULL,
    publication_version text,
    source_url text NOT NULL,
    fetched_at timestamp with time zone NOT NULL,
    byte_size bigint NOT NULL,
    file_sha256 bytea NOT NULL,
    artifact_key text NOT NULL,
    storage_mode text NOT NULL,
    validation_result text NOT NULL,
    active boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    activated_at timestamp with time zone,
    CONSTRAINT tax_file_import_active_valid CHECK (((NOT active) OR (validation_result = 'valid'::text))),
    CONSTRAINT tax_file_import_portable_key CHECK ((artifact_key = ((('tax/'::text || source_name) ||
        '/sha256/'::text) || encode(file_sha256, 'hex'::text)))),
    CONSTRAINT tax_file_imports_byte_size_check CHECK ((byte_size >= 0)),
    CONSTRAINT tax_file_imports_file_sha256_check CHECK ((octet_length(file_sha256) = 32)),
    CONSTRAINT tax_file_imports_source_name_check CHECK ((source_name ~ '^[a-z][a-z0-9_-]*$'::text)),
    CONSTRAINT tax_file_imports_storage_mode_check CHECK ((storage_mode = ANY (ARRAY['s3'::text, 'local'::text]))),
    CONSTRAINT tax_file_imports_validation_result_check CHECK ((validation_result = ANY (ARRAY['valid'::text, 'invalid'::text]))),
    CONSTRAINT tax_file_imports_county_id_source_name_source_url_file_sha2_key UNIQUE (county_id, source_name,
        source_url, file_sha256, fetched_at),
    CONSTRAINT tax_file_imports_pkey PRIMARY KEY (id)
);

CREATE TABLE tax_ingest_publications (
    source_name text NOT NULL,
    source_url text NOT NULL,
    capture_id uuid NOT NULL,
    byte_sha256 bytea NOT NULL,
    canonical_sha256 bytea NOT NULL,
    canonical_version text NOT NULL,
    normalized_sha256 bytea NOT NULL,
    normalization_version text NOT NULL,
    CONSTRAINT tax_ingest_publications_byte_sha256_check CHECK ((octet_length(byte_sha256) = 32)),
    CONSTRAINT tax_ingest_publications_canonical_sha256_check CHECK ((octet_length(canonical_sha256) = 32)),
    CONSTRAINT tax_ingest_publications_normalized_sha256_check CHECK ((octet_length(normalized_sha256) = 32)),
    CONSTRAINT tax_ingest_publications_pkey PRIMARY KEY (source_name),
    CONSTRAINT tax_ingest_publications_capture_id_fkey FOREIGN KEY (capture_id) REFERENCES ingest_captures(id)
);

CREATE TABLE tax_ingest_history (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    source_name text NOT NULL,
    capture_id uuid,
    table_name text NOT NULL,
    record_id uuid NOT NULL,
    cause text NOT NULL,
    before_value jsonb,
    after_value jsonb,
    changed_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    CONSTRAINT tax_ingest_history_cause_check CHECK ((cause = ANY (ARRAY['source_observation'::text,
        'normalization_correction'::text, 'offline_retry'::text]))),
    CONSTRAINT tax_ingest_history_pkey PRIMARY KEY (id),
    CONSTRAINT tax_ingest_history_capture_id_fkey FOREIGN KEY (capture_id) REFERENCES ingest_captures(id)
);

CREATE TABLE tax_latest_observations (
    source_name text NOT NULL,
    capture_id uuid NOT NULL,
    observed_at timestamp with time zone NOT NULL,
    CONSTRAINT tax_latest_observations_pkey PRIMARY KEY (source_name),
    CONSTRAINT tax_latest_observations_capture_id_fkey FOREIGN KEY (capture_id) REFERENCES ingest_captures(id)
);

CREATE TABLE tax_unmatched_records (
    id bigint GENERATED ALWAYS AS IDENTITY NOT NULL,
    import_id uuid NOT NULL,
    capture_id uuid,
    parcel_key text NOT NULL,
    tax_year smallint NOT NULL,
    reason text DEFAULT 'parcel_not_found'::text NOT NULL,
    recorded_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT tax_unmatched_records_parcel_key_check CHECK ((parcel_key <> ''::text)),
    CONSTRAINT tax_unmatched_records_reason_check CHECK ((reason = 'parcel_not_found'::text)),
    CONSTRAINT tax_unmatched_records_tax_year_check CHECK (((tax_year = 0) OR ((tax_year >= 1900) AND (tax_year <= 2200)))),
    CONSTRAINT tax_unmatched_records_import_id_parcel_key_tax_year_key UNIQUE (import_id, parcel_key, tax_year),
    CONSTRAINT tax_unmatched_records_pkey PRIMARY KEY (id),
    CONSTRAINT tax_unmatched_records_capture_id_fkey FOREIGN KEY (capture_id) REFERENCES ingest_captures(id),
    CONSTRAINT tax_unmatched_records_import_id_fkey FOREIGN KEY (import_id) REFERENCES tax_file_imports(id) ON
        DELETE CASCADE
);

-- +goose StatementBegin
CREATE FUNCTION record_tax_ingest_change() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    previous JSONB;
    current_value JSONB;
    source TEXT;
    record UUID;
    reason TEXT;
    capture TEXT;
BEGIN
    IF TG_OP <> 'INSERT' THEN
        previous := to_jsonb(OLD) - ARRAY['file_sha256','source_url','fetched_at','created_at','updated_at'];
    END IF;
    IF TG_OP <> 'DELETE' THEN
        current_value := to_jsonb(NEW) - ARRAY['file_sha256','source_url','fetched_at','created_at','updated_at'];
    END IF;
    IF previous IS NOT DISTINCT FROM current_value THEN
        RETURN COALESCE(NEW, OLD);
    END IF;
    IF TG_OP = 'DELETE' THEN
        record := OLD.id;
        IF TG_TABLE_NAME <> 'tax_foreclosure_parcels' THEN source := OLD.source_name; END IF;
    ELSE
        record := NEW.id;
        IF TG_TABLE_NAME <> 'tax_foreclosure_parcels' THEN source := NEW.source_name; END IF;
    END IF;
    IF TG_TABLE_NAME = 'tax_foreclosure_parcels' THEN
        SELECT source_name INTO source FROM tax_foreclosure_cases
        WHERE id = CASE WHEN TG_OP = 'DELETE' THEN OLD.case_id ELSE NEW.case_id END;
    END IF;
    IF source IS NULL THEN source := 'union_foreclosure'; END IF;
    reason := current_setting('landman.tax_change_cause', true);
    capture := current_setting('landman.tax_capture_id', true);
    IF reason IS NULL OR reason = '' THEN reason := 'source_observation'; END IF;
    INSERT INTO tax_ingest_history (source_name,capture_id,table_name,record_id,cause,before_value,after_value)
    VALUES (source,NULLIF(capture, '')::uuid,TG_TABLE_NAME,record,reason,previous,current_value);
    RETURN COALESCE(NEW, OLD);
END $$;
-- +goose StatementEnd

CREATE VIEW tax_owed AS
SELECT d.parcel_id,d.tax_year,SUM(d.balance_due) AS balance_due
FROM tax_delinquent_balances d
WHERE d.balance_due > 0
GROUP BY d.parcel_id,d.tax_year;

CREATE INDEX tax_bills_parcel_year_idx ON tax_bills USING btree (parcel_id, tax_year);

CREATE INDEX tax_delinquent_balances_parcel_year_idx ON tax_delinquent_balances USING btree (parcel_id, tax_year);

CREATE UNIQUE INDEX tax_file_imports_one_active ON tax_file_imports USING btree (county_id, source_name) WHERE active;

CREATE UNIQUE INDEX tax_foreclosure_cases_number_idx ON tax_foreclosure_cases USING btree (county_id, source_name,
        case_number) WHERE (case_number IS NOT NULL);

CREATE UNIQUE INDEX tax_foreclosure_cases_unnumbered_idx ON tax_foreclosure_cases USING btree (county_id,
        source_name, parcel_set_sha256, legal_sha256) WHERE (case_number IS NULL);

CREATE INDEX tax_foreclosure_parcels_parcel_idx ON tax_foreclosure_parcels USING btree (parcel_id, case_id);

CREATE INDEX tax_foreclosure_pipeline_parcel_idx ON tax_foreclosure_pipeline USING btree (parcel_id);

CREATE INDEX tax_ingest_history_record_idx ON tax_ingest_history USING btree (table_name, record_id, changed_at);

CREATE INDEX tax_unmatched_records_page ON tax_unmatched_records USING btree (import_id, id);

CREATE TRIGGER tax_bills_history AFTER INSERT OR DELETE OR UPDATE ON tax_bills FOR EACH ROW EXECUTE FUNCTION record_tax_ingest_change();

CREATE TRIGGER tax_delinquent_history AFTER INSERT OR DELETE OR UPDATE ON tax_delinquent_balances FOR EACH ROW
        EXECUTE FUNCTION record_tax_ingest_change();

CREATE TRIGGER tax_foreclosure_cases_history AFTER INSERT OR DELETE OR UPDATE ON tax_foreclosure_cases FOR EACH ROW
        EXECUTE FUNCTION record_tax_ingest_change();

CREATE TRIGGER tax_foreclosure_parcels_history AFTER INSERT OR DELETE OR UPDATE ON tax_foreclosure_parcels FOR EACH
        ROW EXECUTE FUNCTION record_tax_ingest_change();

CREATE TRIGGER tax_foreclosure_pipeline_history AFTER INSERT OR DELETE OR UPDATE ON tax_foreclosure_pipeline FOR
        EACH ROW EXECUTE FUNCTION record_tax_ingest_change();

-- +goose Down
-- The fresh-only baseline must never discard retained records or weaken write guards.
-- +goose StatementBegin
DO $$ BEGIN
    RAISE EXCEPTION 'fresh database baseline cannot be downgraded';
END $$;
-- +goose StatementEnd
