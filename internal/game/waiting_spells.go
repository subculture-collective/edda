package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

func init() {
	cohortRules[srd521.ConjureElementalSpell] = "Choose air, earth, fire or water. A Large, intangible spirit of that element appears in a ruled unoccupied space within 60 feet and stays there while you concentrate, up to 10 minutes. When a creature you can see enters its space, or starts its turn within 5 feet of it, and the spirit holds nobody, that creature makes a Dexterity saving throw. On a failure it takes 8d8 damage of the spirit's type and is Restrained until the spell ends. It saves again at the start of each of its turns: 4d8 damage on a failure, and free on a success. Both rolls gain 1d8 for each slot level above 5. The spirit spares you, your allies, and any creature you choose with conjure-elemental:spare-creature."
	cohortRules[srd521.DelayedBlastSpell] = "A glowing bead appears at a ruled point within 150 feet while you concentrate, up to 1 minute. When the spell ends the bead explodes: each creature within 20 feet of it makes a Dexterity saving throw, 12d6 Fire damage, or half on a success. The damage grows by 1d6 each time your turn ends with the spell live, and by 1d6 for each slot level above 7. Flammable objects that aren't worn or carried start burning. End the spell on your turn with delayed-blast-fireball:detonate. A creature that touches the bead (delayed-blast-fireball:touch-bead) makes a Dexterity saving throw: on a failure the bead explodes, and on a success the creature can throw it up to 40 feet."
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.ConjureElementalSpell, srd521.DelayedBlastSpell)
}

const (
	// beadTouchKey, in the caster's stats, says who touches its bead and what
	// happens to it.
	beadTouchKey     = "srd521_bead_touch"
	beadTouchProfile = "srd521-bead-touch-v1"

	fieldToucher = "toucher"
	fieldThen    = "then"
	fieldHits    = "hits"
	fieldLanding = "landing"
	fieldLit     = "landing_objects"

	beadLeft   = "leaves"
	beadThrown = "throws"

	beadFirst = "The bead of your Delayed Blast Fireball still glows, and it explodes when that spell ends. Make it explode first: /spell delayed-blast-fireball:detonate."
)

// BeadPlan is a later use of a live Delayed Blast Fireball bead.
type BeadPlan struct {
	CastID string
	Slot   int
	// Grown counts the turns the caster ended with the spell live.
	Grown int
	// ItemDC is the save DC of an item the spell was cast from, or 0.
	ItemDC int
	Type   string
	// Spared are the creatures SparedBy protects from the explosion.
	Spared   []string
	SparedBy string
	// Touch is what a creature does with the bead, and Landing who is around the
	// place it is thrown to.
	Touch   *BeadTouched
	Landing *CohortArea
}

// BeadTouched is the ruling of a creature touching the bead.
type BeadTouched struct {
	Profile  string    `json:"profile"`
	Location uuid.UUID `json:"location_id"`
	Cast     string    `json:"cast_id"`
	Pose     string    `json:"pose"`
	By       uuid.UUID `json:"by"`
	// Throws says the creature throws the bead if its save succeeds, and Hits that
	// the bead then enters a creature's space or strikes something solid.
	Throws bool `json:"throws,omitempty"`
	Hits   bool `json:"hits,omitempty"`
	// Landing is the bead's Sphere at the place it is thrown to.
	Landing *AreaRuling `json:"landing,omitempty"`
}

// readBeadTouch is the ruling of a touch of the bead of cast, while everyone
// still stands where they stood.
func readBeadTouch(stats []byte, location *uuid.UUID, enc *combat.Encounter, cast string) *BeadTouched {
	var stored struct {
		Touch *BeadTouched `json:"srd521_bead_touch"`
	}
	if location == nil || json.Unmarshal(stats, &stored) != nil {
		return nil
	}
	t := stored.Touch
	if t == nil || t.Profile != beadTouchProfile || t.Location != *location || t.Cast != cast || cast == "" || t.Pose != ScenePose(location, enc) || t.By == uuid.Nil || t.Throws != (t.Landing != nil) || t.Hits && !t.Throws {
		return nil
	}
	return t
}

// liveBead is the caster's bead that hasn't exploded, or nil.
func liveBead(casting *srd521.CastingBuild, now int) *srd521.AreaCast {
	if casting == nil || casting.SpellCohort == nil {
		return nil
	}
	c, a := casting.Concentration, casting.SpellCohort.Area
	if c == nil || c.Spell != srd521.DelayedBlastSpell || c.StartedAt > now || c.ExpiresAt <= now || a == nil || a.CastID != c.ID {
		return nil
	}
	return a
}

// endsBead reports a cast that would end the Concentration on a live bead, and
// so make it explode in the middle of another spell.
func endsBead(casting *srd521.CastingBuild, spell srd521.CohortSpell, choice string, slot, now int) bool {
	return liveBead(casting, now) != nil && endsHold(spell, choice, slot)
}

// endsHold reports a cast that ends what its caster concentrates on.
func endsHold(spell srd521.CohortSpell, choice string, slot int) bool {
	if srd521.FollowUp(choice) || choice == srd521.CohortRepeat {
		return false
	}
	timing, err := spell.CastTiming(choice, slot)
	return spell.Concentrates(slot) || err == nil && timing.MagicActionTurns > 0
}

// prepareBead reads what making a live bead explode, or touching it, does now.
func prepareBead(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, casting *srd521.CastingBuild, now int, lock bool) (string, error) {
	cast := liveBead(casting, now)
	if cast == nil {
		return "You have no live bead of Delayed Blast Fireball.", nil
	}
	enc, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	c := casting.Concentration
	bead := &BeadPlan{CastID: c.ID, Slot: cast.SlotLevel, Grown: srd521.BeadGrowth(c, now), ItemDC: c.ItemDC, Type: srd521.BeadType(cast)}
	bead.Spared, bead.SparedBy = cast.Spares()
	if enc != nil && enc.Status == "active" && enc.Zone != nil && enc.Zone.CastID == c.ID {
		bead.Grown = enc.Zone.Grown
	}
	ruling, ok := ReadAreaRuling(pc.Stats, pc.CurrentLocationID, plan.Spell, cast.SlotLevel)
	if !ok || !ruling.Stands(pc.CurrentLocationID, enc) {
		return "The GM has to say who stands within 20 feet of the bead now.", nil
	}
	area, reason, err := resolveArea(ctx, database, campaign, pc, plan.Spell, ruling, enc, false, lock)
	if err != nil || area == nil {
		return reason, err
	}
	if plan.Choice == srd521.BeadTouch {
		bead.Touch = readBeadTouch(pc.Stats, pc.CurrentLocationID, enc, c.ID)
		if bead.Touch == nil || !slices.ContainsFunc(area.Creatures, func(t CohortTarget) bool { return t.ID == bead.Touch.By }) {
			return "Say who touches the bead and what it does with it.", nil
		}
		if bead.Touch.Landing != nil {
			if bead.Landing, reason, err = resolveArea(ctx, database, campaign, pc, plan.Spell, *bead.Touch.Landing, enc, false, lock); err != nil || bead.Landing == nil {
				return reason, err
			}
		}
	}
	plan.Area, plan.Bead, plan.RepeatSlot = area, bead, cast.SlotLevel
	plan.Targets = []CohortTarget{{ID: pc.ID, Kind: "area", Name: "The bead: " + area.Names(), Raw: pc.Stats}}
	return "", nil
}

// beadOptions word what the bead does now, for the preview.
func (p *CohortPlan) beadOptions(sheet *srd521.CharacterSheet) []string {
	bead := p.Bead
	if bead == nil {
		return nil
	}
	blast := fmt.Sprintf("explodes: each creature within 20 feet of it makes a Dexterity saving throw, %dd6 %s damage, or half on a success", srd521.BeadDice(bead.Slot, bead.Grown), capitalized(bead.Type))
	out := []string{"You end the spell, and the bead " + blast + ". Around it: " + p.Area.Names() + "."}
	if t := bead.Touch; t != nil {
		i := slices.IndexFunc(p.Area.Creatures, func(c CohortTarget) bool { return c.ID == t.By })
		after := "leaves the bead where it is"
		switch {
		case t.Hits:
			after = "throws the bead into something, where it explodes. Around that place: " + bead.Landing.Names()
		case t.Throws:
			after = "throws the bead away, and it comes to rest unexploded. Around that place: " + bead.Landing.Names()
		}
		out = []string{
			fmt.Sprintf("%s touches the bead and makes a Dexterity saving throw. On a failure the bead %s. Around it: %s.", p.Area.Creatures[i].Name, blast, p.Area.Names()),
			"On a success it " + after + ".",
		}
	}
	var spared []string
	for _, c := range p.Area.Creatures {
		if slices.Contains(bead.Spared, c.ID.String()) {
			spared = append(spared, c.Name)
		}
	}
	if len(spared) > 0 {
		out = append(out, fmt.Sprintf("%s protects %s: no damage.", bead.SparedBy, joinNames(spared)))
	}
	if bonus := srd521.EmpoweredEvocationBonus(sheet, p.Spell); bonus > 0 {
		out = append(out, fmt.Sprintf("Empowered Evocation: add %d to the damage roll.", bonus))
	}
	return out
}

// AreaObjects are the objects with ids at the caster's location that an area's
// ruling can name.
func AreaObjects(ctx context.Context, database statedb.DBTX, campaignID, caster uuid.UUID, location *uuid.UUID, ids []uuid.UUID, lock bool) ([]CohortTarget, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	return readCohortObjects(ctx, database, domain.Campaign{ID: campaignID}, domain.PlayerCharacter{ID: caster, CurrentLocationID: location}, ids, cohortNeeds{anywhere: true}, lock)
}

// beadTouch asks who touches the live bead and what becomes of it, together with
// who stands around it.
func (b *sceneBuilder) beadTouch(spell srd521.CohortSpell, slot int) (*SceneForm, error) {
	cast := liveBead(b.build.Casting, b.now)
	if cast == nil {
		return nil, nil
	}
	around, err := b.area(spell, slot)
	if err != nil {
		return nil, err
	}
	_, creatures, feet, err := b.creatures(anywhereFeet)
	if err != nil {
		return nil, err
	}
	now := readBeadTouch(b.pc.Stats, b.pc.CurrentLocationID, b.enc, cast.CastID)
	form := &SceneForm{Needed: around.Needed || now == nil, Title: "A creature touches the bead",
		Help: "A creature that touches the bead makes a Dexterity saving throw. On a failure the bead explodes. On a success the creature can throw it up to 40 feet; it explodes if it enters a creature's space or strikes something solid."}
	toucher := SceneField{ID: fieldToucher, Label: "Who touches the bead", Kind: SceneOne, Player: true, Options: creatures}
	then := SceneField{ID: fieldThen, Label: "What it does if its save succeeds", Kind: SceneOne, Player: true, Options: []SceneOption{
		{ID: beadLeft, Label: "It leaves the bead where it is"},
		{ID: beadThrown, Label: "It throws the bead up to 40 feet"},
	}}
	thrown := &SceneWhen{Field: fieldThen, Option: beadThrown}
	hits := SceneField{ID: fieldHits, When: thrown, Label: "The thrown bead enters a creature's space or strikes something solid", Kind: SceneOne, Options: yesNo()}
	landing := SceneField{ID: fieldLanding, When: thrown, Label: "Creatures within 20 feet of where the thrown bead comes down", Kind: SceneMany, Options: creatures}
	lit := SceneField{ID: fieldLit, When: thrown, Label: "Objects within 20 feet of where it comes down", Kind: SceneMany}
	if now != nil {
		toucher.Value, then.Value = []string{now.By.String()}, []string{beadLeft}
		if now.Throws {
			then.Value, hits.Value = []string{beadThrown}, []string{no}
			if now.Hits {
				hits.Value = []string{yes}
			}
			landing.Value, lit.Value = idStrings(now.Landing.Creatures), idStrings(now.Landing.Objects)
		}
	}
	form.Fields = append([]SceneField{toucher, then}, around.Fields...)
	form.Fields = append(form.Fields, hits, landing)
	if i := slices.IndexFunc(around.Fields, func(f SceneField) bool { return f.ID == fieldObjects }); i >= 0 {
		lit.Options = around.Fields[i].Options
		form.Fields = append(form.Fields, lit)
	}
	keepOffered(form.Fields)

	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		by, err := uuid.Parse(v.one(fieldToucher))
		if err != nil {
			return nil, errors.New("Say who touches the bead.")
		}
		// Whoever touches the bead is beside it.
		here := SceneAnswers{}
		for _, f := range around.Fields {
			here[f.ID] = v[f.ID]
		}
		if !slices.Contains(here[fieldInside], by.String()) {
			here[fieldInside] = append(slices.Clone(here[fieldInside]), by.String())
		}
		out, err := around.answer(here)
		if err != nil {
			return nil, err
		}
		t := BeadTouched{Profile: beadTouchProfile, Location: *b.pc.CurrentLocationID, Cast: cast.CastID, Pose: ScenePose(b.pc.CurrentLocationID, b.enc), By: by, Throws: v.one(fieldThen) == beadThrown}
		out.Text += fmt.Sprintf(" %s touches the bead", labelOf(creatures, by))
		if t.Throws {
			t.Hits = v.one(fieldHits) == yes
			inside := v.ids(fieldLanding)
			from, known := feet[by]
			for _, id := range inside {
				if d, ok := feet[id]; ok && known && (d > from+srd521.BeadThrowFeet+20 || from > d+srd521.BeadThrowFeet+20) {
					return nil, fmt.Errorf("%s stands %d feet from you and %s %d feet, so a throw of 40 feet can't bring the bead within 20 feet of it.", labelOf(creatures, id), d, labelOf(creatures, by), from)
				}
			}
			distance, err := areaDistance(inside, feet, false, 20, packMeasureFeet)
			if err != nil {
				return nil, err
			}
			clear, hidden, size := true, false, 20
			t.Landing = &AreaRuling{Profile: areaProfile, Location: t.Location, Hidden: &hidden, ClearPath: &clear, Distance: &distance, Size: &size, Creatures: inside, Half: []uuid.UUID{}, ThreeQuarters: []uuid.UUID{}, Objects: v.ids(fieldLit), Pose: t.Pose}
			out.Text += " and throws it, if it can, to a place where " + areaNames(creatures, inside, "stand") + " within 20 feet"
			if t.Hits {
				out.Text += "; it strikes something there"
			}
		}
		out.Text += "."
		out.Facts[beadTouchKey] = t
		return out, nil
	}
	return form, nil
}

// spiritArea words the form of a conjured spirit: at the cast only who stands
// beside it, since its space is unoccupied.
func (b *sceneBuilder) spiritArea(form *SceneForm, live bool, creatures []SceneOption, ruling AreaRuling) {
	near := SceneField{ID: fieldNear, Label: "Creatures within 5 feet of the spirit", Kind: SceneMany, Options: creatures, Value: idStrings(ruling.Near)}
	form.Needed = form.Needed || ruling.Near == nil
	form.Title, form.Help = "Where the spirit appears", "Conjure Elemental's Large spirit, 10 feet across, appears in an unoccupied space within 60 feet and stays there. Edda keeps no map, so say who stands beside it."
	form.Fields = []SceneField{near}
	if live {
		form.Title, form.Help = "Who is by your elemental spirit now", "The spirit fills a space 10 feet across and doesn't move, and creatures can pass through it. Say who is in its space and who else is within 5 feet of it. A creature you name in its space has entered it."
		form.Fields = []SceneField{{ID: fieldInside, Label: "Creatures in the spirit's space", Kind: SceneMany, Options: creatures, Value: idStrings(ruling.Creatures)}, near}
	}
}

// spiritText says where creatures stand around the spirit.
func spiritText(creatures []SceneOption, r AreaRuling) string {
	text := "The GM ruled that " + areaNames(creatures, r.Near, "stand") + " within 5 feet of the elemental spirit"
	if len(r.Creatures) > 0 {
		text += " and " + areaNames(creatures, r.Creatures, "stand") + " in its space"
	}
	return strings.TrimSpace(text) + "."
}
