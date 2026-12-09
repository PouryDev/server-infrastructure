-- +goose Up
ALTER TABLE shop_tryon_paid_attempt ADD COLUMN attempt_no bigint GENERATED ALWAYS AS IDENTITY,
    ADD COLUMN provider_status integer NOT NULL DEFAULT 0 CHECK (provider_status BETWEEN 0 AND 599),
    ADD COLUMN provider_code text NOT NULL DEFAULT '';

-- Keep the single-row claim table compatible with the previous image.
-- A manual release atomically moves the failed row here, preserving the audit.
CREATE TABLE shop_tryon_paid_attempt_history (LIKE shop_tryon_paid_attempt INCLUDING DEFAULTS);
ALTER TABLE shop_tryon_paid_attempt_history ADD COLUMN released_at timestamptz NOT NULL DEFAULT now(),
    ADD PRIMARY KEY (attempt_no);

-- +goose Down
DROP TABLE shop_tryon_paid_attempt_history;
ALTER TABLE shop_tryon_paid_attempt DROP COLUMN attempt_no,
    DROP COLUMN provider_status, DROP COLUMN provider_code;
