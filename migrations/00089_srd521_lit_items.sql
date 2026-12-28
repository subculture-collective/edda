-- +goose Up
-- A Flame Tongue or a Gem of Brightness sheds its light only while it is lit, so what a
-- character wears and holds has to say so.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION srd521_worn_items(owner uuid) RETURNS jsonb AS $$
    SELECT jsonb_agg(jsonb_strip_nulls(jsonb_build_object(
        'id', i.id::text,
        'srd521_id', i.properties->'srd521_id',
        'srd521_item', i.properties->'srd521_item',
        'srd521_base', i.properties->'srd521_base',
        'srd521_attuned', i.properties->'srd521_attuned',
        'srd521_lit', i.properties->'srd521_lit',
        'srd521_resistance', i.properties->'srd521_resistance'
    )) ORDER BY i.id)
    FROM items i
    WHERE i.player_character_id = owner AND i.equipped AND i.quantity > 0
      AND i.properties ?| ARRAY['srd521_id', 'srd521_item']
      AND (i.properties->'srd521_attuned' = 'true'::jsonb OR (i.rarity <> 'common' AND i.item_type <> 'weapon'))
$$ LANGUAGE sql STABLE;
-- +goose StatementEnd

UPDATE player_characters p SET stats = jsonb_set(p.stats, '{srd521_worn}', srd521_worn_items(p.id))
WHERE jsonb_typeof(p.stats) = 'object' AND EXISTS (SELECT 1 FROM items i WHERE i.player_character_id = p.id AND i.equipped AND i.properties ? 'srd521_lit') AND srd521_worn_items(p.id) IS NOT NULL;

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION srd521_worn_items(owner uuid) RETURNS jsonb AS $$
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

UPDATE player_characters p SET stats = jsonb_set(p.stats, '{srd521_worn}', srd521_worn_items(p.id))
WHERE jsonb_typeof(p.stats) = 'object' AND EXISTS (SELECT 1 FROM items i WHERE i.player_character_id = p.id AND i.equipped AND i.properties ? 'srd521_lit') AND srd521_worn_items(p.id) IS NOT NULL;
