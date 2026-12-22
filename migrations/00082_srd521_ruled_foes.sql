-- +goose Up
-- The owner's initiative ruling covers several creatures per character, each
-- with its own stat block (docs/foe-roster.md). bandit_version holds the
-- chosen stat block's revision.
ALTER TABLE srd521_bandit_admissions ADD COLUMN stat_block text NOT NULL DEFAULT 'bandit';
ALTER TABLE srd521_bandit_admissions DROP CONSTRAINT srd521_bandit_admissions_pkey;
ALTER TABLE srd521_bandit_admissions ADD PRIMARY KEY (campaign_id, actor_id, npc_id);

-- +goose Down
-- The earlier table holds one Bandit ruling per character.
DELETE FROM srd521_bandit_admissions WHERE stat_block <> 'bandit';
DELETE FROM srd521_bandit_admissions WHERE ctid NOT IN (
  SELECT DISTINCT ON (campaign_id, actor_id) ctid FROM srd521_bandit_admissions
  ORDER BY campaign_id, actor_id, admitted DESC, (joined_encounter_id IS NULL) DESC, npc_id
);
ALTER TABLE srd521_bandit_admissions DROP CONSTRAINT srd521_bandit_admissions_pkey;
ALTER TABLE srd521_bandit_admissions ADD PRIMARY KEY (campaign_id, actor_id);
ALTER TABLE srd521_bandit_admissions DROP COLUMN stat_block;
