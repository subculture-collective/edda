-- +goose Up
CREATE TABLE srd521_vessel_deckhand_assignments (
  assignment_id uuid PRIMARY KEY,
  release_id uuid UNIQUE,
  campaign_id uuid NOT NULL,
  vessel_id uuid NOT NULL,
  vessel_revision integer NOT NULL CHECK (vessel_revision > 0),
  actor_id uuid NOT NULL,
  scene_id uuid NOT NULL,
  npc_id uuid NOT NULL REFERENCES npcs(id) ON DELETE CASCADE,
  payment_id uuid NOT NULL REFERENCES srd521_coin_receipts(action_id) ON DELETE CASCADE,
  actor_revision timestamptz NOT NULL,
  FOREIGN KEY (vessel_id, vessel_revision) REFERENCES srd521_vessel_berth_bindings(vessel_id,vessel_revision) ON DELETE CASCADE,
  FOREIGN KEY (actor_id, campaign_id) REFERENCES player_characters(id,campaign_id) ON DELETE CASCADE,
  FOREIGN KEY (scene_id, campaign_id) REFERENCES locations(id,campaign_id) ON DELETE CASCADE,
  CHECK (release_id IS DISTINCT FROM assignment_id)
);
CREATE UNIQUE INDEX srd521_vessel_deckhand_exclusive
 ON srd521_vessel_deckhand_assignments(campaign_id,npc_id) WHERE release_id IS NULL;

-- +goose Down
DROP TABLE srd521_vessel_deckhand_assignments;
