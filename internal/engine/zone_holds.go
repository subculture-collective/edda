package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Outside a fight nobody's turns are tracked, so the Strength (Athletics) checks of a
// creature that a Web, an Entangle or Black Tentacles holds are rolled as soon as it is
// held, one for every SaveSeconds, like the saves that creatures repeat (grip.repeats).

// restrain has the area of an Entangle or Black Tentacles take hold of a creature that
// failed its save, until the spell ends or the creature gets free. It returns the words
// for that.
func restrain(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, spell string, t game.CohortTarget, encounter *combat.Encounter, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) (string, error) {
	if r.After == nil || r.After.Spell != spell {
		return "", ErrActionRefresh
	}
	const immune, held = "it is immune to the Restrained condition", "it has the Restrained condition until the spell ends or it frees itself with a Strength (Athletics) check"
	if !activeEncounter(encounter) {
		cast, err := uuid.Parse(r.After.ID)
		if err != nil {
			return "", ErrActionRefresh
		}
		g := &grip{caster: pc.ID, StoryMagic: game.StoryMagic{Cast: cast, Spell: spell, Slot: r.SlotLevel, At: r.TimeAfter, DC: dc}}
		took, err := g.snares(ctx, tx, campaign, pc.CurrentLocationID, game.HeldOne{ID: t.ID, Name: t.Name, Character: t.Kind != "creature"}, r.TimeAfter, r.After.ExpiresAt, dice)
		if err != nil {
			return "", err
		}
		if !took {
			return immune, nil
		}
		return held + ". It tries about every 6 seconds of game time", nil
	}
	if encounterActor(encounter, t.ID) == nil {
		return "", ErrActionRefresh
	}
	applied, err := ApplyConditionInstance(ctx, tx, campaign, t.ID, encounter, srd521.ZoneHold(spell, r.After.ID), dice)
	if err != nil {
		return "", err
	}
	if !applied.Applied {
		return immune, nil
	}
	if encounter.Active().ID == t.ID {
		encounter.StopIfPinned()
	}
	return held, nil
}

// snares records outside a fight that the area holds one, from the campaign second now
// until at the latest the end of the spell. It returns false for one that is immune.
func (g *grip) snares(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, location *uuid.UUID, one game.HeldOne, now, end int, dice srd521.Dice) (bool, error) {
	if took, err := g.catches(ctx, tx, campaign, one, end, dice); err != nil || !took {
		return false, err
	}
	var err error
	if g.Held[len(g.Held)-1].Until, err = g.escapes(ctx, tx, campaign, location, one, nil, now, end-now, dice); err != nil {
		return false, err
	}
	return true, g.keep(ctx, tx, campaign)
}

// characterConditions reads the saved conditions of a character.
func characterConditions(ctx context.Context, tx pgx.Tx, campaign, id uuid.UUID) (*srd521.Conditions, error) {
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, id, campaign).Scan(&stats); err != nil {
		return nil, fmt.Errorf("read the character's conditions: %w", err)
	}
	conditions, err := srd521.DecodeConditions(stats)
	if err != nil {
		return nil, ErrActionRefresh
	}
	return &conditions, nil
}

// escapes rolls the checks with which whoever the area holds tries to get free during
// the next seconds. conditions are a character's in a fight that ends, and nil when its
// own are saved. It returns the campaign second at which a check succeeds, or 0.
func (g *grip) escapes(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, location *uuid.UUID, one game.HeldOne, conditions *srd521.Conditions, now, seconds int, dice srd521.Dice) (int, error) {
	rounds := seconds / srd521.SaveSeconds
	if one.Character {
		sheet, err := defendingSheet(ctx, tx, campaign, one.ID)
		if err != nil {
			return 0, errors.Join(ErrActionRefresh, err)
		}
		if conditions == nil {
			if conditions, err = characterConditions(ctx, tx, campaign, one.ID); err != nil {
				return 0, err
			}
		}
		for n := 1; n <= rounds; n++ {
			check, err := srd521.ResolveCheck(sheet, srd521.Check{Kind: srd521.AbilityCheck, Tester: one.ID.String(), Ability: "strength", Skill: "athletics", Conditions: conditions, Roller: one.ID.String()}, srd521.Difficulty{Value: g.DC, OutcomeKnown: true}, dice)
			if err != nil {
				return 0, ErrActionRefresh
			}
			if check.Success() {
				return now + n*srd521.SaveSeconds, nil
			}
		}
		return 0, nil
	}
	facts, err := game.ReadCreatureFacts(ctx, tx, campaign, one.ID, g.caster, location, false)
	if err != nil || facts == nil {
		return 0, err
	}
	check, known, err := game.AthleticsCheck(ctx, tx, campaign, facts)
	// A creature whose strength nobody has ruled stays where it is, as in a fight.
	if err != nil || !known || check.Modifier+20 < g.DC {
		return 0, err
	}
	after, err := srd521.RepeatedSaves(srd521.AreaSave{DC: g.DC, Modifier: check.Modifier, Advantage: check.Advantage}, rounds, dice)
	if err != nil || after == 0 {
		return 0, err
	}
	return now + after, nil
}

// struggles is the turn in a fight of a creature that makes no attack while the area
// holds it: it takes its action to break free. It reports that the creature got free.
func (r *emanationRun) struggles(ctx context.Context, encounter *combat.Encounter) (bool, error) {
	zone, creature := encounter.Zone, encounter.Active()
	if encounter.Status != "active" || zone == nil || !srd521.HoldsInZone(zone.Spell) || zone.DC < 1 || creature.IsIncapacitated() || creature.CantTakeActions() {
		return false, nil
	}
	held, what := srd521.ZoneHold(zone.Spell, zone.CastID), srd521.ZoneHoldName(zone.Spell)
	stuck := func() bool {
		return slices.ContainsFunc(creature.Instances, func(i srd521.ConditionInstance) bool { return i.ID == held.ID })
	}
	if !stuck() {
		return false, nil
	}
	_, err := r.breaksFree(ctx, encounter, held, zone.DC, zone.Spell, "break free of the "+what, "breaks free of the "+what)
	return err == nil && !stuck(), err
}

// carryZoneHolds hands whom the area of a Web, an Entangle or Black Tentacles still
// holds at the end of a fight to its caster, while the caster concentrates on it. It
// returns the conditions that the player's character keeps.
func carryZoneHolds(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, location *uuid.UUID, encounter *combat.Encounter, now int, dice srd521.Dice) (*grip, []srd521.ConditionInstance, error) {
	zone := encounter.Zone
	if zone == nil || !srd521.HoldsInZone(zone.Spell) || !slices.ContainsFunc(encounter.Actors, func(a combat.EncounterActor) bool { return a.Player && a.ID == zone.CasterID }) {
		return nil, nil, nil
	}
	cast, err := uuid.Parse(zone.CastID)
	if err != nil {
		return nil, nil, nil
	}
	h, _, _, err := game.ReadCasterMagic(ctx, tx, campaign, zone.CasterID)
	if err != nil {
		return nil, nil, err
	}
	g := &grip{caster: zone.CasterID, StoryMagic: game.StoryMagic{Cast: cast, Spell: zone.Spell, Slot: zone.Slot, At: now, DC: zone.DC}}
	if !g.Live(h.Concentration, now) {
		return nil, nil, nil
	}
	var kept []srd521.ConditionInstance
	instance := srd521.ZoneHold(zone.Spell, zone.CastID)
	for _, actor := range encounter.Actors {
		if actor.HP <= 0 && !actor.Player || !slices.ContainsFunc(actor.Instances, func(i srd521.ConditionInstance) bool { return i.ID == instance.ID }) {
			continue
		}
		one := game.HeldOne{ID: actor.ID, Name: actor.Name, Character: actor.Player}
		if one.Until, err = g.escapes(ctx, tx, campaign, location, one, &actor.Conditions, now, h.Concentration.ExpiresAt-now, dice); err != nil {
			return nil, nil, err
		}
		if one.Character {
			held := instance
			held.Until = h.Concentration.ExpiresAt
			kept = append(kept, held)
		}
		g.Held = append(g.Held, one)
	}
	return g, kept, nil
}
