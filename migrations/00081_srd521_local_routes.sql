-- +goose Up
CREATE TABLE srd521_local_routes (
 id uuid PRIMARY KEY,
 campaign_id uuid NOT NULL,
 actor_id uuid NOT NULL,
 origin_id uuid NOT NULL,
 destination_id uuid NOT NULL,
 name text NOT NULL,
 basis text NOT NULL,
 facts jsonb,
 CHECK(origin_id<>destination_id),
 UNIQUE(campaign_id,actor_id,origin_id,destination_id,basis),
 FOREIGN KEY(actor_id,campaign_id) REFERENCES player_characters(id,campaign_id) ON DELETE CASCADE,
 FOREIGN KEY(origin_id,campaign_id) REFERENCES locations(id,campaign_id) ON DELETE CASCADE,
 FOREIGN KEY(destination_id,campaign_id) REFERENCES locations(id,campaign_id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX srd521_local_routes_one_pair ON srd521_local_routes(campaign_id, LEAST(origin_id,destination_id),GREATEST(origin_id,destination_id)) WHERE facts IS NOT NULL;
-- +goose Down
DROP TABLE srd521_local_routes;
