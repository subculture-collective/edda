package game

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Scene subjects that are not spells, and choices that are not a cast's.
const (
	// SceneTeleport is the space Misty Step, Blink Steps and Cloud's Jaunt go to.
	SceneTeleport = "teleport-space"
	// SceneSanctuary is the ground point of a Nature's Sanctuary.
	SceneSanctuary = "natures-sanctuary"
	// sceneMove moves a Nature's Sanctuary, and sceneLive describes the scene
	// around an effect that already lasts.
	sceneMove = "move"
	sceneLive = "live"
	// sceneFire is fire reaching the caster's live Web.
	sceneFire = "fire"
)

const (
	yes = "yes"
	no  = "no"
)

// unsettled answers a form whose facts still leave the spell unusable.
const unsettled = "Those answers don't settle it. Check each one and try again."

// SpentScene is the key of the answer one casting of a spell uses up, so that the
// next one asks again, or "".
func SpentScene(spell, choice string) string {
	switch spell {
	case srd521.AugurySpell:
		return omenKey
	case srd521.DivinationSpell:
		return divinationKey
	case srd521.CommuneSpell:
		return communeKey
	case srd521.DruidcraftSpell:
		if choice == srd521.DruidcraftWeather {
			return weatherKey
		}
	case srd521.MassCureWoundsSpell:
		return spellPointKey
	case srd521.ChainLightningSpell, srd521.ChromaticOrbSpell:
		return spellChainKey
	case srd521.CreateFoodAndWaterSpell:
		return srd521.PlacementKey
	case srd521.GeasSpell:
		return geasRulingKey
	case srd521.FindFamiliarSpell:
		if familiarAppears(choice) {
			return srd521.FamiliarSpaceKey
		}
	case srd521.FindSteedSpell:
		return srd521.SteedSceneKey
	case srd521.AnimateObjectsSpell:
		return objectsRulingKey
	case srd521.GiantInsectSpell:
		return insectSpaceKey
	case srd521.SummonDragonSpell:
		return dragonSpaceKey
	case srd521.AlterSelfSpell:
		if srd521.AlterSelfLooks(choice) {
			return srd521.AlterSelfAppearanceRulingKey
		}
	case srd521.DelayedBlastSpell:
		if choice == srd521.BeadTouch {
			return beadTouchKey
		}
	case srd521.HeatMetalSpell:
		if choice == srd521.HeatObject || choice == srd521.CohortRepeat {
			return heatRulingKey
		}
	case srd521.InstantSummonsSpell:
		return srd521.InstantSummonsRulingKey
	case srd521.SecretChestSpell:
		if choice != srd521.StoryRecall {
			return ChestRulingKey
		}
	}
	if choice == srd521.CohortBreak {
		return evilHoldKey
	}
	if spell == srd521.WishSpell && choice == srd521.WishImmunity {
		return wishImmunityKey
	}
	if spell == srd521.WishSpell && choice == srd521.WishLearning {
		return wishFeatKey
	}
	if spell == srd521.WishSpell && choice == srd521.WishRedo {
		return wishRedoKey
	}
	if srd521.MovesArea(choice) || choice == srd521.ThrowGlobe {
		return areaMoveKey
	}
	if spell == srd521.DisintegrateSpell && choice == srd521.DisintegrateObject || srd521.ResizesObject(choice) || spell == srd521.WishSpell && slices.Contains([]string{srd521.WishObject, srd521.WishRedoOther, srd521.WishReality}, choice) {
		return StoryRulingKey
	}
	if choice == srd521.FoesNotice {
		return noticeRulingKey
	}
	if told, ok := srd521.ToldSpell(spell, choice); ok {
		if srd521.StoryUse(choice) || !told.StoryAsks(srd521.CastChoice(choice)) {
			return ""
		}
		return StoryRulingKey
	}
	if srd521.HeldAsks(spell, choice) && !srd521.StoryUse(choice) {
		return heldRulingKey
	}
	if spell == srd521.TeleportCircleSpell && srd521.StoryUse(choice) {
		return TravelKey
	}
	if story, ok := srd521.StorySpellByID(spell); ok {
		if _, travels := story.Trip(storyChoice(choice), 0); travels {
			return TravelKey
		}
		switch {
		case spell == srd521.EtherealnessSpell && choice == srd521.StoryEnd:
			return returnKey
		case choice == srd521.StoryBlinkBack:
			return blinkKey
		case spell == srd521.DreamSpell && choice != srd521.StoryEnd:
			return dreamRulingKey
		case choice == srd521.StorySpring:
			return wardSpringKey
		case choice == srd521.StoryGround:
			return groundRulingKey
		case choice == srd521.StoryTerrain:
			return mirageRulingKey
		}
		if story.StoryAsks(choice) {
			return StoryRulingKey
		}
	}
	return ""
}

// settle finishes a form that writes one fact. open reports stats in which the
// question is still open.
func (b *sceneBuilder) settle(form *SceneForm, key, text string, open func(stats []byte) bool, value func(SceneAnswers) (any, error)) *SceneForm {
	form.Needed = open(b.pc.Stats)
	keepOffered(form.Fields)
	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		fact, err := value(v)
		if err != nil {
			return nil, err
		}
		out := &SceneRuling{Facts: map[string]any{key: fact}, Text: text}
		stats, err := withFacts(b.pc.Stats, out.Facts)
		if err != nil {
			return nil, err
		}
		if open(stats) {
			return nil, errors.New(unsettled)
		}
		return out, nil
	}
	return form
}

// fact is a stored ruling: its profile, the caster's location and the rest.
func (b *sceneBuilder) fact(profile string, rest map[string]any) map[string]any {
	rest["profile"], rest["location_id"] = profile, *b.pc.CurrentLocationID
	return rest
}

// creatures are the living creatures here, the caster first, with the distances
// that are known. One known to be farther away than feet is left out.
func (b *sceneBuilder) creatures(feet int) ([]CohortTarget, []SceneOption, map[uuid.UUID]int, error) {
	found, err := areaCreatures(b.ctx, b.db, b.campaign, b.pc, b.lock)
	if err != nil {
		return nil, nil, nil, err
	}
	known := []CohortTarget{}
	options, distances := []SceneOption{}, map[uuid.UUID]int{}
	for _, t := range found {
		o := SceneOption{ID: t.ID.String(), Label: t.Name}
		d := b.feet(t)
		if d > feet || b.apart(t.ID) {
			continue
		}
		if t.Kind == "self" {
			o.Label = t.Name + " (you)"
		} else if d >= 0 {
			o.Detail = fmt.Sprintf("%d feet from you", d)
		}
		if b.fighting() && b.enc.HeightOf(t.ID) > 0 {
			o.Detail = strings.TrimPrefix(o.Detail+", "+aloft(b.enc.HeightOf(t.ID)), ", ")
		}
		if d >= 0 {
			distances[t.ID] = d
		}
		known, options = append(known, t), append(options, o)
	}
	return known, options, distances, nil
}

func (b *sceneBuilder) spellForm(s SceneSubject, spell srd521.CohortSpell) (*SceneForm, error) {
	if striker, ok := srd521.StrikerOf(spell.ID); ok && s.Choice == srd521.CohortRepeat {
		return b.strikerForm(spell, striker)
	}
	switch {
	case s.Choice == srd521.CohortDisperse:
		return b.wind(), nil
	case spell.ID == srd521.WebSpell && s.Choice == sceneFire:
		return b.webFire()
	case s.Choice == srd521.BeadTouch:
		return b.beadTouch(spell, b.liveAreas()[spell.ID])
	case srd521.MovesArea(s.Choice):
		return b.areaMove(spell)
	case s.Choice == srd521.ThrowGlobe:
		return b.globeThrow(spell)
	case spell.ID == srd521.FreezingSphereSpell && s.Choice == sceneGlobe:
		return b.globeNear()
	case spell.ID == srd521.MassCureWoundsSpell:
		return b.healingPoint(spell)
	case spell.ID == srd521.ChainLightningSpell || spell.ID == srd521.ChromaticOrbSpell:
		return b.chain(spell)
	case spell.ID == srd521.AugurySpell:
		return b.omen(), nil
	case spell.ID == srd521.DivinationSpell:
		return b.divination(), nil
	case spell.ID == srd521.CommuneSpell:
		return b.commune(), nil
	case spell.ID == srd521.DruidcraftSpell && s.Choice == srd521.DruidcraftWeather:
		return b.forecast(), nil
	case spell.ID == srd521.CreateFoodAndWaterSpell:
		return b.placement(spell), nil
	case spell.ID == srd521.PurifyFoodAndDrinkSpell:
		return b.provisions(), nil
	case spell.ID == srd521.DaylightSpell:
		return b.daylight(s.Choice == sceneLive)
	case spell.ID == srd521.FindFamiliarSpell:
		return b.familiarSpace(s.Choice), nil
	case spell.ID == srd521.GuardianOfFaithSpell:
		return b.guardian(s.Choice)
	case spell.ID == srd521.FindSteedSpell:
		return b.steed(s.Choice)
	case spell.ID == srd521.AnimateObjectsSpell:
		return b.objects(), nil
	case spell.ID == srd521.GiantInsectSpell:
		return b.insectSpace(), nil
	case spell.ID == srd521.SummonDragonSpell:
		return b.dragonSpace(), nil
	case spell.ID == srd521.GeasSpell && s.Choice != srd521.GeasDisobeyed:
		return b.geas()
	case srd521.HeldAsks(spell.ID, s.Choice):
		return b.heldForm(s, spell)
	case s.Choice == srd521.HeatObject, spell.ID == srd521.HeatMetalSpell && s.Choice == srd521.CohortRepeat:
		return b.heatObject(s.Choice == srd521.CohortRepeat)
	case spell.ID == srd521.MeldStoneSpell:
		return b.stone(s.Choice), nil
	case spell.ID == srd521.AlterSelfSpell && srd521.AlterSelfLooks(s.Choice):
		return b.changedLook(), nil
	case spell.ID == srd521.LocateAnimalsOrPlants && s.Choice != "":
		return b.nature(srd521.LocateKind(s.Choice)), nil
	case spell.ID == srd521.SpeakWithPlantsSpell && s.Choice == "":
		return b.plantMemory(), nil
	case spell.ID == srd521.SpeakWithPlantsSpell:
		return b.plantAreas(s.Choice)
	case spell.ID == srd521.PlantGrowthSpell && s.Choice == srd521.PlantEnrichment:
		return b.crops(), nil
	case spell.ID == srd521.PlantGrowthSpell:
		return b.plantAreas("")
	}
	return nil, nil
}

// feetField is a distance of an unoccupied space the caster can see.
func feetField(id, label string, least, most, value int) SceneField {
	f := SceneField{ID: id, Label: label, Kind: SceneNumber, Min: least, Max: most}
	if value >= 0 {
		f.Value = []string{strconv.Itoa(value)}
	}
	return f
}

const teleportFeet = 30

// landingFrom starts the question how far the space is from a creature.
const landingFrom = "from:"

// anywhereFeet leaves no creature out for its distance.
const anywhereFeet = 1 << 20

// reaches refuses a creature that is too far from the caster, or too near it, to
// stand within size feet of a point feet away.
func reaches(options []SceneOption, ids []uuid.UUID, distances map[uuid.UUID]int, feet, size int) error {
	for _, id := range ids {
		if d, ok := distances[id]; ok && (d > feet+size || feet > d+size) {
			return fmt.Errorf("%s stands %d feet from you, so it can't be within %d feet of a point %d feet away.", labelOf(options, id), d, size, feet)
		}
	}
	return nil
}

// teleport asks where a teleport ends: how far away the free space is and, in a
// fight, how far everyone else is from it.
func (b *sceneBuilder) teleport() *SceneForm {
	return b.landing(teleportKey, teleportFeet, "Name an unoccupied space you can see within 30 feet. Distances are in steps of 5 feet.", "The GM ruled on a free space a teleport can reach.")
}

// landing is teleport's form for a destination kept under key, at most most feet
// away.
func (b *sceneBuilder) landing(key string, most int, help, text string) *SceneForm {
	now, ok := readLanding(b.pc.Stats, b.pc.CurrentLocationID, key, most)
	distance := -1
	if ok {
		distance = now.Distance
	}
	form := &SceneForm{Title: "Where the teleport ends", Help: help,
		Fields: []SceneField{feetField(fieldDistance, "Distance to the space, in feet", 5, most, distance)}}
	if b.fighting() {
		for _, a := range b.enc.Actors {
			if a.Player || a.HP <= 0 {
				continue
			}
			value := -1
			if ok {
				if d, stated := now.From[a.ID]; stated {
					value = d
				} else if focus := b.enc.FocusFoe(); now.Foe != nil && focus != nil && focus.ID == a.ID {
					value = *now.Foe
				}
			}
			f := feetField(landingFrom+a.ID.String(), "Distance from the space to "+a.Name+", in feet", 0, 1000, value)
			form.Fields = append(form.Fields, f)
		}
		if between := b.wallsBefore(key); len(between) > 0 {
			f := SceneField{ID: "crosses", Label: "Walls between you and that space", Kind: SceneMany, Optional: true, Options: between}
			if ok {
				f.Value = idStrings(now.Crosses)
			}
			form.Fields = append(form.Fields, f)
		}
	}
	open := func(stats []byte) bool {
		t, ok := readLanding(stats, b.pc.CurrentLocationID, key, most)
		return !ok || b.fighting() && t.FeetFrom(b.enc) == nil
	}
	return b.settle(form, key, text, open, func(v SceneAnswers) (any, error) { return b.landingFacts(v, nil) })
}

// landingFacts reads the answers of a landing form. In a fight, those beside the caster
// arrive with them.
func (b *sceneBuilder) landingFacts(v SceneAnswers, beside []uuid.UUID) (any, error) {
	feet := v.number(fieldDistance)
	hidden, seen, occupied := false, true, false
	f := teleportFacts{Profile: teleportProfile, Location: *b.pc.CurrentLocationID, Hidden: &hidden, Distance: &feet, Seen: &seen, Occupied: &occupied}
	if feet%5 != 0 {
		return nil, errors.New("Give the distance in steps of 5 feet.")
	}
	if !b.fighting() {
		return f, nil
	}
	f.Pose, f.Crosses, f.From = ScenePose(b.pc.CurrentLocationID, b.enc), v.ids("crosses"), map[uuid.UUID]int{}
	focus := b.enc.FocusFoe()
	for _, a := range b.enc.Actors {
		if a.Player || a.HP <= 0 {
			continue
		}
		d := touchFeet
		if !slices.Contains(beside, a.ID) {
			if feet == 0 || len(v[landingFrom+a.ID.String()]) == 0 {
				return nil, errors.New("Say how far away the spot is, and how far it is from everybody in the fight who stays.")
			}
			d = v.number(landingFrom + a.ID.String())
			if d%5 != 0 {
				return nil, errors.New("Give each distance in steps of 5 feet.")
			}
			if from := b.enc.DistanceTo(a.ID); from >= 0 && (d > from+feet || d < max(from-feet, feet-from)) {
				return nil, fmt.Errorf("%s stands %d feet from you, so it can't be %d feet from a space %d feet away.", a.Name, from, d, feet)
			}
		}
		f.From[a.ID] = d
		if focus != nil && focus.ID == a.ID {
			f.Foe = &d
		}
	}
	return f, nil
}

// healingPoint asks who is near the point Mass Cure Wounds heals around.
func (b *sceneBuilder) healingPoint(spell srd521.CohortSpell) (*SceneForm, error) {
	const reach, radius = 60, 30
	_, options, distances, err := b.creatures(reach + radius)
	if err != nil {
		return nil, err
	}
	form := &SceneForm{Title: "Who is near the point of " + spell.Label, Help: "The healing starts at a point you can see within 60 feet and reaches creatures within 30 feet of it. Edda keeps no map, so say who is near enough. You choose whom to heal among them.",
		Fields: []SceneField{{ID: fieldInside, Label: "Creatures within 30 feet of the point", Kind: SceneMany, Options: options, Value: idStrings(spellPoint(b.pc.Stats, b.pc.CurrentLocationID))}}}
	return b.settle(form, spellPointKey, "The GM ruled on who is near the point of "+spell.Label+".", func(stats []byte) bool {
		return len(spellPoint(stats, b.pc.CurrentLocationID)) == 0
	}, func(v SceneAnswers) (any, error) {
		inside := v.ids(fieldInside)
		if len(inside) == 0 {
			return nil, errors.New("Choose at least one creature near the point.")
		}
		distance, err := areaDistance(inside, distances, false, radius, reach)
		if err != nil {
			return nil, err
		}
		return b.fact(spellPointProfile, map[string]any{"hidden": false, "distance_feet": distance, "line_of_sight": true, "creature_ids": inside}), nil
	}), nil
}

// chain asks which creatures stand within 30 feet of each other. Two creatures
// at 10 and 15 feet from the caster surely do, and two at 5 and 60 surely don't.
func (b *sceneBuilder) chain(spell srd521.CohortSpell) (*SceneForm, error) {
	const leap = leapFeet
	leaps := 1
	if spell.ID == srd521.ChromaticOrbSpell {
		leaps = srd521.ChromaticLeaps(9)
	}
	known, options, distances, err := b.creatures(spell.RangeFeet + leaps*leap)
	if err != nil {
		return nil, err
	}
	known = slices.DeleteFunc(known, func(t CohortTarget) bool { return t.Kind != "creature" })
	links := ReadChainLinks(b.pc.Stats, b.pc.CurrentLocationID)
	f := SceneField{ID: "pairs", Label: "Pairs within 30 feet of each other", Kind: SceneMany}
	pairs, sure := map[string][2]uuid.UUID{}, [][2]uuid.UUID{}
	for i, x := range known {
		for _, y := range known[i+1:] {
			dx, xok := distances[x.ID]
			dy, yok := distances[y.ID]
			if xok && yok && (dx > dy+leap || dy > dx+leap) {
				continue
			}
			pair := [2]uuid.UUID{x.ID, y.ID}
			if xok && yok && dx+dy <= leap {
				sure = append(sure, pair)
				continue
			}
			id := x.ID.String() + "/" + y.ID.String()
			pairs[id] = pair
			f.Options = append(f.Options, SceneOption{ID: id, Label: labelOf(options, x.ID) + " and " + labelOf(options, y.ID)})
			if slices.Contains(links[x.ID], y.ID) {
				f.Value = append(f.Value, id)
			}
		}
	}
	if len(f.Options) == 0 {
		return nil, nil
	}
	form := &SceneForm{Title: "Who stands close enough for " + spell.Label + " to leap", Help: spell.Label + " leaps to a creature within 30 feet of another target. Without an answer it leaps only where their distances from you leave no doubt."}
	if len(sure) > 0 {
		form.Help += " By their distances from you, " + strconv.Itoa(len(sure)) + " more pair" + map[bool]string{true: "s stand", false: " stands"}[len(sure) > 1] + " that close already."
	}
	form.Fields = []SceneField{f}
	form = b.settle(form, spellChainKey, "The GM ruled on who stands close enough for "+spell.Label+" to leap.", func(stats []byte) bool {
		return len(ReadChainLinks(stats, b.pc.CurrentLocationID)) == 0
	}, func(v SceneAnswers) (any, error) {
		near := map[uuid.UUID][]uuid.UUID{}
		for _, t := range known {
			near[t.ID] = []uuid.UUID{}
		}
		for _, id := range v["pairs"] {
			sure = append(sure, pairs[id])
		}
		for _, p := range sure {
			near[p[0]], near[p[1]] = append(near[p[0]], p[1]), append(near[p[1]], p[0])
		}
		return b.fact(spellChainProfile, map[string]any{"links": near}), nil
	})
	form.Needed = false
	return form, nil
}

func optionsOf(labels map[string]string) []SceneOption {
	out := []SceneOption{}
	for _, id := range slices.Sorted(maps.Keys(labels)) {
		out = append(out, SceneOption{ID: id, Label: labels[id]})
	}
	return out
}

func (b *sceneBuilder) omen() *SceneForm {
	form := &SceneForm{Title: "What the omen says", Asks: "Your plan for the next 30 minutes", Help: "Augury gives an omen about a plan for the next 30 minutes. Answer as the powers would: they don't know what may change the outcome later.",
		Fields: []SceneField{{ID: "omen", Label: "Omen", Kind: SceneOne, Options: optionsOf(srd521.AuguryOmens)}}}
	return b.settle(form, omenKey, "The GM ruled on the omen Augury gives.", func(stats []byte) bool {
		return readOmen(stats, b.pc.CurrentLocationID) == ""
	}, func(v SceneAnswers) (any, error) {
		return omenRuling{Profile: omenProfile, Location: *b.pc.CurrentLocationID, Omen: v.one("omen")}, nil
	})
}

func (b *sceneBuilder) divination() *SceneForm {
	form := &SceneForm{Title: "The reply to Divination", Asks: "Your question", Help: "Divination asks one question about a goal, event or activity within 7 days. Give a truthful reply: a short phrase, a cryptic rhyme or an omen.",
		Fields: []SceneField{{ID: "answer", Label: "Reply", Kind: SceneText, Max: srd521.DivinationAnswerMax}}}
	return b.settle(form, divinationKey, "The GM gave the reply for Divination.", func(stats []byte) bool {
		return readDivinationAnswer(stats, b.pc.CurrentLocationID) == ""
	}, func(v SceneAnswers) (any, error) {
		return divinationRuling{Profile: divinationProfile, Location: *b.pc.CurrentLocationID, Answer: v.one("answer")}, nil
	})
}

func (b *sceneBuilder) commune() *SceneForm {
	form := &SceneForm{Title: "The answers to Commune", Asks: "Your questions, up to three", Help: "Commune asks up to three questions that yes or no can answer. Give each answer in order: yes, no, or a short phrase such as \"unclear\"."}
	for i := range srd521.CommuneMaxQuestions {
		form.Fields = append(form.Fields, SceneField{ID: fmt.Sprintf("answer_%d", i+1), Label: fmt.Sprintf("Answer %d", i+1), Kind: SceneText, Max: srd521.CommuneAnswerMax, Optional: i > 0})
	}
	return b.settle(form, communeKey, "The GM gave the answers for Commune.", func(stats []byte) bool {
		return readCommuneAnswers(stats, b.pc.CurrentLocationID) == nil
	}, func(v SceneAnswers) (any, error) {
		r := communeRuling{Profile: communeProfile, Location: *b.pc.CurrentLocationID}
		for _, f := range form.Fields {
			if a := v.one(f.ID); a != "" {
				r.Answers = append(r.Answers, a)
			}
		}
		return r, nil
	})
}

func (b *sceneBuilder) forecast() *SceneForm {
	f := SceneField{ID: "forecast", Label: "Weather here for the next 24 hours", Kind: SceneOne}
	for _, id := range slices.Sorted(maps.Keys(srd521.DruidcraftForecasts)) {
		f.Options = append(f.Options, SceneOption{ID: id, Label: capitalized(id)})
	}
	return b.settle(&SceneForm{Title: "The weather Druidcraft predicts", Help: "The Weather Sensor shows what the weather will be at your location.", Fields: []SceneField{f}}, weatherKey, "The GM ruled on the weather Druidcraft predicts.", func(stats []byte) bool {
		return readWeather(stats, b.pc.CurrentLocationID) == ""
	}, func(v SceneAnswers) (any, error) {
		return b.fact(weatherProfile, map[string]any{"forecast": v.one("forecast")}), nil
	})
}

func (b *sceneBuilder) placement(spell srd521.CohortSpell) *SceneForm {
	now, distance := readPlacement(b.pc.Stats, b.pc.CurrentLocationID, spell.RangeFeet), -1
	if now != nil {
		distance = *now.Distance
	}
	form := &SceneForm{Title: "Where the food and water appear", Help: "They appear on the ground in an unoccupied space or in containers you can see within 30 feet.",
		Fields: []SceneField{feetField(fieldDistance, "Distance to the space, in feet", 0, spell.RangeFeet, distance)}}
	return b.settle(form, srd521.PlacementKey, "The GM ruled on where the food and water appear.", func(stats []byte) bool {
		return readPlacement(stats, b.pc.CurrentLocationID, spell.RangeFeet) == nil
	}, func(v SceneAnswers) (any, error) {
		return b.fact(srd521.PlacementProfile, map[string]any{"hidden": false, "distance_feet": v.number(fieldDistance), "line_of_sight": true, "unoccupied": true}), nil
	})
}

func (b *sceneBuilder) provisions() *SceneForm {
	form := &SceneForm{Title: "What food and drink is in the Sphere", Help: "Purify Food and Drink cleans the nonmagical food and drink in a 5-foot-radius Sphere around a point within 10 feet. Count each portion that is poisoned or rotten."}
	held := []struct{ id, label, kind, taint string }{
		{"food_poison", "Poisoned food", "food", "poison"}, {"food_rot", "Rotten food", "food", "rot"},
		{"drink_poison", "Poisoned drink", "drink", "poison"}, {"drink_rot", "Spoiled drink", "drink", "rot"},
	}
	now := readProvisions(b.pc.Stats, b.pc.CurrentLocationID)
	for _, h := range held {
		f := SceneField{ID: h.id, Label: h.label + " (portions)", Kind: SceneNumber, Max: srd521.PurifyMaxEntries, Optional: true}
		if n := 0; now != nil {
			for _, e := range now.Entries {
				if e.Kind == h.kind && e.Taint == h.taint && !*e.Magical {
					n++
				}
			}
			f.Value = []string{strconv.Itoa(n)}
		}
		form.Fields = append(form.Fields, f)
	}
	return b.settle(form, srd521.ProvisionsKey, "The GM ruled on the food and drink Purify Food and Drink reaches.", func(stats []byte) bool {
		p := readProvisions(stats, b.pc.CurrentLocationID)
		return p == nil || !slices.ContainsFunc(p.Entries, func(e srd521.ProvisionEntry) bool { return e.Taint != "none" })
	}, func(v SceneAnswers) (any, error) {
		entries, magical := []srd521.ProvisionEntry{}, false
		for _, h := range held {
			for range v.number(h.id) {
				entries = append(entries, srd521.ProvisionEntry{Kind: h.kind, Taint: h.taint, Magical: &magical})
			}
		}
		if len(entries) < 1 || len(entries) > srd521.PurifyMaxEntries {
			return nil, fmt.Errorf("Count 1 to %d portions in all.", srd521.PurifyMaxEntries)
		}
		return b.fact(srd521.ProvisionsProfile, map[string]any{"hidden": false, "distance_feet": srd521.PurifyRangeFeet, "sphere_feet": srd521.PurifySphereFeet, "entries": entries}), nil
	})
}

// shiningDaylight is the caster's Daylight that still shines in this scene.
func (b *sceneBuilder) shiningDaylight() *srd521.DaylightEffect {
	if c := b.build.Casting; c != nil && c.SpellCohort != nil {
		if e := c.SpellCohort.Daylight; e.Live(b.now) && e.LocationID == b.pc.CurrentLocationID.String() {
			return e
		}
	}
	return nil
}

// daylight asks where the sunlight comes from and who stands in it. One that
// already shines keeps the object it comes from.
func (b *sceneBuilder) daylight(live bool) (*SceneForm, error) {
	const point, reach, lit = "point", srd521.DaylightFeet, srd521.DaylightFeet + srd521.DaylightDimFeet
	shining := b.shiningDaylight()
	if live && shining == nil {
		return nil, nil
	}
	_, options, distances, err := b.creatures(reach + lit)
	if err != nil {
		return nil, err
	}
	objects, err := readCohortObjects(b.ctx, b.db, b.campaign, b.pc, nil, cohortNeeds{anywhere: true}, b.lock)
	if err != nil {
		return nil, err
	}
	now, ruled := ReadDaylightRuling(b.pc.Stats, b.pc.CurrentLocationID)
	from := SceneField{ID: "origin", Player: true, Label: "What the light comes from", Kind: SceneOne, Options: []SceneOption{{ID: point, Label: "A point"}}, Value: []string{point}}
	if live && shining.ObjectID != "" {
		from.Options = nil
	}
	at := map[string]int{}
	for _, o := range objects {
		id := o.ID.String()
		if o.Distance < 0 || o.Distance > reach || !live && *o.Object.Attended || live && id != shining.ObjectID {
			continue
		}
		from.Options, at[id] = append(from.Options, SceneOption{ID: id, Label: o.Name, Detail: fmt.Sprintf("%d feet from you", o.Distance)}), o.Distance
		if live || now.Object != nil && *now.Object == o.ID {
			from.Value = []string{id}
		}
	}
	if len(from.Options) == 0 {
		return nil, nil
	}
	form := &SceneForm{Title: "Who is in the light of Daylight", Help: "Daylight shines from a point you can see, or from an object nobody wears or carries, within 60 feet. It sheds Bright Light for 60 feet and Dim Light for 60 feet more."}
	if live {
		form.Title = "Who is in the light of your Daylight now"
	}
	if len(from.Options) > 1 || len(at) > 0 {
		form.Fields = append(form.Fields, from)
	}
	if len(at) < len(from.Options) {
		distance := -1
		if ruled && now.Object == nil {
			distance = *now.Distance
		}
		f := feetField(fieldDistance, "Distance from you to the point, in feet", 0, reach, distance)
		f.Optional = len(at) > 0
		form.Fields = append(form.Fields, f)
	}
	if len(at) > 0 {
		form.Fields = append(form.Fields, SceneField{ID: "covered", Label: "Something opaque covers the object", Kind: SceneOne, Options: yesNo(), Value: []string{yesOr(now.covered())}})
	}
	form.Fields = append(form.Fields, SceneField{ID: "bright", Label: "Within 60 feet of it (Bright Light)", Kind: SceneMany, Options: options, Value: idStrings(now.Bright)},
		SceneField{ID: "dim", Label: "60 to 120 feet from it (Dim Light)", Kind: SceneMany, Options: options, Value: idStrings(now.Dim)})
	dark := false
	if b.build.Casting != nil {
		_, _, dark = ownDarkness(b.build.Casting, b.now)
	}
	if dark {
		form.Fields = append(form.Fields, overlapField(now, "The sunlight overlaps your Darkness"))
	}
	return b.settle(form, daylightRulingKey, "The GM ruled on who stands in the light of Daylight.", func(stats []byte) bool {
		r, ok := ReadDaylightRuling(stats, b.pc.CurrentLocationID)
		return !ok || dark && r.DarknessOverlap == nil
	}, func(v SceneAnswers) (any, error) {
		seen, hidden := true, false
		r := DaylightRuling{Profile: daylightProfile, Location: *b.pc.CurrentLocationID, Hidden: &hidden, ClearPath: &seen, Bright: v.ids("bright"), Dim: v.ids("dim")}
		feet := v.number(fieldDistance)
		if id, err := uuid.Parse(v.one("origin")); err == nil {
			covered := v.one("covered") == yes
			r.Object, r.Covered, feet = &id, &covered, at[id.String()]
		} else if v.one(fieldDistance) == "" {
			return nil, errors.New("Give the distance to the point.")
		}
		r.Distance = &feet
		for _, id := range r.Bright {
			if slices.Contains(r.Dim, id) {
				return nil, fmt.Errorf("%s stands in Bright Light or in Dim Light, not both.", labelOf(options, id))
			}
		}
		if err := reaches(options, r.Bright, distances, feet, reach); err != nil {
			return nil, err
		}
		for _, id := range r.Dim {
			if d, ok := distances[id]; ok && (d > feet+lit || feet > d+lit || d+feet < reach) {
				return nil, fmt.Errorf("%s stands %d feet from you, so it can't be 60 to 120 feet from a light %d feet away.", labelOf(options, id), d, feet)
			}
		}
		if dark {
			overlap := v.one(fieldOverlap) == yes
			r.DarknessOverlap = &overlap
		}
		return r, nil
	}), nil
}

const fieldOverlap = "overlap"

// overlapField asks whether the caster's own Daylight and Darkness meet.
func overlapField(now DaylightRuling, label string) SceneField {
	f := SceneField{ID: fieldOverlap, Label: label, Kind: SceneOne, Options: yesNo()}
	if now.DarknessOverlap != nil {
		f.Value = []string{yesOr(*now.DarknessOverlap)}
	}
	return f
}

func yesNo() []SceneOption {
	return []SceneOption{{ID: yes, Label: "Yes"}, {ID: no, Label: "No"}}
}

func yesOr(v bool) string {
	if v {
		return yes
	}
	return no
}

// space is a fact about an unoccupied space the caster can see.
func space(feet int) map[string]any {
	return map[string]any{"distance_feet": feet, "line_of_sight": true, "unoccupied": true}
}

// familiarAppears reports a use of Find Familiar that needs a free space.
func familiarAppears(choice string) bool {
	return !slices.Contains([]string{srd521.CohortFamiliarSenses, srd521.CohortFamiliarDismiss, srd521.CohortFamiliarDismissForever}, choice)
}

func (b *sceneBuilder) familiarSpace(choice string) *SceneForm {
	if !familiarAppears(choice) {
		return nil
	}
	reach := srd521.FamiliarRangeFeet
	if choice == srd521.CohortFamiliarReappear {
		reach = srd521.FamiliarRecallFeet
	}
	now, _ := ReadFamiliarSpace(b.pc.Stats, b.pc.CurrentLocationID)
	distance := -1
	if now != nil && now.CanAppear(reach) {
		distance = now.DistanceFeet
	}
	form := &SceneForm{Title: "Where your familiar appears", Help: fmt.Sprintf("It appears in an unoccupied space you can see within %d feet.", reach),
		Fields: []SceneField{feetField(fieldDistance, "Distance to the space, in feet", 0, reach, distance)}}
	return b.settle(form, srd521.FamiliarSpaceKey, "The GM ruled on where the familiar can appear.", func(stats []byte) bool {
		s, _ := ReadFamiliarSpace(stats, b.pc.CurrentLocationID)
		return s == nil || !s.CanAppear(reach)
	}, func(v SceneAnswers) (any, error) {
		return b.fact(srd521.FamiliarSpaceProfile, space(v.number(fieldDistance))), nil
	})
}

// guardian asks where the guardian stands and who comes near it, or for one that
// already stands only the second.
func (b *sceneBuilder) guardian(choice string) (*SceneForm, error) {
	scene, _ := ReadGuardianScene(b.pc.Stats, b.pc.CurrentLocationID)
	_, options, distances, err := b.creatures(anywhereFeet)
	if err != nil {
		return nil, err
	}
	near := SceneField{ID: "near", Label: "Creatures within 10 feet of the guardian", Kind: SceneMany, Options: options, Value: idStrings(scene.Within)}
	form := &SceneForm{Title: "Where the guardian stands", Help: "The guardian fills a Large unoccupied space you can see within 30 feet. An enemy that moves within 10 feet of it for the first time on a turn, or starts its turn there, takes damage."}
	if choice == sceneLive {
		form.Title, form.Fields = "Who is near your Guardian of Faith now", []SceneField{near}
	} else {
		distance := -1
		if scene.Space != nil {
			distance = scene.Space.DistanceFeet
		}
		form.Fields = []SceneField{feetField(fieldDistance, "Distance to the space, in feet", 0, srd521.GuardianRangeFeet, distance), near}
	}
	return b.settle(form, srd521.GuardianSceneKey, "The GM ruled on who is near the guardian.", func(stats []byte) bool {
		s, _ := ReadGuardianScene(stats, b.pc.CurrentLocationID)
		return s.Space == nil || !s.Space.CanAppear(srd521.GuardianRangeFeet)
	}, func(v SceneAnswers) (any, error) {
		feet := v.number(fieldDistance)
		if choice == sceneLive {
			// The caster may have moved, so its distance says nothing now.
			if feet = 0; scene.Space != nil {
				feet = scene.Space.DistanceFeet
			}
		} else if err := reaches(options, v.ids("near"), distances, feet, srd521.GuardianReachFeet); err != nil {
			return nil, err
		}
		return b.fact(srd521.GuardianSceneProfile, map[string]any{"space": space(feet), "within_10_feet_ids": v.ids("near")}), nil
	}), nil
}

// steed asks where a steed appears, or what its one Bonus Action can reach.
func (b *sceneBuilder) steed(choice string) (*SceneForm, error) {
	scene, _ := ReadSteedScene(b.pc.Stats, b.pc.CurrentLocationID)
	if choice != srd521.CohortSteedBonus {
		distance := -1
		if scene.Space != nil {
			distance = scene.Space.DistanceFeet
		}
		form := &SceneForm{Title: "Where your steed appears", Help: "It appears in a Large unoccupied space you can see within 30 feet.",
			Fields: []SceneField{feetField(fieldDistance, "Distance to the space, in feet", 0, srd521.SteedRangeFeet, distance)}}
		return b.settle(form, srd521.SteedSceneKey, "The GM ruled on where the steed can appear.", func(stats []byte) bool {
			s, _ := ReadSteedScene(stats, b.pc.CurrentLocationID)
			return s.Space == nil || !s.Space.CanAppear(srd521.SteedRangeFeet)
		}, func(v SceneAnswers) (any, error) {
			return b.fact(srd521.SteedSceneProfile, map[string]any{"space": space(v.number(fieldDistance))}), nil
		}), nil
	}
	steed, err := ReadSteed(b.ctx, b.db, b.campaign.ID, b.pc, b.lock)
	if err != nil || steed == nil || !steed.Present {
		return nil, nil
	}
	ability := steed.Summon.SteedBonusAction()
	if kind := steed.Summon.Type; kind != "fiend" && kind != "celestial" {
		form := &SceneForm{Title: "Where Fey Step takes your steed", Help: "The steed, with its rider if it has one, teleports to an unoccupied space within 60 feet of itself.", Fields: []SceneField{
			feetField("step_feet", "Distance from the steed to the space, in feet", 0, srd521.SteedBonusFeet, -1),
			feetField("caster_feet", "Distance from you to the space, in feet", 0, 1000, -1),
		}}
		return b.settle(form, srd521.SteedSceneKey, "The GM ruled on where Fey Step takes the steed.", func(stats []byte) bool {
			s, _ := ReadSteedScene(stats, b.pc.CurrentLocationID)
			return !s.Step.Legal()
		}, func(v SceneAnswers) (any, error) {
			return b.fact(srd521.SteedSceneProfile, map[string]any{"step": map[string]any{"distance_feet": v.number("step_feet"), "caster_feet": v.number("caster_feet"), "unoccupied": true}}), nil
		}), nil
	}
	known, options, _, err := b.creatures(anywhereFeet)
	if err != nil {
		return nil, err
	}
	options = slices.DeleteFunc(options, func(o SceneOption) bool {
		return o.ID == steed.Target.ID.String() || !slices.ContainsFunc(known, func(t CohortTarget) bool { return t.Kind == "creature" && t.ID.String() == o.ID })
	})
	f := SceneField{ID: "near", Label: fmt.Sprintf("Creatures within %d feet of the steed that it can see", ability.RangeFeet), Kind: SceneMany, Options: options}
	for _, c := range scene.Creatures {
		if scene.Sighted(c.ID, ability.RangeFeet) {
			f.Value = append(f.Value, c.ID)
		}
	}
	form := &SceneForm{Title: "Who your steed can reach with " + ability.Name, Help: "Edda keeps no map, so say which creatures are near enough to the steed.", Fields: []SceneField{f}}
	return b.settle(form, srd521.SteedSceneKey, "The GM ruled on who the steed can reach.", func(stats []byte) bool {
		s, raw := ReadSteedScene(stats, b.pc.CurrentLocationID)
		return raw == nil || s.Creatures == nil && s.Space != nil
	}, func(v SceneAnswers) (any, error) {
		creatures := []map[string]any{}
		for _, id := range v.ids("near") {
			creatures = append(creatures, map[string]any{"target_id": id, "distance_feet": ability.RangeFeet, "line_of_sight": true})
		}
		return b.fact(srd521.SteedSceneProfile, map[string]any{"creatures": creatures}), nil
	}), nil
}

func (b *sceneBuilder) geas() (*SceneForm, error) {
	found, err := readCohortCreatures(b.ctx, b.db, b.campaign, b.pc, cohortNeeds{rangeFeet: srd521.GeasRangeFeet, visible: true}, b.lock)
	if err != nil {
		return nil, err
	}
	target := SceneField{ID: "target", Player: true, Label: "Creature that hears the command", Kind: SceneOne}
	for _, t := range found {
		target.Options = append(target.Options, SceneOption{ID: t.ID.String(), Label: t.Name})
	}
	if len(target.Options) == 0 {
		return nil, nil
	}
	form := &SceneForm{Title: "The command Geas gives", Help: "Give a verbal command to a creature you can see within 60 feet. A creature that doesn't understand it is unaffected, and a command that would mean certain death ends the spell.", Fields: []SceneField{
		target,
		{ID: "command", Player: true, Label: "Command", Kind: SceneText, Max: srd521.GeasCommandLimit},
		{ID: "understands", Label: "The creature understands it", Kind: SceneOne, Options: yesNo()},
		{ID: "suicidal", Label: "Obeying would mean certain death", Kind: SceneOne, Options: yesNo()},
	}}
	return b.settle(form, geasRulingKey, "The GM ruled on the command Geas gives.", func(stats []byte) bool {
		_, ok := ReadGeasRuling(stats, b.pc.CurrentLocationID)
		return !ok
	}, func(v SceneAnswers) (any, error) {
		understands, suicidal := v.one("understands") == yes, v.one("suicidal") == yes
		return GeasRuling{Profile: geasProfile, Location: *b.pc.CurrentLocationID, Target: v.ids("target")[0], Command: v.one("command"), Understands: &understands, Suicidal: &suicidal}, nil
	}), nil
}

// stone asks about the stone the caster steps into, or what has happened to the
// stone that holds it.
func (b *sceneBuilder) stone(choice string) *SceneForm {
	melded, now := srd521.DecodeMelded(b.pc.Stats, b.now), ReadStoneRuling(b.pc.Stats, b.pc.CurrentLocationID)
	value := func(s StoneRuling) map[string]any {
		return b.fact(meldStoneProfile, map[string]any{"stone_id": s.ID, "name": s.Name, "distance_feet": s.Distance, "fits_body": s.Fits, "state": s.State, "exit": s.Exit})
	}
	if melded == nil {
		if choice != "" {
			return nil
		}
		f := SceneField{ID: "name", Label: "Stone you step into", Kind: SceneText, Max: 80}
		if now != nil {
			f.Value = []string{now.Name}
		}
		form := &SceneForm{Title: "The stone you meld with", Help: "Name a stone object or surface you can touch that is large enough to hold your whole body.", Fields: []SceneField{f}}
		return b.settle(form, meldStoneKey, "The GM ruled on a stone Meld into Stone can use.", func(stats []byte) bool {
			r := ReadStoneRuling(stats, b.pc.CurrentLocationID)
			return r == nil || r.Distance > 5 || !srd521.StoneAdmits(r.State, r.Fits)
		}, func(v SceneAnswers) (any, error) {
			return value(StoneRuling{ID: uuid.New(), Name: v.one("name"), Distance: 5, Fits: true, State: srd521.StoneIntact}), nil
		})
	}
	id, err := uuid.Parse(melded.StoneID)
	if err != nil {
		return nil
	}
	form := &SceneForm{Title: "What happened to the stone that holds you", Help: "Say so only when it changes. A stone you no longer fit in expels you for 6d6 Force damage, and a destroyed or transmuted one for 50.", Fields: []SceneField{
		{ID: "state", Label: melded.Name + " is now", Kind: SceneOne, Options: []SceneOption{
			{ID: srd521.StoneIntact, Label: "Whole, or damaged but still large enough"},
			{ID: srd521.StoneDamaged, Label: "Too small to hold you"},
			{ID: srd521.StoneDestroyed, Label: "Destroyed"},
			{ID: srd521.StoneTransmuted, Label: "Turned into another substance"},
		}, Value: []string{srd521.StoneIntact}},
		{ID: "exit", Label: "Unoccupied space where you would come out", Kind: SceneText, Max: 80},
	}}
	form = b.settle(form, meldStoneKey, "The GM ruled on the stone that holds the caster.", func(stats []byte) bool {
		return ReadStoneRuling(stats, b.pc.CurrentLocationID) == nil
	}, func(v SceneAnswers) (any, error) {
		return value(StoneRuling{ID: id, Name: melded.Name, Distance: 0, Fits: v.one("state") == srd521.StoneIntact, State: v.one("state"), Exit: v.one("exit")}), nil
	})
	form.Needed = false
	return form
}

// nature asks where the closest Beast or Plant of a kind is.
func (b *sceneBuilder) nature(kind string) *SceneForm {
	if !slices.Contains(srd521.LocateNatureKinds, kind) {
		return nil
	}
	finds := readNatureFinds(b.pc.Stats, b.pc.CurrentLocationID)
	of := func(f srd521.NatureFind) bool { return f.Kind == kind }
	direction := SceneField{ID: "direction", Label: "Direction", Kind: SceneOne, Optional: true}
	for _, d := range srd521.NatureDirections {
		direction.Options = append(direction.Options, SceneOption{ID: d, Label: capitalized(d)})
	}
	feet := feetField(fieldDistance, "Distance, in feet", 0, srd521.LocateNatureFeet, -1)
	feet.Optional = true
	if i := slices.IndexFunc(finds, of); i >= 0 && finds[i].DistanceFeet <= srd521.LocateNatureFeet {
		direction.Value, feet.Value = []string{finds[i].Direction}, []string{strconv.Itoa(finds[i].DistanceFeet)}
	}
	form := &SceneForm{Title: "The closest " + kind, Help: "The spell finds the closest " + kind + " within 5 miles (26,400 feet). Leave both blank if there is none.", Fields: []SceneField{direction, feet}}
	form = b.settle(form, natureKey, "The GM ruled on where the closest "+kind+" is.", func(stats []byte) bool {
		return !slices.ContainsFunc(readNatureFinds(stats, b.pc.CurrentLocationID), of)
	}, func(v SceneAnswers) (any, error) {
		if (v.one("direction") == "") != (v.one(fieldDistance) == "") {
			return nil, errors.New("Give both the direction and the distance, or neither.")
		}
		found := srd521.NatureFind{Kind: kind, Direction: v.one("direction"), DistanceFeet: v.number(fieldDistance)}
		if found.Direction == "" {
			// One beyond the spell's reach is one it doesn't find.
			found.Direction, found.DistanceFeet = srd521.NatureDirections[0], srd521.LocateNatureFeet+1
		}
		return b.fact(natureProfile, map[string]any{"finds": append(slices.DeleteFunc(slices.Clone(finds), of), found)}), nil
	})
	// Without an answer the spell finds none.
	form.Needed = false
	return form
}

const plantEntries = 3

// plantMemory asks what the plants here noticed in the past day.
func (b *sceneBuilder) plantMemory() *SceneForm {
	now := readPlantFacts(b.pc.Stats, b.pc.CurrentLocationID)
	form := &SceneForm{Title: "What the plants here noticed", Help: "Plants can tell what happened near them in the past 24 hours: creatures that passed, weather and the like."}
	for i := range plantEntries {
		event := SceneField{ID: fmt.Sprintf("event_%d", i+1), Label: fmt.Sprintf("Event %d", i+1), Kind: SceneText, Max: 200, Optional: i > 0}
		hours := SceneField{ID: fmt.Sprintf("hours_%d", i+1), Label: fmt.Sprintf("Hours since event %d", i+1), Kind: SceneNumber, Max: 24, Optional: i > 0}
		if i < len(now) {
			event.Value, hours.Value = []string{now[i].Event}, []string{strconv.Itoa(now[i].HoursAgo)}
		}
		form.Fields = append(form.Fields, event, hours)
	}
	form = b.settle(form, plantsKey, "The GM ruled on what the plants here noticed.", func(stats []byte) bool {
		return len(readPlantFacts(stats, b.pc.CurrentLocationID)) == 0
	}, func(v SceneAnswers) (any, error) {
		events := []srd521.PlantEvent{}
		for i := range plantEntries {
			if text := v.one(fmt.Sprintf("event_%d", i+1)); text != "" {
				events = append(events, srd521.PlantEvent{HoursAgo: v.number(fmt.Sprintf("hours_%d", i+1)), Event: text})
			}
		}
		return b.fact(plantsProfile, map[string]any{"events": events}), nil
	})
	// Plants that noticed nothing can still be spoken with.
	form.Needed = false
	return form
}

// plantFact is the stored ruling on plants with one part of it replaced.
func (b *sceneBuilder) plantFact(r PlantRuling) map[string]any {
	if r.Areas == nil {
		r.Areas = []PlantArea{}
	}
	if r.Crops == nil {
		r.Crops = []PlantCrop{}
	}
	return b.fact(plantGrowthProfile, map[string]any{"point_distance_feet": 0, "areas": r.Areas, "crops": r.Crops})
}

// plantAreas asks which separate patches of plants grow here and who stands in
// them: for Plant Growth, and for the plants a caster of Speak with Plants asks
// to part or tangle (choice).
func (b *sceneBuilder) plantAreas(choice string) (*SceneForm, error) {
	now := ReadPlantRuling(b.pc.Stats, b.pc.CurrentLocationID)
	_, options, _, err := b.creatures(srd521.PlantGrowthRangeFeet + 100)
	if err != nil {
		return nil, err
	}
	talk := choice != ""
	form := &SceneForm{Title: "The plants Plant Growth can thicken", Help: "Name each separate patch of normal plants within 100 feet of a point you choose within 150 feet. You choose which of them to overgrow."}
	if talk {
		form.Title, form.Help = "The plants near you", "Name each patch of plants within 30 feet of you, and whether it is Difficult Terrain already."
	}
	for i := range plantEntries {
		n := i + 1
		name := SceneField{ID: fmt.Sprintf("name_%d", n), Label: fmt.Sprintf("Patch %d", n), Kind: SceneText, Max: 80, Optional: i > 0}
		inside := SceneField{ID: fmt.Sprintf("inside_%d", n), Label: fmt.Sprintf("Creatures in patch %d", n), Kind: SceneMany, Options: options}
		hard := SceneField{ID: fmt.Sprintf("difficult_%d", n), Label: fmt.Sprintf("Patch %d is Difficult Terrain", n), Kind: SceneOne, Options: yesNo(), Value: []string{no}}
		if i < len(now.Areas) {
			a := now.Areas[i]
			name.Value, inside.Value, hard.Value = []string{a.Name}, idStrings(a.Occupants), []string{yesOr(a.Difficult)}
		}
		form.Fields = append(form.Fields, name, inside)
		if talk {
			form.Fields = append(form.Fields, hard)
		}
	}
	return b.settle(form, plantGrowthKey, "The GM ruled on the plants here.", func(stats []byte) bool {
		return len(ReadPlantRuling(stats, b.pc.CurrentLocationID).Areas) == 0
	}, func(v SceneAnswers) (any, error) {
		areas := []PlantArea{}
		for i := range plantEntries {
			n := i + 1
			name := v.one(fmt.Sprintf("name_%d", n))
			if name == "" {
				continue
			}
			// The same patch keeps its ID, so what magic did to it stays.
			a := PlantArea{ID: uuid.New()}
			if j := slices.IndexFunc(now.Areas, func(a PlantArea) bool { return a.Name == name }); j >= 0 {
				a = now.Areas[j]
			}
			a.Name, a.Occupants = name, v.ids(fmt.Sprintf("inside_%d", n))
			if talk {
				a.InEmanation, a.Difficult = true, v.one(fmt.Sprintf("difficult_%d", n)) == yes
			}
			if slices.ContainsFunc(areas, func(o PlantArea) bool { return o.Name == name }) {
				return nil, errors.New("Give each patch its own name.")
			}
			areas = append(areas, a)
		}
		return b.plantFact(PlantRuling{Areas: areas, Crops: now.Crops}), nil
	}), nil
}

// crops asks which food plants grow near enough to enrich.
func (b *sceneBuilder) crops() *SceneForm {
	now := ReadPlantRuling(b.pc.Stats, b.pc.CurrentLocationID)
	form := &SceneForm{Title: "The crops Enrichment feeds", Help: "Name the food plants within half a mile of a point you choose within 150 feet, and how many pounds each normally yields."}
	for i := range plantEntries {
		n := i + 1
		name := SceneField{ID: fmt.Sprintf("name_%d", n), Label: fmt.Sprintf("Crop %d", n), Kind: SceneText, Max: 80, Optional: i > 0}
		pounds := SceneField{ID: fmt.Sprintf("pounds_%d", n), Label: fmt.Sprintf("Normal harvest of crop %d, in pounds", n), Kind: SceneNumber, Min: 1, Max: 1_000_000, Optional: i > 0}
		if i < len(now.Crops) {
			name.Value, pounds.Value = []string{now.Crops[i].Name}, []string{strconv.Itoa(now.Crops[i].Pounds)}
		}
		form.Fields = append(form.Fields, name, pounds)
	}
	return b.settle(form, plantGrowthKey, "The GM ruled on the crops here.", func(stats []byte) bool {
		return len(ReadPlantRuling(stats, b.pc.CurrentLocationID).Crops) == 0
	}, func(v SceneAnswers) (any, error) {
		crops := []PlantCrop{}
		for i := range plantEntries {
			n := i + 1
			name, pounds := v.one(fmt.Sprintf("name_%d", n)), v.number(fmt.Sprintf("pounds_%d", n))
			if (name == "") != (pounds == 0) {
				return nil, errors.New("Give each crop its name and its harvest.")
			}
			if name == "" {
				continue
			}
			c := PlantCrop{ID: uuid.New(), Name: name, Pounds: pounds}
			if j := slices.IndexFunc(now.Crops, func(c PlantCrop) bool { return c.Name == name }); j >= 0 {
				c.ID = now.Crops[j].ID
			}
			crops = append(crops, c)
		}
		return b.plantFact(PlantRuling{Areas: now.Areas, Crops: crops}), nil
	})
}

// sanctuary asks where a Nature's Sanctuary stands and which of the Druid's side
// are in it.
func (b *sceneBuilder) sanctuary(choice string) *SceneForm {
	if !b.fighting() {
		return nil
	}
	live := b.enc.LiveSanctuary()
	if live == nil && choice != "" {
		return nil
	}
	now, ruled := ReadSanctuaryRuling(b.pc.Stats, b.pc.CurrentLocationID)
	f := SceneField{ID: fieldInside, Label: "You and your allies in the Cube", Kind: SceneMany, Value: idStrings(now.Occupants)}
	for _, a := range b.enc.Actors {
		if a.Player {
			f.Options = append(f.Options, SceneOption{ID: a.ID.String(), Label: a.Name + " (you)"})
		} else if a.Ally && a.HP > 0 {
			f.Options = append(f.Options, SceneOption{ID: a.ID.String(), Label: a.Name})
		}
	}
	form := &SceneForm{Title: "Where Nature's Sanctuary rises", Help: "It is a 15-foot Cube on the ground within 120 feet of you. You and your allies have Half Cover in it."}
	switch choice {
	case sceneLive:
		if live.CasterID != b.pc.ID {
			return nil
		}
		form.Title = "Who is in your Nature's Sanctuary now"
		form.Fields = []SceneField{f}
	case sceneMove:
		form.Title = "Where Nature's Sanctuary moves"
		form.Fields = []SceneField{feetField("move_feet", "How far the Cube moves, in feet", 5, srd521.NaturesSanctuaryMoveFeet, -1), feetField(fieldDistance, "Distance from you to its new place, in feet", 0, srd521.NaturesSanctuaryRangeFeet, -1), f}
	default:
		form.Fields = []SceneField{feetField(fieldDistance, "Distance from you to the Cube, in feet", 0, srd521.NaturesSanctuaryRangeFeet, -1), f}
	}
	form = b.settle(form, sanctuaryKey, "The GM ruled on Nature's Sanctuary.", func(stats []byte) bool {
		r, ok := ReadSanctuaryRuling(stats, b.pc.CurrentLocationID)
		return !ok || choice == sceneMove && r.PointID == live.PointID
	}, func(v SceneAnswers) (any, error) {
		point, distance, move := uuid.New(), v.number(fieldDistance), v.number("move_feet")
		if choice == sceneLive {
			point, distance, move = live.PointID, now.Distance, 0
		}
		return b.fact(sanctuaryProfile, map[string]any{"point_id": point, "point_distance_feet": distance, "move_feet": move, "on_ground": true, "occupants": v.ids(fieldInside)}), nil
	})
	if choice == sceneLive {
		form.Needed = !ruled || now.PointID != live.PointID
	}
	return form
}

// wind asks whether a strong wind reaches the caster's live fog.
func (b *sceneBuilder) wind() *SceneForm {
	if b.build.Casting == nil || b.build.Casting.Concentration == nil {
		return nil
	}
	cast := b.build.Casting.Concentration.ID
	what := "fog"
	if b.build.Casting.Concentration.Spell != srd521.FogCloudSpell {
		what = "cloud"
	}
	form := &SceneForm{Title: "The wind and your " + what, Help: "A strong wind, such as one from Gust of Wind, disperses the " + what + ".",
		Fields: []SceneField{{ID: "wind", Label: "A strong wind reaches the " + what, Kind: SceneOne, Options: yesNo()}}}
	return b.settle(form, windKey, "The GM ruled that a strong wind reaches the "+what+".", func(stats []byte) bool {
		return !WindReaches(stats, b.pc.CurrentLocationID, cast)
	}, func(v SceneAnswers) (any, error) {
		if v.one("wind") != yes {
			return nil, fmt.Errorf("Without a strong wind the %s stays, and there is nothing to record.", what)
		}
		return b.fact(windProfile, map[string]any{"cast_id": cast}), nil
	})
}

// webFire asks who stands in the 5-foot Cube of webs that fire reaches.
func (b *sceneBuilder) webFire() (*SceneForm, error) {
	if !b.fighting() || b.enc.Zone == nil || b.enc.Zone.Spell != srd521.WebSpell || b.enc.Zone.CasterID != b.pc.ID {
		return nil, nil
	}
	zone := b.enc.Zone
	f := SceneField{ID: fieldInside, Label: "Creatures in the burning Cube", Kind: SceneMany}
	for _, a := range b.enc.Actors {
		if a.HP > 0 && slices.Contains(zone.Members, a.ID) {
			f.Options = append(f.Options, SceneOption{ID: a.ID.String(), Label: a.Name})
		}
	}
	form := &SceneForm{Title: "Fire reaches your Web", Help: "Answer only when fire touches the webs. A 5-foot Cube burns away in 1 round, and a creature that starts its turn in the fire takes 2d4 Fire damage.", Fields: []SceneField{f}}
	form = b.settle(form, webFireKey, "The GM ruled that fire reaches the webs.", func(stats []byte) bool {
		_, ok := ReadWebFire(stats, b.pc.CurrentLocationID, zone.CastID)
		return !ok
	}, func(v SceneAnswers) (any, error) {
		return b.fact(webFireProfile, map[string]any{"cast_id": zone.CastID, "cube_id": uuid.NewString(), "creatures": v.ids(fieldInside)}), nil
	})
	form.Needed = false
	return form, nil
}
