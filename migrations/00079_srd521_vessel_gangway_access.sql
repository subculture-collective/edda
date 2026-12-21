-- +goose Up
CREATE TABLE srd521_vessel_gangway_access (
  campaign_id uuid NOT NULL,
  vessel_id uuid NOT NULL,
  vessel_revision integer NOT NULL CHECK (vessel_revision > 0),
  policy_revision integer NOT NULL CHECK (policy_revision > 0),
  actor_id uuid NOT NULL,
  shore_id uuid NOT NULL,
  deck_id uuid NOT NULL,
  event_id uuid NOT NULL,
  gangway_present boolean NOT NULL,
  shore_to_deck boolean NOT NULL,
  deck_to_shore boolean NOT NULL,
  PRIMARY KEY (vessel_id,vessel_revision,policy_revision),
  UNIQUE (campaign_id,event_id),
  CHECK (shore_id <> deck_id),
  CHECK (gangway_present OR (NOT shore_to_deck AND NOT deck_to_shore)),
  FOREIGN KEY (vessel_id,campaign_id) REFERENCES srd521_transports(id,campaign_id) ON DELETE CASCADE,
  FOREIGN KEY (vessel_id,vessel_revision) REFERENCES srd521_vessel_berth_bindings(vessel_id,vessel_revision) ON DELETE CASCADE,
  FOREIGN KEY (actor_id,campaign_id) REFERENCES player_characters(id,campaign_id) ON DELETE CASCADE,
  FOREIGN KEY (shore_id,campaign_id) REFERENCES locations(id,campaign_id) ON DELETE CASCADE,
  FOREIGN KEY (deck_id,campaign_id) REFERENCES locations(id,campaign_id) ON DELETE CASCADE
);
-- +goose Down
DROP TABLE srd521_vessel_gangway_access;
