-- +goose Up
CREATE TABLE srd521_bandit_admissions (
  campaign_id uuid NOT NULL,
  actor_id uuid NOT NULL,
  location_id uuid NOT NULL,
  npc_id uuid NOT NULL REFERENCES npcs(id) ON DELETE CASCADE,
  revision uuid NOT NULL,
  basis text NOT NULL,
  bandit_version text NOT NULL,
  admitted boolean NOT NULL,
  fresh_uninjured boolean NOT NULL,
  joined_encounter_id uuid,
  CHECK (admitted OR (NOT fresh_uninjured AND joined_encounter_id IS NULL)),
  distance_feet integer NOT NULL CHECK (distance_feet BETWEEN 0 AND 80),
  cover text NOT NULL CHECK (cover IN ('none','half','three-quarters')),
  light text NOT NULL CHECK (light IN ('bright','dim')),
  PRIMARY KEY (campaign_id,actor_id),
  FOREIGN KEY (actor_id,campaign_id) REFERENCES player_characters(id,campaign_id) ON DELETE CASCADE,
  FOREIGN KEY (location_id,campaign_id) REFERENCES locations(id,campaign_id) ON DELETE CASCADE
);
CREATE TABLE srd521_bandit_disclosures (
  campaign_id uuid NOT NULL,
  actor_id uuid NOT NULL,
  location_id uuid NOT NULL,
  npc_id uuid NOT NULL REFERENCES npcs(id) ON DELETE CASCADE,
  basis text NOT NULL,
  name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
  PRIMARY KEY (campaign_id,actor_id,location_id,npc_id,basis),
  FOREIGN KEY (actor_id,campaign_id) REFERENCES player_characters(id,campaign_id) ON DELETE CASCADE,
  FOREIGN KEY (location_id,campaign_id) REFERENCES locations(id,campaign_id) ON DELETE CASCADE
);
-- +goose Down
DROP TABLE srd521_bandit_disclosures;
DROP TABLE srd521_bandit_admissions;
