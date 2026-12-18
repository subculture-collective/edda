-- +goose Up
CREATE TABLE srd521_druidic_inscriptions (
  id UUID PRIMARY KEY,
  campaign_id UUID NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
  location_id UUID NOT NULL REFERENCES locations(id) ON DELETE CASCADE,
  author_id UUID NOT NULL REFERENCES player_characters(id) ON DELETE CASCADE,
  body TEXT NOT NULL CHECK (char_length(body) BETWEEN 1 AND 600),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX srd521_druidic_inscriptions_scene ON srd521_druidic_inscriptions(campaign_id, location_id, created_at, id);
CREATE TABLE srd521_druidic_receipts (
  campaign_id UUID NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
  actor_id UUID NOT NULL REFERENCES player_characters(id) ON DELETE CASCADE,
  action_id UUID NOT NULL,
  request_hash BYTEA NOT NULL,
  result JSONB NOT NULL,
  PRIMARY KEY (campaign_id, actor_id, action_id)
);

-- +goose Down
DROP TABLE IF EXISTS srd521_druidic_receipts;
DROP TABLE IF EXISTS srd521_druidic_inscriptions;
