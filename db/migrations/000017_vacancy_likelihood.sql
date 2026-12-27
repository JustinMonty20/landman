-- +goose Up
-- A parcel can have a result without either county layer. Keep the old
-- observations and validation history, but do not expose the old classifications.
ALTER TABLE vacancy_assessments
    ALTER COLUMN structure_generation DROP NOT NULL,
    ALTER COLUMN assessment_generation DROP NOT NULL,
    DROP CONSTRAINT vacancy_assessments_tier_check;
UPDATE vacancy_assessments SET tier='unknown', reason='requires_likelihood_refresh';
ALTER TABLE vacancy_assessments ADD CONSTRAINT vacancy_assessments_tier_check
    CHECK (tier IN ('high','medium','low','unknown'));

-- An observation time is not a source date.
ALTER TABLE vacancy_live_validation ALTER COLUMN source_as_of DROP NOT NULL;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION vacancy_validate_live_identity() RETURNS trigger
    LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS (SELECT 1 FROM vacancy_live_generations g WHERE g.id=NEW.generation_id
  AND g.capture_id=NEW.capture_id AND g.source_name=NEW.source_name
  AND g.normalized_sha256=NEW.normalized_sha256 AND g.observed_count>0
  AND (NEW.source_as_of IS NULL OR NEW.source_as_of <= g.retrieved_at::date)
  AND NEW.reviewed_at >= g.retrieved_at) THEN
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

-- Use the last decision, including refusals, not the last successful decision.
CREATE INDEX vacancy_result_latest ON vacancy_validation_result (generation_id, id DESC);
CREATE OR REPLACE VIEW vacancy_current_validation AS
SELECT v.* FROM vacancy_live_validation v
JOIN vacancy_live_generations g ON g.id=v.generation_id
JOIN vacancy_latest_observations h ON h.source_name=v.source_name AND h.capture_id=v.capture_id
JOIN LATERAL (
 SELECT result.* FROM vacancy_validation_result result
 WHERE result.generation_id=v.generation_id
 ORDER BY result.id DESC LIMIT 1
) r ON true
WHERE v.machine_policy_id IS NULL AND r.policy_id IS NULL AND r.policy_version=2
 AND NOT g.temporal_uncertain
 AND (v.source_name='union_structures_171' OR g.parser_admission_verified)
 AND v.capture_contract_version=1 AND v.normalized_sha256=g.normalized_sha256
 AND g.capture_id=v.capture_id AND g.source_name=v.source_name
 AND r.accepted AND r.source_name=v.source_name AND r.capture_id=v.capture_id
 AND r.normalized_sha256=v.normalized_sha256
 AND (v.source_name<>'union_assessed_value_0' OR
      r.proof->'selected_reported_av_year'=to_jsonb(v.selected_reported_av_year));

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
 RAISE EXCEPTION 'Cannot restore mandatory sources for partial vacancy assessments';
END $$;
-- +goose StatementEnd
