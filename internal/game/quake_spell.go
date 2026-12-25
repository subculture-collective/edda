package game

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

func init() {
	cohortRules[srd521.EarthquakeSpell] = "The ground shakes in a 100-foot-radius circle around a ruled point within 500 feet while you concentrate, up to 1 minute, and is Difficult Terrain. When you cast the spell and at the end of each of your turns, every creature on the ground there, you among them, makes a Dexterity saving throw or has the Prone condition and loses its Concentration. Each time, a structure that stands on the ground there takes 50 Bludgeoning damage and collapses at 0 Hit Points. Whoever is within half its height then makes a Dexterity saving throw: 12d6 Bludgeoning damage, Prone and buried until a DC 20 Strength (Athletics) check as an action frees it, or half the damage only. If you want, 1d6 fissures open at the end of the turn on which you cast the spell, each 10 feet wide and 1d10 × 10 feet deep. A creature that one opens under makes a Dexterity saving throw or falls in."
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.EarthquakeSpell)
}

const (
	fieldFissures   = "fissures"
	fieldUnder      = "under"
	fieldStructures = "structures"

	// mostStructures is how many structures a ruling can name.
	mostStructures = 3
	// mostStructureHP and mostStructureFeet are the largest Hit Points and height that a
	// ruling can give a structure.
	mostStructureHP   = 2000
	mostStructureFeet = 200
	mostStructureName = 60
)

// QuakeRuling is what an Earthquake finds in its area apart from the creatures.
type QuakeRuling struct {
	// Open says that fissures open at the end of the turn on which the spell is cast, and
	// Under under whom, those the caster names first first.
	Open  bool        `json:"open,omitempty"`
	Under []uuid.UUID `json:"under_ids,omitempty"`
	// Structures are those that stand on the ground there.
	Structures []QuakeStructure `json:"structures,omitempty"`
}

// QuakeStructure is a structure in the area of an Earthquake.
type QuakeStructure struct {
	What   string `json:"what"`
	HP     int    `json:"hit_points"`
	Height int    `json:"height_feet"`
	// Near are the creatures within half the structure's height of it.
	Near []uuid.UUID `json:"near_ids,omitempty"`
}

// Name is the structure's name at the start of a sentence.
func (s QuakeStructure) Name() string { return capitalized(s.What) }

// valid reports a ruling that an Earthquake over these creatures can use.
func (q *QuakeRuling) valid(creatures []uuid.UUID) bool {
	if q == nil || len(q.Under) > 0 && !q.Open || repeats(q.Under) || len(q.Structures) > mostStructures ||
		slices.ContainsFunc(q.Under, func(id uuid.UUID) bool { return !slices.Contains(creatures, id) }) {
		return false
	}
	return !slices.ContainsFunc(q.Structures, func(s QuakeStructure) bool {
		return strings.TrimSpace(s.What) == "" || s.HP < 1 || s.HP > mostStructureHP || s.Height < 1 || s.Height > mostStructureFeet || repeats(s.Near)
	})
}

// repeats reports that ids names a creature twice.
func repeats(ids []uuid.UUID) bool {
	for i, id := range ids {
		if slices.Contains(ids[:i], id) {
			return true
		}
	}
	return false
}

// beside are the creatures near a structure that aren't in the spell's area.
func (r AreaRuling) beside() []uuid.UUID {
	out := []uuid.UUID{}
	if r.Quake == nil {
		return out
	}
	for _, s := range r.Quake.Structures {
		for _, id := range s.Near {
			if !slices.Contains(r.Creatures, id) && !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
	}
	return out
}

// SaveQuake keeps what the caster's Earthquake has left of its area: the structures that
// still stand, and whether fissures are still to open.
func SaveQuake(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID, q QuakeRuling) error {
	raw, err := json.Marshal(q)
	if err != nil {
		return err
	}
	_, err = database.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{`+spellAreasKey+`,`+srd521.EarthquakeSpell+`,quake}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND stats#>'{`+spellAreasKey+`,`+srd521.EarthquakeSpell+`}' IS NOT NULL`, raw, caster, campaign)
	return err
}

// structureField names a question about one structure.
func structureField(field string, n int) string { return fmt.Sprintf("%s_%d", field, n) }

// quakeArea words the form of Earthquake and asks what else is on the shaking ground: the
// fissures are the player's to open, the structures the storyteller's to name.
func (b *sceneBuilder) quakeArea(form *SceneForm, live bool, creatures []SceneOption, ruling AreaRuling) {
	now := ruling.Quake
	if now == nil {
		now = &QuakeRuling{}
	}
	form.Help += " It shakes only creatures on the ground, so leave out whoever is in the air."
	if live {
		form.Help += " Name the structures that still stand there, with the Hit Points they have left."
	} else {
		fighting := b.fighting()
		others := slices.DeleteFunc(slices.Clone(creatures), func(o SceneOption) bool {
			id, err := uuid.Parse(o.ID)
			return err != nil || id == b.pc.ID || fighting && b.enc.IsAlly(id)
		})
		form.Fields = append(form.Fields,
			SceneField{ID: fieldFissures, Player: true, Label: "Open 1d6 fissures at the end of this turn", Kind: SceneOne, Options: yesNo(), Value: []string{yesOr(now.Open)}},
			SceneField{ID: fieldUnder, Player: true, When: &SceneWhen{Field: fieldFissures, Option: yes}, Label: "Creatures to open a fissure under, one each; when fewer open, the last ones are left out", Kind: SceneMany, Options: others, Value: idStrings(now.Under)})
	}
	which := []SceneOption{{ID: "1", Label: "A structure"}, {ID: "2", Label: "A second one"}, {ID: "3", Label: "A third one"}}
	stand := SceneField{ID: fieldStructures, Label: "Structures that touch the ground in the area, such as houses or walls", Kind: SceneMany, Options: which, Value: []string{}}
	asked := []SceneField{}
	for n := 1; n <= mostStructures; n++ {
		option := strconv.Itoa(n)
		when := &SceneWhen{Field: fieldStructures, Option: option}
		what := SceneField{ID: structureField("what", n), When: when, Label: fmt.Sprintf("What structure %d is", n), Kind: SceneText, Max: mostStructureName}
		hp := SceneField{ID: structureField("hp", n), When: when, Label: fmt.Sprintf("Hit Points of structure %d", n), Kind: SceneNumber, Min: 1, Max: mostStructureHP}
		height := SceneField{ID: structureField("height", n), When: when, Label: fmt.Sprintf("Height of structure %d in feet", n), Kind: SceneNumber, Min: 1, Max: mostStructureFeet}
		near := SceneField{ID: structureField("near", n), When: when, Label: fmt.Sprintf("Creatures no farther from structure %d than half its height", n), Kind: SceneMany, Options: creatures}
		if n <= len(now.Structures) {
			s := now.Structures[n-1]
			stand.Value = append(stand.Value, option)
			what.Value, hp.Value, height.Value, near.Value = []string{s.What}, []string{strconv.Itoa(s.HP)}, []string{strconv.Itoa(s.Height)}, idStrings(s.Near)
		}
		asked = append(asked, what, hp, height, near)
	}
	form.Fields = append(append(form.Fields, stand), asked...)
}

// quakeAnswers reads the answers to quakeArea's questions. Fissures that a live Earthquake
// has still to open stay as the player placed them.
func quakeAnswers(v SceneAnswers, live bool, inside []uuid.UUID, was *QuakeRuling) *QuakeRuling {
	q := &QuakeRuling{Open: v.one(fieldFissures) == yes, Under: v.ids(fieldUnder)}
	if live {
		q.Open, q.Under = false, nil
		if was != nil {
			q.Open, q.Under = was.Open, slices.Clone(was.Under)
		}
	}
	q.Under = slices.DeleteFunc(q.Under, func(id uuid.UUID) bool { return !slices.Contains(inside, id) })
	for n := 1; n <= mostStructures; n++ {
		if slices.Contains(v[fieldStructures], strconv.Itoa(n)) {
			q.Structures = append(q.Structures, QuakeStructure{What: v.one(structureField("what", n)), HP: v.number(structureField("hp", n)), Height: v.number(structureField("height", n)), Near: v.ids(structureField("near", n))})
		}
	}
	return q
}

// quakeOption tells the player what Earthquake would shake in the ruled area.
func (p *CohortPlan) quakeOption() string {
	return "On the ground there: " + p.Area.Names() + "." + quakeText(func(id uuid.UUID) string {
		if i := slices.IndexFunc(slices.Concat(p.Area.Creatures, p.Area.Beside), func(c CohortTarget) bool { return c.ID == id }); i >= 0 {
			return slices.Concat(p.Area.Creatures, p.Area.Beside)[i].Name
		}
		return "a creature that is gone"
	}, p.Area.Ruling.Quake)
}

// quakeText says where fissures open and which structures stand there.
func quakeText(name func(uuid.UUID) string, q *QuakeRuling) string {
	list := func(ids []uuid.UUID) string {
		names := []string{}
		for _, id := range ids {
			names = append(names, name(id))
		}
		return joinNames(names)
	}
	text := ""
	switch {
	case len(q.Under) > 0:
		text = " Fissures open at the end of this turn, one under each of these while there are enough: " + list(q.Under) + "."
	case q.Open:
		text = " Fissures open at the end of this turn, under nobody."
	}
	for _, s := range q.Structures {
		text += fmt.Sprintf(" %s stands there, %d feet high, with %d Hit Points.", s.Name(), s.Height, s.HP)
		if len(s.Near) > 0 {
			text += fmt.Sprintf(" Within %d feet of it: %s.", srd521.RubbleReach(s.Height), list(s.Near))
		}
	}
	return text
}
