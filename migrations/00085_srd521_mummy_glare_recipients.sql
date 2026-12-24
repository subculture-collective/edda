-- +goose Up
-- A Mummy a character raised with Create Undead uses Dreadful Glare on the
-- character's foes, so an immunity's recipient can be an NPC as well as a
-- character, like a Ghast's Stench.
ALTER TABLE srd521_mummy_glare_immunities DROP CONSTRAINT srd521_mummy_glare_immunities_recipient_id_campaign_id_fkey;
-- +goose Down
DELETE FROM srd521_mummy_glare_immunities m WHERE NOT EXISTS (SELECT 1 FROM player_characters p WHERE p.id=m.recipient_id AND p.campaign_id=m.campaign_id);
ALTER TABLE srd521_mummy_glare_immunities ADD CONSTRAINT srd521_mummy_glare_immunities_recipient_id_campaign_id_fkey
 FOREIGN KEY(recipient_id,campaign_id) REFERENCES player_characters(id,campaign_id) ON DELETE CASCADE;
