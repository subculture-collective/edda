package game

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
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
	if p.Spell.ID == srd521.SpikeGrowthSpell {
		return out + p.thornsOption(dc)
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

// thornsOption tells the player who travels over the thorns of a Spike Growth in the next 6
// seconds.
func (p *CohortPlan) thornsOption(dc int) string {
	storm := p.Area.Ruling.Storm
	among := func(ids []uuid.UUID) string {
		return nobodyOr(slices.DeleteFunc(slices.Clone(p.Area.Creatures), func(t CohortTarget) bool { return !slices.Contains(ids, t.ID) }))
	}
	if len(storm.Walks) == 0 {
		return "Nobody moves over the thorns."
	}
	d := srd521.ThornDamage(storm.Feet)
	out := fmt.Sprintf("Each creature that travels over the thorns takes 2d4 Piercing damage for every 5 feet, %dd%d for %d feet: %s.", d.Count, d.Sides, storm.Feet, among(storm.Walks))
	if len(storm.Searches) > 0 {
		out += fmt.Sprintf(" First searching the ground: %s. One that succeeds on a DC %d Wisdom (Perception or Survival) check notices the thorns and stays off them.", among(storm.Searches), dc)
	}
	return out
}

// thornFields asks who travels over the thorns of a Spike Growth in the next 6 seconds.
func (b *sceneBuilder) thornFields(form *SceneForm, creatures []SceneOption, was *StormRuling) {
	others := slices.DeleteFunc(slices.Clone(creatures), func(o SceneOption) bool { return o.ID == b.pc.ID.String() })
	feet := max(was.Feet, 10)
	form.Help += " The thorns look like natural ground. They deal 2d4 Piercing damage for every 5 feet that a creature travels over them, and none to one that stands still, jumps over them or flies."
	form.Fields = append(form.Fields,
		SceneField{ID: fieldWalks, Within: fieldInside, Label: "Who travels over the thorns in those 6 seconds, on foot, pushed or carried along the ground", Kind: SceneMany, Options: creatures, Value: idStrings(was.Walks)},
		SceneField{ID: fieldFeet, Label: "How many feet each of them travels over the thorns", Kind: SceneNumber, Min: 5, Max: srd521.ThornFeetMost, Value: []string{strconv.Itoa(feet)}},
		SceneField{ID: fieldSearch, Within: fieldWalks, Label: "Who of them didn't see you cast the spell and searches the ground first (one that notices the thorns stays off them)", Kind: SceneMany, Options: others, Value: idStrings(was.Searches)})
}

// walks reads the answers to thornFields.
func (s *StormRuling) walks(v SceneAnswers, inside []uuid.UUID) {
	s.Walks = slices.DeleteFunc(v.ids(fieldWalks), func(id uuid.UUID) bool { return !slices.Contains(inside, id) })
	s.Searches = slices.DeleteFunc(v.ids(fieldSearch), func(id uuid.UUID) bool { return !slices.Contains(s.Walks, id) })
	if len(s.Walks) > 0 {
		s.Feet = v.number(fieldFeet)
	}
}

// NoticeCheck is a creature's better one of the Wisdom (Perception) and the Wisdom
// (Survival) check that shows it camouflaged ground: that of its stat block, or the Wisdom
// that the owner ruled for it. known is false when nothing says how wise it is.
func NoticeCheck(ctx context.Context, database statedb.DBTX, campaign, id uuid.UUID) (check CreatureCheck, known bool, err error) {
	block, trained, err := ownBlock(ctx, database, campaign, id)
	if err != nil {
		return check, false, err
	}
	if block != nil {
		check, _ = blockCheck(*block, trained, "perception", "wis")
		if survival, _ := blockCheck(*block, trained, "survival", "wis"); survival.Modifier > check.Modifier {
			check = survival
		}
		return check, true, nil
	}
	t := CohortTarget{ID: id}
	if ok, err := attachDefense(ctx, database, campaign, &t, false); err != nil || !ok {
		return check, false, err
	}
	return CreatureCheck{Modifier: t.Defense.Wisdom}, true, nil
}
