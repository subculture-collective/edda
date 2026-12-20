-- +goose Up
CREATE TABLE srd521_faith_recipient_rulings (
  token UUID PRIMARY KEY,
  campaign_id UUID NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
  actor_id UUID NOT NULL REFERENCES player_characters(id) ON DELETE CASCADE,
  npc_id UUID NOT NULL REFERENCES npcs(id) ON DELETE CASCADE,
  location_id UUID NOT NULL REFERENCES locations(id) ON DELETE CASCADE,
  revision TEXT NOT NULL,
  distance_feet INTEGER NOT NULL CHECK (distance_feet BETWEEN 0 AND 60),
  cover TEXT NOT NULL CHECK (cover IN ('none', 'half', 'three-quarters')),
  UNIQUE (campaign_id, actor_id, npc_id)
);
-- +goose Down
DROP TABLE srd521_faith_recipient_rulings;
