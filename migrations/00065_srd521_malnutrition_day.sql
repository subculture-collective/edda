-- +goose Up
-- A campaign with an explicitly tracked living food day may not skip its
-- midnight. The same transaction records the real owner closure, then writes
-- its nutrition ledger and clock. Ordinary untracked campaigns are unchanged.
-- +goose StatementBegin
CREATE FUNCTION srd521_require_nutrition_day() RETURNS trigger AS $$
DECLARE skipped boolean := false;
BEGIN
    -- Start-over keeps character stats while deleting the clock and history.
    -- Refuse that incomplete reset for tracked living actors; a real campaign
    -- deletion is still allowed (the parent campaign row is already gone).
    IF TG_OP = 'DELETE' THEN
        IF EXISTS (SELECT 1 FROM campaigns WHERE id=OLD.campaign_id)
          AND EXISTS (
            SELECT 1 FROM player_characters p
            WHERE p.campaign_id=OLD.campaign_id AND p.status='active'
              AND p.stats ? 'srd521_nutrition'
              AND COALESCE(p.stats#>>'{srd521_death_saves,dead}','false')<>'true'
          ) THEN
            RAISE EXCEPTION 'Cannot reset the tracked daily food chronology without its owner.' USING ERRCODE = '23514';
        END IF;
        RETURN OLD;
    END IF;
    IF TG_OP = 'UPDATE' THEN
        IF NEW.day = OLD.day THEN RETURN NEW; END IF;
        skipped := NEW.day <> OLD.day + 1;
    END IF;
    IF EXISTS (
        SELECT 1 FROM player_characters p
        WHERE p.campaign_id = NEW.campaign_id AND p.status = 'active'
          AND p.stats ? 'srd521_nutrition'
          AND COALESCE(p.stats#>>'{srd521_death_saves,dead}', 'false') <> 'true'
          AND (
            skipped
            OR COALESCE(p.stats#>>'{srd521_nutrition,last_day}', '') <> (NEW.day - 1)::text
            OR NOT EXISTS (
                SELECT 1 FROM session_logs l
                WHERE l.campaign_id = NEW.campaign_id AND l.input_type = 'meta'
                  AND l.tool_calls->0->>'Tool' = 'gm_nutrition_day'
                  AND l.tool_calls->0->'Arguments'->>'actor_id' = p.id::text
                  AND l.tool_calls->0->'Arguments'->>'day' = (NEW.day - 1)::text
                  AND l.tool_calls->0->'Arguments'->>'closure_id' = p.stats#>>'{srd521_nutrition,last_closure}'
            )
          )
    ) THEN
        RAISE EXCEPTION 'Settle the explicitly tracked daily food intake before crossing the campaign day.' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END
$$ LANGUAGE plpgsql;
-- +goose StatementEnd
CREATE TRIGGER srd521_nutrition_day_boundary
    BEFORE INSERT OR UPDATE OF day ON campaign_time
    FOR EACH ROW EXECUTE FUNCTION srd521_require_nutrition_day();
CREATE TRIGGER srd521_nutrition_clock_reset
    BEFORE DELETE ON campaign_time
    FOR EACH ROW EXECUTE FUNCTION srd521_require_nutrition_day();

-- +goose Down
DROP TRIGGER srd521_nutrition_clock_reset ON campaign_time;
DROP TRIGGER srd521_nutrition_day_boundary ON campaign_time;
DROP FUNCTION srd521_require_nutrition_day();
