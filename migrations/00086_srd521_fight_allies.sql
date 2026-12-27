-- +goose Up
-- An admitted creature can fight beside the character instead of against them
-- (docs/multi-creature-encounters.md).
ALTER TABLE srd521_bandit_admissions ADD COLUMN ally boolean NOT NULL DEFAULT false;

-- +goose Down
-- The earlier table holds foes only.
DELETE FROM srd521_bandit_admissions WHERE ally;
ALTER TABLE srd521_bandit_admissions DROP COLUMN ally;
