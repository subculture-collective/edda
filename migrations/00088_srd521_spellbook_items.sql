-- +goose Up
-- A Wizard's sheet names the item its spellbook is, so that a book which is
-- somewhere else can't be studied (docs/wizard-and-sorcerer.md).
UPDATE player_characters p
SET stats = jsonb_set(p.stats, '{srd521,features,spellbook,item}', to_jsonb(b.id::text))
FROM (
    SELECT DISTINCT ON (campaign_id, properties->>'srd521_wizard_owner')
        id, campaign_id, properties->>'srd521_wizard_owner' AS owner
    FROM items
    WHERE properties->>'srd521_id' = 'spellbook' AND properties->>'srd521_wizard_owner' IS NOT NULL
    ORDER BY campaign_id, properties->>'srd521_wizard_owner', created_at, id
) b
WHERE b.campaign_id = p.campaign_id AND b.owner = p.id::text
    AND p.stats#>'{srd521,features,spellbook}' IS NOT NULL;

-- +goose Down
UPDATE player_characters
SET stats = stats#-'{srd521,features,spellbook,item}'
WHERE stats#>'{srd521,features,spellbook,item}' IS NOT NULL;
