-- +goose Up
ALTER TABLE user_parcel_record_operations ADD COLUMN devnet_history_fingerprint bytea CHECK (devnet_history_fingerprint IS NULL OR octet_length(devnet_history_fingerprint)=32);
-- +goose Down
ALTER TABLE user_parcel_record_operations DROP COLUMN devnet_history_fingerprint;
