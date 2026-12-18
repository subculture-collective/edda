-- +goose Up
-- Private GM hearing contacts: opaque handles are not NPC IDs and are never
-- published as campaign history. Facts bind an actor, scene and observed row
-- revisions. A changed scene or revision invalidates the contact.
CREATE TABLE srd521_hearing_contacts (
 token uuid PRIMARY KEY,
 campaign_id uuid NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
 listener_id uuid NOT NULL,
 npc_id uuid NOT NULL REFERENCES npcs(id) ON DELETE CASCADE,
 location_id uuid NOT NULL,
 campaign_revision timestamptz NOT NULL,
 listener_revision timestamptz NOT NULL,
 npc_revision timestamptz NOT NULL,
 encounter_revision text NOT NULL,
 distance_feet integer NOT NULL CHECK(distance_feet BETWEEN 0 AND 60),
 source_version text NOT NULL CHECK(source_version='5.2.1'),
 FOREIGN KEY(listener_id,campaign_id) REFERENCES player_characters(id,campaign_id) ON DELETE CASCADE,
 FOREIGN KEY(location_id,campaign_id) REFERENCES locations(id,campaign_id) ON DELETE CASCADE,
 UNIQUE(campaign_id,listener_id,npc_id)
);
-- +goose Down
DROP TABLE srd521_hearing_contacts;
