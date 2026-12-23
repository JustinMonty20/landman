-- +goose Up
-- Clear cached structure polygons whenever typed structure rows change or are
-- truncated so a re-admitted generation with the same row count rebuilds shapes.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION vacancy_invalidate_changed_structure_rows() RETURNS trigger LANGUAGE plpgsql AS $$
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
CREATE OR REPLACE FUNCTION vacancy_invalidate_truncated_structure_rows() RETURNS trigger LANGUAGE plpgsql AS $$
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

DELETE FROM vacancy_live_shapes s
WHERE NOT EXISTS (
 SELECT 1 FROM vacancy_live_validation v WHERE v.generation_id=s.generation_id
);

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'structure shape invalidation cannot be downgraded'; END $$;
-- +goose StatementEnd
