package game

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

func init() {
	cohortRules[srd521.ReverseGravitySpell] = "Gravity turns around in a 50-foot-radius, 100-foot-high Cylinder around a ruled point within 100 feet while you concentrate, up to 1 minute. Every creature and object in it that nothing holds to the ground falls up to its top. A creature that can reach something fixed makes a Dexterity saving throw: on a success it holds on and doesn't fall. Whoever strikes a ceiling takes the damage of a fall from that height, 1d6 Bludgeoning for every 10 feet. Without a ceiling they hang at the top. When the spell ends, whoever is up there falls back down."
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.ReverseGravitySpell)
}

const (
	fieldTop = "top_feet"

	gravityFirst = "Your Reverse Gravity still lasts, and whoever it holds up falls when it ends. End your Concentration on it first."
	gravityFalls = "Whoever your Reverse Gravity holds up falls back down and takes the damage of that fall."
)

// LiveGravity is the caster's Reverse Gravity that lasts at now, or nil.
func LiveGravity(casting *srd521.CastingBuild, now int) *srd521.AreaCast {
	if casting == nil || casting.SpellCohort == nil {
		return nil
	}
	c, a := casting.Concentration, casting.SpellCohort.Area
	if c == nil || c.Spell != srd521.ReverseGravitySpell || c.StartedAt > now || c.ExpiresAt <= now || a == nil || a.CastID != c.ID {
		return nil
	}
	return a
}

// endsGravity reports a cast that would end the Concentration on a live Reverse Gravity.
func endsGravity(casting *srd521.CastingBuild, spell srd521.CohortSpell, choice string, slot, now int) bool {
	return LiveGravity(casting, now) != nil && endsHold(spell, choice, slot)
}

// GravityFalls are the creatures that a Reverse Gravity cast with slot holds up outside
// a fight: everyone in its area but those who hold on to something. feet is how high up
// they are.
func GravityFalls(stats []byte, location *uuid.UUID, cast *srd521.AreaCast) (ids []uuid.UUID, feet int) {
	spell, _ := srd521.CohortSpellByID(srd521.ReverseGravitySpell)
	ruling, ok := ReadAreaRuling(stats, location, spell, cast.SlotLevel)
	if !ok {
		return nil, 0
	}
	ids = slices.DeleteFunc(slices.Clone(ruling.Creatures), func(id uuid.UUID) bool { return slices.Contains(cast.Spared, id.String()) })
	return ids, *ruling.Top
}

// SaveGravityHolds records who holds on to something fixed under the caster's Reverse
// Gravity.
func SaveGravityHolds(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID, cast string, holding []uuid.UUID) error {
	ids, err := json.Marshal(idStrings(holding))
	if err != nil {
		return err
	}
	_, err = database.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort,area,spared}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND stats#>>'{srd521,casting,spell_cohort,area,cast_id}'=$4`, ids, caster, campaign, cast)
	return err
}

// gravityArea words the form of Reverse Gravity and asks what stops a fall there: the
// fixed things in reach, and the ceiling.
func (b *sceneBuilder) gravityArea(form *SceneForm, live bool, creatures []SceneOption, ruling AreaRuling) {
	top := SceneField{ID: fieldTop, Label: "Feet of open space above the ground there, up to a ceiling (100 when there is none, or a higher one)", Kind: SceneNumber, Min: 1, Max: srd521.ReverseGravityHeight}
	if ruling.Top != nil {
		top.Value = []string{strconv.Itoa(*ruling.Top)}
	} else if feet, ok := readHeadroom(b.pc.Stats, b.pc.CurrentLocationID, b.enc); ok && feet > 0 {
		top.Value = []string{strconv.Itoa(min(feet, srd521.ReverseGravityHeight))}
	}
	form.Help += " Leave out whoever something holds to the ground."
	label := "Creatures that can reach something fixed to hold on to"
	if live {
		form.Help += " Whoever you leave out now has left it and falls back down."
		label += " as they come into it"
	}
	form.Fields = append(form.Fields, SceneField{ID: fieldNear, Within: fieldInside, Label: label, Kind: SceneMany, Options: creatures, Value: idStrings(ruling.Near)}, top)
}

// alongGround are the distances of the creatures of a fight along the ground: Reverse
// Gravity holds them over the place where they stood.
func alongGround(feet map[uuid.UUID]int, enc *combat.Encounter) map[uuid.UUID]int {
	out := map[uuid.UUID]int{}
	for id, d := range feet {
		out[id] = d
		if ground := enc.GroundTo(id); ground >= 0 {
			out[id] = ground
		}
	}
	return out
}

// gravityOption tells the player what Reverse Gravity would do in the ruled area.
func (p *CohortPlan) gravityOption() string {
	return "In the area: " + p.Area.Names() + "." + gravityText(func(id uuid.UUID) string {
		for _, c := range p.Area.Creatures {
			if c.ID == id {
				return c.Name
			}
		}
		return "That creature"
	}, p.Area.Ruling)
}

// gravityText says what stops a fall in the area.
func gravityText(name func(uuid.UUID) string, r AreaRuling) string {
	names := []string{}
	for _, id := range r.Near {
		names = append(names, name(id))
	}
	text := " Nobody"
	if len(names) > 0 {
		text = " " + capitalized(joinNames(names))
	}
	text += " can reach something fixed there to hold on to."
	if *r.Top < srd521.ReverseGravityHeight {
		return text + fmt.Sprintf(" The ceiling is %d feet up.", *r.Top)
	}
	return text + " No ceiling is in the way."
}
