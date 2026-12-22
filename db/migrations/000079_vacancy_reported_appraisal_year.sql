-- +goose Up
-- The county's reported appraisal year is a row label selected from one retained
-- generation. It is distinct from the dated source policy and is not an
-- attestation that the labeled year is officially effective.
ALTER TABLE vacancy_live_validation ADD COLUMN selected_reported_av_year integer
 CHECK (selected_reported_av_year BETWEEN 1900 AND 9999);

-- Preserve immutable history. Only the latest currently valid legacy
-- admission can carry its old policy year forward, and only when that year
-- is the newest retained AV year for the same generation.
ALTER TABLE vacancy_live_validation DISABLE TRIGGER vacancy_admit_capture_receipts_trigger;
UPDATE vacancy_live_validation v
SET selected_reported_av_year=v.effective_av_year
FROM vacancy_current_validation current
JOIN vacancy_latest_observations latest
  ON latest.source_name=current.source_name AND latest.capture_id=current.capture_id
WHERE v.generation_id=current.generation_id
AND v.source_name='union_assessed_value_0'
AND v.selected_reported_av_year IS NULL
AND v.effective_av_year=(
 SELECT max(a.parcel_year) FROM vacancy_live_assessments a
 WHERE a.generation_id=v.generation_id AND a.assess_category='AV'
 AND a.parcel_year BETWEEN 1900 AND 9999
);
ALTER TABLE vacancy_live_validation ENABLE TRIGGER vacancy_admit_capture_receipts_trigger;

ALTER TABLE vacancy_live_validation DROP CONSTRAINT vacancy_live_validation_check;
ALTER TABLE vacancy_live_validation ADD CONSTRAINT vacancy_live_validation_check CHECK (
 (source_name='union_structures_171' AND status_evidence IS NOT NULL
  AND length(trim(status_evidence))>0 AND effective_av_year IS NULL
  AND selected_reported_av_year IS NULL)
 OR
 (source_name='union_assessed_value_0' AND status_evidence IS NULL
  AND (selected_reported_av_year IS NULL OR effective_av_year IS NULL
   OR selected_reported_av_year=effective_av_year))
);

-- Keep legacy policy files readable, but the policy's old year field no longer
-- selects appraisal evidence. New files do not need to provide it.
ALTER TABLE vacancy_source_policy DROP CONSTRAINT vacancy_source_policy_check1;
ALTER TABLE vacancy_source_policy ADD CONSTRAINT vacancy_source_policy_check1 CHECK (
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
);

-- +goose StatementBegin
CREATE FUNCTION vacancy_validate_reported_av_year() RETURNS trigger LANGUAGE plpgsql AS $$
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
CREATE CONSTRAINT TRIGGER vacancy_validate_reported_av_year_trigger
AFTER INSERT ON vacancy_live_validation DEFERRABLE INITIALLY DEFERRED
FOR EACH ROW EXECUTE FUNCTION vacancy_validate_reported_av_year();

-- Typed source-row rewrites withdraw the generation proof and every derived
-- assessment. A no-op UPDATE preserves the immutable admission, allowing
-- current validation to avoid rescanning retained countywide rows.
-- +goose StatementBegin
CREATE FUNCTION vacancy_invalidate_changed_structure_rows() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE changed uuid[]; admitted uuid[];
BEGIN
 IF TG_OP='INSERT' THEN
  SELECT array_agg(DISTINCT generation_id) INTO changed FROM inserted;
 ELSIF TG_OP='DELETE' THEN
  SELECT array_agg(DISTINCT generation_id) INTO changed FROM deleted;
 ELSE
  SELECT array_agg(DISTINCT coalesce(n.generation_id,o.generation_id)) INTO changed
  FROM inserted n FULL JOIN deleted o USING (generation_id,ordinal)
  WHERE to_jsonb(n) IS DISTINCT FROM to_jsonb(o);
 END IF;
 IF changed IS NULL THEN
  RETURN NULL;
 END IF;
 SELECT array_agg(v.generation_id) INTO admitted
 FROM unnest(changed) AS changed_generation(generation_id)
 JOIN vacancy_live_validation v USING (generation_id)
 WHERE v.source_name='union_structures_171';
 IF admitted IS NULL THEN
  RETURN NULL;
 END IF;
 DELETE FROM vacancy_assessments WHERE structure_generation=ANY(admitted);
 DELETE FROM vacancy_live_validation WHERE generation_id=ANY(admitted);
 RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE TRIGGER vacancy_structure_rows_insert_invalidation
AFTER INSERT ON vacancy_live_structures REFERENCING NEW TABLE AS inserted
FOR EACH STATEMENT EXECUTE FUNCTION vacancy_invalidate_changed_structure_rows();
CREATE TRIGGER vacancy_structure_rows_update_invalidation
AFTER UPDATE ON vacancy_live_structures REFERENCING OLD TABLE AS deleted NEW TABLE AS inserted
FOR EACH STATEMENT EXECUTE FUNCTION vacancy_invalidate_changed_structure_rows();
CREATE TRIGGER vacancy_structure_rows_delete_invalidation
AFTER DELETE ON vacancy_live_structures REFERENCING OLD TABLE AS deleted
FOR EACH STATEMENT EXECUTE FUNCTION vacancy_invalidate_changed_structure_rows();

-- +goose StatementBegin
CREATE FUNCTION vacancy_invalidate_truncated_structure_rows() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE admitted uuid[];
BEGIN
 SELECT array_agg(v.generation_id) INTO admitted
 FROM vacancy_live_validation v
 WHERE v.source_name='union_structures_171';
 IF admitted IS NULL THEN
  RETURN NULL;
 END IF;
 DELETE FROM vacancy_assessments WHERE structure_generation=ANY(admitted);
 DELETE FROM vacancy_live_validation WHERE generation_id=ANY(admitted);
 RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE TRIGGER vacancy_structure_rows_truncate_invalidation
AFTER TRUNCATE ON vacancy_live_structures
FOR EACH STATEMENT EXECUTE FUNCTION vacancy_invalidate_truncated_structure_rows();

-- +goose StatementBegin
CREATE FUNCTION vacancy_invalidate_changed_assessment_rows() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE changed uuid[]; admitted uuid[];
BEGIN
 IF TG_OP='INSERT' THEN
  SELECT array_agg(DISTINCT generation_id) INTO changed FROM inserted;
 ELSIF TG_OP='DELETE' THEN
  SELECT array_agg(DISTINCT generation_id) INTO changed FROM deleted;
 ELSE
  SELECT array_agg(DISTINCT coalesce(n.generation_id,o.generation_id)) INTO changed
  FROM inserted n FULL JOIN deleted o USING (generation_id,ordinal)
  WHERE to_jsonb(n) IS DISTINCT FROM to_jsonb(o);
 END IF;
 IF changed IS NULL THEN
  RETURN NULL;
 END IF;
 SELECT array_agg(v.generation_id) INTO admitted
 FROM unnest(changed) AS changed_generation(generation_id)
 JOIN vacancy_live_validation v USING (generation_id)
 WHERE v.source_name='union_assessed_value_0';
 IF admitted IS NULL THEN
  RETURN NULL;
 END IF;
 DELETE FROM vacancy_assessments WHERE assessment_generation=ANY(admitted);
 DELETE FROM vacancy_live_validation WHERE generation_id=ANY(admitted);
 RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE TRIGGER vacancy_assessment_rows_insert_invalidation
AFTER INSERT ON vacancy_live_assessments REFERENCING NEW TABLE AS inserted
FOR EACH STATEMENT EXECUTE FUNCTION vacancy_invalidate_changed_assessment_rows();
CREATE TRIGGER vacancy_assessment_rows_update_invalidation
AFTER UPDATE ON vacancy_live_assessments REFERENCING OLD TABLE AS deleted NEW TABLE AS inserted
FOR EACH STATEMENT EXECUTE FUNCTION vacancy_invalidate_changed_assessment_rows();
CREATE TRIGGER vacancy_assessment_rows_delete_invalidation
AFTER DELETE ON vacancy_live_assessments REFERENCING OLD TABLE AS deleted
FOR EACH STATEMENT EXECUTE FUNCTION vacancy_invalidate_changed_assessment_rows();

-- +goose StatementBegin
CREATE FUNCTION vacancy_invalidate_truncated_assessment_rows() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE admitted uuid[];
BEGIN
 SELECT array_agg(v.generation_id) INTO admitted
 FROM vacancy_live_validation v
 WHERE v.source_name='union_assessed_value_0';
 IF admitted IS NULL THEN
  RETURN NULL;
 END IF;
 DELETE FROM vacancy_assessments WHERE assessment_generation=ANY(admitted);
 DELETE FROM vacancy_live_validation WHERE generation_id=ANY(admitted);
 RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE TRIGGER vacancy_assessment_rows_truncate_invalidation
AFTER TRUNCATE ON vacancy_live_assessments
FOR EACH STATEMENT EXECUTE FUNCTION vacancy_invalidate_truncated_assessment_rows();

-- Preserve a current legacy result only if its year matches the new rule.
-- Keep earlier validation results as history.
INSERT INTO vacancy_validation_result(source_name,generation_id,capture_id,normalized_sha256,
 policy_id,policy_version,accepted,reason,proof)
SELECT v.source_name,v.generation_id,v.capture_id,v.normalized_sha256,p.id,p.version,true,
 'accepted_migration_backfill',r.proof || jsonb_build_object('selected_reported_av_year',v.selected_reported_av_year)
FROM vacancy_live_validation v
JOIN vacancy_source_policy p ON p.id=v.machine_policy_id AND p.source_name=v.source_name
JOIN vacancy_latest_observations latest
  ON latest.source_name=v.source_name AND latest.capture_id=v.capture_id
JOIN LATERAL (
 SELECT result.* FROM vacancy_validation_result result
 WHERE result.generation_id=v.generation_id AND result.policy_id=p.id
 ORDER BY result.id DESC LIMIT 1
) r ON r.accepted AND r.capture_id=v.capture_id AND r.normalized_sha256=v.normalized_sha256
WHERE v.source_name='union_assessed_value_0'
 AND v.selected_reported_av_year IS NOT NULL
 AND v.selected_reported_av_year=(
  SELECT max(a.parcel_year) FROM vacancy_live_assessments a
  WHERE a.generation_id=v.generation_id AND a.assess_category='AV'
    AND a.parcel_year BETWEEN 1900 AND 9999
 );

CREATE OR REPLACE VIEW vacancy_current_validation AS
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

-- Rename retained publication facts before callers can read the upgraded schema.
-- Preserve the year used to publish each row and all other facts.
UPDATE vacancy_assessments
SET facts=(facts-'effective_av_year') || jsonb_build_object('reported_av_year',facts->'effective_av_year')
WHERE facts ? 'effective_av_year' AND NOT facts ? 'reported_av_year';

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'reported appraisal-year selection cannot be downgraded'; END $$;
-- +goose StatementEnd
