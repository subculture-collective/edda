-- +goose Up
-- A character sheet is projected from stats alone. This keeps the magic items a
-- character wears in stats.srd521_worn, whichever write equips, unequips,
-- attunes to, hands over or removes the item record. The rules decide what each
-- of them gives (internal/rules/srd521/magic_items.go). A magic weapon stays
-- out: its bonus is read from its own record at each attack.
-- +goose StatementBegin
CREATE FUNCTION srd521_worn_items(owner uuid) RETURNS jsonb AS $$
    SELECT jsonb_agg(jsonb_strip_nulls(jsonb_build_object(
        'id', i.id::text,
        'srd521_id', i.properties->'srd521_id',
        'srd521_item', i.properties->'srd521_item',
        'srd521_base', i.properties->'srd521_base',
        'srd521_attuned', i.properties->'srd521_attuned',
        'srd521_resistance', i.properties->'srd521_resistance'
    )) ORDER BY i.id)
    FROM items i
    WHERE i.player_character_id = owner AND i.equipped AND i.quantity > 0
      AND i.properties ?| ARRAY['srd521_id', 'srd521_item']
      AND (i.properties->'srd521_attuned' = 'true'::jsonb OR (i.rarity <> 'common' AND i.item_type <> 'weapon'))
$$ LANGUAGE sql STABLE;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION srd521_mirror_worn_items() RETURNS trigger AS $$
DECLARE
    owners uuid[] := '{}';
BEGIN
    IF TG_OP <> 'INSERT' THEN owners := owners || OLD.player_character_id; END IF;
    IF TG_OP <> 'DELETE' THEN owners := owners || NEW.player_character_id; END IF;
    UPDATE player_characters p
    SET stats = CASE WHEN w.worn IS NULL THEN p.stats - 'srd521_worn' ELSE jsonb_set(p.stats, '{srd521_worn}', w.worn) END,
        updated_at = clock_timestamp()
    FROM (SELECT o.id, srd521_worn_items(o.id) AS worn FROM (SELECT DISTINCT unnest(owners) AS id) o WHERE o.id IS NOT NULL) w
    WHERE p.id = w.id AND p.stats->'srd521_worn' IS DISTINCT FROM w.worn;
    RETURN NULL;
END
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER srd521_worn_items_change
    AFTER INSERT OR DELETE OR UPDATE OF equipped, properties, quantity, rarity, item_type, player_character_id ON items
    FOR EACH ROW EXECUTE FUNCTION srd521_mirror_worn_items();

UPDATE player_characters p SET stats = jsonb_set(p.stats, '{srd521_worn}', srd521_worn_items(p.id))
WHERE srd521_worn_items(p.id) IS NOT NULL AND jsonb_typeof(p.stats) = 'object';

-- +goose Down
DROP TRIGGER srd521_worn_items_change ON items;
DROP FUNCTION srd521_mirror_worn_items();
DROP FUNCTION srd521_worn_items(uuid);
UPDATE player_characters SET stats = stats - 'srd521_worn' WHERE stats ? 'srd521_worn';
