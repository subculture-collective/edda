-- +goose Up
-- A waiting fight can take place underwater (docs/underwater-combat.md): in calm water,
-- or in a strong current. Every creature of one fight has the same value.
ALTER TABLE srd521_bandit_admissions ADD COLUMN water text NOT NULL DEFAULT '' CHECK (water IN ('', 'calm', 'strong-current'));

-- +goose Down
ALTER TABLE srd521_bandit_admissions DROP COLUMN water;
