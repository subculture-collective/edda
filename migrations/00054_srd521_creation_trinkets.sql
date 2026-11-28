-- +goose Up
-- srd521_creation_trinkets keeps each user's saved creation trinket roll
-- (SRD 5.2.1 pp. 26-27). A user has at most one roll that no character has
-- taken, so a die can't be rolled again. Granting it records the choice
-- (empty for a row without one) and the one new character that received it;
-- deleting that campaign leaves the roll granted.
CREATE TABLE srd521_creation_trinkets (
  id             uuid        PRIMARY KEY,
  user_id        uuid        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  offer_revision text        NOT NULL,
  source_sha256  text        NOT NULL,
  die            integer     NOT NULL CHECK (die BETWEEN 1 AND 100),
  created_at     timestamptz NOT NULL DEFAULT now(),
  granted_at     timestamptz,
  choice         text,
  campaign_id    uuid        REFERENCES campaigns(id) ON DELETE SET NULL,
  CONSTRAINT srd521_creation_trinkets_grant CHECK (
    (granted_at IS NULL) = (choice IS NULL) AND (granted_at IS NOT NULL OR campaign_id IS NULL))
);

CREATE UNIQUE INDEX srd521_creation_trinkets_unclaimed
  ON srd521_creation_trinkets (user_id)
  WHERE granted_at IS NULL;

-- One created campaign, and so one created character, takes at most one.
CREATE UNIQUE INDEX srd521_creation_trinkets_campaign
  ON srd521_creation_trinkets (campaign_id);

-- +goose Down
DROP TABLE srd521_creation_trinkets;
