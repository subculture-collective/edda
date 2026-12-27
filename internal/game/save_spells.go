package game

import (
	"context"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// The casting rules of Banishment, Maze, Divine Word, Contagion, Compulsion, Heat
// Metal and Calm Emotions, as the preview words them.
func init() {
	cohortRules[srd521.BanishmentSpell] = "A creature you can see within 30 feet (one more for each slot level above 4) makes a Charisma saving throw or goes to a harmless demiplane while you concentrate, for up to 1 minute. It is Incapacitated there, no one can target it, and it comes back to the space it left. An Aberration, a Celestial, an Elemental, a Fey or a Fiend that is away for the whole minute doesn't come back. Edda's limit: creatures in the active encounter."
	cohortRules[srd521.MazeSpell] = "A creature you can see within 60 feet goes to a labyrinth on a demiplane while you concentrate, for up to 10 minutes. It gets no saving throw. No one can target it, and on each of its turns it takes a Study action: a DC 20 Intelligence (Investigation) check that succeeds ends the spell. It comes back to the space it left. Edda's limit: a creature in the active encounter."
	cohortRules[srd521.DivineWordSpell] = "A Bonus Action, Verbal only. Each creature you choose within 30 feet makes a Charisma saving throw. One that fails is affected by its current Hit Points: 0–20 it dies; 21–30 it is Blinded, Deafened and Stunned for 1 hour; 31–40 Blinded and Deafened for 10 minutes; 41–50 Deafened for 1 minute; more than 50, nothing. A Celestial, an Elemental, a Fey or a Fiend that fails is also forced back to its plane. Edda's limit: creatures in the active encounter that Total Cover doesn't shield."
	cohortRules[srd521.ContagionSpell] = "A creature you touch makes a Constitution saving throw or takes 11d8 Necrotic damage and is Poisoned, with Disadvantage on saving throws of the ability you choose meanwhile. It saves again at the end of each of its turns: three successes end the spell, three failures hold it for 7 days. Edda's limit: a creature in the active encounter. Nothing in Edda ends its Poisoned condition early, so the extra saving throw against such an effect never comes up."
	cohortRules[srd521.CompulsionSpell] = "Each creature you choose that you can see within 30 feet makes a Wisdom saving throw or is Charmed while you concentrate, for up to 1 minute. A Bonus Action, on this turn or a later one, names a direction: each Charmed creature moves that way as far as it can on its next turn, then saves again and takes the rest of its turn. A Charmed creature can't attack you. Edda's limit: creatures in the active encounter. A fight tracks distances rather than a map, so the direction is toward you, away from you or to one side of you."
	cohortRules[srd521.HeatMetalSpell] = "A manufactured metal object you can see within 60 feet glows red-hot while you concentrate, for up to 1 minute. Any creature in contact with it takes 2d8 Fire damage now (1d8 more for each slot level above 2), and again for a Bonus Action on your later turns. One that holds or wears it and takes the damage makes a Constitution saving throw or drops it if it can; one that keeps it has Disadvantage on attack rolls and ability checks until the start of your next turn. In a fight you can choose the weapon or armor that a creature's stat block lists. For any other object say in your own words which one: the storyteller says who is in contact with it. Edda's limits: a creature picks a dropped weapon up as its turn starts, and outside a fight the storyteller plays the Disadvantage."
	cohortRules[srd521.CalmEmotionsSpell] = "Each Humanoid in a 20-foot-radius Sphere within 60 feet makes a Charisma saving throw while you concentrate, for up to 1 minute. Choose for each one: it is Immune to the Charmed and Frightened conditions, and ones it already has are suppressed; or it is Indifferent and stands down until it takes damage or sees an ally take damage. You and your allies choose to fail the save. Cast it around you to protect only your own side. Edda's limit: an active encounter."
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.BanishmentSpell, srd521.MazeSpell, srd521.DivineWordSpell, srd521.ContagionSpell, srd521.CompulsionSpell, srd521.HeatMetalSpell, srd521.CalmEmotionsSpell)
}

const (
	banishedReason     = "This creature is banished to another plane: no one can target it until the spell ends."
	fissureReason      = "This creature is down in a fissure: no one can target it until it has climbed out."
	winkedReason       = "Your Antimagic Field keeps this creature from existing: no one can target it until the field leaves it."
	mazedReason        = "This creature is lost in the labyrinth of Maze: no one can target it until it finds the way out or the spell ends."
	calmNeedsEncounter = "Calm Emotions needs an active encounter: whom it calms is tracked only there."
	heatDropped        = "The creature let go of the red-hot weapon; it isn't touching the metal."
)

// awayReason says where a creature that is away has gone.
func awayReason(encounter *combat.Encounter, id uuid.UUID) string {
	if encounter.Hurled(id) {
		return hurledReason
	}
	if encounter.Swallowed(id) {
		return fissureReason
	}
	if encounter.Winked(id) {
		return winkedReason
	}
	for _, a := range encounter.Afflictions {
		if a.TargetID == id && (a.Spell == srd521.MazeSpell || a.Source == srd521.SourceID(srd521.MazeSpell)) {
			return mazedReason
		}
	}
	return banishedReason
}

// activeEncounter reads the campaign's encounter, or nil when none is active.
func activeEncounter(ctx context.Context, database statedb.DBTX, campaign uuid.UUID) (*combat.Encounter, error) {
	encounter, err := ReadEncounter(ctx, database, campaign)
	if err != nil || encounter == nil || encounter.Status != "active" {
		return nil, err
	}
	return encounter, nil
}

// prepareCompulsion offers a direction for the creatures a live Compulsion
// charms. The caster names it once for all of them.
func prepareCompulsion(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, self CohortTarget, casting *srd521.CastingBuild, now int) (string, error) {
	blocked := plan.Spell.Label + " holds no creature to move."
	c := casting.Concentration
	if c == nil || c.Spell != plan.Spell.ID || c.StartedAt > now || c.ExpiresAt <= now {
		return blocked, nil
	}
	encounter, err := activeEncounter(ctx, database, campaign.ID)
	if err != nil || encounter == nil {
		return blocked, err
	}
	if encounter.Active().ID != pc.ID {
		return "You name a direction on your turn.", nil
	}
	if !slices.ContainsFunc(encounter.Afflictions, func(a combat.Affliction) bool {
		return a.CastID == c.ID && a.CasterID == pc.ID && encounter.Living(a.TargetID)
	}) {
		return blocked, nil
	}
	plan.MaxTargets, plan.Targets = 1, []CohortTarget{self}
	return "", nil
}

// heatedGear is the metal a creature of the encounter holds or wears, read from
// its stat block, or "".
func heatedGear(encounter *combat.Encounter, id uuid.UUID, choice string) string {
	facts, ok := encounter.FactsOf(id)
	if !ok {
		return ""
	}
	block, err := MartialTarget{Bandit: facts.Bandit, Beast: facts.Beast, Foe: facts.Foe}.statBlock()
	if err != nil || block == nil {
		return ""
	}
	return srd521.HeatedGear(block.Gear, choice)
}

// prepareHeatMetal offers the creatures whose metal the caster can heat, or the
// one whose metal it heats already.
func prepareHeatMetal(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, casting *srd521.CastingBuild, needs cohortNeeds, sees, lock bool) (string, error) {
	encounter, err := activeEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	if encounter == nil {
		return "The weapon or armor of a creature can only be heated in a fight. Outside one, heat another metal object and say which one.", nil
	}
	plan.MaxTargets = 1
	repeat := plan.Choice == srd521.CohortRepeat
	if reason := usedLater(encounter, pc.ID, plan.Spell); repeat && reason != "" {
		return reason, nil
	}
	// The cast needs sight of the object; dealing the damage again only range.
	if !repeat && !sees {
		return "", nil
	}
	needs.visible = !repeat
	found, err := readCohortCreatures(ctx, database, campaign, pc, needs, lock)
	if err != nil {
		return "", err
	}
	if found, err = withDefense(ctx, database, campaign.ID, found, lock); err != nil {
		return "", err
	}
	reason := ""
	for _, t := range found {
		choice := plan.Choice
		if repeat {
			heated := encounter.HeatedOn(t.ID)
			if heated == nil || heated.ID != casting.Concentration.ID {
				continue
			}
			if encounter.Dropped(t.ID) {
				reason = heatDropped
				continue
			}
			choice = heated.Choice
		}
		gear := heatedGear(encounter, t.ID, choice)
		if t.Defense == nil || gear == "" {
			continue
		}
		t.Detail = " (" + gear + ")"
		plan.Targets = append(plan.Targets, t)
	}
	if len(plan.Targets) == 0 && reason == "" {
		reason = "No creature in range has metal of this kind listed in its stat block."
		if repeat {
			reason = "No creature in range is touching the red-hot metal."
		}
	}
	if len(plan.Targets) > 0 {
		reason = ""
	}
	return reason, nil
}

// calmSide is the caster and each Humanoid on its side within the sphere's
// radius of it.
func calmSide(encounter *combat.Encounter, self CohortTarget) []CohortTarget {
	area, _ := srd521.AreaSpellByID(srd521.CalmEmotionsSpell)
	return slices.DeleteFunc(fightSide(encounter, self, area.SizeFeet), func(t CohortTarget) bool {
		return t.Kind != "self" && ChannelCreatureType(encounter, t.ID) != "humanoid"
	})
}

// fieldCalmed asks whom Calm Emotions keeps from being Charmed or Frightened.
const fieldCalmed = "calmed"

// calmField asks which effect of Calm Emotions each creature gets. Until its
// caster says otherwise it protects the caster's own side.
func (b *sceneBuilder) calmField(known []CohortTarget, creatures []SceneOption, ruling AreaRuling) SceneField {
	calmed := ruling.Calmed
	if calmed == nil {
		calmed = b.withFriends(known, nil)
	}
	return SceneField{ID: fieldCalmed, Player: true, Label: "Whom the spell keeps from being Charmed or Frightened. Anyone else in the Sphere becomes Indifferent instead", Kind: SceneMany, Options: creatures, Value: idStrings(calmed)}
}

// Calms reports whether Calm Emotions keeps t from being Charmed or Frightened
// rather than making it Indifferent. ours says that it is on the caster's side.
func (r AreaRuling) Calms(id uuid.UUID, ours bool) bool {
	if r.Calmed == nil {
		return ours
	}
	return slices.Contains(r.Calmed, id)
}

// calmText names whom Calm Emotions protects and whom it makes Indifferent.
func calmText(creatures []SceneOption, r AreaRuling) string {
	indifferent := slices.DeleteFunc(slices.Clone(r.Creatures), func(id uuid.UUID) bool { return slices.Contains(r.Calmed, id) })
	out := ""
	if len(r.Calmed) > 0 {
		out = " The spell keeps " + labelsOf(creatures, r.Calmed) + " from being Charmed or Frightened."
	}
	if len(indifferent) > 0 {
		out += " It can make " + labelsOf(creatures, indifferent) + " Indifferent."
	}
	return out
}

// calmUnstated reports a creature of the area whose saving throw or type isn't
// stated: sparing it would be a guess.
func calmUnstated(area *CohortArea) bool {
	return slices.ContainsFunc(area.Creatures, func(t CohortTarget) bool {
		return t.Kind == "creature" && (t.Defense == nil || t.Defense.Charisma == nil || srd521.StatedValidity(t.Defense.Humanoid) == srd521.TargetUnverified)
	})
}
