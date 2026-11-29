-- +goose Up
ALTER TABLE parcel_owner_labels
  ADD COLUMN estate_heirs_name_indicator TEXT NOT NULL DEFAULT 'unknown',
  ADD COLUMN estate_heirs_matched_term TEXT,
  ADD COLUMN estate_heirs_owner_line SMALLINT,
  ADD COLUMN classifier_version SMALLINT NOT NULL DEFAULT 0,
  ADD CONSTRAINT owner_estate_heirs_evidence CHECK (
    (estate_heirs_name_indicator = 'matched' AND estate_heirs_matched_term IS NOT NULL AND estate_heirs_owner_line IS NOT NULL AND estate_heirs_matched_term IN ('ESTATE OF','ESTATE','HEIR','HEIRS') AND estate_heirs_owner_line IN (1,2))
    OR (estate_heirs_name_indicator IN ('not_detected','unknown') AND estate_heirs_matched_term IS NULL AND estate_heirs_owner_line IS NULL)
  ),
  ADD CONSTRAINT owner_classifier_version CHECK (classifier_version = 1 OR (classifier_version = 0 AND estate_heirs_name_indicator = 'unknown' AND estate_heirs_matched_term IS NULL AND estate_heirs_owner_line IS NULL));
CREATE INDEX parcel_owner_labels_estate_heirs_matched ON parcel_owner_labels(parcel_id) WHERE estate_heirs_name_indicator='matched';

-- +goose Down
DROP INDEX parcel_owner_labels_estate_heirs_matched;
ALTER TABLE parcel_owner_labels DROP CONSTRAINT owner_classifier_version, DROP CONSTRAINT owner_estate_heirs_evidence,
  DROP COLUMN classifier_version, DROP COLUMN estate_heirs_owner_line, DROP COLUMN estate_heirs_matched_term, DROP COLUMN estate_heirs_name_indicator;
