package game

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// nobodyOr names the creatures, or says "nobody".
func nobodyOr(creatures []CohortTarget) string {
	names := []string{}
	for _, t := range creatures {
		names = append(names, t.Name)
	}
	if len(names) == 0 {
		return "nobody"
	}
	return joinNames(names)
}

// ZoneFails says what the area of a spell does on a later turn to a creature that fails
// its save, besides the damage. It is "" for a spell that only deals damage.
func ZoneFails(spell string) string {
	switch spell {
	case srd521.WebSpell, srd521.BlackTentaclesSpell:
		return "has the Restrained condition"
	case srd521.StinkingCloudSpell:
		return "has the Poisoned condition for those 6 seconds and can't take an action or a Bonus Action"
	case srd521.SleetStormSpell:
		return "falls Prone and loses its Concentration"
	case srd521.GustOfWindSpell:
		return fmt.Sprintf("is pushed %d feet away from you", srd521.GustPushFeet)
	}
	return ""
}

// zoneTurnOption tells the player what the area does to whoever is there during the next
// 6 seconds.
func (p *CohortPlan) zoneTurnOption(dc int) string {
	rule, _ := srd521.ZoneRuleFor(p.Spell.ID)
	area, _ := srd521.AreaSpellByID(p.Spell.ID)
	out := "6 seconds pass. "
	if p.Area.Ruling.Anchor == srd521.WebUnanchored {
		return out + "Nothing holds the webs: they collapse, and the spell ends."
	}
	if rule.Drifts {
		out += fmt.Sprintf("The cloud rolls %d feet farther away from you. ", srd521.DriftFeet)
	}
	harm, d := ZoneFails(p.Spell.ID), srd521.ZoneDamage(p.Spell, p.RepeatSlot)
	if d.Count > 0 {
		takes := fmt.Sprintf("takes %dd%d %s damage", d.Count, d.Sides, capitalized(d.Type))
		if rule.Sure {
			return out + "Each creature in the wall or by its hot side " + takes + ": " + nobodyOr(p.Area.Creatures) + "."
		}
		if harm != "" {
			harm = takes + " and " + harm
		} else {
			harm = takes
		}
	}
	if area.HalfOnSave && d.Count > 0 {
		harm += ", or half as much on a success"
	}
	where := "in the area"
	if p.Spell.ID == srd521.FlamingSphereSpell {
		where = "within 5 feet of the sphere"
	}
	return out + fmt.Sprintf("Each creature %s makes a DC %d %s saving throw. One that fails %s: %s.", where, dc, capitalized(area.Ability), harm, nobodyOr(p.Area.Creatures))
}

// zoneTurnForm asks who is in a lasting area as the next 6 seconds outside a fight pass.
// stale says that the last answer was given on an earlier turn.
func (b *sceneBuilder) zoneTurnForm(form *SceneForm, spell string, stale bool) {
	if !b.passing {
		return
	}
	rule, _ := srd521.ZoneRuleFor(spell)
	form.Needed = form.Needed || stale
	if rule.Drifts {
		form.Help += " Say who is in it once it has rolled on."
		return
	}
	form.Help += " Say who enters it or is still there as the next 6 seconds pass."
}
