package engine

import (
	"context"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// The ground of a Forbiddance or a Hallow is in its caster's record. In a fight the
// storyteller says who is on it, and from then on the encounter follows who enters it and
// leaves it (combat/holy_ground.go).

// standOnGround puts the grounds of the caster around the creatures that the storyteller
// named, and says who is on them.
func standOnGround(plan *game.CohortPlan, encounter *combat.Encounter, r *srd521.CohortCastReceipt) error {
	if !activeEncounter(encounter) || len(plan.Story.There) == 0 {
		return ErrActionRefresh
	}
	for _, one := range plan.Story.There {
		i := slices.IndexFunc(plan.Story.Live, func(m game.StoryMagic) bool { return m.Cast == one.Cast })
		if i < 0 {
			return ErrActionRefresh
		}
		m := plan.Story.Live[i]
		encounter.PutGround(m.GroundBarrier(), one.Who, one.Free)
		outcome := "“" + m.What + "”. Nobody is on that ground"
		if len(one.Who) > 0 {
			outcome = "“" + m.What + "”. On that ground: " + actorNames(encounter, one.Who)
		}
		r.Results = append(r.Results, srd521.CohortResult{Target: m.Contract().Label, Outcome: outcome})
	}
	return nil
}

// actorNames name creatures of the fight.
func actorNames(encounter *combat.Encounter, ids []uuid.UUID) string {
	names := []string{}
	for _, id := range ids {
		names = append(names, actorName(encounter, id))
	}
	return game.ChannelNames(names)
}

// grounds are the caster's grounds that the fight knows and that still last, with whom
// each one stops and on whom it works.
func (r *emanationRun) grounds(ctx context.Context, encounter *combat.Encounter, caster *areaCaster, live []game.StoryMagic) ([]combat.Barrier, error) {
	var out []combat.Barrier
	for _, m := range live {
		if !m.Contract().Ground || caster.Location == nil || m.Location != *caster.Location || !encounter.HasGround(m.Cast) {
			continue
		}
		b := m.GroundBarrier()
		for _, a := range encounter.Actors {
			kind, err := r.creatureType(ctx, encounter, a)
			if err != nil {
				return nil, err
			}
			stops, affects := m.GroundStops(kind)
			if stops {
				b.Stops = append(b.Stops, a.ID)
			}
			if affects {
				b.Affects = append(b.Affects, a.ID)
			}
		}
		out = append(out, b)
	}
	return out, nil
}

// creatureType is what type of creature magic finds an actor to be. Every character is a
// Humanoid.
func (r *emanationRun) creatureType(ctx context.Context, encounter *combat.Encounter, a combat.EncounterActor) (string, error) {
	if a.Player {
		return "humanoid", nil
	}
	return game.MagicCreatureType(ctx, r.tx, r.campaignID, a.ID, game.ChannelCreatureType(encounter, a.ID))
}

// syncGrounds has each ground do what it does to the creatures on it now: a Forbiddance
// hurts whoever came in, and a Hallow frightens creatures and ends the fear and the charm
// of those that it keeps out.
func (r *emanationRun) syncGrounds(ctx context.Context, encounter *combat.Encounter) error {
	for _, b := range encounter.Grounds() {
		for _, id := range encounter.TakeEntered(b.CastID) {
			if !activeEncounter(encounter) || !b.Hurts(id) || encounter.Quelled(id) || encounter.StruckEntering(b.CastID, id) {
				continue
			}
			if err := r.groundStrike(ctx, encounter, b, id, srd521.ZoneEnters); err != nil {
				return err
			}
		}
	}
	for i := range encounter.Actors {
		a := &encounter.Actors[i]
		fear := encounter.HallowOn(a.ID, srd521.HallowFear)
		after, ended := a.Without(func(c srd521.ConditionInstance) bool {
			if srd521.IsGroundInstance(c.ID) {
				return fear == nil || c.ID != srd521.GroundInstance(fear.CastID.String()).ID
			}
			source, err := uuid.Parse(c.Creator)
			return err == nil && (c.Condition == srd521.ConditionCharmed || c.Condition == srd521.ConditionFrightened) && encounter.HallowAgainst(source, a.ID)
		})
		a.Conditions = after
		for _, c := range ended {
			if !srd521.IsGroundInstance(c.ID) {
				r.areaNotes = append(r.areaNotes, fmt.Sprintf("On the hallowed ground %s is no longer %s.", a.Name, capitalWord(c.Condition)))
			}
		}
		if fear == nil || a.HP <= 0 && !a.Player || !activeEncounter(encounter) {
			continue
		}
		instance := srd521.GroundInstance(fear.CastID.String())
		if slices.ContainsFunc(a.Instances, func(c srd521.ConditionInstance) bool { return c.ID == instance.ID }) {
			continue
		}
		applied, err := ApplyConditionInstance(ctx, r.tx, r.campaignID, a.ID, encounter, instance, r.dice)
		if err != nil {
			return err
		}
		if applied.Applied {
			r.areaNotes = append(r.areaNotes, fmt.Sprintf("On the hallowed ground %s is Frightened.", a.Name))
		}
	}
	return nil
}

// groundTurnEnd hurts a creature that ends its turn on the ground of a Forbiddance.
func (r *emanationRun) groundTurnEnd(ctx context.Context, encounter *combat.Encounter, creature uuid.UUID) error {
	for _, b := range encounter.Grounds() {
		if !activeEncounter(encounter) || !b.Hurts(creature) || encounter.Quelled(creature) {
			continue
		}
		if err := r.groundStrike(ctx, encounter, b, creature, srd521.ZoneTurnEnd); err != nil {
			return err
		}
	}
	return nil
}

// groundStrike deals the damage of a Forbiddance to a creature.
func (r *emanationRun) groundStrike(ctx context.Context, encounter *combat.Encounter, b combat.Barrier, id uuid.UUID, trigger string) error {
	actor := encounterActor(encounter, id)
	if actor == nil || actor.HP <= 0 {
		return nil
	}
	d := srd521.ForbiddanceDamage(b.Effect)
	dice, total, err := srd521.RollCohortDice(d.Count, d.Sides, r.dice)
	if err != nil {
		return err
	}
	where, name := "enters", actor.Name
	if trigger == srd521.ZoneTurnEnd {
		where = "ends its turn on"
	}
	h, err := damageAreaTarget(ctx, r.tx, r.campaignID, id, actor.Player, []srd521.DamagePart{{Type: d.Type, Amount: total}}, fmt.Sprintf("ground-%s-%s-%s", b.CastID, turnKey(encounter), trigger), encounter, r.dice)
	if err != nil {
		return err
	}
	r.areaSaves = append(r.areaSaves, &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: b.CastID.String(), Spell: b.Spell, CreatureID: id.String(), Creature: name, Trigger: trigger, Dice: dice, Damage: h.Taken,
		Reason:    fmt.Sprintf("%s %s the ground of the %s and takes %d %s damage; it makes no saving throw.", name, where, b.Label, h.Taken, d.Type) + h.Note,
		SourceIDs: []string{srd521.SourceID(b.Spell)}})
	return nil
}

// leaveGrounds takes the fear of a Hallow from everybody as the fight ends. From then on
// the storyteller plays it.
func leaveGrounds(encounter *combat.Encounter) {
	for i := range encounter.Actors {
		a := &encounter.Actors[i]
		a.Conditions, _ = a.Without(func(c srd521.ConditionInstance) bool { return srd521.IsGroundInstance(c.ID) })
	}
}

// hallowed doubles damage of the type to which a Hallow makes a creature on its ground
// vulnerable.
func hallowed(encounter *combat.Encounter, id uuid.UUID, damage int, resisted *srd521.ResistanceReceipt, parts []srd521.DamagePart) (int, *srd521.ResistanceReceipt) {
	b := encounter.HallowOn(id, srd521.HallowVulnerability)
	if b == nil {
		return damage, resisted
	}
	return srd521.Vulnerability([]string{b.Type}, "Hallow", srd521.SourceID(srd521.HallowSpell), damage, resisted, parts)
}

// hallowResistance is the Resistance that a Hallow gives a creature on its ground.
func hallowResistance(encounter *combat.Encounter, id uuid.UUID) []srd521.ResistanceSource {
	b := encounter.HallowOn(id, srd521.HallowResistance)
	if b == nil {
		return nil
	}
	return []srd521.ResistanceSource{srd521.GroundResistance(b.CastID.String(), b.Type)}
}

// placeResistances are the Resistances that a creature has from where it is: on hallowed
// ground, or underwater.
func placeResistances(encounter *combat.Encounter, id uuid.UUID) []srd521.ResistanceSource {
	out := hallowResistance(encounter, id)
	if activeEncounter(encounter) && encounter.Underwater() {
		out = append(out, srd521.WaterResistance())
	}
	return out
}

// harms says what the damage of a Forbiddance does to a creature outside a fight, or that
// it does nothing to it.
func (w *wardSpring) harms(c wardCreature) (string, error) {
	kind := w.kind(c)
	if !c.Character {
		var err error
		if kind, err = game.MagicCreatureType(w.ctx, w.tx, w.campaign, c.ID, kind); err != nil {
			return "", err
		}
	}
	if _, hurts := w.ward.GroundStops(kind); !hurts {
		return "is no creature that " + w.strike.Name + " hurts", nil
	}
	takes, _, err := w.hurt(c, nil, false)
	return "is on the ground of " + w.strike.Name + takes, err
}
