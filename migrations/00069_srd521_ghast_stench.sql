-- +goose Up
-- Successful saves carry between encounters, but only for the same
-- campaign, manifested Ghast, and recipient. The recipient can be a PC or
-- NPC; only the trusted encounter turn-start resolver writes this table.
CREATE TABLE srd521_ghast_stench_immunities (
 campaign_id uuid NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
 source_id uuid NOT NULL REFERENCES npcs(id) ON DELETE CASCADE,
 recipient_id uuid NOT NULL,
 expires_at integer NOT NULL CHECK(expires_at >= 86400),
 PRIMARY KEY(campaign_id, source_id, recipient_id),
 CHECK(source_id <> recipient_id)
);
-- +goose Down
DROP TABLE srd521_ghast_stench_immunities;
