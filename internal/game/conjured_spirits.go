package game

import (
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func init() {
	cohortRules[srd521.ConjureCelestialSpell] = "A pillar of light fills a 10-foot-radius, 40-foot-high Cylinder at a ruled point within 90 feet with Bright Light while you concentrate, up to 10 minutes. Choose for each creature in it that you can see: the Healing Light restores 4d12 Hit Points plus your spellcasting ability modifier, and against the Searing Light it makes a Dexterity saving throw, taking 6d12 Radiant damage, or half on a success. Both gain 1d12 for each slot level above 7. A light shines on a creature again when it enters the Cylinder, when the Cylinder moves onto it or when it ends its turn there, once per turn. When you move on your turn, you can also move the Cylinder up to 30 feet with conjure-celestial:move-pillar."
	cohortRules[srd521.ConjureFeySpell] = "A Medium spirit in the shape of a Fey creature of your choice appears within 60 feet while you concentrate, up to 10 minutes, and makes one melee spell attack against a creature within 5 feet of it: 3d12 Psychic damage plus your spellcasting ability modifier, and 1d12 more for each slot level above 6. A creature that it hits is Frightened of you and the spirit until the start of your next turn. On your later turns, conjure-fey:repeat teleports the spirit up to 30 feet as a Bonus Action and attacks again. The spirit isn't a creature of the fight: nothing can attack it."
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.ConjureCelestialSpell, srd521.ConjureFeySpell, srd521.ArcaneSwordSpell)
}

// usedLater refuses to use a spell again on the turn of its cast, or returns "".
func usedLater(enc *combat.Encounter, caster uuid.UUID, spell srd521.CohortSpell) string {
	if enc != nil && enc.Status == "active" && enc.Active().ID == caster && enc.Budget.LaterUse == spell.ID {
		return "You can use " + spell.Label + " again on your later turns, not on the turn you cast it."
	}
	return ""
}

// fieldHealed asks on whom the Healing Light of Conjure Celestial shines.
const fieldHealed = "healed"

// lightsField asks which light shines on each creature in a pillar. Until its caster says
// otherwise, the Healing Light shines on the caster, on the other characters and on
// whoever fights beside them.
func (b *sceneBuilder) lightsField(known []CohortTarget, creatures []SceneOption, ruling AreaRuling) SceneField {
	healed := b.withFriends(known, ruling.Healed)
	return SceneField{ID: fieldHealed, Player: true, Label: "Whom the Healing Light shines on. The Searing Light burns anyone else in the pillar", Kind: SceneMany, Options: creatures, Value: idStrings(healed)}
}

// withFriends are the chosen creatures that are still here, and after them the
// caster, the other characters and whoever fights beside them.
func (b *sceneBuilder) withFriends(known []CohortTarget, chosen []uuid.UUID) []uuid.UUID {
	out := slices.DeleteFunc(slices.Clone(chosen), func(id uuid.UUID) bool {
		return !slices.ContainsFunc(known, func(t CohortTarget) bool { return t.ID == id })
	})
	for _, t := range known {
		friend := t.Kind == "self" || t.Kind == "character" || b.fighting() && b.enc.IsAlly(t.ID)
		if friend && !slices.Contains(out, t.ID) {
			out = append(out, t.ID)
		}
	}
	return out
}

// Heals reports a creature in a pillar on which the Healing Light shines.
func (r AreaRuling) Heals(id uuid.UUID) bool { return slices.Contains(r.Healed, id) }

// Lights splits the creatures of a pillar by the light that shines on them.
func (r AreaRuling) Lights(creatures []CohortTarget) (healed, seared []CohortTarget) {
	for _, t := range creatures {
		if r.Heals(t.ID) {
			healed = append(healed, t)
		} else {
			seared = append(seared, t)
		}
	}
	return healed, seared
}

// lightsText names the creatures under each light, or is "" when there are none.
func lightsText(r AreaRuling, creatures []CohortTarget) string {
	names := func(ts []CohortTarget) string {
		out := make([]string, len(ts))
		for i, t := range ts {
			out[i] = t.Name
		}
		return joinNames(out)
	}
	healed, seared := r.Lights(creatures)
	out := ""
	if len(healed) > 0 {
		out = "The Healing Light shines on " + names(healed) + "."
	}
	if len(seared) > 0 {
		if out != "" {
			out += " "
		}
		out += "The Searing Light shines on " + names(seared) + "."
	}
	return out
}
