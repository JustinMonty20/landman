-- +goose Up
CREATE TABLE vacancy_assessments (
    parcel_id uuid NOT NULL,
    tier text NOT NULL,
    rule_version integer NOT NULL,
    parcel_generation text NOT NULL,
    structure_generation uuid NOT NULL,
    assessment_generation uuid NOT NULL,
    facts jsonb NOT NULL,
    reason text NOT NULL,
    assessed_at timestamp with time zone DEFAULT now() NOT NULL,
    topology_revision bigint,
    CONSTRAINT vacancy_assessments_rule_version_check CHECK ((rule_version > 0)),
    CONSTRAINT vacancy_assessments_tier_check CHECK ((tier = ANY (ARRAY['strong_candidate'::text, 'review'::text,
        'conflict'::text, 'unknown'::text]))),
    CONSTRAINT vacancy_assessments_pkey PRIMARY KEY (parcel_id),
    CONSTRAINT vacancy_assessments_parcel_id_fkey FOREIGN KEY (parcel_id) REFERENCES parcels(id) ON DELETE CASCADE
);

CREATE TABLE vacancy_source_policy (
    id bigint GENERATED ALWAYS AS IDENTITY NOT NULL,
    source_name text NOT NULL,
    version integer NOT NULL,
    source_url text NOT NULL,
    source_as_of date NOT NULL,
    valid_from timestamp with time zone NOT NULL,
    valid_until timestamp with time zone NOT NULL,
    coverage_evidence text NOT NULL,
    coverage_reference text NOT NULL,
    terms_evidence text NOT NULL,
    terms_reference text NOT NULL,
    snapshot_evidence text NOT NULL,
    snapshot_reference text NOT NULL,
    status_evidence text,
    current_statuses text[] DEFAULT '{}'::text[] NOT NULL,
    other_statuses text[] DEFAULT '{}'::text[] NOT NULL,
    effective_av_year integer,
    CONSTRAINT vacancy_source_policy_check CHECK (((valid_until > valid_from) AND (source_as_of <= ((valid_from AT
        TIME ZONE 'UTC'::text))::date))),
CONSTRAINT vacancy_source_policy_check1 CHECK (
 (source_name='union_structures_171' AND effective_av_year IS NULL
  AND length(trim(coalesce(status_evidence,'')))>0
  AND cardinality(current_statuses)>0 AND NOT current_statuses && other_statuses
  AND array_position(current_statuses,NULL) IS NULL
  AND array_position(other_statuses,NULL) IS NULL)
 OR
 (source_name='union_assessed_value_0' AND status_evidence IS NULL
  AND cardinality(current_statuses)=0 AND cardinality(other_statuses)=0
  AND (effective_av_year IS NULL OR
       (effective_av_year BETWEEN 1900 AND 9999
        AND effective_av_year<=extract(year from source_as_of))))
),
    CONSTRAINT vacancy_source_policy_coverage_evidence_check CHECK ((length(TRIM(BOTH FROM coverage_evidence)) > 0)),
    CONSTRAINT vacancy_source_policy_coverage_reference_check CHECK ((coverage_reference ~~ 'https://%'::text)),
    CONSTRAINT vacancy_source_policy_snapshot_evidence_check CHECK ((length(TRIM(BOTH FROM snapshot_evidence)) > 0)),
    CONSTRAINT vacancy_source_policy_snapshot_reference_check CHECK ((snapshot_reference ~~ 'https://%'::text)),
    CONSTRAINT vacancy_source_policy_source_name_check CHECK ((source_name = ANY
        (ARRAY['union_structures_171'::text, 'union_assessed_value_0'::text]))),
    CONSTRAINT vacancy_source_policy_source_url_check CHECK ((source_url ~~ 'https://%'::text)),
    CONSTRAINT vacancy_source_policy_terms_evidence_check CHECK ((length(TRIM(BOTH FROM terms_evidence)) > 0)),
    CONSTRAINT vacancy_source_policy_terms_reference_check CHECK ((terms_reference ~~ 'https://%'::text)),
    CONSTRAINT vacancy_source_policy_version_check CHECK ((version > 0)),
    CONSTRAINT vacancy_source_policy_pkey PRIMARY KEY (id),
    CONSTRAINT vacancy_source_policy_source_name_version_key UNIQUE (source_name, version)
);

CREATE TABLE vacancy_live_validation (
    generation_id uuid NOT NULL,
    capture_id uuid NOT NULL,
    source_name text NOT NULL,
    normalized_sha256 text NOT NULL,
    source_url text NOT NULL,
    terms_evidence text NOT NULL,
    coverage_evidence text NOT NULL,
    count_evidence text NOT NULL,
    snapshot_evidence text NOT NULL,
    source_as_of date NOT NULL,
    reviewed_at timestamp with time zone DEFAULT now() NOT NULL,
    status_evidence text,
    effective_av_year integer,
    current_statuses text[] DEFAULT ARRAY[]::text[] NOT NULL,
    capture_contract_version integer DEFAULT 0 NOT NULL,
    machine_policy_id bigint,
    selected_reported_av_year integer,
    CONSTRAINT vacancy_live_validation_capture_contract_version_check CHECK ((capture_contract_version = ANY
        (ARRAY[0, 1]))),
    CONSTRAINT vacancy_live_validation_check CHECK ((((source_name = 'union_structures_171'::text) AND
        (status_evidence IS NOT NULL) AND (length(TRIM(BOTH FROM status_evidence)) > 0) AND (effective_av_year IS NULL) AND
        (selected_reported_av_year IS NULL)) OR ((source_name = 'union_assessed_value_0'::text) AND (status_evidence IS
        NULL) AND ((selected_reported_av_year IS NULL) OR (effective_av_year IS NULL) OR (selected_reported_av_year = effective_av_year))))),
    CONSTRAINT vacancy_live_validation_check1 CHECK (((cardinality(current_statuses) > 0) OR (source_name = 'union_assessed_value_0'::text))),
    CONSTRAINT vacancy_live_validation_count_evidence_check CHECK ((length(TRIM(BOTH FROM count_evidence)) > 0)),
    CONSTRAINT vacancy_live_validation_coverage_evidence_check CHECK ((length(TRIM(BOTH FROM coverage_evidence)) > 0)),
    CONSTRAINT vacancy_live_validation_effective_av_year_check CHECK (((effective_av_year >= 1900) AND
        (effective_av_year <= 9999))),
    CONSTRAINT vacancy_live_validation_normalized_sha256_check CHECK ((normalized_sha256 ~ '^[0-9a-f]{64}$'::text)),
    CONSTRAINT vacancy_live_validation_selected_reported_av_year_check CHECK (((selected_reported_av_year >= 1900)
        AND (selected_reported_av_year <= 9999))),
    CONSTRAINT vacancy_live_validation_snapshot_evidence_check CHECK ((length(TRIM(BOTH FROM snapshot_evidence)) > 0)),
    CONSTRAINT vacancy_live_validation_source_name_check CHECK ((source_name = ANY
        (ARRAY['union_structures_171'::text, 'union_assessed_value_0'::text]))),
    CONSTRAINT vacancy_live_validation_source_url_check CHECK ((source_url ~~ 'https://%'::text)),
    CONSTRAINT vacancy_live_validation_terms_evidence_check CHECK ((length(TRIM(BOTH FROM terms_evidence)) > 0)),
    CONSTRAINT vacancy_live_validation_pkey PRIMARY KEY (generation_id),
    CONSTRAINT vacancy_live_validation_capture_id_fkey FOREIGN KEY (capture_id) REFERENCES ingest_captures(id),
    CONSTRAINT vacancy_live_validation_generation_id_fkey FOREIGN KEY (generation_id) REFERENCES vacancy_live_generations(id),
    CONSTRAINT vacancy_live_validation_machine_policy_id_fkey FOREIGN KEY (machine_policy_id) REFERENCES vacancy_source_policy(id)
);

CREATE TABLE vacancy_validation_result (
    id bigint GENERATED ALWAYS AS IDENTITY NOT NULL,
    attempted_at timestamp with time zone DEFAULT now() NOT NULL,
    source_name text NOT NULL,
    generation_id uuid,
    capture_id uuid,
    normalized_sha256 text,
    policy_id bigint,
    policy_version integer,
    accepted boolean NOT NULL,
    reason text NOT NULL,
    proof jsonb DEFAULT '{}'::jsonb NOT NULL,
    CONSTRAINT vacancy_validation_result_pkey PRIMARY KEY (id),
    CONSTRAINT vacancy_validation_result_policy_id_fkey FOREIGN KEY (policy_id) REFERENCES vacancy_source_policy(id)
);

-- Keep these admission foreign keys unvalidated, including on a fresh database.
ALTER TABLE ONLY vacancy_assessments
    ADD CONSTRAINT vacancy_assessments_assessment_generation_fkey FOREIGN KEY (assessment_generation) REFERENCES
        vacancy_live_validation(generation_id) NOT VALID;

-- Keep these admission foreign keys unvalidated, including on a fresh database.
ALTER TABLE ONLY vacancy_assessments
    ADD CONSTRAINT vacancy_assessments_structure_generation_fkey FOREIGN KEY (structure_generation) REFERENCES
        vacancy_live_validation(generation_id) NOT VALID;

-- +goose StatementBegin
CREATE FUNCTION vacancy_admit_capture_receipts() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE m jsonb; n integer; observed integer; revision text; root text := 'OBJECTID+%3E%3D+0+AND+OBJECTID+%3C%3D+9223372036854775807';
BEGIN
 IF TG_OP='UPDATE' THEN
  RAISE EXCEPTION 'vacancy validation is immutable; withdraw and re-admit after invalidating assessments';
 END IF;
 SELECT convert_from(c.manifest,'UTF8')::jsonb,g.observed_count INTO m,observed
 FROM ingest_captures c JOIN vacancy_live_generations g ON g.capture_id=c.id
 WHERE c.id=NEW.capture_id AND g.id=NEW.generation_id AND c.source_name=NEW.source_name
 AND c.published_at IS NOT NULL AND g.source_name=NEW.source_name;
 IF m IS NULL OR m->>'source' IS DISTINCT FROM NEW.source_name OR m->>'kind' IS DISTINCT FROM 'full_scan'
 OR (m->>'count')::integer IS DISTINCT FROM observed OR jsonb_typeof(m->'receipts') IS DISTINCT FROM 'array' THEN
  RAISE EXCEPTION 'vacancy admission requires current capture protocol and complete live HTTP receipts';
 END IF;
 n := jsonb_array_length(m->'receipts');
 IF NEW.source_name='union_assessed_value_0' THEN
  revision := m->'receipts'->0->>'revision';
  IF NOT (SELECT parser_admission_verified AND NOT temporal_uncertain FROM vacancy_live_generations WHERE id=NEW.generation_id)
   OR revision IS NULL OR revision NOT IN ('assessment-count-first-v1','assessment-statistics-v2','assessment-range-walk-v3')
   OR n < 3 OR n > 2048 OR observed < 0 OR observed > 500000
   OR (revision<>'assessment-range-walk-v3' AND m->'receipts'->0->>'request' IS DISTINCT FROM NEW.source_url||'?f=json&returnCountOnly=true&where=1%3D1')
   OR (revision='assessment-range-walk-v3' AND (
    n < 7 OR coalesce(m->'receipts'->0->>'request','') NOT LIKE NEW.source_url||'?f=json&outStatistics=%&returnGeometry=false&where=1%3D1'
    OR m->'receipts'->1->>'request' IS DISTINCT FROM NEW.source_url||'?f=json&outFields=%2A&resultRecordCount=2000&returnGeometry=false&where=OBJECTID+IS+NULL+OR+OBJECTID+%3C+0'
    OR m->'receipts'->(n-2)->>'request' IS DISTINCT FROM m->'receipts'->1->>'request'
    OR m->'receipts'->(n-1)->>'request' IS DISTINCT FROM m->'receipts'->0->>'request'))
   OR (revision='assessment-count-first-v1' AND (
    m->'receipts'->1->>'request' IS DISTINCT FROM NEW.source_url||'?f=json&returnCountOnly=true&where='||root
    OR m->'receipts'->(n-1)->>'request' IS DISTINCT FROM m->'receipts'->0->>'request'
    OR (observed <= 2000 AND (n <> CASE WHEN observed=0 THEN 3 ELSE 5 END
      OR (observed>0 AND (m->'receipts'->2->>'request' IS DISTINCT FROM NEW.source_url||'?f=json&outFields=%2A&resultRecordCount=2000&returnGeometry=false&where='||root
       OR m->'receipts'->3->>'request' IS DISTINCT FROM m->'receipts'->1->>'request'))))))
   OR (revision='assessment-statistics-v2' AND (
    coalesce(m->'receipts'->1->>'request','') NOT LIKE NEW.source_url||'?f=json&outStatistics=%&returnGeometry=false&where=1%3D1'
    OR m->'receipts'->(n-1)->>'request' IS DISTINCT FROM m->'receipts'->1->>'request'
    OR (observed <= 2000 AND (n <> CASE WHEN observed=0 THEN 3 ELSE 5 END
      OR (observed>0 AND (coalesce(m->'receipts'->2->>'request','') NOT LIKE NEW.source_url||'?f=json&outFields=%2A&resultRecordCount=2000&returnGeometry=false&where=OBJECTID+%3E%3D+%'
       OR coalesce(m->'receipts'->3->>'request','') NOT LIKE NEW.source_url||'?f=json&returnCountOnly=true&where=OBJECTID+%3E%3D+%')))))) THEN
   RAISE EXCEPTION 'vacancy admission requires current capture protocol and complete live HTTP receipts';
  END IF;
 ELSIF NEW.source_name='union_structures_171' THEN
  IF n < 5 OR (m->'receipts'->1->>'request') NOT LIKE '%returnIdsOnly=true%'
   OR (m->'receipts'->(n-2)->>'request') NOT LIKE '%returnIdsOnly=true%'
   OR (m->'receipts'->(n-1)->>'request') NOT LIKE '%returnCountOnly=true%' THEN
   RAISE EXCEPTION 'vacancy admission requires current capture protocol and complete live HTTP receipts';
  END IF;
 ELSE
  RAISE EXCEPTION 'vacancy admission requires current capture protocol and complete live HTTP receipts';
 END IF;
 IF EXISTS (SELECT 1 FROM jsonb_array_elements(m->'receipts') r WHERE
   coalesce((r->>'http_status')::integer,0)<>200 OR split_part(coalesce(r->>'request',''), '?', 1)<>NEW.source_url
   OR coalesce((r->>'response_complete')::boolean,false)=false
   OR (NEW.source_name='union_assessed_value_0' AND r->>'revision' IS DISTINCT FROM revision)
   OR (NEW.source_name='union_structures_171' AND coalesce(r->>'revision','')<>'')) THEN
  RAISE EXCEPTION 'vacancy admission requires current capture protocol and complete live HTTP receipts';
 END IF;
 IF NEW.effective_av_year IS NOT NULL AND NEW.effective_av_year > LEAST(EXTRACT(YEAR FROM NEW.source_as_of)::integer, EXTRACT(YEAR FROM NEW.reviewed_at)::integer) THEN
  RAISE EXCEPTION 'future assessment year cannot be admitted';
 END IF;
 NEW.capture_contract_version := 1;
 RETURN NEW;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION vacancy_check_parser_manifest() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
IF NEW.source_name='union_assessed_value_0' AND
 NOT EXISTS (SELECT 1 FROM vacancy_live_generations g JOIN ingest_captures c ON c.id=g.capture_id
 WHERE g.id=NEW.generation_id AND g.parser_admission_verified
 AND g.parser_manifest_sha256 IS NOT NULL AND c.manifest_sha256=g.parser_manifest_sha256
 AND digest(c.manifest,'sha256')=c.manifest_sha256) THEN
 RAISE EXCEPTION 'assessment admission requires parser proof bound to the exact retained capture';
END IF;
RETURN NEW;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION vacancy_policy_immutable() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN RAISE EXCEPTION 'vacancy source policies are immutable; add a new version'; END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION vacancy_validate_live_identity() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
 IF NOT EXISTS (SELECT 1 FROM vacancy_live_generations g WHERE g.id=NEW.generation_id
  AND g.capture_id=NEW.capture_id AND g.source_name=NEW.source_name
  AND g.normalized_sha256=NEW.normalized_sha256 AND g.observed_count>0
  AND NEW.source_as_of <= g.retrieved_at::date AND NEW.reviewed_at >= g.retrieved_at) THEN
  RAISE EXCEPTION 'vacancy validation must bind an unchanged live generation';
 END IF;
 IF NOT EXISTS (SELECT 1 FROM vacancy_latest_observations h WHERE h.source_name=NEW.source_name AND h.capture_id=NEW.capture_id) THEN
  RAISE EXCEPTION 'vacancy validation requires latest accepted capture';
 END IF;
 IF NOT EXISTS (SELECT 1 FROM ingest_captures c
  CROSS JOIN LATERAL (SELECT convert_from(c.manifest,'UTF8')::jsonb AS body) m
  WHERE c.id=NEW.capture_id AND c.source_name=NEW.source_name AND c.published_at IS NOT NULL
  AND m.body->>'source'=NEW.source_name
  AND (m.body->>'count')::integer=(SELECT observed_count FROM vacancy_live_generations WHERE id=NEW.generation_id)
  AND jsonb_array_length(m.body->'receipts')>0
  AND NOT EXISTS (SELECT 1 FROM jsonb_array_elements(m.body->'receipts') r
   WHERE coalesce((r->>'http_status')::integer,0)<>200
   OR coalesce((r->>'response_complete')::boolean,false)=false)) THEN
  RAISE EXCEPTION 'vacancy validation requires published complete live HTTP receipts';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION vacancy_validate_reported_av_year() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE latest integer;
BEGIN
 IF NEW.source_name='union_assessed_value_0' THEN
  SELECT max(parcel_year) INTO latest
  FROM vacancy_live_assessments
  WHERE generation_id=NEW.generation_id AND assess_category='AV'
    AND parcel_year BETWEEN 1900 AND 9999;
  IF latest IS NULL OR NEW.selected_reported_av_year IS DISTINCT FROM latest THEN
   RAISE EXCEPTION 'selected reported AV year must be the newest usable AV year in the retained generation';
  END IF;
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd

CREATE VIEW vacancy_current_validation AS
SELECT v.* FROM vacancy_live_validation v
JOIN vacancy_source_policy p ON p.id=v.machine_policy_id AND p.source_name=v.source_name
JOIN vacancy_live_generations g ON g.id=v.generation_id
JOIN LATERAL (
 SELECT result.* FROM vacancy_validation_result result
 WHERE result.generation_id=v.generation_id AND result.policy_id=p.id
 ORDER BY result.id DESC LIMIT 1
) r ON true
WHERE p.id=(SELECT id FROM vacancy_source_policy WHERE source_name=v.source_name ORDER BY version DESC LIMIT 1)
 AND NOT g.temporal_uncertain
 AND now()>=p.valid_from AND now()<p.valid_until
 AND v.capture_contract_version=1 AND v.source_url=p.source_url AND v.source_as_of=p.source_as_of
 AND v.current_statuses=p.current_statuses
 AND r.accepted AND r.capture_id=v.capture_id AND r.normalized_sha256=v.normalized_sha256
 AND (v.source_name<>'union_assessed_value_0' OR
      r.proof->'selected_reported_av_year'=to_jsonb(v.selected_reported_av_year));

CREATE INDEX vacancy_assessments_tier_idx ON vacancy_assessments USING btree (tier);

CREATE INDEX vacancy_result_capture ON vacancy_validation_result USING btree (capture_id);

CREATE INDEX vacancy_result_lookup ON vacancy_validation_result USING btree (generation_id, policy_id, id DESC);

CREATE INDEX vacancy_validation_result_source ON vacancy_validation_result USING btree (source_name, attempted_at DESC);

CREATE TRIGGER vacancy_admit_capture_receipts_trigger BEFORE INSERT OR UPDATE ON vacancy_live_validation FOR EACH
        ROW EXECUTE FUNCTION vacancy_admit_capture_receipts();

CREATE TRIGGER vacancy_check_parser_manifest_trigger BEFORE INSERT ON vacancy_live_validation FOR EACH ROW EXECUTE
        FUNCTION vacancy_check_parser_manifest();

CREATE TRIGGER vacancy_policy_immutable_trigger BEFORE DELETE OR UPDATE ON vacancy_source_policy FOR EACH ROW
        EXECUTE FUNCTION vacancy_policy_immutable();

CREATE TRIGGER vacancy_validate_live_identity_trigger BEFORE INSERT OR UPDATE ON vacancy_live_validation FOR EACH
        ROW EXECUTE FUNCTION vacancy_validate_live_identity();

CREATE CONSTRAINT TRIGGER vacancy_validate_reported_av_year_trigger AFTER INSERT ON vacancy_live_validation
        DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION vacancy_validate_reported_av_year();

-- +goose Down
-- The fresh-only baseline must never discard retained records or weaken write guards.
-- +goose StatementBegin
DO $$ BEGIN
    RAISE EXCEPTION 'fresh database baseline cannot be downgraded';
END $$;
-- +goose StatementEnd
