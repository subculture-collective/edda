package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// areaCaster is the encounter player's saved casting state, locked for the
// transaction.
type areaCaster struct {
	ID                   uuid.UUID
	Location             *uuid.UUID
	Stats                []byte
	Level, HP, MaxHP, XP int
	Build                srd521.Build
}

func (r *emanationRun) readAreaCaster(ctx context.Context, encounter *combat.Encounter) (*areaCaster, error) {
	for _, a := range encounter.Actors {
		if !a.Player {
			continue
		}
		c := &areaCaster{ID: a.ID}
		err := r.tx.QueryRow(ctx, `SELECT current_location_id,stats,level,hp,max_hp,experience FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, a.ID, r.campaignID).Scan(&c.Location, &c.Stats, &c.Level, &c.HP, &c.MaxHP, &c.XP)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrActionRefresh
		}
		if err != nil {
			return nil, err
		}
		var envelope struct {
			Build srd521.Build `json:"srd521"`
		}
		if json.Unmarshal(c.Stats, &envelope) != nil {
			return nil, ErrActionRefresh
		}
		c.Build = envelope.Build
		return c, nil
	}
	return nil, ErrActionRefresh
}

// saveDC is the caster's spell save DC.
func (c *areaCaster) saveDC() (int, error) {
	sheet, err := srd521.Project(c.Stats, c.Level, c.HP, c.MaxHP, c.XP)
	if err != nil || sheet.Spellcasting == nil {
		return 0, ErrActionRefresh
	}
	return 8 + sheet.Proficiency.Value + sheet.Spellcasting.Modifier.Value, nil
}

// syncAreas keeps the encounter's zone, Sleep and hail true to the caster's
// saved Concentration and rulings. A cast whose Concentration ended is gone. A
// live zone is built from the caster's saved cast, so an encounter that starts
// under one holds it, with nobody entering. A creature the ruling now names
// that it did not before has entered, and saves once on this turn.
func (r *emanationRun) syncAreas(ctx context.Context, encounter *combat.Encounter) error {
	if !activeEncounter(encounter) {
		return nil
	}
	caster, err := r.readAreaCaster(ctx, encounter)
	if err != nil {
		return err
	}
	var fixture *srd521.SpellCohortFixture
	var concentration *srd521.Concentration
	if c := caster.Build.Casting; c != nil {
		fixture, concentration = c.SpellCohort, c.Concentration
	}
	now, err := r.now(ctx, encounter)
	if err != nil {
		return err
	}
	live := fixture != nil && concentration != nil && concentration.StartedAt <= now && concentration.ExpiresAt > now
	if encounter.Zone != nil && (!live || concentration.ID != encounter.Zone.CastID) {
		encounter.Zone = nil
	}
	if encounter.Sleep != nil && (!live || concentration.ID != encounter.Sleep.CastID) {
		target, _ := encounter.EndSleep()
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("Sleep ends on %s: its concentration ended.", actorName(encounter, target)))
	}
	if h := encounter.Hail; h != nil && fixture != nil {
		if ruling, ok := ruleFor(caster, srd521.IceStormSpell, 4); ok {
			h.Members = ruledMembers(encounter, ruling)
		} else {
			h.Members = []uuid.UUID{}
		}
	}
	if !live || !srd521.ZoneSpell(concentration.Spell) || fixture.Area == nil || fixture.Area.CastID != concentration.ID {
		return nil
	}
	members := []uuid.UUID{}
	if ruling, ok := ruleFor(caster, concentration.Spell, fixture.Area.SlotLevel); ok {
		members = ruledMembers(encounter, ruling)
	}
	if encounter.Zone == nil {
		encounter.Zone = &combat.SpellZone{CastID: concentration.ID, Spell: concentration.Spell, CasterID: caster.ID, Slot: fixture.Area.SlotLevel, Members: members, Saved: map[string]string{}}
		return nil
	}
	var entered []uuid.UUID
	for _, id := range members {
		if !slices.Contains(encounter.Zone.Members, id) {
			entered = append(entered, id)
		}
	}
	encounter.Zone.Members = members
	for _, id := range entered {
		if err := r.zoneTrigger(ctx, encounter, caster, id, "enters"); err != nil {
			return err
		}
	}
	return nil
}

func ruleFor(caster *areaCaster, spellID string, slot int) (game.AreaRuling, bool) {
	spell, ok := srd521.CohortSpellByID(spellID)
	if !ok {
		return game.AreaRuling{}, false
	}
	return game.ReadAreaRuling(caster.Stats, caster.Location, spell, slot)
}

func actorName(e *combat.Encounter, id uuid.UUID) string {
	if a := encounterActor(e, id); a != nil {
		return a.Name
	}
	return "its target"
}

// zoneTrigger makes one creature save against the live zone, once per turn.
func (r *emanationRun) zoneTrigger(ctx context.Context, encounter *combat.Encounter, caster *areaCaster, id uuid.UUID, trigger string) error {
	zone := encounter.Zone
	actor := encounterActor(encounter, id)
	if zone == nil || actor == nil || !activeEncounter(encounter) {
		return nil
	}
	key := turnKey(encounter)
	if zone.Saved == nil {
		zone.Saved = map[string]string{}
	}
	if zone.Saved[id.String()] == key {
		return nil
	}
	zone.Saved[id.String()] = key
	dc, err := caster.saveDC()
	if err != nil {
		return err
	}
	spell, _ := srd521.CohortSpellByID(zone.Spell)
	area, _ := srd521.AreaSpellByID(zone.Spell)
	saver, err := saverFor(ctx, r.tx, r.campaignID, caster.ID, caster.Location, id, area.Ability, "none", dc, encounter)
	if err != nil {
		return err
	}
	ok, err := saver.Save.Resolve(r.dice)
	if err != nil {
		return err
	}
	receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: zone.CastID, Spell: zone.Spell, CreatureID: id.String(), Creature: actor.Name, Trigger: trigger, Success: ok, SourceIDs: []string{srd521.SourceID(zone.Spell)}}
	receipt.Reason = fmt.Sprintf("%s %s the %s save against %s (%s).", actor.Name, map[bool]string{true: "succeeds on", false: "fails"}[ok], abilityLabel(area.Ability), spell.Label, trigger)
	switch zone.Spell {
	case srd521.SleetStormSpell:
		if !ok {
			actor.Prone = true
			receipt.Reason += " It has the Prone condition."
			if actor.Player {
				effects, err := applyConcentrationEvents(ctx, r.tx, r.campaignID, id, caster.hpNow(ctx, r.tx, r.campaignID), []srd521.ConcentrationEvent{{Kind: srd521.ConcentrationSleetStorm}}, encounter, r.dice)
				if err != nil {
					return err
				}
				r.concentration = append(r.concentration, effects...)
				for _, e := range effects {
					receipt.Reason += " " + e.Reason
				}
			}
		}
	case srd521.InsectPlagueSpell:
		rolls, err := srd521.RollAreaDamage(spell, 0, zone.Slot, r.dice)
		if err != nil {
			return err
		}
		amount := area.SaveDamage(rolls[0].Total, ok)
		receipt.Dice = rolls[0].Dice
		if amount > 0 {
			h, err := damageAreaTarget(ctx, r.tx, r.campaignID, id, actor.Player, []srd521.DamagePart{{Type: rolls[0].Type, Amount: amount}}, fmt.Sprintf("zone-%s-%s", zone.CastID, key), encounter, r.dice)
			if err != nil {
				return err
			}
			receipt.Damage = h.Taken
			receipt.Reason += fmt.Sprintf(" It takes %d piercing damage.", h.Taken) + h.Note
		} else {
			receipt.Reason += " It takes no damage."
		}
	}
	r.areaSaves = append(r.areaSaves, receipt)
	return nil
}

// hpNow is the caster's current Hit Points, read again after damage.
func (c *areaCaster) hpNow(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID) int {
	var hp int
	if tx.QueryRow(ctx, `SELECT hp FROM player_characters WHERE id=$1 AND campaign_id=$2`, c.ID, campaignID).Scan(&hp) != nil {
		return c.HP
	}
	return hp
}

// areaTurnEnd resolves what the end of the active creature's turn forces: an
// Insect Plague save where it stands, Sleep's second save for its sleeper, and
// the end of Ice Storm's terrain at the end of the caster's next turn.
func (r *emanationRun) areaTurnEnd(ctx context.Context, encounter *combat.Encounter) error {
	if err := r.syncAreas(ctx, encounter); err != nil || !activeEncounter(encounter) {
		return err
	}
	creature := encounter.Active().ID
	if z := encounter.Zone; z != nil && z.Spell == srd521.InsectPlagueSpell && slices.Contains(z.Members, creature) {
		caster, err := r.readAreaCaster(ctx, encounter)
		if err != nil {
			return err
		}
		if err := r.zoneTrigger(ctx, encounter, caster, creature, "turn-end"); err != nil {
			return err
		}
	}
	if s := encounter.Sleep; s != nil && s.TargetID == creature && s.Stage == combat.SleepIncapacitated && activeEncounter(encounter) {
		if err := r.sleepRepeat(ctx, encounter); err != nil {
			return err
		}
	}
	if activeEncounter(encounter) {
		encounter.EndHail()
	}
	return nil
}

// sleepRepeat is the sleeper's second Wisdom save at the end of its turn.
func (r *emanationRun) sleepRepeat(ctx context.Context, encounter *combat.Encounter) error {
	s := encounter.Sleep
	caster, err := r.readAreaCaster(ctx, encounter)
	if err != nil {
		return err
	}
	saver, err := saverFor(ctx, r.tx, r.campaignID, s.CasterID, caster.Location, s.TargetID, "wisdom", "none", s.DC, encounter)
	if err != nil {
		return err
	}
	ok, err := saver.Save.Resolve(r.dice)
	if err != nil {
		return err
	}
	name := actorName(encounter, s.TargetID)
	receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: s.CastID, Spell: srd521.SleepSpell, CreatureID: s.TargetID.String(), Creature: name, Trigger: "repeat", Success: ok, SourceIDs: []string{srd521.SourceID(srd521.SleepSpell)}}
	if ok {
		encounter.EndSleep()
		receipt.Reason = fmt.Sprintf("%s succeeds on the repeated Wisdom save: Sleep ends on it.", name)
	} else {
		if err := encounter.FallAsleep(); err != nil {
			return ErrActionRefresh
		}
		receipt.Reason = fmt.Sprintf("%s fails the repeated Wisdom save and falls Unconscious (Prone) for the duration, until it takes damage or is shaken awake.", name)
	}
	r.areaSaves = append(r.areaSaves, receipt)
	return nil
}

// areaTurnStart resolves what the start of the new active creature's turn
// forces: a Sleet Storm save for one that starts inside.
func (r *emanationRun) areaTurnStart(ctx context.Context, encounter *combat.Encounter) error {
	if err := r.syncAreas(ctx, encounter); err != nil || !activeEncounter(encounter) {
		return err
	}
	creature := encounter.Active().ID
	if z := encounter.Zone; z != nil && z.Spell == srd521.SleetStormSpell && slices.Contains(z.Members, creature) {
		caster, err := r.readAreaCaster(ctx, encounter)
		if err != nil {
			return err
		}
		return r.zoneTrigger(ctx, encounter, caster, creature, "turn-start")
	}
	return nil
}

// areaNarrative words the saves a zone or Sleep forced, and notes the cast that
// ended.
func (r *emanationRun) areaNarrative() string {
	out := ""
	for _, n := range r.areaNotes {
		out += " " + n
	}
	for _, s := range r.areaSaves {
		out += " " + s.Reason
	}
	return out
}

// blurredAgainst reports whether the player's live Blur gives the NPC's attack
// Disadvantage: unless the NPC perceives the player with Blindsight or
// Truesight, from its pinned stat block or its trusted senses.
func blurredAgainst(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, player, npc *combat.EncounterActor) (bool, error) {
	var stats []byte
	var location *uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT stats,current_location_id FROM player_characters WHERE id=$1 AND campaign_id=$2`, player.ID, campaignID).Scan(&stats, &location); err != nil {
		return false, err
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(stats, &envelope) != nil || envelope.Build.Casting == nil || envelope.Build.Casting.Concentration == nil {
		return false, nil
	}
	c := envelope.Build.Casting.Concentration
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return false, err
	}
	if c.Spell != srd521.BlurSpell || c.StartedAt > now || c.ExpiresAt <= now {
		return false, nil
	}
	var properties []byte
	if err := tx.QueryRow(ctx, `SELECT properties FROM npcs WHERE id=$1 AND campaign_id=$2`, npc.ID, campaignID).Scan(&properties); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, err
	}
	var pinned srd521.MonsterSenses
	switch {
	case encounter.Bandit != nil:
		m, _, err := encounter.Bandit.Record()
		if err != nil {
			return false, ErrActionRefresh
		}
		pinned = m.Senses
	case encounter.Beast != nil:
		m, err := encounter.Beast.Pinned()
		if err != nil {
			return false, ErrActionRefresh
		}
		pinned = m.Senses
	}
	senses := game.ReadAttackerSenses(properties, npc.ID, location, pinned)
	s := encounter.Space
	if s == nil || s.Validate() != nil {
		return false, ErrActionRefresh
	}
	return !srd521.SeesThroughBlur(senses.Blindsight, senses.Truesight, *s.DistanceFeet, *s.LineOfSight, s.Cover), nil
}
