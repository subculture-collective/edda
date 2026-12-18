-- +goose Up
-- Changing the actual location through any owner invalidates the continuous
-- residence proof. A qualified same-altitude route may restore it afterward
-- in its own transaction. No other character or location is changed.
-- +goose StatementBegin
CREATE FUNCTION srd521_invalidate_altitude_residence() RETURNS trigger AS $$
BEGIN
    IF NEW.current_location_id IS DISTINCT FROM OLD.current_location_id THEN
        NEW.stats = NEW.stats - 'srd521_altitude_residence';
    END IF;
    RETURN NEW;
END
$$ LANGUAGE plpgsql;
-- +goose StatementEnd
CREATE TRIGGER srd521_altitude_residence_location
    BEFORE UPDATE OF current_location_id ON player_characters
    FOR EACH ROW EXECUTE FUNCTION srd521_invalidate_altitude_residence();

-- +goose Down
DROP TRIGGER srd521_altitude_residence_location ON player_characters;
DROP FUNCTION srd521_invalidate_altitude_residence();
