-- +goose Up
CREATE TABLE shop_login_aliases (
 alias text PRIMARY KEY CHECK(alias<>'' AND alias=lower(btrim(alias))),
 user_id text NOT NULL REFERENCES shop_users(id) ON DELETE CASCADE
);
CREATE INDEX shop_login_aliases_user ON shop_login_aliases(user_id);
CREATE TABLE shop_legacy_records (
 source text NOT NULL,
 kind text NOT NULL,
 id text NOT NULL,
 data jsonb NOT NULL,
 PRIMARY KEY(source,kind,id)
);
-- +goose Down
DROP TABLE shop_legacy_records,shop_login_aliases;
