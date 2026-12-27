package game

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// cursedAttunements matches the cursed magic items their holder is attuned to.
const cursedAttunements = `properties->'` + srd521.ItemAttunedKey + `'='true'::jsonb AND properties->'` + srd521.ItemCursedKey + `'='true'::jsonb`

// CreatureCurses are the curses on one creature, each read from the effect that
// placed it: its live Geas, the live Hexes on it, the ones saved on it and, in an
// encounter, each Bestow Curse.
type CreatureCurses struct {
	Geas   string
	Hexes  []CohortEffect
	Bestow []combat.TurnEffect
	// Saved are the curses saved on the creature itself, such as a Rotting Fist's.
	Saved []srd521.Curse
	// Memory says that Modify Memory changed what it remembers, which is no
	// curse but which Remove Curse restores all the same.
	Memory bool
	// Befuddled says that a Befuddlement is on it, which only Greater Restoration,
	// Heal and Wish end.
	Befuddled bool
}

// Any reports a creature that Remove Curse does something for.
func (c CreatureCurses) Any() bool {
	return c.Geas != "" || c.Memory || len(c.Hexes)+len(c.Bestow)+len(c.Saved) > 0
}

// readCreatureCurses reads what curses a creature now.
func readCreatureCurses(ctx context.Context, database statedb.DBTX, campaignID, id uuid.UUID, encounter *combat.Encounter, now int) (CreatureCurses, error) {
	var c CreatureCurses
	var properties []byte
	if err := database.QueryRow(ctx, `SELECT COALESCE(properties,'{}'::jsonb) FROM npcs WHERE id=$1 AND campaign_id=$2`, id, campaignID).Scan(&properties); err != nil {
		return c, err
	}
	if geas, ok := srd521.LiveGeas(properties, now); ok {
		c.Geas = geas.CastID
	}
	var err error
	if c.Saved, err = srd521.DecodeCurses(properties); err != nil {
		return c, err
	}
	c.Memory = len(srd521.AlteredMemories(properties)) > 0
	mind, err := befuddled(properties, id, now)
	if err != nil {
		return c, err
	}
	c.Befuddled = mind != nil
	if c.Hexes, err = ReadCohortEffects(ctx, database, campaignID, id, srd521.HexSpell, now); err != nil {
		return c, err
	}
	if encounter != nil && encounter.Status == "active" {
		for _, t := range encounter.TurnEffectsOn(id) {
			if t.Kind == combat.TurnEffectBestowCurse {
				c.Bestow = append(c.Bestow, t)
			}
		}
	}
	return c, nil
}

// prepareRemoveCurse offers each of the characters that carries a curse, every
// known creature the caster can touch, and each cursed magic item one of the
// characters is attuned to. A creature is offered whether or not it is cursed,
// so the offer says nothing about it.
func prepareRemoveCurse(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, characters []CohortTarget, rangeFeet, now int, lock bool) error {
	for _, t := range characters {
		if curses, err := srd521.DecodeCurses(t.Raw); err == nil && len(curses) > 0 {
			plan.Targets = append(plan.Targets, t)
		}
	}
	creatures, err := readCohortCreatures(ctx, database, campaign, pc, cohortNeeds{rangeFeet: rangeFeet}, lock)
	if err != nil {
		return err
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return err
	}
	plan.Curses = map[uuid.UUID]CreatureCurses{}
	for _, t := range creatures {
		if plan.Curses[t.ID], err = readCreatureCurses(ctx, database, campaign.ID, t.ID, encounter, now); err != nil {
			return err
		}
	}
	plan.Targets = append(plan.Targets, creatures...)
	items, err := readCohortItems(ctx, database, campaign, pc, cursedAttunements, characters[1:], lock)
	if err != nil {
		return err
	}
	for _, t := range items {
		t.Detail = " (cursed item; ends the Attunement)"
		plan.Targets = append(plan.Targets, t)
	}
	return nil
}

// curseLines tell the storyteller of the curses on the character.
func curseLines(stats []byte, now int) ([]string, error) {
	curses, err := srd521.DecodeCurses(stats)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, c := range curses {
		what := "is under a curse (" + c.Name() + ")"
		if srd521.Rotting([]srd521.Curse{c}) {
			what = fmt.Sprintf("is cursed by a Mummy's Rotting Fist: no rest, spell or potion gives them Hit Points back, and the curse lowers their Hit Point maximum by 3d6 every 24 hours, next in %s. At a maximum of 0 they die", srd521.TimeLeft(c.NextToll()-now))
		}
		out = append(out, what+fmt.Sprintf(". It lasts until a Remove Curse or a Greater Restoration ends it. If somebody casts one of them on the character in the story, call end_magic with the spell “%s”", c.Name()))
	}
	return out, nil
}

// liftCurse ends a curse on the character that somebody else's magic ended. It returns
// nothing when the character has no curse that end names.
func (s *StoryService) liftCurse(ctx context.Context, campaign, actor uuid.UUID, end tools.MagicEnd) (map[string]any, error) {
	var stats []byte
	if err := s.db.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, actor, campaign).Scan(&stats); err != nil {
		return nil, fmt.Errorf("read the character's curses: %w", err)
	}
	curses, err := srd521.DecodeCurses(stats)
	if err != nil {
		return nil, err
	}
	remove, _ := srd521.CohortSpellByID(srd521.RemoveCurseSpell)
	all := strings.EqualFold(end.Spell, remove.Label)
	kept, ended := []srd521.Curse{}, []string{}
	for _, c := range curses {
		if all || strings.EqualFold(end.Spell, c.Name()) {
			ended = append(ended, c.Name())
		} else {
			kept = append(kept, c)
		}
	}
	if len(ended) == 0 {
		return nil, nil
	}
	stored, err := json.Marshal(kept)
	if err != nil {
		return nil, err
	}
	name := strings.Join(ended, ", ")
	if err := s.noFight(ctx, campaign, name); err != nil {
		return nil, err
	}
	_, err = s.db.Exec(ctx, `UPDATE player_characters SET stats=CASE WHEN $4 THEN stats-$3::text ELSE jsonb_set(stats,ARRAY[$3::text],$5::jsonb) END,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, actor, campaign, srd521.CursesKey, len(kept) == 0, stored)
	return map[string]any{"name": name, "reason": end.Reason, "curse": true}, err
}

// creatureRots reports the curse of a Mummy's Rotting Fist on a creature, which keeps
// it from regaining Hit Points.
func creatureRots(ctx context.Context, database statedb.DBTX, campaign, id uuid.UUID) (bool, error) {
	var properties []byte
	err := database.QueryRow(ctx, `SELECT COALESCE(properties,'{}'::jsonb) FROM npcs WHERE id=$1 AND campaign_id=$2`, id, campaign).Scan(&properties)
	return srd521.IsRotting(properties), err
}

// rottingHolders lists everyone in the campaign with that curse.
func rottingHolders(ctx context.Context, database statedb.DBTX, campaign uuid.UUID) ([]uuid.UUID, error) {
	rows, err := database.Query(ctx, `SELECT id FROM player_characters WHERE campaign_id=$1 AND stats @> $2::jsonb
		UNION ALL SELECT id FROM npcs WHERE campaign_id=$1 AND properties @> $2::jsonb`, campaign, srd521.RottingFistHolders)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}
