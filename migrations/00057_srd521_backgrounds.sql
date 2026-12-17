-- +goose Up
-- Append-only published campaign content. The confirmation request UUID
-- identifies one immutable version, independently of the display name.
CREATE TABLE srd521_backgrounds (
 campaign_id uuid NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
 version_id uuid NOT NULL,
 source_version text NOT NULL CHECK (source_version='5.2.1'),
 definition jsonb NOT NULL CHECK (jsonb_typeof(definition)='object'),
 PRIMARY KEY(campaign_id,version_id)
);
-- +goose Down
DROP TABLE srd521_backgrounds;
