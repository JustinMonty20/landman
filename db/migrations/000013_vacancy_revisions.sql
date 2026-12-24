-- +goose Up
CREATE TABLE vacancy_parcel_topology (
    county_id text NOT NULL,
    revision bigint NOT NULL,
    CONSTRAINT vacancy_parcel_topology_pkey PRIMARY KEY (county_id)
);

CREATE TABLE vacancy_source_revision (
    county_id text NOT NULL,
    revision bigint NOT NULL,
    CONSTRAINT vacancy_source_revision_pkey PRIMARY KEY (county_id)
);

-- The initial topology revision includes the polygonal footprint cache fence.
INSERT INTO vacancy_parcel_topology(county_id,revision) VALUES ('union',1);
INSERT INTO vacancy_source_revision(county_id,revision) VALUES ('union',0);

-- +goose StatementBegin
CREATE FUNCTION bump_vacancy_assessment_revision() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE changed boolean;
BEGIN
 IF TG_OP='INSERT' THEN
  SELECT EXISTS(SELECT 1 FROM inserted) INTO changed;
 ELSIF TG_OP='DELETE' THEN
  SELECT EXISTS(SELECT 1 FROM deleted) INTO changed;
 ELSE
  SELECT EXISTS(SELECT 1 FROM inserted n FULL JOIN deleted o USING (parcel_id)
    WHERE to_jsonb(n) IS DISTINCT FROM to_jsonb(o)) INTO changed;
 END IF;
 IF changed AND current_setting('landman.vacancy_revision_bumped',true) IS DISTINCT FROM '1' THEN
  UPDATE vacancy_source_revision SET revision=revision+1 WHERE county_id='union';
  PERFORM set_config('landman.vacancy_revision_bumped','1',true);
 END IF;
 RETURN NULL;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION bump_vacancy_evidence_revision() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE changed boolean;
BEGIN
 IF TG_OP='INSERT' THEN
  SELECT EXISTS(SELECT 1 FROM inserted WHERE county_id='union' AND source_name='union_county_gis') INTO changed;
 ELSIF TG_OP='DELETE' THEN
  SELECT EXISTS(SELECT 1 FROM deleted WHERE county_id='union' AND source_name='union_county_gis') INTO changed;
 ELSE
  SELECT EXISTS(SELECT 1 FROM inserted n FULL JOIN deleted o USING (county_id,source_name,source_parcel_id)
    WHERE (n.county_id='union' AND n.source_name='union_county_gis' OR o.county_id='union' AND o.source_name='union_county_gis')
    AND to_jsonb(n) IS DISTINCT FROM to_jsonb(o)) INTO changed;
 END IF;
 IF changed AND current_setting('landman.vacancy_revision_bumped',true) IS DISTINCT FROM '1' THEN
  UPDATE vacancy_source_revision SET revision=revision+1 WHERE county_id='union';
  PERFORM set_config('landman.vacancy_revision_bumped','1',true);
 END IF;
 RETURN NULL;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION bump_vacancy_parcel_topology() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
IF (TG_OP = 'INSERT' AND NEW.county_id = 'union' AND NEW.source_name = 'union_county_gis')
   OR (TG_OP = 'DELETE' AND OLD.county_id = 'union' AND OLD.source_name = 'union_county_gis')
   OR (TG_OP = 'UPDATE' AND (OLD.county_id,OLD.source_name,OLD.source_parcel_id,OLD.shape)
       IS DISTINCT FROM (NEW.county_id,NEW.source_name,NEW.source_parcel_id,NEW.shape)
       AND ((OLD.county_id = 'union' AND OLD.source_name = 'union_county_gis')
         OR (NEW.county_id = 'union' AND NEW.source_name = 'union_county_gis'))) THEN
    IF current_setting('landman.vacancy_revision_bumped',true) IS DISTINCT FROM '1' THEN
      UPDATE vacancy_source_revision SET revision=revision+1 WHERE county_id='union';
      PERFORM set_config('landman.vacancy_revision_bumped','1',true);
    ELSE
      -- Take the row lock even if this transaction has already bumped it.
      PERFORM 1 FROM vacancy_source_revision WHERE county_id='union' FOR UPDATE;
    END IF;
    UPDATE vacancy_parcel_topology SET revision=revision+1 WHERE county_id='union';
END IF;
RETURN NULL;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION bump_vacancy_source_revision() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE changed boolean;
BEGIN
IF TG_OP='INSERT' THEN
 SELECT EXISTS(SELECT 1 FROM inserted WHERE county_id='union' AND source_name='union_county_gis') INTO changed;
ELSIF TG_OP='DELETE' THEN
 SELECT EXISTS(SELECT 1 FROM deleted WHERE county_id='union' AND source_name='union_county_gis') INTO changed;
ELSE
 -- xmin and therefore serving membership changes even for a no-op tuple rewrite.
 SELECT EXISTS(SELECT 1 FROM inserted WHERE county_id='union' AND source_name='union_county_gis')
 OR EXISTS(SELECT 1 FROM deleted WHERE county_id='union' AND source_name='union_county_gis') INTO changed;
END IF;
IF changed AND current_setting('landman.vacancy_revision_bumped',true) IS DISTINCT FROM '1' THEN
 UPDATE vacancy_source_revision SET revision=revision+1 WHERE county_id='union';
 PERFORM set_config('landman.vacancy_revision_bumped','1',true);
END IF;
RETURN NULL;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION bump_vacancy_validation_revision() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE changed boolean := false;
BEGIN
 IF TG_OP='INSERT' THEN
  SELECT EXISTS(SELECT 1 FROM inserted) INTO changed;
 ELSE
  SELECT EXISTS(SELECT 1 FROM deleted) INTO changed;
 END IF;
 IF changed AND current_setting('landman.vacancy_revision_bumped',true) IS DISTINCT FROM '1' THEN
  UPDATE vacancy_source_revision SET revision=revision+1 WHERE county_id='union';
  PERFORM set_config('landman.vacancy_revision_bumped','1',true);
 END IF;
 RETURN NULL;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
-- All writers take the source revision lock before tuple and topology locks,
-- including FK cascades and source-row invalidation.
CREATE FUNCTION lock_vacancy_source_revision() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
 PERFORM 1 FROM vacancy_source_revision WHERE county_id='union' FOR UPDATE;
 RETURN NULL;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION vacancy_invalidate_changed_assessment_rows() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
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

-- +goose StatementBegin
CREATE FUNCTION vacancy_invalidate_changed_generation() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
 IF OLD.normalized_sha256 IS DISTINCT FROM NEW.normalized_sha256
  OR OLD.normalizer_version IS DISTINCT FROM NEW.normalizer_version
  OR OLD.observed_count IS DISTINCT FROM NEW.observed_count THEN
  DELETE FROM vacancy_assessments WHERE structure_generation=OLD.id OR assessment_generation=OLD.id;
  DELETE FROM vacancy_live_validation WHERE generation_id=OLD.id;
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd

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
 DELETE FROM vacancy_live_shapes WHERE generation_id=ANY(changed);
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

-- +goose StatementBegin
CREATE FUNCTION vacancy_invalidate_truncated_assessment_rows() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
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

-- +goose StatementBegin
CREATE FUNCTION vacancy_invalidate_truncated_structure_rows() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE admitted uuid[];
BEGIN
 DELETE FROM vacancy_live_shapes;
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

-- +goose StatementBegin
CREATE FUNCTION vacancy_track_capture() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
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

CREATE TRIGGER vacancy_assessment_delete_revision AFTER DELETE ON vacancy_assessments REFERENCING OLD TABLE AS
        deleted FOR EACH STATEMENT EXECUTE FUNCTION bump_vacancy_assessment_revision();

CREATE TRIGGER vacancy_assessment_insert_revision AFTER INSERT ON vacancy_assessments REFERENCING NEW TABLE AS
        inserted FOR EACH STATEMENT EXECUTE FUNCTION bump_vacancy_assessment_revision();

CREATE TRIGGER vacancy_assessment_rows_delete_invalidation AFTER DELETE ON vacancy_live_assessments REFERENCING OLD
        TABLE AS deleted FOR EACH STATEMENT EXECUTE FUNCTION vacancy_invalidate_changed_assessment_rows();

CREATE TRIGGER vacancy_assessment_rows_insert_invalidation AFTER INSERT ON vacancy_live_assessments REFERENCING NEW
        TABLE AS inserted FOR EACH STATEMENT EXECUTE FUNCTION vacancy_invalidate_changed_assessment_rows();

CREATE TRIGGER vacancy_assessment_rows_truncate_invalidation AFTER TRUNCATE ON vacancy_live_assessments FOR EACH
        STATEMENT EXECUTE FUNCTION vacancy_invalidate_truncated_assessment_rows();

CREATE TRIGGER vacancy_assessment_rows_update_invalidation AFTER UPDATE ON vacancy_live_assessments REFERENCING OLD
        TABLE AS deleted NEW TABLE AS inserted FOR EACH STATEMENT EXECUTE FUNCTION vacancy_invalidate_changed_assessment_rows();

CREATE TRIGGER vacancy_assessment_update_revision AFTER UPDATE ON vacancy_assessments REFERENCING OLD TABLE AS
        deleted NEW TABLE AS inserted FOR EACH STATEMENT EXECUTE FUNCTION bump_vacancy_assessment_revision();

CREATE TRIGGER vacancy_assessments_revision_lock BEFORE INSERT OR DELETE OR UPDATE ON vacancy_assessments FOR EACH
        STATEMENT EXECUTE FUNCTION lock_vacancy_source_revision();

CREATE TRIGGER vacancy_evidence_delete AFTER DELETE ON parcel_evidence_current REFERENCING OLD TABLE AS deleted FOR
        EACH STATEMENT EXECUTE FUNCTION bump_vacancy_evidence_revision();

CREATE TRIGGER vacancy_evidence_insert AFTER INSERT ON parcel_evidence_current REFERENCING NEW TABLE AS inserted FOR
        EACH STATEMENT EXECUTE FUNCTION bump_vacancy_evidence_revision();

CREATE TRIGGER vacancy_evidence_revision_lock BEFORE INSERT OR DELETE OR UPDATE ON parcel_evidence_current FOR EACH
        STATEMENT EXECUTE FUNCTION lock_vacancy_source_revision();

CREATE TRIGGER vacancy_evidence_update AFTER UPDATE ON parcel_evidence_current REFERENCING OLD TABLE AS deleted NEW
        TABLE AS inserted FOR EACH STATEMENT EXECUTE FUNCTION bump_vacancy_evidence_revision();

CREATE TRIGGER vacancy_generations_revision_lock BEFORE INSERT OR DELETE OR UPDATE ON vacancy_evidence_generations
        FOR EACH STATEMENT EXECUTE FUNCTION lock_vacancy_source_revision();

CREATE TRIGGER vacancy_invalidate_changed_generation_trigger BEFORE UPDATE ON vacancy_live_generations FOR EACH ROW
        EXECUTE FUNCTION vacancy_invalidate_changed_generation();

CREATE TRIGGER vacancy_latest_revision_lock BEFORE INSERT OR DELETE OR UPDATE ON vacancy_latest_observations FOR
        EACH STATEMENT EXECUTE FUNCTION lock_vacancy_source_revision();

CREATE TRIGGER vacancy_live_assessments_revision_lock BEFORE INSERT OR DELETE OR UPDATE ON vacancy_live_assessments
        FOR EACH STATEMENT EXECUTE FUNCTION lock_vacancy_source_revision();

CREATE TRIGGER vacancy_live_generations_revision_lock BEFORE INSERT OR DELETE OR UPDATE ON vacancy_live_generations
        FOR EACH STATEMENT EXECUTE FUNCTION lock_vacancy_source_revision();

CREATE TRIGGER vacancy_live_structures_revision_lock BEFORE INSERT OR DELETE OR UPDATE ON vacancy_live_structures
        FOR EACH STATEMENT EXECUTE FUNCTION lock_vacancy_source_revision();

CREATE TRIGGER vacancy_parcel_revision_lock BEFORE INSERT OR DELETE OR UPDATE ON parcels FOR EACH STATEMENT EXECUTE
        FUNCTION lock_vacancy_source_revision();

CREATE TRIGGER vacancy_parcel_topology_change AFTER INSERT OR DELETE OR UPDATE OF county_id, source_name,
        source_parcel_id, shape ON parcels FOR EACH ROW EXECUTE FUNCTION bump_vacancy_parcel_topology();

CREATE CONSTRAINT TRIGGER vacancy_pending_capture_trigger AFTER INSERT ON vacancy_live_generations DEFERRABLE
        INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION vacancy_track_capture();

CREATE TRIGGER vacancy_policy_revision_bump AFTER INSERT ON vacancy_source_policy REFERENCING NEW TABLE AS inserted
        FOR EACH STATEMENT EXECUTE FUNCTION bump_vacancy_validation_revision();

CREATE TRIGGER vacancy_policy_revision_lock BEFORE INSERT ON vacancy_source_policy FOR EACH STATEMENT EXECUTE
        FUNCTION lock_vacancy_source_revision();

CREATE TRIGGER vacancy_result_revision_bump AFTER INSERT ON vacancy_validation_result REFERENCING NEW TABLE AS
        inserted FOR EACH STATEMENT EXECUTE FUNCTION bump_vacancy_validation_revision();

CREATE TRIGGER vacancy_result_revision_lock BEFORE INSERT ON vacancy_validation_result FOR EACH STATEMENT EXECUTE
        FUNCTION lock_vacancy_source_revision();

CREATE TRIGGER vacancy_rows_revision_lock BEFORE INSERT OR DELETE OR UPDATE ON vacancy_assessment_rows FOR EACH
        STATEMENT EXECUTE FUNCTION lock_vacancy_source_revision();

CREATE TRIGGER vacancy_source_delete AFTER DELETE ON parcels REFERENCING OLD TABLE AS deleted FOR EACH STATEMENT
        EXECUTE FUNCTION bump_vacancy_source_revision();

CREATE TRIGGER vacancy_source_insert AFTER INSERT ON parcels REFERENCING NEW TABLE AS inserted FOR EACH STATEMENT
        EXECUTE FUNCTION bump_vacancy_source_revision();

CREATE TRIGGER vacancy_source_update AFTER UPDATE ON parcels REFERENCING OLD TABLE AS deleted NEW TABLE AS inserted
        FOR EACH STATEMENT EXECUTE FUNCTION bump_vacancy_source_revision();

CREATE TRIGGER vacancy_structure_rows_delete_invalidation AFTER DELETE ON vacancy_live_structures REFERENCING OLD
        TABLE AS deleted FOR EACH STATEMENT EXECUTE FUNCTION vacancy_invalidate_changed_structure_rows();

CREATE TRIGGER vacancy_structure_rows_insert_invalidation AFTER INSERT ON vacancy_live_structures REFERENCING NEW
        TABLE AS inserted FOR EACH STATEMENT EXECUTE FUNCTION vacancy_invalidate_changed_structure_rows();

CREATE TRIGGER vacancy_structure_rows_truncate_invalidation AFTER TRUNCATE ON vacancy_live_structures FOR EACH
        STATEMENT EXECUTE FUNCTION vacancy_invalidate_truncated_structure_rows();

CREATE TRIGGER vacancy_structure_rows_update_invalidation AFTER UPDATE ON vacancy_live_structures REFERENCING OLD
        TABLE AS deleted NEW TABLE AS inserted FOR EACH STATEMENT EXECUTE FUNCTION vacancy_invalidate_changed_structure_rows();

CREATE TRIGGER vacancy_structures_revision_lock BEFORE INSERT OR DELETE OR UPDATE ON vacancy_structures FOR EACH
        STATEMENT EXECUTE FUNCTION lock_vacancy_source_revision();

CREATE TRIGGER vacancy_track_capture_trigger AFTER UPDATE OF capture_id ON vacancy_latest_observations FOR EACH ROW
        WHEN ((old.capture_id IS DISTINCT FROM new.capture_id)) EXECUTE FUNCTION vacancy_track_capture();

CREATE TRIGGER vacancy_validation_delete_revision AFTER DELETE ON vacancy_live_validation REFERENCING OLD TABLE AS
        deleted FOR EACH STATEMENT EXECUTE FUNCTION bump_vacancy_validation_revision();

CREATE TRIGGER vacancy_validation_insert_revision AFTER INSERT ON vacancy_live_validation REFERENCING NEW TABLE AS
        inserted FOR EACH STATEMENT EXECUTE FUNCTION bump_vacancy_validation_revision();

CREATE TRIGGER vacancy_validation_revision_lock BEFORE INSERT OR DELETE OR UPDATE ON vacancy_live_validation FOR
        EACH STATEMENT EXECUTE FUNCTION lock_vacancy_source_revision();

-- +goose Down
-- The fresh-only baseline must never discard retained records or weaken write guards.
-- +goose StatementBegin
DO $$ BEGIN
    RAISE EXCEPTION 'fresh database baseline cannot be downgraded';
END $$;
-- +goose StatementEnd
