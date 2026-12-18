-- +goose Up
-- A private hearing contact cast cannot put its raw encounter into public
-- history or a returned/replayed receipt. Preserve the authoritative state
-- privately at the same turn, tied to its completed action and owning actor.
CREATE TABLE srd521_private_encounter_snapshots (
 campaign_id uuid NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
 turn_number integer NOT NULL CHECK(turn_number>0),
 action_id uuid NOT NULL UNIQUE REFERENCES turn_attempts(id) ON DELETE CASCADE,
 actor_id uuid NOT NULL,
 state jsonb NOT NULL CHECK(jsonb_typeof(state)='object' AND jsonb_typeof(state->'actors')='array'),
 PRIMARY KEY(campaign_id,turn_number),
 FOREIGN KEY(campaign_id,turn_number) REFERENCES session_logs(campaign_id,turn_number) ON DELETE CASCADE,
 FOREIGN KEY(actor_id,campaign_id) REFERENCES player_characters(id,campaign_id) ON DELETE CASCADE
);
-- +goose Down
DROP TABLE srd521_private_encounter_snapshots;
