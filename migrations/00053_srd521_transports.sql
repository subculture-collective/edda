-- +goose Up
-- srd521_transports holds the owned animals, drawn vehicles and vessels a GM
-- declares (SRD 5.2.1 pp. 100-101). identity is the GM's name for one
-- instance; row_id is its catalogue table row. state holds an animal's pack
-- load, a drawn vehicle's hitch, or a vessel's Hit Points and berth. Every
-- change adds one to revision. A NULL character owns a vessel for the party.
CREATE TABLE srd521_transports (
  id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
  campaign_id  uuid        NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
  character_id uuid,
  kind         text        NOT NULL CHECK (kind IN ('animal', 'drawn-vehicle', 'vessel')),
  identity     text        NOT NULL,
  row_id       text        NOT NULL,
  status       text        NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'withdrawn')),
  revision     integer     NOT NULL DEFAULT 1 CHECK (revision >= 1),
  state        jsonb       NOT NULL DEFAULT '{}'::jsonb,
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT srd521_transports_owner CHECK (kind = 'vessel' OR character_id IS NOT NULL),
  CONSTRAINT srd521_transports_character_fk
    FOREIGN KEY (character_id, campaign_id)
    REFERENCES player_characters(id, campaign_id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX srd521_transports_identity
  ON srd521_transports (campaign_id, lower(identity))
  WHERE status = 'open';

-- srd521_vessel_damage keeps each applied damage instance under the ID of the
-- event that dealt it, so a retried declaration never applies it twice.
CREATE TABLE srd521_vessel_damage (
  event_id    uuid        PRIMARY KEY,
  campaign_id uuid        NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
  vessel_id   uuid        NOT NULL REFERENCES srd521_transports(id) ON DELETE CASCADE,
  request     jsonb       NOT NULL,
  receipt     jsonb       NOT NULL,
  created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX srd521_vessel_damage_campaign ON srd521_vessel_damage (campaign_id);

-- A GM policy record turns magic-item buying and selling on.
ALTER TABLE srd521_economy_records DROP CONSTRAINT srd521_economy_records_kind_check;
ALTER TABLE srd521_economy_records ADD CONSTRAINT srd521_economy_records_kind_check
  CHECK (kind IN ('charge', 'offer', 'valuable', 'lifestyle-period', 'lifestyle-choice', 'inclusion-mark', 'magic-item-policy'));

-- +goose Down
DELETE FROM srd521_economy_records WHERE kind = 'magic-item-policy';
ALTER TABLE srd521_economy_records DROP CONSTRAINT srd521_economy_records_kind_check;
ALTER TABLE srd521_economy_records ADD CONSTRAINT srd521_economy_records_kind_check
  CHECK (kind IN ('charge', 'offer', 'valuable', 'lifestyle-period', 'lifestyle-choice', 'inclusion-mark'));
DROP TABLE srd521_vessel_damage;
DROP TABLE srd521_transports;
