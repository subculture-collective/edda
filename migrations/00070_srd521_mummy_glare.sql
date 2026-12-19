-- +goose Up
CREATE TABLE srd521_mummy_glare_immunities (
 campaign_id uuid NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
 source_id uuid NOT NULL REFERENCES npcs(id) ON DELETE CASCADE,
 recipient_id uuid NOT NULL,
 expires_at integer NOT NULL CHECK(expires_at >= 86400),
 PRIMARY KEY(campaign_id, source_id, recipient_id),
 FOREIGN KEY(recipient_id,campaign_id) REFERENCES player_characters(id,campaign_id) ON DELETE CASCADE
);
-- +goose Down
DROP TABLE srd521_mummy_glare_immunities;
