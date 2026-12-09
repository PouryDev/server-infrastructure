-- +goose Up
ALTER TABLE shop_tryon_settings
    ADD COLUMN gapgpt_key_cipher text NOT NULL DEFAULT '',
    ADD COLUMN credential_revision bigint NOT NULL DEFAULT 0 CHECK (credential_revision >= 0);
-- Previously a live flag could depend on an environment-only key. Switch that
-- state to local mode until the administrator configures the new credential.
UPDATE shop_tryon_settings SET live_photo=false WHERE live_photo;
ALTER TABLE shop_tryon_settings
    ADD CONSTRAINT shop_tryon_live_requires_key CHECK (NOT live_photo OR gapgpt_key_cipher <> '');

-- +goose Down
ALTER TABLE shop_tryon_settings DROP CONSTRAINT shop_tryon_live_requires_key,
    DROP COLUMN gapgpt_key_cipher, DROP COLUMN credential_revision;
