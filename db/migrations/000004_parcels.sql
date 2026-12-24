-- +goose Up
CREATE TABLE parcels (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    county_id text NOT NULL,
    county_code text NOT NULL,
    source_name text NOT NULL,
    source_parcel_id text NOT NULL,
    parcel_number text,
    account_number text,
    parcel_year smallint,
    current_name_1 text,
    current_name_2 text,
    tax_name_1 text,
    tax_name_2 text,
    tax_owner_id_1 text,
    tax_owner_id_2 text,
    mailing_line_1 text,
    mailing_line_2 text,
    mailing_city text,
    mailing_state text,
    mailing_postal_code text,
    situs_line_1 text,
    situs_line_2 text,
    situs_city text,
    situs_state text,
    situs_postal_code text,
    legal_description text,
    plat_book text,
    plat_page text,
    deed_book text,
    deed_page text,
    land_code text,
    land_type text,
    property_use text,
    subdivision text,
    mapped_acres numeric(14,6),
    gross_acres numeric(14,6),
    valued_acres numeric(14,6),
    valued_sqft numeric(16,2),
    year_built smallint,
    sqft numeric(14,2),
    basement text,
    quality_code text,
    structure text,
    structure_style text,
    valuation_land numeric(14,2),
    valuation_improvement numeric(14,2),
    valuation_total numeric(14,2),
    valuation_assessed numeric(14,2),
    shape geometry(Geometry,3857),
    srid integer DEFAULT 3857 NOT NULL,
    source_srid integer,
    source_area numeric(20,6),
    source_length numeric(20,6),
    source_extras jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT parcels_county_id_check CHECK ((county_id = 'union'::text)),
    CONSTRAINT parcels_nonnegative_area_check CHECK ((((mapped_acres IS NULL) OR (mapped_acres >= (0)::numeric)) AND
        ((gross_acres IS NULL) OR (gross_acres >= (0)::numeric)) AND ((valued_acres IS NULL) OR (valued_acres >=
        (0)::numeric)) AND ((valued_sqft IS NULL) OR (valued_sqft >= (0)::numeric)) AND ((sqft IS NULL) OR (sqft >=
        (0)::numeric)) AND ((source_area IS NULL) OR (source_area >= (0)::numeric)) AND ((source_length IS NULL) OR
        (source_length >= (0)::numeric)))),
    CONSTRAINT parcels_nonnegative_valuation_check CHECK ((((valuation_land IS NULL) OR (valuation_land >=
        (0)::numeric)) AND ((valuation_improvement IS NULL) OR (valuation_improvement >= (0)::numeric)) AND
        ((valuation_total IS NULL) OR (valuation_total >= (0)::numeric)) AND ((valuation_assessed IS NULL) OR
        (valuation_assessed >= (0)::numeric)))),
    CONSTRAINT parcels_parcel_year_check CHECK (((parcel_year IS NULL) OR ((parcel_year >= 1900) AND (parcel_year <= 2200)))),
    CONSTRAINT parcels_srid_matches_shape CHECK (((shape IS NULL) OR (st_srid(shape) = srid))),
    CONSTRAINT parcels_year_built_check CHECK (((year_built IS NULL) OR (year_built = 0) OR ((year_built >= 1600)
        AND (year_built <= 2200)))),
    CONSTRAINT parcels_pkey PRIMARY KEY (id),
    CONSTRAINT parcels_source_identity_unique UNIQUE (county_id, source_name, source_parcel_id)
);

CREATE TABLE parcel_sales (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    parcel_id uuid NOT NULL,
    sequence smallint NOT NULL,
    sale_date date,
    og_sale_date bigint,
    amount numeric(14,2),
    deed_book text,
    deed_page text,
    deed_type text,
    deed_quality text,
    grantor text,
    grantor_2 text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT parcel_sales_amount_nonnegative_check CHECK (((amount IS NULL) OR (amount >= (0)::numeric))),
    CONSTRAINT parcel_sales_sequence_check CHECK ((sequence > 0)),
    CONSTRAINT parcel_sales_parcel_sequence_unique UNIQUE (parcel_id, sequence),
    CONSTRAINT parcel_sales_pkey PRIMARY KEY (id),
    CONSTRAINT parcel_sales_parcel_id_fkey FOREIGN KEY (parcel_id) REFERENCES parcels(id) ON DELETE CASCADE
);

COMMENT ON COLUMN parcel_sales.sale_date IS 'Normalized sale calendar date from ArcGIS epoch milliseconds; time-of-day is intentionally not retained.';

COMMENT ON COLUMN parcel_sales.og_sale_date IS 'Original ArcGIS sale date value in Unix epoch milliseconds, retained for traceability.';

COMMENT ON COLUMN parcels.shape IS 'Geometry column. 3857 is the storage SRID. Writers transform into it before insert. source_srid is the native code.';

COMMENT ON COLUMN parcels.srid IS 'Storage SRID of parcels.shape. 3857 is the storage SRID. Writers transform into it. source_srid is the native code.';

CREATE INDEX parcel_sales_parcel_id_idx ON parcel_sales USING btree (parcel_id);

CREATE INDEX parcel_sales_sale_date_idx ON parcel_sales USING btree (sale_date);

CREATE INDEX parcels_account_number_idx ON parcels USING btree (account_number);

CREATE INDEX parcels_address_prefix_idx ON parcels USING btree (county_id, source_name, lower("left"(situs_line_1,
        80)) text_pattern_ops);

CREATE INDEX parcels_county_code_idx ON parcels USING btree (county_code);

CREATE INDEX parcels_county_id_idx ON parcels USING btree (county_id);

CREATE INDEX parcels_discovery_id_idx ON parcels USING btree (county_id, source_name, id) INCLUDE (mapped_acres);

CREATE INDEX parcels_number_prefix_idx ON parcels USING btree (county_id, source_name, lower("left"(parcel_number,
        80)) text_pattern_ops);

CREATE INDEX parcels_parcel_number_idx ON parcels USING btree (parcel_number);

CREATE INDEX parcels_shape_gist_idx ON parcels USING gist (shape);

CREATE INDEX parcels_source_extras_gin_idx ON parcels USING gin (source_extras);

CREATE INDEX parcels_source_parcel_id_idx ON parcels USING btree (source_parcel_id);

CREATE INDEX parcels_source_update_stamp_idx ON parcels USING btree (county_id, source_name, updated_at DESC);

-- +goose Down
-- The fresh-only baseline must never discard retained records or weaken write guards.
-- +goose StatementBegin
DO $$ BEGIN
    RAISE EXCEPTION 'fresh database baseline cannot be downgraded';
END $$;
-- +goose StatementEnd
