-- +goose Up
-- A transport identity is not a living creature. The campaign owner binds
-- the two actual records explicitly; neither can be shared or silently
-- replaced. Rest events record a real uninterrupted stationary hour.
CREATE TABLE srd521_travel_mount_bindings (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 campaign_id uuid NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
 actor_id uuid NOT NULL,
 animal_id uuid NOT NULL REFERENCES srd521_transports(id) ON DELETE CASCADE,
 horse_id uuid NOT NULL REFERENCES npcs(id) ON DELETE CASCADE,
 revision uuid NOT NULL,
 bound_at integer NOT NULL CHECK(bound_at>=0),
 last_rest_id uuid,
 last_rest_end integer,
 FOREIGN KEY(actor_id,campaign_id) REFERENCES player_characters(id,campaign_id) ON DELETE CASCADE,
 UNIQUE(campaign_id,actor_id), UNIQUE(animal_id), UNIQUE(horse_id),
 CHECK((last_rest_id IS NULL AND last_rest_end IS NULL) OR (last_rest_id IS NOT NULL AND last_rest_end IS NOT NULL AND last_rest_end>=bound_at+3600))
);
CREATE TABLE srd521_travel_mount_events (
 event_id uuid PRIMARY KEY,
 campaign_id uuid NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
 actor_id uuid NOT NULL,
 request_hash text NOT NULL,
 receipt jsonb NOT NULL,
 FOREIGN KEY(actor_id,campaign_id) REFERENCES player_characters(id,campaign_id) ON DELETE CASCADE
);
-- +goose Down
DROP TABLE srd521_travel_mount_events;
DROP TABLE srd521_travel_mount_bindings;
