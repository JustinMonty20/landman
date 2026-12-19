-- +goose Up
ALTER TABLE vacancy_live_generations ADD COLUMN temporal_uncertain boolean NOT NULL DEFAULT false;
-- Keep parser integrity separate from observed source changes.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION vacancy_admit_capture_receipts() RETURNS trigger LANGUAGE plpgsql AS $$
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
CREATE OR REPLACE VIEW vacancy_current_validation AS
SELECT v.* FROM vacancy_live_validation v
JOIN vacancy_source_policy p ON p.id=v.machine_policy_id AND p.source_name=v.source_name
JOIN vacancy_live_generations g ON g.id=v.generation_id
WHERE p.id=(SELECT id FROM vacancy_source_policy WHERE source_name=v.source_name ORDER BY version DESC LIMIT 1)
 AND NOT g.temporal_uncertain
 AND now()>=p.valid_from AND now()<p.valid_until
 AND v.capture_contract_version=1 AND v.source_url=p.source_url AND v.source_as_of=p.source_as_of
 AND v.effective_av_year IS NOT DISTINCT FROM p.effective_av_year AND v.current_statuses=p.current_statuses
 AND (SELECT r.accepted AND r.capture_id=v.capture_id AND r.normalized_sha256=v.normalized_sha256
      FROM vacancy_validation_result r WHERE r.generation_id=v.generation_id AND r.policy_id=p.id
      ORDER BY r.id DESC LIMIT 1);
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'range walk admission cannot be downgraded'; END $$;
-- +goose StatementEnd
