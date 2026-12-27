package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// payCurses takes from each holder of a Rotting Fist's curse what the 24-hour periods
// since the last payment cost it (docs/curses.md). It runs after everything that moves
// the campaign clock. A creature that isn't a character pays once no fight is on, and
// its toll is returned only where a character is there to see it.
func payCurses(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter, dice srd521.Dice) ([]srd521.RottingToll, error) {
	now, err := damageClock(ctx, tx, campaign, encounter)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT id,name,true,stats->'`+srd521.CursesKey+`',true FROM player_characters WHERE campaign_id=$1 AND stats @> $2::jsonb
		UNION ALL
		SELECT n.id,n.name,false,n.properties->'`+srd521.CursesKey+`',EXISTS(SELECT 1 FROM player_characters p WHERE p.campaign_id=n.campaign_id AND p.current_location_id=n.location_id)
		FROM npcs n WHERE n.campaign_id=$1 AND n.alive AND NOT $3::bool AND n.properties @> $2::jsonb
		ORDER BY 3 DESC,1`, campaign, srd521.RottingFistHolders, activeEncounter(encounter))
	if err != nil {
		return nil, fmt.Errorf("read who a Rotting Fist cursed: %w", err)
	}
	type holder struct {
		ID        uuid.UUID
		Name      string
		Character bool
		Curses    json.RawMessage
		Seen      bool
	}
	holders, err := pgx.CollectRows(rows, pgx.RowToStructByPos[holder])
	if err != nil {
		return nil, err
	}
	var out []srd521.RottingToll
	for _, h := range holders {
		var curses []srd521.Curse
		if err := json.Unmarshal(h.Curses, &curses); err != nil {
			continue // Another character's unreadable record holds up nobody's turn.
		}
		i := slices.IndexFunc(curses, func(c srd521.Curse) bool { return c.DaysDue(now) > 0 })
		if i < 0 {
			continue
		}
		toll := srd521.NewRottingToll(h.ID.String(), h.Name, h.Character)
		pay, save := payCreatureCurse, saveCreatureList[srd521.Curse]
		if h.Character {
			pay, save = payCharacterCurse, saveStatList[srd521.Curse]
		}
		before := curses[i].Days
		if err := pay(ctx, tx, campaign, h.ID, encounter, &curses[i], toll, now, dice); err != nil {
			return nil, err
		}
		if curses[i].Days == before {
			continue
		}
		if err := save(ctx, tx, campaign, h.ID, srd521.CursesKey, curses); err != nil {
			return nil, err
		}
		if toll.Days > 0 && h.Seen {
			out = append(out, *toll)
		}
	}
	return out, nil
}

// payCharacterCurse charges a character the days due under curse.
func payCharacterCurse(ctx context.Context, tx pgx.Tx, campaign, id uuid.UUID, encounter *combat.Encounter, curse *srd521.Curse, toll *srd521.RottingToll, now int, dice srd521.Dice) error {
	for curse.DaysDue(now) > 0 {
		at := curse.NextToll()
		hp, maxHP, stats, saves, err := lockedCharacter(ctx, tx, campaign, id)
		if err != nil {
			return err
		}
		if saves.Dead { // The curse takes nothing from the dead.
			curse.Days++
			continue
		}
		if maxHP == 0 { // Another body than its own died; its soul is about to leave.
			return nil
		}
		held, err := srd521.MaximumHeldBySpells(stats)
		if err != nil {
			return err
		}
		aura, err := game.ReadAuraOfLife(ctx, tx, campaign, id, at, false)
		if err != nil {
			return err
		}
		if aura != nil {
			curse.Days++
			toll.Keep(hp, maxHP)
			continue
		}
		// With Aid gone nothing would be left of the maximum, so the day waits for that.
		if held > 0 && maxHP-held <= 1 {
			return nil
		}
		loss, err := srd521.RollRottingLoss(maxHP, held, dice)
		if err != nil {
			return err
		}
		receipt, err := lowerHPMaximum(ctx, tx, campaign, id, encounter, srd521.HPMaxReduction{ID: curse.ID, Source: srd521.RottingFistSource, Amount: loss.Amount}, held, at)
		if err != nil {
			return err
		}
		curse.Days++
		toll.Take(*loss, receipt.MaxHPBefore, receipt.MaxHPAfter, receipt.HPAfter, receipt.MaxHPAfter == 0 && !srd521.BodySpared(stats))
	}
	return nil
}

// payCreatureCurse charges a creature the days due under curse. One whose Hit Point
// maximum Edda doesn't know owes them until it does.
func payCreatureCurse(ctx context.Context, tx pgx.Tx, campaign, id uuid.UUID, encounter *combat.Encounter, curse *srd521.Curse, toll *srd521.RottingToll, now int, dice srd521.Dice) error {
	var hp int
	var properties []byte
	if err := tx.QueryRow(ctx, `SELECT COALESCE(hp,0),properties FROM npcs WHERE id=$1 AND campaign_id=$2 AND alive FOR UPDATE`, id, campaign).Scan(&hp, &properties); err != nil {
		return err
	}
	maximum, err := game.CreatureMaximum(ctx, tx, campaign, id)
	if err != nil || maximum == 0 {
		return err
	}
	stored, err := srd521.DecodeHPMaxReductions(properties)
	if err != nil {
		return err
	}
	for curse.DaysDue(now) > 0 {
		curse.Days++
		if maximum == 0 {
			continue
		}
		loss, err := srd521.RollRottingLoss(maximum, 0, dice)
		if err != nil {
			return err
		}
		stored = srd521.AddHPMaxReduction(stored, srd521.HPMaxReduction{ID: curse.ID, Source: srd521.RottingFistSource, Amount: loss.Amount})
		maximum -= loss.Amount
		toll.Wither(maximum == 0)
	}
	if err := saveCreatureList(ctx, tx, campaign, id, srd521.HPMaxReductionsKey, stored); err != nil {
		return err
	}
	if maximum == 0 {
		if err := killCreatureOutright(withoutKillTracking(ctx), tx, campaign, id, encounter); err != nil {
			return err
		}
		return causeOfDeath(ctx, tx, campaign, id, srd521.DeathByHPMaximum)
	}
	return guarded(ctx, tx, `UPDATE npcs SET hp=LEAST(hp,$3::int),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, id, campaign, maximum)
}

// curseCreature puts a curse on a creature that isn't a character, and reports whether
// it is new.
func curseCreature(ctx context.Context, tx pgx.Tx, campaign, id uuid.UUID, curse srd521.Curse) (bool, error) {
	stored, err := creatureCurses(ctx, tx, campaign, id)
	if err != nil {
		return false, err
	}
	after, placed, err := srd521.AddCurse(stored, curse)
	if err != nil || !placed {
		return false, err
	}
	return true, saveCreatureList(ctx, tx, campaign, id, srd521.CursesKey, after)
}

// endCreatureCurses ends the curses a creature that isn't a character carries, or only
// the one with the given ID, and returns them.
func endCreatureCurses(ctx context.Context, tx pgx.Tx, campaign, id uuid.UUID, encounter *combat.Encounter, only string) ([]srd521.Curse, error) {
	stored, err := creatureCurses(ctx, tx, campaign, id)
	if err != nil {
		return nil, err
	}
	var ended, kept []srd521.Curse
	for _, c := range stored {
		if only == "" || c.ID == only {
			ended = append(ended, c)
		} else {
			kept = append(kept, c)
		}
	}
	if len(ended) == 0 {
		return nil, nil
	}
	encounter.Rot(id, srd521.Rotting(kept))
	return ended, saveCreatureList(ctx, tx, campaign, id, srd521.CursesKey, kept)
}

// creatureCurses locks a creature and reads its curses.
func creatureCurses(ctx context.Context, tx pgx.Tx, campaign, id uuid.UUID) ([]srd521.Curse, error) {
	var properties []byte
	if err := tx.QueryRow(ctx, `SELECT COALESCE(properties,'{}'::jsonb) FROM npcs WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, id, campaign).Scan(&properties); err != nil {
		return nil, err
	}
	return srd521.DecodeCurses(properties)
}

// saveCreatureList is saveStatList for a creature that isn't a character.
func saveCreatureList[T any](ctx context.Context, tx pgx.Tx, campaign, id uuid.UUID, key string, list []T) error {
	if len(list) == 0 {
		return guarded(ctx, tx, `UPDATE npcs SET properties=COALESCE(properties,'{}'::jsonb)-$3::text,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, id, campaign, key)
	}
	encoded, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return guarded(ctx, tx, `UPDATE npcs SET properties=jsonb_set(COALESCE(properties,'{}'::jsonb),ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, id, campaign, key, encoded)
}

// tollNotes words what the curses took.
func tollNotes(tolls []srd521.RottingToll) string {
	out := ""
	for _, t := range tolls {
		out += t.Note()
	}
	return out
}

// witherCursed is payCurses after a story tool, which can let time pass. The note goes
// to the storyteller with the tool's result.
func (e *Engine) witherCursed(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, result *tools.ToolResult) error {
	encounter, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil || activeEncounter(encounter) {
		return err
	}
	var dice srd521.Dice = actionDice{}
	if e.actionDice != nil {
		dice = e.actionDice
	}
	tolls, err := payCurses(ctx, tx, campaign, nil, dice)
	if err != nil || len(tolls) == 0 {
		return err
	}
	souls, err := settleHosts(ctx, tx, campaign, nil, uuid.Nil, nil, false, dice)
	if err != nil {
		return err
	}
	if result.Data == nil {
		result.Data = map[string]any{}
	}
	result.Data["mummy_curse"] = strings.TrimSpace(tollNotes(tolls) + souls)
	return nil
}

// restoreAfterLongRest puts a lowered Hit Point maximum and lowered ability scores back
// once a character finishes a Long Rest (srd521.LongRestRestores).
func restoreAfterLongRest(ctx context.Context, tx pgx.Tx, campaign, id uuid.UUID, effect *srd521.EffectReceipt) error {
	if !srd521.FinishedLongRest(effect) {
		return nil
	}
	hp, maxHP, stats, saves, err := lockedCharacter(ctx, tx, campaign, id)
	if err != nil {
		return err
	}
	restored, err := srd521.LongRestRestores(stats)
	if err != nil {
		return ErrActionRefresh
	}
	if saves.Dead || !restored.Any() {
		return nil
	}
	if !restored.Cursed {
		hp += restored.Maximum
	}
	if err := saveStatList[srd521.AbilityReduction](ctx, tx, campaign, id, srd521.AbilityReductionsKey, nil); err != nil {
		return err
	}
	if err := saveHPMaximum(ctx, tx, campaign, id, hp, maxHP+restored.Maximum, restored.Kept); err != nil {
		return err
	}
	effect.HPAfter = hp
	effect.Reason += " " + restored.Note()
	return nil
}
