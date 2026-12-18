-- +goose Up
-- A spell-generated berry owns its identity even after transfer or consumption.
-- Its private ledger records an actual consumption interval without exposing
-- inventory IDs in public spell history. Expired/consumed rows cannot be reused.
CREATE TABLE srd521_goodberry_sources (
 item_id uuid PRIMARY KEY,
 campaign_id uuid NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
 cast_id uuid NOT NULL,
 caster_id uuid NOT NULL,
 holder_id uuid NOT NULL,
 created_at integer NOT NULL CHECK(created_at>=0 AND created_at<=2147310847),
 expires_at integer NOT NULL CHECK(expires_at=created_at+86400),
 consumed_at integer,
 consume_action uuid UNIQUE,
 CHECK((consumed_at IS NULL AND consume_action IS NULL) OR
       (consumed_at IS NOT NULL AND consumed_at>=created_at AND consumed_at<expires_at AND consume_action IS NOT NULL))
);
CREATE INDEX srd521_goodberry_nourishment ON srd521_goodberry_sources(campaign_id,holder_id,consumed_at) WHERE consumed_at IS NOT NULL;
-- +goose Down
DROP TABLE srd521_goodberry_sources;
