-- +goose Up
-- Private, immutable percentile check receipt. The typed crafting ruling is
-- the only material availability consumed by a project.
CREATE TABLE srd521_magic_material_checks (
  campaign_id uuid NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
  action_id uuid NOT NULL,
  ruling_id uuid NOT NULL UNIQUE REFERENCES srd521_crafting_rulings(id) ON DELETE CASCADE,
  character_id uuid NOT NULL,
  product text NOT NULL,
  location_id uuid NOT NULL,
  settlement text NOT NULL CHECK (settlement IN ('city','town','village')),
  day integer NOT NULL CHECK (day >= 1),
  percentile integer NOT NULL CHECK (percentile BETWEEN 1 AND 100),
  available boolean NOT NULL,
  disclosed boolean NOT NULL,
  PRIMARY KEY (campaign_id,action_id),
  FOREIGN KEY (character_id,campaign_id) REFERENCES player_characters(id,campaign_id) ON DELETE CASCADE,
  CHECK (available = (percentile <= CASE WHEN settlement='city' THEN 75 ELSE 25 END))
);
CREATE INDEX srd521_magic_material_checks_owner ON srd521_magic_material_checks(campaign_id, character_id, product, day DESC);
-- +goose Down
DROP TABLE srd521_magic_material_checks;
