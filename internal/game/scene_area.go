package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Fields of an area's form.
const (
	fieldInside    = "inside"
	fieldHalf      = "half_cover"
	fieldThree     = "three_quarters_cover"
	fieldObjects   = "objects"
	fieldSize      = "size_feet"
	fieldDistance  = "distance_feet"
	fieldAnchor    = "anchor"
	fieldBehind    = "behind"
	fieldSleepless = "sleepless"
	fieldNear      = "near"
)

// area asks who stands in a spell's area. Where the declared distances rule an
// answer out, the answer is refused.
func (b *sceneBuilder) area(spell srd521.CohortSpell, slot int) (*SceneForm, error) {
	area, _ := spell.Area()
	size := area.SizeAt(spell.Level, max(slot, spell.Level))
	live, reach := b.liveArea(spell.ID), spell.RangeFeet
	rule, _ := srd521.ZoneRuleFor(spell.ID)
	if live && rule.Drifts {
		reach = farFeet
	}
	if live && srd521.StaysPut(spell.ID) {
		reach = farFeet
	}
	wide := 0
	switch spell.ID {
	case srd521.WallOfFireSpell:
		wide = srd521.WallOfFireReach
	case srd521.ConjureElementalSpell:
		wide = srd521.ElementalReach
	case srd521.ConjureAnimalsSpell:
		wide = srd521.PackSpace
	case srd521.EarthquakeSpell:
		wide = srd521.RubbleReach(mostStructureFeet)
	}
	known, creatures, feet, err := b.creatures(size + reach + wide)
	if err != nil {
		return nil, err
	}
	gravity, quake, sphere, pack := spell.ID == srd521.ReverseGravitySpell, spell.ID == srd521.EarthquakeSpell, spell.ID == srd521.FlamingSphereSpell, spell.ID == srd521.ConjureAnimalsSpell
	if gravity && b.fighting() {
		feet = alongGround(feet, b.enc)
	}
	// A pack never hurts its caster. An area that starts at a creature leaves it out.
	if area.FromCaster || pack {
		start := b.pc.ID
		if from := b.enc.CastsFrom(); from != uuid.Nil && !pack {
			start = from
		}
		known = slices.DeleteFunc(known, func(t CohortTarget) bool { return t.ID == start })
		creatures = slices.DeleteFunc(creatures, func(o SceneOption) bool { return o.ID == start.String() })
	}

	ruling, ruled := ReadAreaRuling(b.pc.Stats, b.pc.CurrentLocationID, spell, slot)
	stands := ruled && ruling.Stands(b.pc.CurrentLocationID, b.enc) && (live || !ruling.spent())
	if !stands && !live {
		var reason string
		if ruling, reason, err = ruledFightArea(b.ctx, b.db, b.campaign.ID, b.pc, spell, slot); err != nil {
			return nil, err
		}
		stands = reason == ""
	}
	steps := 0
	if pack && live && b.fighting() && b.enc.Zone != nil && b.enc.Zone.Spell == spell.ID {
		steps = b.enc.Zone.Steps
		stands = stands && ruling.Steps == steps
	}
	form := &SceneForm{Needed: !stands, Title: "Who is in the area of " + spell.Label}
	if live {
		form.Title = "Who is in your " + spell.Label + " now"
	}
	form.Help = spell.Label + " fills " + areaText(spell, area, size) + ". Edda keeps no map, so say who stands in it. A creature behind Total Cover from where the area starts isn't in it."
	if live && ruled && !stands {
		form.Help += " Someone has moved since the last answer."
	}
	if live && rule.Drifts {
		form.Help += fmt.Sprintf(" It rolls %d feet away from you at the start of each of your turns.", srd521.DriftFeet)
	}

	if spell.ID == srd521.AlarmSpell {
		creatures = nil
		form.Title, form.Help = "The area Alarm wards", "Alarm wards a door, a window or an area no larger than a "+strconv.Itoa(size)+"-foot Cube within "+strconv.Itoa(spell.RangeFeet)+" feet."
	}
	inside := "Creatures in the area"
	if sphere {
		inside = "Creatures within 5 feet of the sphere"
		form.Title = "Who is near the Flaming Sphere"
		form.Help = "The sphere is 5 feet across and appears in an unoccupied space on the ground within 60 feet. A creature that ends its turn within 5 feet of it saves against its fire. Edda keeps no map, so say who is that near."
		if live {
			form.Title = "Who is near your Flaming Sphere now"
			form.Help = "A creature that ends its turn within 5 feet of your Flaming Sphere saves against its fire. Edda keeps no map, so say who is that near now."
		}
	}
	form.Fields = []SceneField{{ID: fieldInside, Label: inside, Kind: SceneMany, Options: creatures, Value: idStrings(ruling.Creatures)}}
	if area.Ability == "dexterity" && len(creatures) > 0 && spell.ID != srd521.ConjureElementalSpell && !gravity && !quake && !sphere && !pack {
		// An area from the caster starts where the declared cover is measured.
		if area.FromCaster && !stands && b.fighting() {
			for _, a := range b.enc.Actors {
				s := b.enc.SpaceOf(a.ID)
				if a.Player || s == nil {
					continue
				}
				is := func(id uuid.UUID) bool { return id == a.ID }
				ruling.Half, ruling.ThreeQuarters = slices.DeleteFunc(ruling.Half, is), slices.DeleteFunc(ruling.ThreeQuarters, is)
				switch s.Cover {
				case "half":
					ruling.Half = append(ruling.Half, a.ID)
				case "three-quarters":
					ruling.ThreeQuarters = append(ruling.ThreeQuarters, a.ID)
				}
			}
		}
		form.Fields = append(form.Fields,
			SceneField{ID: fieldHalf, Within: fieldInside, Label: "Behind Half Cover from where the area starts (+2 to the save)", Kind: SceneMany, Options: creatures, Value: idStrings(ruling.Half)},
			SceneField{ID: fieldThree, Within: fieldInside, Label: "Behind Three-Quarters Cover from where the area starts (+5 to the save)", Kind: SceneMany, Options: creatures, Value: idStrings(ruling.ThreeQuarters)})
	}
	gust := spell.ID == srd521.GustOfWindSpell
	if area.Objects || area.Ignites || gust {
		objects, err := readCohortObjects(b.ctx, b.db, b.campaign, b.pc, nil, cohortNeeds{anywhere: true}, b.lock)
		if err != nil {
			return nil, err
		}
		if gust {
			// The wind only puts out what burns.
			objects = slices.DeleteFunc(objects, func(o CohortTarget) bool { return !o.Burning })
		}
		if len(objects) > 0 {
			f := SceneField{ID: fieldObjects, Label: map[bool]string{false: "Objects in the area", true: "Objects the sphere touches"}[sphere], Kind: SceneMany, Value: idStrings(ruling.Objects)}
			for _, o := range objects {
				f.Options = append(f.Options, SceneOption{ID: o.ID.String(), Label: o.Name})
			}
			form.Fields = append(form.Fields, f)
		}
	}
	// A wave that stands already is as long as it was.
	resizes := area.UpTo && !(live && srd521.HasTurns(spell.ID))
	if resizes {
		f := SceneField{ID: fieldSize, Label: sizeLabel(spell.ID), Kind: SceneNumber, Min: 1, Max: size, Value: []string{strconv.Itoa(size)}}
		if ruling.Size != nil {
			f.Value = []string{strconv.Itoa(*ruling.Size)}
		}
		form.Fields = append(form.Fields, f)
	}
	// The Darkness that Sunburst may dispel is measured from both centers.
	if spell.ID == srd521.DarknessSpell || spell.ID == srd521.SunburstSpell {
		f := SceneField{ID: fieldDistance, Label: "Distance from you to the center, in feet (leave blank if it doesn't matter)", Kind: SceneNumber, Max: spell.RangeFeet, Optional: true}
		if ruling.Distance != nil {
			f.Value = []string{strconv.Itoa(*ruling.Distance)}
		}
		form.Fields = append(form.Fields, f)
	}
	// Sunlight dispels a weak Darkness it overlaps.
	var sunlight *DaylightRuling
	if spell.ID == srd521.DarknessSpell && !live {
		if r, ok := liveDaylight(b.pc.Stats, b.pc.CurrentLocationID, b.now); ok {
			sunlight = &r
			form.Needed = form.Needed || r.DarknessOverlap == nil && max(slot, spell.Level) <= srd521.DaylightDispelsAtMost
			form.Fields = append(form.Fields, overlapField(r, "The Darkness overlaps your Daylight"))
		}
	}
	if spell.ID == srd521.WebSpell {
		f := SceneField{ID: fieldAnchor, Label: "What holds the webs", Kind: SceneOne, Options: []SceneOption{
			{ID: srd521.WebAnchored, Label: "Two solid masses, such as walls or trees"},
			{ID: srd521.WebSurface, Label: "A floor, wall or ceiling they lie across"},
			{ID: srd521.WebUnanchored, Label: "Nothing: they collapse at the start of your next turn"},
		}}
		if ruling.Anchor != "" {
			f.Value = []string{ruling.Anchor}
		}
		form.Fields = append(form.Fields, f)
	}
	if spell.ID == srd521.WindWallSpell {
		others := slices.DeleteFunc(slices.Clone(creatures), func(o SceneOption) bool { return o.ID == b.pc.ID.String() })
		form.Fields = append(form.Fields, SceneField{ID: fieldBehind, Label: "Creatures on the far side of the wall from you", Kind: SceneMany, Options: others, Value: idStrings(WindWalled(b.pc.Stats, b.pc.CurrentLocationID))})
	}
	if spell.ID == srd521.WallOfFireSpell {
		form.Needed = form.Needed || ruling.Near == nil
		form.Fields = append(form.Fields, SceneField{ID: fieldNear, Label: "Creatures within 10 feet of the hot side, outside the wall", Kind: SceneMany, Options: creatures, Value: idStrings(ruling.Near)})
	}
	if spell.ID == srd521.ConjureElementalSpell {
		b.spiritArea(form, live, creatures, ruling)
	}
	if pack {
		packArea(form, live, creatures, ruling)
	}
	if gravity {
		b.gravityArea(form, live, creatures, ruling)
	}
	if quake {
		b.quakeArea(form, live, creatures, ruling)
	}
	if gust && !live {
		gustFlames(form, ruling)
	}
	readStorm, err := b.stormArea(form, spell, known, creatures, ruling)
	if err != nil {
		return nil, err
	}
	if sphere {
		b.sphereLight(form, creatures, ruling)
	}
	if spell.ID == srd521.ConjureCelestialSpell {
		form.Help += " The lights shine only on creatures that you can see, so leave out the others."
		form.Fields = append([]SceneField{b.lightsField(known, creatures, ruling)}, form.Fields...)
	}
	if spell.ID == srd521.CalmEmotionsSpell {
		form.Fields = append([]SceneField{b.calmField(known, creatures, ruling)}, form.Fields...)
	}
	if spell.ID == srd521.FreezingSphereSpell {
		form.Fields = append(form.Fields, waterFields(creatures, ruling)...)
	}
	if spell.ID == srd521.SleepSpell {
		f := SceneField{ID: fieldSleepless, Within: fieldInside, Label: "Creatures that never sleep, such as elves (they succeed automatically)", Kind: SceneMany, Value: idStrings(ruling.Sleepless)}
		for _, t := range known {
			if t.Kind != "creature" {
				continue
			}
			ok, err := attachDefense(b.ctx, b.db, b.campaign.ID, &t, b.lock)
			if err != nil {
				return nil, err
			}
			if ok && t.Defense.SleepUnstated && !t.Defense.ExhaustionImmune {
				f.Options = append(f.Options, SceneOption{ID: t.ID.String(), Label: t.Name})
			}
		}
		// A ruling that leaves the question open doesn't let the spell be cast.
		if len(f.Options) > 0 {
			form.Needed = form.Needed || ruling.Sleepless == nil
			form.Fields = append(form.Fields, f)
		}
	}
	if spell.ID == srd521.AlarmSpell {
		form.Fields = slices.DeleteFunc(form.Fields, func(f SceneField) bool { return f.ID == fieldInside })
	}
	keepOffered(form.Fields)

	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		inside, beside := v.ids(fieldInside), []uuid.UUID(nil)
		if spell.ID == srd521.ConjureElementalSpell {
			beside = v.ids(fieldNear)
		}
		distance, err := areaDistance(slices.Concat(inside, beside), feet, area.FromCaster, size, reach)
		if pack {
			distance, err = packDistance(inside, feet, v.one(fieldBeside) == yes, reach)
		}
		if err != nil {
			return nil, err
		}
		if v.one(fieldDistance) != "" {
			distance = v.number(fieldDistance)
			if err := reaches(creatures, inside, feet, distance, size); err != nil {
				return nil, err
			}
		}
		clear, hidden := true, false
		r := AreaRuling{Profile: areaProfile, Location: *b.pc.CurrentLocationID, Hidden: &hidden, ClearPath: &clear, Distance: &distance, Size: &size, Creatures: inside,
			Half: v.ids(fieldHalf), ThreeQuarters: v.ids(fieldThree), Objects: v.ids(fieldObjects), Anchor: v.one(fieldAnchor), Pose: ScenePose(b.pc.CurrentLocationID, b.enc)}
		if resizes {
			length := v.number(fieldSize)
			r.Size = &length
		} else if area.UpTo && ruling.Size != nil {
			r.Size = ruling.Size
		}
		// Cover matters only to a creature in the area.
		outside := func(id uuid.UUID) bool { return !slices.Contains(inside, id) }
		r.Half, r.ThreeQuarters = slices.DeleteFunc(r.Half, outside), slices.DeleteFunc(r.ThreeQuarters, outside)
		for _, id := range r.Half {
			if slices.Contains(r.ThreeQuarters, id) {
				return nil, fmt.Errorf("%s has one kind of cover, not two.", labelOf(creatures, id))
			}
		}
		if spell.ID == srd521.SleepSpell {
			r.Sleepless = v.ids(fieldSleepless)
		}
		if spell.ID == srd521.WindWallSpell {
			r.Grounded = &clear
		}
		if spell.ID == srd521.WallOfFireSpell || spell.ID == srd521.ConjureElementalSpell {
			r.Near = slices.DeleteFunc(v.ids(fieldNear), func(id uuid.UUID) bool { return slices.Contains(inside, id) })
		}
		if gravity {
			top := v.number(fieldTop)
			r.Near, r.Top = slices.DeleteFunc(v.ids(fieldNear), outside), &top
		}
		r.Beside, r.Steps = pack && v.one(fieldBeside) == yes, steps
		if quake {
			r.Quake = quakeAnswers(v, live, inside, ruling.Quake)
		}
		if err := readStorm(v, &r); err != nil {
			return nil, err
		}
		if sphere {
			// Whoever is within 5 feet of the sphere is in its Bright Light anyway.
			r.Bright, r.Dim = slices.DeleteFunc(v.ids(fieldBright), func(id uuid.UUID) bool { return slices.Contains(inside, id) }), slices.DeleteFunc(v.ids(fieldDim), func(id uuid.UUID) bool { return slices.Contains(inside, id) })
			for _, id := range r.Dim {
				if slices.Contains(r.Bright, id) {
					return nil, fmt.Errorf("%s is in the sphere's Bright Light or in its Dim Light, not in both.", labelOf(creatures, id))
				}
			}
		}
		if spell.ID == srd521.ConjureCelestialSpell {
			r.Healed = slices.DeleteFunc(v.ids(fieldHealed), outside)
		}
		if spell.ID == srd521.CalmEmotionsSpell {
			r.Calmed = append([]uuid.UUID{}, slices.DeleteFunc(v.ids(fieldCalmed), outside)...)
		}
		if spell.ID == srd521.FreezingSphereSpell && v.one(fieldWater) == yes {
			r.Water, r.Swimming = true, slices.DeleteFunc(v.ids(fieldSwimming), outside)
		}
		if v.one(fieldFlames) != "" {
			flames := v.number(fieldFlames)
			r.Flames = &flames
		}
		areas, err := withStored(b.pc.Stats, spellAreasKey, spell.ID, r)
		if err != nil {
			return nil, err
		}
		out := &SceneRuling{Facts: map[string]any{spellAreasKey: areas}, Text: "The GM ruled that " + areaNames(creatures, inside, "stand") + " in the area of " + spell.Label + "."}
		if sphere {
			out.Text = "The GM ruled that " + areaNames(creatures, inside, "stand") + " within 5 feet of the Flaming Sphere."
		}
		if spell.ID == srd521.AlarmSpell {
			out.Text = fmt.Sprintf("The GM ruled on the area Alarm wards, %d feet on a side.", *r.Size)
		}
		if spell.ID == srd521.ConjureElementalSpell {
			out.Text = spiritText(creatures, r)
		} else if pack {
			out.Text = packText(creatures, r)
		} else if gravity {
			out.Text += gravityText(func(id uuid.UUID) string { return labelOf(creatures, id) }, r)
		} else if quake {
			out.Text += quakeText(func(id uuid.UUID) string { return labelOf(creatures, id) }, r.Quake)
		} else if len(r.Near) > 0 {
			out.Text += " " + capitalized(areaNames(creatures, r.Near, "stand")) + " within 10 feet of its hot side."
		} else if r.Water {
			out.Text += waterText(creatures, r)
		} else if spell.ID == srd521.ConjureCelestialSpell && len(inside) > 0 {
			out.Text += " " + lightsText(r, slices.DeleteFunc(slices.Clone(known), func(t CohortTarget) bool { return outside(t.ID) }))
		}
		if spell.ID == srd521.CalmEmotionsSpell {
			out.Text += calmText(creatures, r)
		}
		out.Text += stormText(spell.ID, creatures, r.Storm)
		if sunlight != nil {
			overlap := v.one(fieldOverlap) == yes
			sunlight.DarknessOverlap = &overlap
			out.Facts[daylightRulingKey] = sunlight
		}
		if spell.ID == srd521.WindWallSpell {
			behind := v.ids(fieldBehind)
			out.Facts[windWallBarrierKey] = map[string]any{"profile": windWallBarrierProfile, "location_id": *b.pc.CurrentLocationID, "behind_ids": behind}
			out.Text += " " + capitalized(areaNames(creatures, behind, "stand")) + " on its far side."
		}
		stats, err := withFacts(b.pc.Stats, out.Facts)
		if err != nil {
			return nil, err
		}
		if _, ok := ReadAreaRuling(stats, b.pc.CurrentLocationID, spell, slot); !ok {
			return nil, errors.New(unresolvedArea)
		}
		return out, nil
	}
	return form, nil
}

// feet is how far a creature stands from the caster by what has been declared,
// or -1. The fight's own distance comes first.
func (b *sceneBuilder) feet(t CohortTarget) int {
	if t.Kind == "self" {
		if from := b.enc.CastsFrom(); from != uuid.Nil {
			return b.enc.HomeDistance(from)
		}
		return 0
	}
	if b.fighting() {
		for _, a := range b.enc.Actors {
			if a.ID == t.ID {
				return b.enc.DistanceTo(t.ID)
			}
		}
	}
	return t.Distance
}

// liveArea reports the caster's own lasting area of a spell: its concentration
// or ground the fight still holds.
func (b *sceneBuilder) liveArea(spell string) bool {
	// Each bolt or beam of a spell that repeats has an area of its own.
	if srd521.IsRepeatSpell(spell) {
		return false
	}
	if c := b.build.Casting; c != nil && c.Concentration != nil && c.SpellCohort != nil && c.SpellCohort.Area != nil {
		live := c.Concentration
		if live.Spell == spell && live.StartedAt <= b.now && b.now < live.ExpiresAt && c.SpellCohort.Area.CastID == live.ID {
			return true
		}
	}
	if b.fighting() {
		for _, g := range b.enc.Ground {
			if g.Spell == spell && g.CasterID == b.pc.ID {
				return true
			}
		}
	}
	return false
}

// liveAreas are the caster's lasting areas whose membership the owner can change
// after the cast, with the slot each was cast with.
func (b *sceneBuilder) liveAreas() map[string]int {
	out := map[string]int{}
	if c := b.build.Casting; c != nil && c.Concentration != nil && b.liveArea(c.Concentration.Spell) {
		out[c.Concentration.Spell] = c.SpellCohort.Area.SlotLevel
	}
	if b.fighting() {
		for _, g := range b.enc.Ground {
			if g.CasterID == b.pc.ID {
				out[g.Spell] = g.Slot
			}
		}
	}
	return out
}

// liveSubjects are what the owner can describe at any time: who is here, whose
// remains lie here, and the caster's lasting effects after the cast, which are
// areas, sunlight, a guardian, a stone and a sanctuary.
func (b *sceneBuilder) liveSubjects() []SceneSubject {
	live := b.liveAreas()
	out := []SceneSubject{{Spell: SceneCompany}, {Spell: SceneBodies}}
	for _, spell := range slices.Sorted(maps.Keys(live)) {
		out = append(out, SceneSubject{Spell: spell, SlotLevel: live[spell]})
		if spell == srd521.WebSpell && b.fighting() {
			out = append(out, SceneSubject{Spell: spell, Choice: sceneFire})
		}
	}
	if b.shiningDaylight() != nil {
		out = append(out, SceneSubject{Spell: srd521.DaylightSpell, Choice: sceneLive})
	}
	if ReadGuardian(b.pc.Stats).Live(b.pc.CurrentLocationID.String(), b.now) {
		out = append(out, SceneSubject{Spell: srd521.GuardianOfFaithSpell, Choice: sceneLive})
	}
	if srd521.DecodeMelded(b.pc.Stats, b.now) != nil {
		out = append(out, SceneSubject{Spell: srd521.MeldStoneSpell})
	}
	if b.strayGlobe() != nil {
		out = append(out, SceneSubject{Spell: srd521.FreezingSphereSpell, Choice: sceneGlobe})
	}
	if b.enc.LiveSanctuary() != nil {
		out = append(out, SceneSubject{Spell: SceneSanctuary, Choice: sceneLive})
	}
	return out
}

// areaDistance is how far away an area that holds these creatures starts, or
// why no such area exists. Two creatures at different distances from the caster
// are at least that difference apart, so an area can be too small for both.
func areaDistance(inside []uuid.UUID, feet map[uuid.UUID]int, fromCaster bool, size, reach int) (int, error) {
	low, high := 0, reach
	if fromCaster {
		high = 0
	}
	for _, id := range inside {
		d, ok := feet[id]
		if !ok {
			continue
		}
		low, high = max(low, d-size), min(high, d+size)
	}
	if low > high {
		if fromCaster {
			return 0, fmt.Errorf("The area reaches %d feet from you, and one of those creatures is farther away.", size)
		}
		return 0, fmt.Errorf("By their distances from you, no area of that size within %d feet holds all of those creatures.", reach)
	}
	return (low + high) / 2, nil
}

// areaText describes an area for the owner.
func areaText(spell srd521.CohortSpell, area srd521.AreaSpell, size int) string {
	away := fmt.Sprintf(" within %d feet", spell.RangeFeet)
	if srd521.HasTurns(spell.ID) {
		away = " within 1 mile"
	}
	switch area.Shape {
	case "sphere", "cylinder":
		if spell.ID == srd521.ReverseGravitySpell {
			return fmt.Sprintf("a %d-foot-radius, %d-foot-high Cylinder around a point%s", size, srd521.ReverseGravityHeight, away)
		}
		return fmt.Sprintf("a %d-foot-radius %s around a point%s", size, capitalized(area.Shape), away)
	case "emanation":
		return fmt.Sprintf("a %d-foot Emanation around you", size)
	case "circle":
		return fmt.Sprintf("a %d-foot-radius circle of ground around a point%s", size, away)
	case "square":
		return fmt.Sprintf("a %d-foot square on the ground%s", size, away)
	case "wall":
		ring := map[string]string{srd521.WallOfFireSpell: ", or a ring up to 20 feet across,", srd521.BladeBarrierSpell: ", or a ring up to 60 feet across,", srd521.WallOfThornsSpell: ", or a circle 20 feet across,"}[spell.ID]
		return fmt.Sprintf("a wall up to %d feet long along the ground%s%s", size, ring, away)
	}
	switch {
	case spell.ID == srd521.FireStormSpell:
		return "up to ten 10-foot Cubes, each touching another," + away
	case spell.ID == srd521.GustOfWindSpell:
		return fmt.Sprintf("a Line from you, %d feet long and 10 feet wide", size)
	case area.FromCaster:
		return fmt.Sprintf("a %d-foot %s from you", size, capitalized(area.Shape))
	case area.UpTo:
		return fmt.Sprintf("a %s of up to %d feet%s", capitalized(area.Shape), size, away)
	}
	return fmt.Sprintf("a %d-foot %s%s", size, capitalized(area.Shape), away)
}

func sizeLabel(spell string) string {
	switch spell {
	case srd521.WindWallSpell, srd521.TsunamiSpell:
		return "Length of the wall in feet"
	case srd521.WallOfFireSpell, srd521.BladeBarrierSpell, srd521.WallOfThornsSpell:
		return "Length of the wall in feet, or the width of a ring"
	case srd521.FireStormSpell:
		return "Length of all the Cubes laid end to end, in feet"
	}
	return "Length of the Cube's side in feet"
}

func capitalized(s string) string {
	_, first := utf8.DecodeRuneInString(s)
	return strings.ToUpper(s[:first]) + s[first:]
}

func labelOf(options []SceneOption, id uuid.UUID) string {
	for _, o := range options {
		if o.ID == id.String() {
			return o.Label
		}
	}
	return "That creature"
}

// areaNames says who stands somewhere: "nobody stands", "Rat stands", "Rat and
// Bat stand".
func areaNames(options []SceneOption, ids []uuid.UUID, verb string) string {
	switch len(ids) {
	case 0:
		return "nobody " + verb + "s"
	case 1:
		return labelOf(options, ids[0]) + " " + verb + "s"
	}
	return labelsOf(options, ids) + " " + verb
}

func labelsOf(options []SceneOption, ids []uuid.UUID) string {
	names := make([]string, len(ids))
	for i, id := range ids {
		names[i] = labelOf(options, id)
	}
	return joinNames(names)
}

func idStrings(ids []uuid.UUID) []string {
	out := []string{}
	for _, id := range ids {
		out = append(out, id.String())
	}
	return out
}

// keepOffered drops current answers that are no longer among the choices, such
// as a creature that has fallen.
func keepOffered(fields []SceneField) {
	for i := range fields {
		f := &fields[i]
		if f.Kind == SceneMany || f.Kind == SceneOne {
			f.Value = slices.DeleteFunc(f.Value, func(v string) bool { return !f.offers(v) })
		}
	}
}

// withStored is the object stored under key with one entry replaced.
func withStored(stats []byte, key, entry string, value any) (map[string]json.RawMessage, error) {
	var stored map[string]json.RawMessage
	if err := json.Unmarshal(stats, &stored); err != nil {
		return nil, err
	}
	out := map[string]json.RawMessage{}
	if len(stored[key]) > 0 && json.Unmarshal(stored[key], &out) != nil || out == nil {
		out = map[string]json.RawMessage{}
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	out[entry] = raw
	return out, nil
}

// withFacts is the caster's stats with an answered form's facts written in.
func withFacts(stats []byte, facts map[string]any) ([]byte, error) {
	var stored map[string]json.RawMessage
	if err := json.Unmarshal(stats, &stored); err != nil {
		return nil, err
	}
	for key, value := range facts {
		raw, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		stored[key] = raw
	}
	return json.Marshal(stored)
}
