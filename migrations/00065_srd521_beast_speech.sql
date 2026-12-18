-- +goose Up
CREATE TABLE srd521_beast_speech_rulings (
 campaign_id UUID NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
 actor_id UUID NOT NULL REFERENCES player_characters(id) ON DELETE CASCADE,
 beast_id UUID NOT NULL REFERENCES npcs(id) ON DELETE CASCADE,
 location_id UUID NOT NULL REFERENCES locations(id) ON DELETE CASCADE,
 revision UUID NOT NULL,
 ruling JSONB NOT NULL,
 PRIMARY KEY(campaign_id,actor_id,beast_id)
);
CREATE TABLE srd521_beast_speech_receipts (
 campaign_id UUID NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
 actor_id UUID NOT NULL REFERENCES player_characters(id) ON DELETE CASCADE,
 action_id UUID NOT NULL,
 request_hash BYTEA NOT NULL,
 receipt JSONB NOT NULL,
 PRIMARY KEY(campaign_id,actor_id,action_id)
);
-- +goose Down
DROP TABLE IF EXISTS srd521_beast_speech_receipts;
DROP TABLE IF EXISTS srd521_beast_speech_rulings;
