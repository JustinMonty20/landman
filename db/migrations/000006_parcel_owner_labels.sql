-- +goose Up
CREATE TABLE parcel_owner_labels (
    parcel_id uuid NOT NULL,
    out_of_state_mailing text NOT NULL,
    entity_name_indicator text NOT NULL,
    corporate_name_indicator text NOT NULL,
    mailing_state text,
    matched_suffix text,
    matched_owner_line smallint,
    classified_at timestamp with time zone NOT NULL,
    estate_heirs_name_indicator text DEFAULT 'unknown'::text NOT NULL,
    estate_heirs_matched_term text,
    estate_heirs_owner_line smallint,
    classifier_version smallint DEFAULT 0 NOT NULL,
    CONSTRAINT owner_classifier_version CHECK (((classifier_version = 1) OR ((classifier_version = 0) AND
        (estate_heirs_name_indicator = 'unknown'::text) AND (estate_heirs_matched_term IS NULL) AND (estate_heirs_owner_line
        IS NULL)))),
    CONSTRAINT owner_corporate_subset CHECK (((corporate_name_indicator <> 'matched'::text) OR
        (entity_name_indicator = 'matched'::text))),
    CONSTRAINT owner_estate_heirs_evidence CHECK ((((estate_heirs_name_indicator = 'matched'::text) AND
        (estate_heirs_matched_term IS NOT NULL) AND (estate_heirs_owner_line IS NOT NULL) AND (estate_heirs_matched_term =
        ANY (ARRAY['ESTATE OF'::text, 'ESTATE'::text, 'HEIR'::text, 'HEIRS'::text])) AND (estate_heirs_owner_line = ANY
        (ARRAY[1, 2]))) OR ((estate_heirs_name_indicator = ANY (ARRAY['not_detected'::text, 'unknown'::text])) AND
        (estate_heirs_matched_term IS NULL) AND (estate_heirs_owner_line IS NULL)))),
    CONSTRAINT owner_mailing_evidence CHECK ((((out_of_state_mailing = 'unknown'::text) = (mailing_state IS NULL))
        AND ((mailing_state IS NULL) OR ((mailing_state = ANY (ARRAY['AL'::text, 'AK'::text, 'AZ'::text, 'AR'::text,
        'CA'::text, 'CO'::text, 'CT'::text, 'DE'::text, 'FL'::text, 'GA'::text, 'HI'::text, 'ID'::text, 'IL'::text,
        'IN'::text, 'IA'::text, 'KS'::text, 'KY'::text, 'LA'::text, 'ME'::text, 'MD'::text, 'MA'::text, 'MI'::text,
        'MN'::text, 'MS'::text, 'MO'::text, 'MT'::text, 'NE'::text, 'NV'::text, 'NH'::text, 'NJ'::text, 'NM'::text,
        'NY'::text, 'NC'::text, 'ND'::text, 'OH'::text, 'OK'::text, 'OR'::text, 'PA'::text, 'RI'::text, 'SC'::text,
        'SD'::text, 'TN'::text, 'TX'::text, 'UT'::text, 'VT'::text, 'VA'::text, 'WA'::text, 'WV'::text, 'WI'::text,
        'WY'::text, 'DC'::text, 'AS'::text, 'GU'::text, 'MP'::text, 'PR'::text, 'VI'::text])) AND ((out_of_state_mailing =
        'no'::text) = (mailing_state = 'NC'::text)))))),
    CONSTRAINT owner_name_evidence CHECK ((((entity_name_indicator = 'matched'::text) AND (matched_suffix IS NOT
        NULL) AND (matched_owner_line IS NOT NULL) AND (matched_suffix = ANY (ARRAY['INC'::text, 'INCORPORATED'::text,
        'CORP'::text, 'CORPORATION'::text, 'LLC'::text, 'LP'::text, 'LLP'::text, 'LTD'::text, 'LIMITED'::text, 'PLC'::text,
        'PC'::text])) AND (matched_owner_line = ANY (ARRAY[1, 2])) AND ((corporate_name_indicator = 'matched'::text) =
        (matched_suffix = ANY (ARRAY['INC'::text, 'INCORPORATED'::text, 'CORP'::text, 'CORPORATION'::text])))) OR
        ((entity_name_indicator <> 'matched'::text) AND (corporate_name_indicator <> 'matched'::text) AND (matched_suffix IS
        NULL) AND (matched_owner_line IS NULL)))),
    CONSTRAINT parcel_owner_labels_corporate_name_indicator_check CHECK ((corporate_name_indicator = ANY
        (ARRAY['matched'::text, 'not_detected'::text, 'unknown'::text]))),
    CONSTRAINT parcel_owner_labels_entity_name_indicator_check CHECK ((entity_name_indicator = ANY
        (ARRAY['matched'::text, 'not_detected'::text, 'unknown'::text]))),
    CONSTRAINT parcel_owner_labels_out_of_state_mailing_check CHECK ((out_of_state_mailing = ANY (ARRAY['yes'::text,
        'no'::text, 'unknown'::text]))),
    CONSTRAINT parcel_owner_labels_pkey PRIMARY KEY (parcel_id),
    CONSTRAINT parcel_owner_labels_parcel_id_fkey FOREIGN KEY (parcel_id) REFERENCES parcels(id) ON DELETE CASCADE
);

CREATE TABLE parcel_owner_label_revision (
    id boolean DEFAULT true NOT NULL,
    revision bigint DEFAULT 0 NOT NULL,
    last_writer_xid bigint,
    CONSTRAINT parcel_owner_label_revision_id_check CHECK (id),
    CONSTRAINT parcel_owner_label_revision_pkey PRIMARY KEY (id)
);

INSERT INTO parcel_owner_label_revision(id,revision,last_writer_xid) VALUES (true,0,NULL);

-- +goose StatementBegin
-- The deferred row trigger takes the revision lock at commit, after parcel locks.
-- Each transaction advances the revision once, including multi-row backfills.
CREATE FUNCTION advance_parcel_owner_label_revision() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
  UPDATE parcel_owner_label_revision SET revision = revision + 1,
    last_writer_xid = pg_current_xact_id()::text::bigint
  WHERE id AND last_writer_xid IS DISTINCT FROM pg_current_xact_id()::text::bigint;
  RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE INDEX parcel_owner_labels_classified_at ON parcel_owner_labels USING btree (classified_at DESC);

CREATE INDEX parcel_owner_labels_corporate_matched ON parcel_owner_labels USING btree (parcel_id) WHERE
        (corporate_name_indicator = 'matched'::text);

CREATE INDEX parcel_owner_labels_entity_matched ON parcel_owner_labels USING btree (parcel_id) WHERE
        (entity_name_indicator = 'matched'::text);

CREATE INDEX parcel_owner_labels_estate_heirs_matched ON parcel_owner_labels USING btree (parcel_id) WHERE
        (estate_heirs_name_indicator = 'matched'::text);

CREATE INDEX parcel_owner_labels_mailing_yes ON parcel_owner_labels USING btree (parcel_id) WHERE
        (out_of_state_mailing = 'yes'::text);

CREATE CONSTRAINT TRIGGER parcel_owner_label_revision_change AFTER INSERT OR DELETE OR UPDATE ON parcel_owner_labels
        DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION advance_parcel_owner_label_revision();

-- +goose Down
-- The fresh-only baseline must never discard retained records or weaken write guards.
-- +goose StatementBegin
DO $$ BEGIN
    RAISE EXCEPTION 'fresh database baseline cannot be downgraded';
END $$;
-- +goose StatementEnd
