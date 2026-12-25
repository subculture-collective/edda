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

// The charms, Hold Person and the other held spells (srd521.IsHeldSpell) hold a
// creature in two places. In a fight the encounter keeps an affliction for it,
// whose turns and damage end the spell. Outside one the caster keeps a record of
// whom the spell holds. A creature is in one place at a time: the start of a fight
// moves it into the encounter (materializeHeld), and the end of the fight moves it
// back (carryHeld).
//
// Many of these spells let the creature save again at the end of each of its turns.
// Outside a fight nobody's turns are tracked, so those saves are rolled as soon as
// the spell takes hold (repeats), and the record keeps the campaign second that
// frees the creature. The first the player hears of it is the time it happens.

// grip is one casting of a held spell with whom it took hold of.
type grip struct {
	game.StoryMagic
	caster uuid.UUID
}

// heldGrip starts the record of a casting.
func heldGrip(plan *game.CohortPlan, caster, cast uuid.UUID, slot, dc, now int) *grip {
	g := &grip{caster: caster, StoryMagic: game.StoryMagic{Cast: cast, Spell: plan.Spell.ID, Choice: heldChoice(plan), Slot: slot, At: now, DC: dc, What: heldWords(plan), Order: heldOrder(plan)}}
	if plan.Spell.Concentration == 0 && !g.Contract().Dispelled {
		g.Until = now + srd521.AfflictionSeconds(plan.Spell.ID, slot)
	}
	if plan.Spell.ID == srd521.PowerWordStunSpell {
		g.Until = now + srd521.StunSpan
	}
	return g
}

// mostRepeats is how many repeated saves are rolled for a spell without a
// duration. Whoever fails them all can't succeed.
const mostRepeats = 1000

// repeats rolls the saves that creature one repeats with ability during the next
// seconds. It returns the campaign second at which one succeeds, or 0.
func (g *grip) repeats(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, location *uuid.UUID, one game.HeldOne, ability string, seconds int, dice srd521.Dice) (int, error) {
	if g.Spell == srd521.PowerWordStunSpell {
		seconds = mostRepeats * srd521.SaveSeconds
	}
	saver, err := saverFor(ctx, tx, campaign, g.caster, location, one.ID, ability, "none", g.DC, nil)
	if errors.Is(err, ErrActionRefresh) {
		// The caster has left it behind.
		saver, err = &areaSaver{Save: srd521.AreaSave{DC: g.DC, Modifier: one.Save}}, nil
	}
	if err != nil {
		return 0, err
	}
	saver.Save.Disadvantage = saver.Save.Disadvantage || one.Heightened
	after, err := srd521.RepeatedSaves(saver.Save, seconds/srd521.SaveSeconds, dice)
	if err != nil || after == 0 {
		return 0, err
	}
	return g.At + after, nil
}

// repeatModifier is a creature's modifier for the save it repeats.
func repeatModifier(d *game.SpellDefense, ability string) int {
	if ability == "constitution" {
		return d.Constitution
	}
	return d.Wisdom
}

// heldChoice is the caster's choice, or what a phantasm does to the creature.
func heldChoice(plan *game.CohortPlan) string {
	if plan.Spell.ID == srd521.PhantasmalForceSpell && plan.Held != nil {
		return plan.Held.Harm
	}
	return plan.Choice
}

// heldWords are what the caster suggested or did to a memory, or "".
func heldWords(plan *game.CohortPlan) string {
	switch {
	case plan.Held != nil:
		return plan.Held.What
	case plan.Choice == srd521.SuggestLeave:
		return "go away"
	case plan.Choice == srd521.SuggestWait:
		return "stand down"
	}
	return ""
}

// heldOrder is what the creature does on its turns in a fight, or "".
func heldOrder(plan *game.CohortPlan) string {
	if srd521.Suggested(plan.Choice) {
		return plan.Choice
	}
	return plan.Held.Order()
}

// keep stores a casting that holds creatures with its caster. A creature it holds
// is free of the caster's earlier castings of the same spell.
func (g *grip) keep(ctx context.Context, tx pgx.Tx, campaign uuid.UUID) error {
	if len(g.Held) == 0 {
		return nil
	}
	h, location, place, err := game.ReadCasterMagic(ctx, tx, campaign, g.caster)
	if err != nil {
		return err
	}
	g.Location, g.Place = location, place
	kept := []game.StoryMagic{}
	for _, m := range h.Magic {
		if m.Spell == g.Spell && len(m.Held) > 0 {
			m.Held = slices.DeleteFunc(m.Held, func(one game.HeldOne) bool {
				return slices.ContainsFunc(g.Held, func(o game.HeldOne) bool { return o.ID == one.ID })
			})
			if m.Cast == g.Cast {
				g.Held = append(m.Held, g.Held...)
				continue
			}
			if len(m.Held) == 0 {
				continue
			}
		}
		kept = append(kept, m)
	}
	h.Magic = append(kept, g.StoryMagic)
	if err := game.SaveHeldMagic(ctx, tx, campaign, h); err != nil {
		return err
	}
	// Nothing else marks the moment a charm runs out by itself.
	return game.RecordCharmOver(ctx, tx, campaign, g.caster, g.StoryMagic, g.Held, g.Until)
}

// modifyMemory gives a creature the memory the caster described.
func modifyMemory(ctx context.Context, tx pgx.Tx, campaign, creature uuid.UUID, caster uuid.UUID, m game.StoryMagic, now int) error {
	raw, err := json.Marshal([]srd521.AlteredMemory{{CastID: m.Cast.String(), CasterID: caster.String(), Choice: m.Choice, What: m.What, At: now}})
	if err != nil {
		return err
	}
	return guarded(ctx, tx, `UPDATE npcs SET properties=jsonb_set(COALESCE(properties,'{}'::jsonb),'{`+srd521.MemoryKey+`}',COALESCE(properties->'`+srd521.MemoryKey+`','[]'::jsonb)||$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, raw, creature, campaign)
}

// restoreMemory gives a creature its true memory back.
func restoreMemory(ctx context.Context, tx pgx.Tx, campaign, creature uuid.UUID) error {
	return guarded(ctx, tx, `UPDATE npcs SET properties=properties-$3::text,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND properties ? $3::text`, creature, campaign, srd521.MemoryKey)
}

// escapePrison keeps Imprisonment from a creature that saved against it.
func escapePrison(ctx context.Context, tx pgx.Tx, campaign, creature uuid.UUID, now int) error {
	return guarded(ctx, tx, `UPDATE npcs SET properties=jsonb_set(COALESCE(properties,'{}'::jsonb),'{`+srd521.PrisonImmuneKey+`}',to_jsonb($1::int)),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, now+srd521.PrisonImmuneSeconds, creature, campaign)
}

// materializeHeld brings the spells that hold creatures into the encounter that
// Initiative was just rolled for. A creature held by a character who is not in
// the fight stays with that character.
func materializeHeld(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter, dice srd521.Dice) error {
	casters, err := game.ReadHeldMagic(ctx, tx, campaign)
	if err != nil || len(casters) == 0 {
		return err
	}
	now, err := damageClock(ctx, tx, campaign, encounter)
	if err != nil {
		return err
	}
	for _, h := range casters {
		if encounterActor(encounter, h.Caster) == nil {
			continue
		}
		for i := range h.Magic {
			m := &h.Magic[i]
			a, ok := srd521.HeldAffliction(m.Spell)
			instance, valid := srd521.HeldInstance(m.Spell, m.Choice, m.Cast.String(), h.Caster.String())
			if !ok || !valid && m.Spell != srd521.PhantasmalForceSpell && !srd521.IsAfterEffect(m.Spell) || len(m.Held) == 0 || !m.Live(h.Concentration, now) {
				continue
			}
			until := m.Until
			if m.Contract().Concentration > 0 {
				until = h.Concentration.ExpiresAt
			}
			away := []game.HeldOne{}
			for _, one := range m.Held {
				actor := encounterActor(encounter, one.ID)
				// settleHeld tells whom a repeated save has freed by now.
				if actor == nil || m.Freed(one, now) {
					away = append(away, one)
					continue
				}
				if brought, err := bringAfterEffect(ctx, tx, campaign, encounter, *m, h.Caster, one.ID, dice); err != nil {
					return err
				} else if brought {
					continue
				}
				instance, ability := instance, ""
				if a.Repeat {
					ability = a.Ability
				}
				// A character brought the condition along, with the time of its end.
				if one.Character {
					actor.Conditions, _ = actor.Without(func(i srd521.ConditionInstance) bool { return i.ID == instance.ID })
				}
				if m.Spell == srd521.SleepSpell && one.Until == 0 {
					instance, ability = srd521.SleepUnconscious(m.Cast.String()), ""
				}
				// Unconscious requires Prone.
				actor.Prone = actor.Prone || instance.Condition == srd521.ConditionUnconscious
				if valid {
					applied, err := ApplyConditionInstance(ctx, tx, campaign, one.ID, encounter, instance, dice)
					if err != nil {
						return err
					}
					if !applied.Applied {
						continue
					}
				}
				// The encounter's zone frees whom its area holds.
				if srd521.HoldsInZone(m.Spell) {
					continue
				}
				record := combat.Affliction{CastID: m.Cast.String(), Spell: m.Spell, CasterID: h.Caster, TargetID: one.ID, InstanceID: instance.ID, Source: a.Source, Ability: ability, DC: m.DC, Heightened: one.Heightened, DamageEnds: a.DamageEnds, Concentration: a.Concentration, Order: m.Order, Choice: m.Choice, What: m.What, SaveModifier: one.Save, Persistent: m.Contract().Dispelled, Slot: m.Slot}
				if a.DamageSave {
					record.DamageSave = a.Ability
				}
				rounds := max(1, (until-now)/srd521.SaveSeconds)
				if m.Spell == srd521.IrresistibleDanceSpell {
					encounter.AddTurnEffect(danceEffect(m.Cast.String(), h.Caster, one.ID, m.DC, instance.ID), rounds)
					continue
				}
				encounter.StartAffliction(record, rounds)
			}
			m.Held = away
		}
		h.Magic = withoutEmpty(h.Magic)
		if err := game.SaveHeldMagic(ctx, tx, campaign, h); err != nil {
			return err
		}
	}
	return nil
}

// withoutEmpty drops the held spells that hold nobody.
func withoutEmpty(magic []game.StoryMagic) []game.StoryMagic {
	return slices.DeleteFunc(magic, func(m game.StoryMagic) bool { return srd521.IsHeldSpell(m.Spell) && len(m.Held) == 0 })
}

// carryHeld hands the creatures that spells still hold at the end of a fight to
// their casters. The fight was at location. It runs before the encounter forgets
// its afflictions, and returns the conditions that the player's character keeps.
func carryHeld(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, location *uuid.UUID, encounter *combat.Encounter, dice srd521.Dice) ([]srd521.ConditionInstance, error) {
	now, err := damageClock(ctx, tx, campaign, encounter)
	if err != nil {
		return nil, err
	}
	var kept []srd521.ConditionInstance
	// The encounter is over, so encounterActor finds nobody in it any more.
	in := func(id uuid.UUID) *combat.EncounterActor {
		if i := slices.IndexFunc(encounter.Actors, func(actor combat.EncounterActor) bool { return actor.ID == id }); i >= 0 {
			return &encounter.Actors[i]
		}
		return nil
	}
	grips := []*grip{}
	held := slices.Clone(encounter.Afflictions)
	for _, t := range encounter.TurnEffects {
		if t.Kind == combat.TurnEffectDanceFailure {
			held = append(held, combat.Affliction{CastID: t.ID, Spell: t.Spell, CasterID: t.CasterID, TargetID: t.TargetID, Ability: t.Ability, DC: t.DC, EndsRound: t.EndsRound})
		}
	}
	for _, a := range held {
		actor, caster := in(a.TargetID), in(a.CasterID)
		cast, err := uuid.Parse(a.CastID)
		if err != nil || a.FoeCast || a.Spell == srd521.ModifyMemorySpell || !srd521.IsHeldSpell(a.Spell) || actor == nil || actor.HP <= 0 || caster == nil || !caster.Player {
			continue
		}
		i := slices.IndexFunc(grips, func(g *grip) bool { return g.Cast == cast })
		if i < 0 {
			spell, _ := srd521.HeldSpellByID(a.Spell)
			g := &grip{caster: a.CasterID, StoryMagic: game.StoryMagic{Cast: cast, Spell: a.Spell, Choice: a.Choice, Slot: a.Slot, At: now, DC: a.DC, What: a.What}}
			if srd521.Suggested(a.Order) || a.Order == srd521.PhantasmStudied {
				g.Order = a.Order
			}
			switch {
			case a.Spell == srd521.PowerWordStunSpell:
				g.Until = now + srd521.StunSpan
			case spell.Concentration == 0 && !spell.Dispelled:
				g.Until = now + srd521.SaveSeconds*max(1, a.EndsRound-encounter.Round)
			}
			i, grips = len(grips), append(grips, g)
		}
		one := game.HeldOne{ID: a.TargetID, Name: actor.Name, Save: a.SaveModifier, Heightened: a.Heightened, Character: actor.Player}
		if a.Ability != "" {
			seconds := srd521.SaveSeconds * max(1, a.EndsRound-encounter.Round)
			if a.Spell == srd521.SleepSpell {
				seconds = srd521.SaveSeconds
			}
			if one.Until, err = grips[i].repeats(ctx, tx, campaign, location, one, a.Ability, seconds, dice); err != nil {
				return nil, err
			}
		}
		if instance, ok := srd521.HeldInstance(a.Spell, a.Choice, a.CastID, a.CasterID.String()); ok && one.Character {
			instance.Until = grips[i].Until
			kept = append(kept, instance)
		}
		grips[i].Held = append(grips[i].Held, one)
	}
	area, stuck, err := carryZoneHolds(ctx, tx, campaign, location, encounter, now, dice)
	if err != nil {
		return nil, err
	}
	if area != nil {
		grips = append(grips, area)
	}
	for _, g := range grips {
		if err := g.keep(ctx, tx, campaign); err != nil {
			return nil, err
		}
	}
	return append(kept, stuck...), nil
}

// settleHeld answers the damage that creatures under a held spell took outside
// the fight they are in, ends the spells that are over, and lets a modified
// memory take hold. targeted reports a creature this action cast another spell on.
func settleHeld(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter, targeted func(uuid.UUID) bool, dice srd521.Dice) (string, error) {
	if err := game.EndLooseHolds(ctx, tx, campaign); err != nil {
		return "", err
	}
	casters, err := game.ReadHeldMagic(ctx, tx, campaign)
	if err != nil || len(casters) == 0 {
		return "", err
	}
	now, err := damageClock(ctx, tx, campaign, encounter)
	if err != nil {
		return "", err
	}
	notes := ""
	for _, h := range casters {
		s := heldSettling{ctx: ctx, tx: tx, campaign: campaign, caster: h.Caster, encounter: encounter, targeted: targeted, now: now, dice: dice}
		over := []uuid.UUID{}
		for i := range h.Magic {
			m := &h.Magic[i]
			if len(m.Held) == 0 {
				continue
			}
			if m.Spell != srd521.ModifyMemorySpell && !m.Live(h.Concentration, now) {
				if err := game.EndHolds(ctx, tx, campaign, *m, m.Held); err != nil {
					return "", err
				}
				m.Held = nil
				continue
			}
			if m.Held, err = s.settle(*m); err != nil {
				return "", err
			}
			if len(m.Held) == 0 && m.Contract().Concentration > 0 && !srd521.HoldsInZone(m.Spell) && !game.InFight(encounter, m.Cast) {
				over = append(over, m.Cast)
			}
		}
		h.Magic = withoutEmpty(h.Magic)
		if err := game.SaveHeldMagic(ctx, tx, campaign, h); err != nil {
			return "", err
		}
		for _, cast := range over {
			if err := game.EndCast(ctx, tx, campaign, h.Caster, cast); err != nil {
				return "", err
			}
		}
		notes += s.notes
	}
	return notes, nil
}

// heldSettling settles one caster's held spells.
type heldSettling struct {
	ctx       context.Context
	tx        pgx.Tx
	campaign  uuid.UUID
	caster    uuid.UUID
	encounter *combat.Encounter
	targeted  func(uuid.UUID) bool
	now       int
	dice      srd521.Dice
	notes     string
}

// settle returns the creatures that the spell still holds.
func (s *heldSettling) settle(m game.StoryMagic) ([]game.HeldOne, error) {
	if m.Ward != nil {
		return s.ward(m)
	}
	a, _ := srd521.HeldAffliction(m.Spell)
	label, left := m.Contract().Label, []game.HeldOne{}
	for _, one := range m.Held {
		if one.Character {
			holds, err := s.character(m, one, a)
			if err != nil {
				return nil, err
			}
			if holds {
				left = append(left, one)
			}
			continue
		}
		var alive bool
		if err := s.tx.QueryRow(s.ctx, `SELECT COALESCE((SELECT alive AND COALESCE(hp,1)>0 FROM npcs WHERE id=$1 AND campaign_id=$2),false)`, one.ID, s.campaign).Scan(&alive); err != nil {
			return nil, err
		}
		if m.Spell == srd521.ModifyMemorySpell {
			holds, err := s.memory(m, one, alive)
			if err != nil {
				return nil, err
			}
			if holds {
				left = append(left, one)
			}
			continue
		}
		switch {
		case !alive:
			continue
		case m.Freed(one, s.now):
			s.notes += freedNote(m, one, a)
			continue
		case one.Hurt && a.DamageSave:
			save, err := srd521.AreaSave{DC: m.DC, Modifier: one.Save, Advantage: true}.Resolve(s.dice)
			if err != nil {
				return nil, err
			}
			if save {
				s.notes += fmt.Sprintf(" Taking damage, %s succeeds on the repeated Wisdom save: %s ends on it.", one.Name, label)
				continue
			}
			s.notes += fmt.Sprintf(" Taking damage, %s fails the repeated Wisdom save: %s holds.", one.Name, label)
		case one.Hurt && a.DamageEnds:
			s.notes += fmt.Sprintf(" %s took damage: %s ends on it.", one.Name, label)
			if err := game.RecordCharmOver(s.ctx, s.tx, s.campaign, s.caster, m, []game.HeldOne{one}, 0); err != nil {
				return nil, err
			}
			continue
		}
		one.Hurt = false
		left = append(left, one)
	}
	return left, nil
}

// freedNote tells that a creature got free of a held spell.
func freedNote(m game.StoryMagic, one game.HeldOne, a srd521.Affliction) string {
	if srd521.HoldsInZone(m.Spell) {
		return fmt.Sprintf(" %s breaks free of the %s with a Strength (Athletics) check.", one.Name, srd521.ZoneHoldName(m.Spell))
	}
	return fmt.Sprintf(" %s succeeds on a repeated %s save: %s ends on it.", one.Name, abilityLabel(a.Ability), m.Contract().Label)
}

// character settles a held spell on a character. It reports whether the spell still
// holds them: something else may have ended the condition.
func (s *heldSettling) character(m game.StoryMagic, one game.HeldOne, a srd521.Affliction) (bool, error) {
	if m.Freed(one, s.now) {
		s.notes += freedNote(m, one, a)
		return false, game.EndHolds(s.ctx, s.tx, s.campaign, m, []game.HeldOne{one})
	}
	instance, ok := srd521.HeldInstance(m.Spell, m.Choice, m.Cast.String(), s.caster.String())
	if !ok {
		return true, nil
	}
	return s.has(one.ID, instance.ID)
}

// has reports a character outside a fight that has a condition instance.
func (s *heldSettling) has(character uuid.UUID, instance string) (holds bool, err error) {
	if err := s.tx.QueryRow(s.ctx, `SELECT COALESCE((SELECT jsonb_path_exists(stats->'srd521_conditions','$.instances[*] ? (@.id==$id)',jsonb_build_object('id',$3::text)) FROM player_characters WHERE id=$1 AND campaign_id=$2),false)`, character, s.campaign, instance).Scan(&holds); err != nil {
		return false, fmt.Errorf("read what holds the character: %w", err)
	}
	return holds, nil
}

// memory settles a Modify Memory cast in a fight. It reports whether the spell
// still holds the creature.
func (s *heldSettling) memory(m game.StoryMagic, one game.HeldOne, alive bool) (bool, error) {
	name, cast := one.Name, m.Cast.String()
	fight := activeEncounter(s.encounter)
	held := func(a combat.Affliction) bool { return a.TargetID == one.ID && a.OfCast(cast) }
	holds := fight && slices.ContainsFunc(s.encounter.Afflictions, held)
	switch {
	case !alive:
		return false, nil
	case one.Hurt || s.targeted(one.ID):
		if fight {
			for _, a := range slices.Clone(s.encounter.Afflictions) {
				if held(a) {
					s.encounter.EndAffliction(a.TargetID, a.CastID)
				}
			}
		}
		s.notes += fmt.Sprintf(" Modify Memory ends on %s, and nothing it remembers has changed.", name)
		return false, nil
	case holds:
		return true, nil
	case fight && s.now < m.At+srd521.MemoryDescribed:
		s.notes += fmt.Sprintf(" Modify Memory ended before you had described the memory. Nothing %s remembers has changed.", name)
		return false, nil
	}
	s.notes += fmt.Sprintf(" The memory takes hold: %s %s.", name, srd521.AlteredMemory{Choice: m.Choice, What: m.What}.Line())
	return false, modifyMemory(s.ctx, s.tx, s.campaign, one.ID, s.caster, m, s.now)
}
