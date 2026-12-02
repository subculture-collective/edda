package game

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// The fourth spell-coverage wave's casting rules, as the preview words them.
func init() {
	for id, text := range map[string]string{
		srd521.StarryWispSpell:  "A ranged spell attack against a creature or an object within 60 feet: 1d8 Radiant damage on a hit, one more die at total levels 5, 11 and 17. Until the end of your next turn the target sheds Dim Light in a 10-foot radius and can't benefit from the Invisible condition (the condition stays and applies again afterwards). Outside an encounter no turn order ends the effect, so the receipt says so.",
		srd521.FlameBladeSpell:  "A Bonus Action, Concentration up to 10 minutes: a fiery blade fills your free hand, shedding Bright Light in a 10-foot radius and Dim Light 10 feet further. As a Magic action you make a melee spell attack against a creature within 5 feet, taking 3d6 Fire damage plus your spellcasting modifier on a hit, 1d6 more for each slot level above 2; the strike spends no slot. You can let go of the blade with no action, and call it back with a Bonus Action while the spell lasts. Encounter only.",
		srd521.MeteorSwarmSpell: "Four 40-foot-radius Spheres within 1 mile, which a ruled area names together: each creature in them, once however many bursts reach it, makes a Dexterity saving throw, taking 20d6 Fire and 20d6 Bludgeoning damage on a failure and half as much on a success. A nonmagical object nobody wears or carries takes the damage too, and burns if it is flammable. Resolves against creatures only: a ruled area that names a character is not offered, since one instance of two damage types can't pass through the character damage path.",
		srd521.FireStormSpell:   "Up to ten contiguous 10-foot cubes within 150 feet, which a ruled area names (its size is the cubes' edges laid end to end, 10 to 100 feet): each creature in them makes a Dexterity saving throw, taking 7d10 Fire damage on a failure and half as much on a success. A nonmagical object nobody wears or carries takes the damage too, and burns if it is flammable. A higher slot adds nothing.",
		srd521.GreaseSpell:      "A ruled 10-foot square of ground within 60 feet for 1 minute, no Concentration: nonflammable grease covers it, Difficult Terrain. Each standing creature in it makes a Dexterity saving throw when it appears and falls Prone on a failure; a creature that enters it first on a turn or ends its turn there saves the same way. The grease ending doesn't undo a fall. Outside an encounter no turn order is tracked, so later saves are not.",
		srd521.ZoneOfTruthSpell: "A ruled 15-foot-radius Sphere within 60 feet for 10 minutes, no Concentration. A creature in it when it appears, or that enters it first on a turn or starts its turn there, makes a Charisma saving throw (its ruled modifier). On a failure it can't speak a deliberate lie while in the Sphere; you know whether each creature succeeds or fails, and a creature is aware of the effect and can be evasive within the limit. Edda reads no mind: the Game Master judges a lie. A zone later in the same encounter replaces this one.",
		srd521.FeatherFallSpell: "A Reaction when you or a creature you can see within 60 feet falls (a declared fall waiting to resolve), up to five creatures, 1 minute, no Concentration: each descends 60 feet each round and, if it lands before the minute ends, takes no falling damage and does not fall Prone; the spell ends for it on landing. A fall of more than 600 feet outlasts the spell and is not softened. Outside encounters only, where falls are declared.",
		srd521.IceKnifeSpell:    "A ranged spell attack against a creature you can see within 60 feet: 1d10 Piercing damage on a hit, whatever the slot. Hit or miss, the knife shatters in a burst on its target: the target and every creature within 5 feet of it, by a ruled 5-foot-radius Sphere, makes a Dexterity saving throw and takes 2d6 Cold damage on a failure and none on a success, 1d6 more for each slot level above 1.",
	} {
		cohortRules[id] = text
	}
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.StarryWispSpell, srd521.IceKnifeSpell, srd521.FlameBladeSpell, srd521.MeteorSwarmSpell, srd521.FireStormSpell, srd521.WeirdSpell, srd521.GreaseSpell, srd521.ZoneOfTruthSpell)
}

// prepareCoverage4 offers the caster as the one target of a fourth-wave spell
// that lives in the encounter, and the foes within reach for a Flame Blade
// strike. The blade is a turn effect of the encounter, so it needs one.
func prepareCoverage4(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, casting *srd521.CastingBuild, now int, lock bool) (string, error) {
	if plan.Spell.ID == srd521.FeatherFallSpell {
		return prepareFeatherFall(ctx, database, campaign, pc, plan, lock)
	}
	plan.Targets = []CohortTarget{{ID: pc.ID, Kind: "self", Name: pc.Name, HP: pc.HP, MaxHP: pc.MaxHP, Raw: pc.Stats}}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	if encounter == nil || encounter.Status != "active" {
		plan.Targets = nil
		return plan.Spell.Label + " needs an active encounter: its blade and its strikes are tracked only there.", nil
	}
	if plan.Choice == "" {
		return "", nil
	}
	// A follow-up needs the caster's live Concentration on the cast that made the blade.
	c, blade := casting.Concentration, encounter.FlameBlade(pc.ID)
	live := c != nil && c.Spell == plan.Spell.ID && c.StartedAt <= now && c.ExpiresAt > now && blade != nil && blade.ID == c.ID
	released := live && blade.Choice == combat.FlameBladeReleased
	switch plan.Choice {
	case srd521.CohortRelease:
		if !live || released {
			plan.Targets = nil
			return "You hold no Flame Blade to let go of.", nil
		}
	case srd521.CohortReinvoke:
		if !released {
			plan.Targets = nil
			return "You have no released Flame Blade to call back.", nil
		}
	case srd521.CohortRepeat:
		if !live || released {
			plan.Targets = nil
			return "You hold no Flame Blade to strike with.", nil
		}
		plan.RepeatSlot = blade.Amount
		found, err := readCohortCreatures(ctx, database, campaign, pc, cohortNeeds{rangeFeet: 5, visible: true}, lock)
		if err != nil {
			return "", err
		}
		plan.Targets, err = withDefense(ctx, database, campaign.ID, found, lock)
		return "", err
	}
	return "", nil
}

// prepareFeatherFall offers the characters that are falling: the caster, and the
// owner's other characters it can see within 60 feet, each with a declared fall
// waiting. A declaration is a ruling made outside encounters, so the spell is
// cast there.
func prepareFeatherFall(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, lock bool) (string, error) {
	plan.Targets = nil
	found, err := readCohortCharacters(ctx, database, campaign, pc, cohortNeeds{rangeFeet: srd521.CohortRange(plan.Spell, 0), visible: true}, lock)
	if err != nil {
		return "", err
	}
	holders := append([]CohortTarget{{ID: pc.ID, Kind: "self", Name: pc.Name, HP: pc.HP, MaxHP: pc.MaxHP, Raw: pc.Stats}}, living(found)...)
	for _, t := range holders {
		if HasDeclaredFall(t.Raw) {
			plan.Targets = append(plan.Targets, t)
		}
	}
	if len(plan.Targets) == 0 {
		return "No creature you can see within 60 feet is falling.", nil
	}
	return "", nil
}
