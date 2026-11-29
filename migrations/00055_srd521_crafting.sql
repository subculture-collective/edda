-- +goose Up
-- The crafting project ledger (SRD 5.2.1 pp. 103 and 206-207). A project has
-- one start, a fixed day count in its saved descriptor, recorded workdays and
-- one completion that creates one item. Its cost is paid once, by the coin
-- action that opens it.
CREATE TABLE srd521_crafting_projects (
  id                uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
  campaign_id       uuid        NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
  character_id      uuid        NOT NULL,
  procedure         text        NOT NULL,
  product           text        NOT NULL,
  descriptor        jsonb       NOT NULL,
  required_days     integer     NOT NULL CHECK (required_days >= 1),
  started_day       integer     NOT NULL CHECK (started_day >= 1),
  status            text        NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'completed')),
  revision          integer     NOT NULL DEFAULT 1 CHECK (revision >= 1),
  -- item_id is the one item the completion created. It stays when that item
  -- later changes hands or is removed.
  item_id           uuid,
  completion_action uuid,
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT srd521_crafting_projects_completion
    CHECK ((status = 'completed') = (item_id IS NOT NULL AND completion_action IS NOT NULL)),
  CONSTRAINT srd521_crafting_projects_character_fk
    FOREIGN KEY (character_id, campaign_id)
    REFERENCES player_characters(id, campaign_id) ON DELETE CASCADE
);

CREATE INDEX srd521_crafting_projects_owner ON srd521_crafting_projects (campaign_id, character_id);

-- One row records 8 hours of one participant on one campaign day. A
-- participant records at most one workday per campaign day across all projects.
CREATE TABLE srd521_crafting_workdays (
  project_id   uuid        NOT NULL REFERENCES srd521_crafting_projects(id) ON DELETE CASCADE,
  campaign_id  uuid        NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
  character_id uuid        NOT NULL,
  day          integer     NOT NULL CHECK (day >= 1),
  hours        integer     NOT NULL CHECK (hours = 8),
  action_id    uuid        NOT NULL,
  created_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (project_id, day, character_id),
  CONSTRAINT srd521_crafting_workdays_one_per_day UNIQUE (campaign_id, character_id, day),
  CONSTRAINT srd521_crafting_workdays_character_fk
    FOREIGN KEY (character_id, campaign_id)
    REFERENCES player_characters(id, campaign_id) ON DELETE CASCADE
);

-- A typed GM ruling for one character's product. It is open until the start
-- that relied on it attaches it to the project. The ledger infers none.
CREATE TABLE srd521_crafting_rulings (
  id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
  campaign_id  uuid        NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
  character_id uuid        NOT NULL,
  procedure    text        NOT NULL,
  product      text        NOT NULL,
  project_id   uuid        REFERENCES srd521_crafting_projects(id) ON DELETE CASCADE,
  kind         text        NOT NULL CHECK (kind IN ('raw-material-availability', 'assigned-tool', 'raw-material-amount', 'day-count', 'extra-assistants', 'workday-without-components')),
  value        jsonb       NOT NULL,
  gm_user_id   uuid        NOT NULL,
  disclosed    boolean     NOT NULL DEFAULT false,
  status       text        NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'used', 'withdrawn')),
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT srd521_crafting_rulings_attached CHECK ((status = 'used') = (project_id IS NOT NULL)),
  CONSTRAINT srd521_crafting_rulings_character_fk
    FOREIGN KEY (character_id, campaign_id)
    REFERENCES player_characters(id, campaign_id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX srd521_crafting_rulings_open
  ON srd521_crafting_rulings (campaign_id, character_id, product, kind)
  WHERE status = 'open';

-- +goose Down
DROP TABLE srd521_crafting_rulings;
DROP TABLE srd521_crafting_workdays;
DROP TABLE srd521_crafting_projects;
