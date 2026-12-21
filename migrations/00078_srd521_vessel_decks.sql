-- +goose Up
CREATE TABLE srd521_vessel_decks (
  vessel_id uuid PRIMARY KEY,
  campaign_id uuid NOT NULL,
  actor_id uuid NOT NULL,
  shore_id uuid NOT NULL,
  deck_id uuid NOT NULL,
  vessel_revision integer NOT NULL CHECK (vessel_revision > 0),
  UNIQUE (campaign_id, deck_id),
  CHECK (shore_id <> deck_id),
  FOREIGN KEY (vessel_id, campaign_id) REFERENCES srd521_transports(id, campaign_id) ON DELETE CASCADE,
  FOREIGN KEY (vessel_id, vessel_revision) REFERENCES srd521_vessel_berth_bindings(vessel_id,vessel_revision) ON DELETE CASCADE,
  FOREIGN KEY (actor_id, campaign_id) REFERENCES player_characters(id,campaign_id) ON DELETE CASCADE,
  FOREIGN KEY (shore_id, campaign_id) REFERENCES locations(id,campaign_id) ON DELETE CASCADE,
  FOREIGN KEY (deck_id, campaign_id) REFERENCES locations(id,campaign_id) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE srd521_vessel_decks;
