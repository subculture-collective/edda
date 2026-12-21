-- +goose Up
ALTER TABLE srd521_transports ADD CONSTRAINT srd521_transports_campaign_id_pair UNIQUE (id, campaign_id);
CREATE TABLE srd521_vessel_berth_bindings (
  vessel_id uuid NOT NULL,
  campaign_id uuid NOT NULL,
  actor_id uuid NOT NULL,
  location_id uuid NOT NULL,
  vessel_revision integer NOT NULL CHECK (vessel_revision > 0),
  PRIMARY KEY (vessel_id, vessel_revision),
  FOREIGN KEY (vessel_id, campaign_id) REFERENCES srd521_transports (id, campaign_id) ON DELETE CASCADE,
  FOREIGN KEY (actor_id, campaign_id) REFERENCES player_characters (id, campaign_id) ON DELETE CASCADE,
  FOREIGN KEY (location_id, campaign_id) REFERENCES locations (id, campaign_id) ON DELETE CASCADE
);
-- +goose Down
DROP TABLE srd521_vessel_berth_bindings;
ALTER TABLE srd521_transports DROP CONSTRAINT srd521_transports_campaign_id_pair;
