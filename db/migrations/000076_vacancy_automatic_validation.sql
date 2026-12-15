-- +goose Up
CREATE TABLE vacancy_source_policy (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 source_name text NOT NULL CHECK (source_name IN ('union_structures_171','union_assessed_value_0')),
 version integer NOT NULL CHECK (version > 0),
 source_url text NOT NULL CHECK (source_url LIKE 'https://%'),
 source_as_of date NOT NULL,
 valid_from timestamptz NOT NULL,
 valid_until timestamptz NOT NULL,
 coverage_evidence text NOT NULL CHECK (length(trim(coverage_evidence))>0),
 coverage_reference text NOT NULL CHECK (coverage_reference LIKE 'https://%'),
 terms_evidence text NOT NULL CHECK (length(trim(terms_evidence))>0),
 terms_reference text NOT NULL CHECK (terms_reference LIKE 'https://%'),
 snapshot_evidence text NOT NULL CHECK (length(trim(snapshot_evidence))>0),
 snapshot_reference text NOT NULL CHECK (snapshot_reference LIKE 'https://%'),
 status_evidence text,
 current_statuses text[] NOT NULL DEFAULT '{}',
 other_statuses text[] NOT NULL DEFAULT '{}',
 effective_av_year integer,
 UNIQUE(source_name,version),
 CHECK (valid_until>valid_from AND source_as_of<=(valid_from AT TIME ZONE 'UTC')::date),
 CHECK ((source_name='union_structures_171' AND effective_av_year IS NULL AND length(trim(coalesce(status_evidence,'')))>0 AND cardinality(current_statuses)>0 AND NOT current_statuses && other_statuses AND array_position(current_statuses,NULL) IS NULL AND array_position(other_statuses,NULL) IS NULL)
 OR (source_name='union_assessed_value_0' AND status_evidence IS NULL AND cardinality(current_statuses)=0 AND cardinality(other_statuses)=0 AND effective_av_year IS NOT NULL AND effective_av_year BETWEEN 1900 AND 9999 AND effective_av_year<=extract(year from source_as_of)))
);
-- +goose StatementBegin
CREATE FUNCTION vacancy_policy_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'vacancy source policies are immutable; add a new version'; END $$;
-- +goose StatementEnd
CREATE TRIGGER vacancy_policy_immutable_trigger BEFORE UPDATE OR DELETE ON vacancy_source_policy FOR EACH ROW EXECUTE FUNCTION vacancy_policy_immutable();
CREATE TRIGGER vacancy_policy_revision_lock BEFORE INSERT ON vacancy_source_policy FOR EACH STATEMENT EXECUTE FUNCTION lock_vacancy_source_revision();
CREATE TRIGGER vacancy_policy_revision_bump AFTER INSERT ON vacancy_source_policy REFERENCING NEW TABLE AS inserted FOR EACH STATEMENT EXECUTE FUNCTION bump_vacancy_validation_revision();
ALTER TABLE vacancy_live_validation ADD COLUMN machine_policy_id bigint REFERENCES vacancy_source_policy(id);
CREATE TABLE vacancy_validation_result (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 attempted_at timestamptz NOT NULL DEFAULT now(),
 source_name text NOT NULL,
 generation_id uuid,
 capture_id uuid,
 normalized_sha256 text,
 policy_id bigint REFERENCES vacancy_source_policy(id),
 policy_version integer,
 accepted boolean NOT NULL,
 reason text NOT NULL,
 proof jsonb NOT NULL DEFAULT '{}'::jsonb
);
CREATE INDEX vacancy_validation_result_source ON vacancy_validation_result(source_name,attempted_at DESC);
CREATE INDEX vacancy_result_lookup ON vacancy_validation_result(generation_id,policy_id,id DESC);
CREATE TRIGGER vacancy_result_revision_lock BEFORE INSERT ON vacancy_validation_result FOR EACH STATEMENT EXECUTE FUNCTION lock_vacancy_source_revision();
CREATE TRIGGER vacancy_result_revision_bump AFTER INSERT ON vacancy_validation_result REFERENCING NEW TABLE AS inserted FOR EACH STATEMENT EXECUTE FUNCTION bump_vacancy_validation_revision();

CREATE INDEX vacancy_result_capture ON vacancy_validation_result(capture_id);

-- New captures can supersede a source before the assessment job runs.
-- +goose StatementBegin
CREATE FUNCTION vacancy_track_capture() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='INSERT' THEN
  INSERT INTO vacancy_validation_result(source_name,generation_id,capture_id,normalized_sha256,accepted,reason)
  SELECT NEW.source_name,NEW.id,NEW.capture_id,NEW.normalized_sha256,false,
   CASE WHEN EXISTS (SELECT 1 FROM vacancy_latest_observations h
                     WHERE h.source_name=NEW.source_name AND h.capture_id=NEW.capture_id)
        THEN 'pending_validation' ELSE 'non_current_capture' END
  WHERE NOT EXISTS (SELECT 1 FROM vacancy_validation_result WHERE generation_id=NEW.id);
  RETURN NEW;
 END IF;
 INSERT INTO vacancy_validation_result(source_name,generation_id,capture_id,normalized_sha256,accepted,reason)
 SELECT OLD.source_name,g.id,OLD.capture_id,g.normalized_sha256,false,'superseded_before_validation'
 FROM vacancy_live_generations g WHERE g.capture_id=OLD.capture_id
  AND NOT EXISTS (SELECT 1 FROM vacancy_validation_result WHERE capture_id=OLD.capture_id AND reason<>'pending_validation');
 RETURN NEW;
END $$;
-- +goose StatementEnd
-- Check the final live head, regardless of insert order in the capture transaction.
CREATE CONSTRAINT TRIGGER vacancy_pending_capture_trigger AFTER INSERT ON vacancy_live_generations
DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION vacancy_track_capture();
CREATE TRIGGER vacancy_track_capture_trigger AFTER UPDATE OF capture_id ON vacancy_latest_observations
FOR EACH ROW WHEN (OLD.capture_id IS DISTINCT FROM NEW.capture_id) EXECUTE FUNCTION vacancy_track_capture();

INSERT INTO vacancy_validation_result(source_name,generation_id,capture_id,normalized_sha256,accepted,reason)
SELECT g.source_name,g.id,g.capture_id,g.normalized_sha256,false,
 CASE WHEN h.capture_id IS NULL THEN 'non_current_capture' ELSE 'pending_validation' END
FROM vacancy_live_generations g LEFT JOIN vacancy_latest_observations h ON h.capture_id=g.capture_id;

-- The latest result for this generation and policy supersedes any earlier acceptance.
CREATE VIEW vacancy_current_validation AS
SELECT v.* FROM vacancy_live_validation v
JOIN vacancy_source_policy p ON p.id=v.machine_policy_id AND p.source_name=v.source_name
WHERE p.id=(SELECT id FROM vacancy_source_policy WHERE source_name=v.source_name ORDER BY version DESC LIMIT 1)
 AND now()>=p.valid_from AND now()<p.valid_until
 AND v.capture_contract_version=1 AND v.source_url=p.source_url AND v.source_as_of=p.source_as_of
 AND v.effective_av_year IS NOT DISTINCT FROM p.effective_av_year AND v.current_statuses=p.current_statuses
 AND (SELECT r.accepted AND r.capture_id=v.capture_id AND r.normalized_sha256=v.normalized_sha256
      FROM vacancy_validation_result r WHERE r.generation_id=v.generation_id AND r.policy_id=p.id
      ORDER BY r.id DESC LIMIT 1);
-- +goose Down
LOCK TABLE vacancy_source_policy IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS (SELECT 1 FROM vacancy_source_policy) THEN
  RAISE EXCEPTION 'cannot downgrade after automatic vacancy policy installation: older readers cannot enforce refusals';
 END IF;
END $$;
-- +goose StatementEnd
DROP TRIGGER vacancy_track_capture_trigger ON vacancy_latest_observations;
DROP TRIGGER vacancy_pending_capture_trigger ON vacancy_live_generations;
DROP FUNCTION vacancy_track_capture();
DROP VIEW vacancy_current_validation;
DROP TABLE vacancy_validation_result;
ALTER TABLE vacancy_live_validation DROP COLUMN machine_policy_id;
DROP TRIGGER vacancy_policy_revision_bump ON vacancy_source_policy;
DROP TRIGGER vacancy_policy_revision_lock ON vacancy_source_policy;
DROP TRIGGER vacancy_policy_immutable_trigger ON vacancy_source_policy;
DROP FUNCTION vacancy_policy_immutable();
DROP TABLE vacancy_source_policy;
