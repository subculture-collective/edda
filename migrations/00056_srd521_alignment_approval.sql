-- +goose Up
-- Trusted fixture input only. No player action can write an approval.
CREATE TABLE srd521_alignment_approval (
 campaign_id uuid NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
 actor_id uuid NOT NULL REFERENCES player_characters(id) ON DELETE CASCADE,
 alignment text NOT NULL CHECK (alignment IN ('Lawful Evil','Neutral Evil','Chaotic Evil')),
 PRIMARY KEY (campaign_id, actor_id, alignment)
);
-- +goose Down
DROP TABLE srd521_alignment_approval;
