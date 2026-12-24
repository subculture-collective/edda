-- +goose Up
-- A Flame Tongue burns until its wielder drops, stows or sheathes it. This puts
-- its flames out whichever write takes the weapon out of the hand.
-- +goose StatementBegin
CREATE FUNCTION srd521_douse_stowed_weapon() RETURNS trigger AS $$
BEGIN
    NEW.properties := NEW.properties - 'srd521_lit';
    RETURN NEW;
END
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER srd521_stowed_weapon
    BEFORE UPDATE OF equipped, player_character_id ON items
    FOR EACH ROW WHEN (NEW.properties ? 'srd521_lit' AND (NOT NEW.equipped OR NEW.player_character_id IS DISTINCT FROM OLD.player_character_id))
    EXECUTE FUNCTION srd521_douse_stowed_weapon();

-- +goose Down
DROP TRIGGER srd521_stowed_weapon ON items;
DROP FUNCTION srd521_douse_stowed_weapon();
UPDATE items SET properties = properties - 'srd521_lit' WHERE properties ? 'srd521_lit';
