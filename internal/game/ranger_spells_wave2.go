package game

import (
	"context"
	"encoding/json"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// The trusted facts the second wave of Ranger spells reads, in the caster's own
// stats. The model can write neither.
const (
	// weatherKey rules the forecast Druidcraft's Weather Sensor shows.
	weatherKey     = "srd521_weather"
	weatherProfile = "weather-v1"
	// natureKey rules the Beasts and Plants Locate Animals or Plants can find.
	natureKey     = "srd521_locate_nature"
	natureProfile = "locate-nature-v1"
	// plantsKey rules what the plants of the caster's scene know of the past
	// day, for Speak with Plants.
	plantsKey     = "srd521_plant_facts"
	plantsProfile = "plant-facts-v1"
)

func init() {
	for id, text := range map[string]string{
		srd521.DruidcraftSpell:           "A Druid cantrip (Druidic Warrior). Choose one effect within 30 feet: a Tiny Weather Sensor that forecasts your location's next 24 hours for 1 round (it shows only a ruled forecast), a Bloom, a harmless Sensory Effect in a 5-foot Cube, or Fire Play to light or snuff out a candle, a torch or a campfire. It deals no damage and changes nothing else.",
		srd521.ElementalismSpell:         "A Druid cantrip (Druidic Warrior). Choose one effect within 30 feet: Beckon Air, Earth, Fire or Water in a 5-foot Cube or square (a breeze, a shroud of dust or one word in dirt, harmless embers and scented smoke, a cool mist or a cup of water), or Sculpt Element to crudely shape up to 1 cubic foot of dirt, sand, fire, smoke, mist or water for 1 hour. None of it deals damage or moves a held door.",
		srd521.ProduceFlameSpell:         "A Druid cantrip (Druidic Warrior). A Bonus Action: a flame in your hand sheds Bright Light 20 feet and Dim Light 20 feet more, with no heat or ignition, for 10 minutes; casting it again ends the earlier flame, and you can dismiss it with no action while not Incapacitated. While you hold it, a Magic action hurls it: a ranged spell attack within 60 feet for 1d8 Fire damage, one more die at total levels 5, 11 and 17. Hurling doesn't end the flame.",
		srd521.LocateAnimalsOrPlants:     "Name one kind of Beast or Plant: you learn the direction and distance to the closest one within 5 miles, if any is present. It can't name an individual. It reads only ruled facts, so a kind that isn't ruled finds nothing.",
		srd521.ProtectionFromEnergySpell: "A willing creature you touch has Resistance to one of Acid, Cold, Fire, Lightning or Thunder damage, chosen when you cast it, for up to 1 hour of concentration. Edda’s limit: yourself and your own characters.",
		srd521.WaterBreathingSpell:       "Up to ten willing creatures you can see within 30 feet can breathe underwater for 24 hours and keep their normal respiration. Edda’s limit: yourself and your own characters. The sheet lists the effect; water is not simulated.",
		srd521.WaterWalkSpell:            "Up to ten willing creatures you can see within 30 feet can move across any liquid surface as if it were harmless solid ground for 1 hour. Lava's heat still hurts. Passing from the surface into the liquid and back takes a Bonus Action. Edda’s limit: yourself and your own characters. The sheet lists the effect; liquids are not simulated.",
		srd521.NondetectionSpell:         "A willing creature you touch can't be targeted by Divination magic or perceived through magical scrying sensors for 8 hours. It doesn't hide a creature from ordinary sight or other magic. Consumes diamond dust worth 25+ GP. Edda’s limit: a creature, yourself or your own characters; places and objects are not played.",
		srd521.SpeakWithPlantsSpell:      "For 10 minutes you can talk to plants in a 30-foot Emanation around you. They are limited in sentience: they follow simple commands, and tell what happened in the past day as the ruling states it. They can't move or uproot, and they know nothing else. A Plant creature talks with you as in a common language. While the spell lasts you can ask ruled plants within 30 feet to part, turning their Difficult Terrain ordinary, or to tangle ordinary ground into Difficult Terrain; they never uproot, and the ground returns when the spell ends.",
		srd521.AnimalMessengerSpell:      "A Tiny Beast you see within 30 feet makes a Charisma saving throw; one whose Challenge Rating isn't 0 succeeds. On a failure it carries your message of up to 25 words toward a destination you have visited, 25 miles a day or 50 if it flies, and mimics it to a creature matching your description. The spell lasts 24 hours, +48 for each slot level above 2; a Beast that doesn't arrive in time loses the message and returns.",
		srd521.MeldStoneSpell:            "Touch stone that fully contains your body and merge with it for up to 8 hours, undetectable by nonmagical senses. You can't see outside, hearing outside has Disadvantage, and you can cast spells only on yourself. Leaving where you entered takes 5 feet of movement and ends the spell. A stone you no longer fit expels you with 6d6 Force damage, and a destroyed or transmuted one with 50, leaving you Prone.",
		srd521.PlantGrowthSpell:          "Overgrowth (Action): the normal plants in a 100-foot-radius Sphere around a point within 150 feet grow thick, and each foot through them costs 4 feet of movement. Choose the ruled areas to overgrow; the others are excluded. Enrichment (8 hours): the ruled food plants within half a mile yield twice their normal harvest for 365 days, once a year. No plants grow where none are ruled.",
		srd521.WindWallSpell:             "A wall of strong wind rises from the ground at a ruled point within 120 feet: up to 50 feet long, 15 feet high and 1 foot thick, along one continuous path on the ground; concentration up to 1 minute. When it appears, each creature in its area makes a Strength saving throw, taking 4d8 Bludgeoning damage, or half on a success; +1d8 for each slot level above 3. It deals no damage afterwards. An ordinary arrow, bolt, bullet or thrown weapon that crosses it misses, to or from the creatures ruled on its far side; boulders and spells pass. No creature that can fly and is Small or smaller goes through it, nor one in gaseous form. It keeps fog, smoke and gases out, and loose light things fly upward: the storyteller tells what that does.",
	} {
		cohortRules[id] = text
	}
}

// readWeather reads the caster's ruled forecast for its scene, or "".
func readWeather(stats []byte, location *uuid.UUID) string {
	var stored map[string]json.RawMessage
	var ruling struct {
		Profile  string    `json:"profile"`
		Location uuid.UUID `json:"location_id"`
		Forecast string    `json:"forecast"`
	}
	if location == nil || json.Unmarshal(stats, &stored) != nil || !exactFields(stored[weatherKey], "profile", "location_id", "forecast") || json.Unmarshal(stored[weatherKey], &ruling) != nil {
		return ""
	}
	if _, ok := srd521.DruidcraftForecasts[ruling.Forecast]; !ok || ruling.Profile != weatherProfile || ruling.Location != *location {
		return ""
	}
	return ruling.Forecast
}

// readNatureFinds reads the caster's ruled Beasts and Plants for its scene. An
// unreadable ruling finds nothing.
func readNatureFinds(stats []byte, location *uuid.UUID) []srd521.NatureFind {
	var stored map[string]json.RawMessage
	var ruling struct {
		Profile  string              `json:"profile"`
		Location uuid.UUID           `json:"location_id"`
		Finds    []srd521.NatureFind `json:"finds"`
	}
	if location == nil || json.Unmarshal(stats, &stored) != nil || !exactFields(stored[natureKey], "profile", "location_id", "finds") || json.Unmarshal(stored[natureKey], &ruling) != nil {
		return nil
	}
	if ruling.Profile != natureProfile || ruling.Location != *location || len(ruling.Finds) > 64 {
		return nil
	}
	for _, f := range ruling.Finds {
		if !slices.Contains(srd521.LocateNatureKinds, f.Kind) || !slices.Contains(srd521.NatureDirections, f.Direction) || f.DistanceFeet < 0 {
			return nil
		}
	}
	return ruling.Finds
}

// readPlantFacts reads what the plants of the caster's scene know. An
// unreadable ruling tells nothing.
func readPlantFacts(stats []byte, location *uuid.UUID) []srd521.PlantEvent {
	var stored map[string]json.RawMessage
	var ruling struct {
		Profile  string              `json:"profile"`
		Location uuid.UUID           `json:"location_id"`
		Events   []srd521.PlantEvent `json:"events"`
	}
	if location == nil || json.Unmarshal(stats, &stored) != nil || !exactFields(stored[plantsKey], "profile", "location_id", "events") || json.Unmarshal(stored[plantsKey], &ruling) != nil {
		return nil
	}
	if ruling.Profile != plantsProfile || ruling.Location != *location || len(ruling.Events) > 32 {
		return nil
	}
	return srd521.PlantMemory(ruling.Events)
}

// markedCreatureDown reports that the creature the caster's Hunter's Mark names
// has dropped to 0 Hit Points. Anything unreadable is not down, so the answer
// discloses nothing about a creature that isn't.
func markedCreatureDown(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, id string, laterThan int) (bool, error) {
	marked, err := uuid.Parse(id)
	if err != nil {
		return false, nil
	}
	var down bool
	// laterThan is the campaign second the cast must come after the recorded
	// death: Hex moves on a later turn, never the one the creature dropped on.
	err = database.QueryRow(ctx, `SELECT COALESCE((SELECT (NOT alive OR COALESCE(hp,0)<=0) AND ($3=0 OR COALESCE((properties->'srd521_death'->>'died_at')::int,-1)<$3) FROM npcs WHERE id=$1 AND campaign_id=$2),(SELECT hp<=0 FROM player_characters WHERE id=$1 AND campaign_id=$2),false)`, marked, campaign, laterThan).Scan(&down)
	return down, err
}

// prepareWave2 offers the second wave's targets and names what blocks a cast.
// handled is false for a spell it doesn't own.
func prepareWave2(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, slot int, lock bool) (blocked string, handled bool, err error) {
	spell, choice := plan.Spell, plan.Choice
	self := CohortTarget{ID: pc.ID, Kind: "self", Name: pc.Name, HP: pc.HP, MaxHP: pc.MaxHP, Raw: pc.Stats}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil || envelope.Build.Casting == nil {
		return "", false, err
	}
	casting := envelope.Build.Casting
	now, err := ReadSpellClock(ctx, database, campaign.ID)
	if err != nil {
		return "", false, err
	}
	others := func(needs cohortNeeds) error {
		found, err := readCohortCharacters(ctx, database, campaign, pc, needs, lock)
		plan.Targets = []CohortTarget{self}
		for _, t := range found {
			if t.HP > 0 {
				plan.Targets = append(plan.Targets, t)
			}
		}
		return err
	}
	switch {
	case srd521.IsMarkSpell(spell.ID) && choice == srd521.CohortMove:
		// Only after the marked creature drops to 0 Hit Points, and with the same
		// reason whatever the cause, so it discloses nothing. A Hex also waits for
		// a later turn than the one the creature dropped on.
		blocked = spell.Label + " can move only after the marked creature has dropped to 0 Hit Points."
		later := 0
		if spell.ID == srd521.HexSpell {
			blocked = "Hex can move only on a later turn after the cursed creature has dropped to 0 Hit Points."
			later = now
		}
		c := casting.Concentration
		if c == nil || c.Spell != spell.ID || c.StartedAt > now || c.ExpiresAt <= now || len(c.RecipientIDs) != 1 {
			return blocked, true, nil
		}
		down, err := markedCreatureDown(ctx, database, campaign.ID, c.RecipientIDs[0], later)
		if err != nil || !down {
			return blocked, true, err
		}
		found, err := readCohortCreatures(ctx, database, campaign, pc, cohortNeeds{rangeFeet: srd521.CohortRange(spell, 0), visible: true}, lock)
		for _, t := range found {
			if t.ID.String() != c.RecipientIDs[0] {
				plan.Targets = append(plan.Targets, t)
			}
		}
		return "", true, err
	case spell.ID == srd521.DruidcraftSpell:
		plan.Targets = []CohortTarget{self}
		if choice == srd521.DruidcraftWeather {
			if plan.Weather = readWeather(pc.Stats, pc.CurrentLocationID); plan.Weather == "" {
				return "The Weather Sensor needs a ruled forecast for your location.", true, nil
			}
		}
	case srd521.CoverageEffectSpell(spell.ID):
		blocked, err = prepareCoverageEffect(ctx, database, campaign, pc, plan, slot, lock)
		return blocked, true, err
	case spell.ID == srd521.ElementalismSpell:
		plan.Targets = []CohortTarget{self}
	case spell.ID == srd521.ProduceFlameSpell:
		plan.Targets = []CohortTarget{self}
		conditions, err := srd521.DecodeConditions(pc.Stats)
		switch {
		case err != nil:
			return "Your conditions are unreadable.", true, nil
		case choice == srd521.CohortExtinguish:
			return srd521.FlameDismissal(casting.SpellCohort.Flame, pc.ID.String(), conditions.IsIncapacitated(), now), true, nil
		case choice == srd521.FlameAttack:
			plan.Targets = nil
			if !casting.SpellCohort.Flame.Live(now) {
				return "You hold no flame to hurl.", true, nil
			}
			if conditions.Has(srd521.ConditionBlinded) {
				return "", true, nil
			}
			found, err := readCohortCreatures(ctx, database, campaign, pc, cohortNeeds{rangeFeet: srd521.ProduceFlameRange, visible: true}, lock)
			if err != nil {
				return "", true, err
			}
			plan.Targets, err = withDefense(ctx, database, campaign.ID, found, lock)
			return "", true, err
		}
	case spell.ID == srd521.LocateAnimalsOrPlants:
		plan.Targets = []CohortTarget{self}
		if find, ok := srd521.ClosestNature(readNatureFinds(pc.Stats, pc.CurrentLocationID), srd521.LocateKind(choice)); ok {
			plan.Found = &find
		}
	case spell.ID == srd521.PlantGrowthSpell:
		plan.Plants = ReadPlantRuling(pc.Stats, pc.CurrentLocationID)
		if choice == srd521.PlantEnrichment {
			if len(plan.Plants.Crops) == 0 {
				return "Enrichment needs ruled food plants within half a mile of a point within 150 feet.", true, nil
			}
			plan.Targets = []CohortTarget{self}
			break
		}
		if len(plan.Plants.Areas) == 0 {
			return "Overgrowth needs ruled normal plants around a point within 150 feet.", true, nil
		}
		for _, area := range plan.Plants.Areas {
			plan.Targets = append(plan.Targets, CohortTarget{ID: area.ID, Kind: "plant-area", Name: area.Name})
		}
		plan.MaxTargets = len(plan.Targets)
	case spell.ID == srd521.SpeakWithPlantsSpell:
		plan.Targets = []CohortTarget{self}
		plan.PlantEvents = readPlantFacts(pc.Stats, pc.CurrentLocationID)
	case spell.ID == srd521.ProtectionFromEnergySpell:
		return "", true, others(cohortNeeds{rangeFeet: spell.RangeFeet, willing: true})
	case spell.ID == srd521.WaterBreathingSpell || spell.ID == srd521.WaterWalkSpell:
		return "", true, others(cohortNeeds{rangeFeet: spell.RangeFeet, visible: true, willing: true})
	case spell.ID == srd521.NondetectionSpell:
		if err := others(cohortNeeds{rangeFeet: spell.RangeFeet, willing: true}); err != nil {
			return "", true, err
		}
		if plan.Material, err = plan.costly(ctx, database, campaign.ID, pc.ID, srd521.RestorationDustID, srd521.NondetectionDustMinGP, lock); err == nil && plan.Material == nil {
			return "Nondetection consumes diamond dust you own recorded at 25 GP or more.", true, nil
		}
		return "", true, err
	default:
		return "", false, nil
	}
	return "", true, nil
}

// ProtectionResistances is the Resistance a character has from the live
// Protection from Energy that governs it: casts of one spell don't combine, so
// the latest applies. The caster's saved Concentration is the authority.
func ProtectionResistances(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int) ([]srd521.ResistanceSource, error) {
	effects, err := ReadCohortEffects(ctx, database, campaign, actor, srd521.ProtectionFromEnergySpell, now)
	if err != nil || len(effects) == 0 {
		return nil, err
	}
	return srd521.ProtectionResistances(effects[0].Concentration.ID, effects[0].Concentration.Choice), nil
}
