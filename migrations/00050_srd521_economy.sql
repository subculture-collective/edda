-- +goose Up
-- srd521_economy_records holds the facts a GM declares for coin actions (SRD
-- 5.2.1 pp. 89 and 101-102) and each character's recorded lifestyle choice.
-- subject separates records that may be open side by side: a character has one
-- open charge, a campaign one open lifestyle period, and so on. A record is
-- consumed or withdrawn, never rewritten.
CREATE TABLE srd521_economy_records (
  id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
  campaign_id  uuid        NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
  character_id uuid,
  kind         text        NOT NULL CHECK (kind IN ('charge', 'offer', 'valuable', 'lifestyle-period', 'lifestyle-choice', 'inclusion-mark')),
  status       text        NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'used', 'withdrawn')),
  subject      text        NOT NULL DEFAULT '',
  facts        jsonb       NOT NULL,
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT srd521_economy_records_character_fk
    FOREIGN KEY (character_id, campaign_id)
    REFERENCES player_characters(id, campaign_id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX srd521_economy_records_open
  ON srd521_economy_records (campaign_id, kind, COALESCE(character_id, '00000000-0000-0000-0000-000000000000'::uuid), subject)
  WHERE status = 'open';

-- srd521_coin_receipts keeps the private operands of each confirmed coin
-- action: the coins named, the holding before and after, and the records used.
-- The public history in session_logs holds none of them.
CREATE TABLE srd521_coin_receipts (
  action_id    uuid        PRIMARY KEY,
  campaign_id  uuid        NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
  character_id uuid        NOT NULL,
  kind         text        NOT NULL,
  operands     jsonb       NOT NULL,
  created_at   timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT srd521_coin_receipts_character_fk
    FOREIGN KEY (character_id, campaign_id)
    REFERENCES player_characters(id, campaign_id) ON DELETE CASCADE
);

CREATE INDEX srd521_coin_receipts_campaign ON srd521_coin_receipts (campaign_id);

-- +goose Down
DROP TABLE srd521_coin_receipts;
DROP TABLE srd521_economy_records;
