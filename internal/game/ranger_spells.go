package game

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// trapKey, in an NPC row, rules one trap the Ranger's Find Traps can sense. The
// model can write none of it.
const (
	trapKey     = "srd521_trap"
	trapProfile = "trap-v1"
	// TrapCreated is a danger someone made on purpose; TrapNatural is a natural
	// weakness, an unstable ceiling or a hidden sinkhole.
	TrapCreated = "created"
	TrapNatural = "natural"
)

func init() {
	for id, text := range map[string]string{
		srd521.CommuneNatureSpell:    "Choose three facts: settlements, portals, one eligible CR 10+ supernatural creature, one prevalent plant/mineral/Beast kind, or water bodies. Outdoors within 3 miles; natural underground within 300 feet; no facts in constructed areas. Casting takes 1 minute or 11 minutes as a Ritual. Only GM-ruled facts are revealed on confirmation.",
		srd521.LongstriderSpell:      "Creatures you touch (one for each slot level) gain +10 feet of Speed for 1 hour, without concentration. Casts of this spell don't combine. Fixture restriction: yourself and your own characters.",
		srd521.BarkskinSpell:         "A Bonus Action: a willing creature you touch has an Armor Class of 17 if its Armor Class is lower, for 1 hour, without concentration. It never lowers a higher Armor Class and adds 17 to nothing. Fixture restriction: yourself and your own characters.",
		srd521.DarkvisionSpell:       "A willing creature you touch has Darkvision out to 150 feet for 8 hours, replacing any shorter range. Fixture restriction: yourself and your own characters.",
		srd521.EnhanceAbilitySpell:   "Creatures you touch (one more for each slot level above 2) have Advantage on ability checks using the chosen ability for 1 hour of concentration. Not Constitution; saving throws and attack rolls are unchanged. One ability applies to every target of a cast. Fixture restriction: yourself and your own characters.",
		srd521.FindTrapsSpell:        "Sense whether a trap is present within 120 feet in line of sight, and the general nature of its danger. It never shows where the trap is, and a natural weakness in the floor, a ceiling or a sinkhole is not a trap.",
		srd521.GoodberrySpell:        "Create ten individual berries you carry. Each lasts 24 hours uneaten; handing one over does not restart that time. Eat an individual verified unexpired berry with your Bonus Action; a supported same-owner transfer preserves its expiry.",
		srd521.StoneskinSpell:        "A willing creature you touch has Resistance to Bludgeoning, Piercing and Slashing damage, magical sources included, for up to 1 hour of concentration. Consumes diamond dust worth 100+ GP. Fixture restriction: yourself and your own characters.",
		srd521.AnimalFriendshipSpell: "A Beast you can see within 30 feet (one more for each slot level above 1) makes a Wisdom saving throw or is Charmed by you for 24 hours. Damage to it ends the spell on it; in the two-creature encounter that is any damage. Encounter only: the Charmed condition is tracked there, and ends with the encounter. A creature ruled not to be a Beast is offered like any other; the slot is spent and the receipt reads as a successful save.",
		srd521.HuntersMarkSpell:      "A Bonus Action: mark one creature you can see within 90 feet, for up to 1 hour of concentration (8 hours with a level 3 or 4 slot, 24 hours with level 5 or higher). Every attack roll of yours that hits it, a spell attack included, deals 1d6 more Force damage, with no once-per-turn limit. The Advantage to find it, moving the mark and a Necrotic or other variant are not played.",
		srd521.BefuddlementSpell:     "One known visible roster spellcaster within 150 feet makes an Intelligence saving throw: 10d12 Psychic damage, half on a success. Failure also blocks spellcasting and the Magic action, including its played spells; ordinary attacks remain. Persistent restriction is tracked on this creature. The 30-day repeat save and restoration are not played yet.",
		srd521.MindSpikeSpell:        "A creature you can see within 120 feet makes a Wisdom saving throw, taking 3d8 Psychic damage, or half on a success; +1d8 for each slot level above 2; concentration up to 1 hour. It has no Verbal component. On a failure you also always know its location while you concentrate and it is on your plane; Edda has no creature that hides from you or turns Invisible against you, so that knowledge is stated, not played.",
		srd521.HexSpell:              "A Bonus Action: curse one creature you can see within 90 feet, for up to 1 hour of concentration (4 hours with a level 2 slot, 8 hours with level 3 or 4, 24 hours with level 5 or higher). Every attack roll of yours that hits it, a spell attack included, deals 1d6 more Necrotic damage, two dice on a Critical Hit, with no once-per-turn limit; a higher slot adds no dice. You also choose one ability, and the creature has Disadvantage on ability checks with it. When the cursed creature drops to 0 Hit Points, a Bonus Action on a later turn curses a new creature (no slot, the same ability and duration). Edda rolls no ability check for a creature, so the Disadvantage is shown, not rolled.",
		srd521.AlarmSpell:            "Ward a door, a window or a ruled area no larger than a 20-foot Cube within 30 feet for 8 hours, as a 1-minute casting or a Ritual. Whenever a creature touches or enters it, you are alerted: an audible handbell within 60 feet of the area for 10 seconds, or a mental ping that wakes you within 1 mile of it. The creatures the ruling names are designated not to set it off. Outside encounters only; the alert itself is not played.",
		srd521.EntangleSpell:         "A ruled 20-foot square within 90 feet becomes Difficult Terrain for up to 1 minute of concentration. Each creature in it when you cast, other than you, makes a Strength saving throw or is Restrained until the spell ends; a Restrained creature can use an action for a Strength (Athletics) check against your spell save DC to break free. Encounter only; a creature entering later is not restrained.",
		srd521.SilenceSpell:          "No sound in a ruled 20-foot-radius Sphere within 120 feet for up to 10 minutes of concentration. Anything ruled entirely inside has Immunity to Thunder damage, creatures there are Deafened, and no spell with a Verbal component can be cast there. It can be cast as a Ritual.",
		srd521.SpikeGrowthSpell:      "A ruled 20-foot-radius Sphere within 150 feet becomes Difficult Terrain for up to 10 minutes of concentration. A creature ruled inside takes 2d4 Piercing damage for every 5 feet it travels in an encounter. The Search needed to notice the camouflaged ground is not played.",
		srd521.PoisonSpraySpell:      "A ranged spell attack within 30 feet: 1d12 Poison damage, one more die at total levels 5, 11 and 17. A miss deals nothing and no saving throw is made. Disadvantage within 5 feet of a foe. A Ranger needs the Druidic Warrior style for this Druid cantrip.",
	} {
		cohortRules[id] = text
	}
}

// RangerEffectsOf reads a character's stored Ranger spell effects.
func rangerEffectsOf(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID) ([]srd521.RangerEffect, error) {
	var stats []byte
	if err := database.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, actor, campaign).Scan(&stats); err != nil {
		// A creature that is not a character, such as a recipient NPC, has none.
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return srd521.DecodeRangerEffects(stats)
}

// ApplyRangerSpellEffects lists the live Ranger spell effects a character has
// on its sheet at campaign second now: Longstrider, Darkvision and Barkskin from
// its stored effects, Stoneskin's Resistance from its caster's live
// concentration. A character whose stored effects can't be read shows none.
func ApplyRangerSpellEffects(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int, sheet *srd521.CharacterSheet) error {
	effects, err := rangerEffectsOf(ctx, database, campaign, actor)
	if err != nil {
		return err
	}
	srd521.ApplyRangerEffects(sheet, effects, actor.String(), now)
	stone, err := ReadCohortEffects(ctx, database, campaign, actor, srd521.StoneskinSpell, now)
	if err != nil {
		return err
	}
	if len(stone) > 0 {
		sheet.Resistances = append(sheet.Resistances, srd521.StoneskinResistances(stone[0].Concentration.ID)...)
	}
	protection, err := ProtectionResistances(ctx, database, campaign, actor, now)
	if err != nil {
		return err
	}
	sheet.Resistances = append(sheet.Resistances, protection...)
	inside, err := insidePassWithoutTrace(ctx, database, campaign, actor, now)
	if err != nil {
		return err
	}
	if inside {
		srd521.ApplyPassWithoutTrace(sheet)
	}
	if err := ApplyEnthrallEffect(ctx, database, campaign, actor, now, sheet); err != nil {
		return err
	}
	return applyBuffState(ctx, database, campaign, actor, now, sheet)
}

// insidePassWithoutTrace reports a character within a live Pass without Trace
// aura that names it: its own, or a caster's whose ruling places it within 30
// feet, in the same scene and not behind Total Cover. The caster's saved
// Concentration is the authority, and membership is read live, so leaving the
// Emanation or the end of the spell takes effect at once.
func insidePassWithoutTrace(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int) (bool, error) {
	effects, err := ReadCohortEffects(ctx, database, campaign, actor, srd521.PassWithoutTrace, now)
	if err != nil {
		return false, err
	}
	for _, e := range effects {
		if e.CasterID == actor {
			return true, nil
		}
		var ruling []byte
		var at, casterAt *uuid.UUID
		if err := database.QueryRow(ctx, `SELECT t.stats->'`+spellTargetKey+`',t.current_location_id,c.current_location_id FROM player_characters t JOIN player_characters c ON c.id=$3 AND c.campaign_id=t.campaign_id WHERE t.id=$2 AND t.campaign_id=$1`, campaign, actor, e.CasterID).Scan(&ruling, &at, &casterAt); err != nil {
			return false, err
		}
		if at == nil || casterAt == nil || *at != *casterAt {
			continue
		}
		if f, ok := parseSpellTarget(ruling, e.CasterID, at, false); ok && (cohortNeeds{rangeFeet: srd521.PassWithoutTraceRadiusFeet}).allows(f) {
			return true, nil
		}
	}
	return false, nil
}

// EnhanceAbilityCastID names the live Enhance Ability that gives actor
// Advantage on an ability check using ability, or "". The caster's saved
// Concentration is the authority.
func EnhanceAbilityCastID(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, ability string, now int) (string, error) {
	if ability == "" {
		return "", nil
	}
	effects, err := ReadCohortEffects(ctx, database, campaign, actor, srd521.EnhanceAbilitySpell, now)
	if err != nil {
		return "", err
	}
	for _, e := range effects {
		if e.Concentration.Choice == ability {
			return e.Concentration.ID, nil
		}
	}
	return "", nil
}

// TrapFacts is one trusted ruling about a trap in the scene.
type TrapFacts struct {
	Profile  string      `json:"profile"`
	Actors   []uuid.UUID `json:"actor_ids"`
	Location uuid.UUID   `json:"location_id"`
	Distance *int        `json:"distance_feet"`
	Sight    *bool       `json:"line_of_sight"`
	Kind     string      `json:"kind"`
	// Danger is the general nature of the danger, never where it is.
	Danger string `json:"danger"`
}

// TrapFinding is one trap Find Traps senses. It names no place, and not the row
// that holds the ruling.
type TrapFinding struct {
	Danger string
}

// readTrapFindings reads the traps Find Traps can sense: within 120 feet of
// the caster, in its line of sight, created on purpose. A natural weakness is
// not a trap; an unreadable ruling is not read.
func readTrapFindings(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, rangeFeet int, lock bool) ([]TrapFinding, error) {
	out := []TrapFinding{}
	if pc.CurrentLocationID == nil {
		return out, nil
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE OF n"
	}
	rows, err := database.Query(ctx, `SELECT n.properties->'`+trapKey+`' FROM npcs n WHERE n.campaign_id=$1 AND n.location_id=$2 AND n.properties ? '`+trapKey+`' ORDER BY n.id`+locking, campaign.ID, *pc.CurrentLocationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var f TrapFacts
		if !exactFields(raw, "profile", "actor_ids", "location_id", "distance_feet", "line_of_sight", "kind", "danger") || json.Unmarshal(raw, &f) != nil {
			continue
		}
		if f.Profile != trapProfile || f.Location != *pc.CurrentLocationID || !slices.Contains(f.Actors, pc.ID) || f.Distance == nil || *f.Distance < 0 || *f.Distance > rangeFeet || f.Sight == nil || !*f.Sight || f.Kind != TrapCreated || f.Danger == "" {
			continue
		}
		out = append(out, TrapFinding{Danger: f.Danger})
	}
	return out, rows.Err()
}

// woodlandActive reports the caster's own live Conjure Woodland Beings, which
// gives it a Disengage with a Bonus Action while the spell lasts.
func woodlandActive(stats []byte, now int) bool {
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(stats, &envelope) != nil || envelope.Build.Casting == nil {
		return false
	}
	c := envelope.Build.Casting.Concentration
	return c != nil && c.Spell == srd521.ConjureWoodlandBeingsSpell && c.StartedAt <= now && now < c.ExpiresAt
}

// prepareRanger offers a Ranger spell's targets and names what blocks it. It
// handles only the spells srd521.IsRangerSpell owns.
func prepareRanger(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, slot, rangeFeet int, lock bool) (string, error) {
	spell := plan.Spell
	self := CohortTarget{ID: pc.ID, Kind: "self", Name: pc.Name, HP: pc.HP, MaxHP: pc.MaxHP, Raw: pc.Stats}
	// touching offers the caster and the owner's other characters in touch.
	touching := func(willing bool) error {
		found, err := readCohortCharacters(ctx, database, campaign, pc, cohortNeeds{rangeFeet: rangeFeet, willing: willing}, lock)
		if err != nil {
			return err
		}
		plan.Targets = []CohortTarget{self}
		for _, t := range found {
			if t.HP > 0 {
				plan.Targets = append(plan.Targets, t)
			}
		}
		return nil
	}
	switch spell.ID {
	case srd521.ConjureWoodlandBeingsSpell:
		plan.Targets = []CohortTarget{self}
		if _, ok := ReadAreaRuling(pc.Stats, pc.CurrentLocationID, spell, slot); !ok {
			return "Conjure Woodland Beings needs a ruled 10-foot Emanation around you.", nil
		}
	case srd521.EnsnaringStrikeSpell:
		var blocked string
		var err error
		plan.Targets, blocked, err = smiteTargets(ctx, database, campaign, pc, spell, lock)
		return blocked, err
	case srd521.ShillelaghSpell:
		// A Club or Quarterstaff the caster holds: equipped, and its own.
		weapons, err := readCohortItems(ctx, database, campaign, pc, `item_type='weapon' AND equipped`, nil, lock)
		if err != nil {
			return "", err
		}
		for _, held := range weapons {
			if weapon, ok := srd521.HandWeapon(held.Raw); ok && srd521.ShillelaghWeapon(weapon.ID) {
				plan.Targets = append(plan.Targets, held)
			}
		}
		if len(plan.Targets) == 0 {
			return "Shillelagh needs a Club or Quarterstaff in your hand.", nil
		}
		return "", nil
	case srd521.LongstriderSpell:
		plan.MaxTargets = srd521.LongstriderTargets(slot)
		return "", touching(false)
	case srd521.EnhanceAbilitySpell:
		plan.MaxTargets = srd521.EnhanceAbilityTargets(slot)
		return "", touching(false)
	case srd521.BarkskinSpell, srd521.DarkvisionSpell:
		return "", touching(true)
	case srd521.StoneskinSpell:
		if err := touching(true); err != nil {
			return "", err
		}
		var err error
		if plan.Material, err = readCostlyItem(ctx, database, campaign.ID, pc.ID, srd521.RestorationDustID, srd521.StoneskinDustMinGP, lock); err == nil && plan.Material == nil {
			return "Stoneskin consumes diamond dust you own recorded at 100 GP or more.", nil
		}
		return "", err
	case srd521.HuntersMarkSpell, srd521.HexSpell:
		// One creature the caster can see within 90 feet.
		var err error
		plan.Targets, err = readCohortCreatures(ctx, database, campaign, pc, cohortNeeds{rangeFeet: rangeFeet, visible: true}, lock)
		return "", err
	case srd521.PassWithoutTrace:
		// The caster is always in its own aura; the creatures it chooses are its
		// owner's other characters within the 30-foot Emanation.
		found, err := readCohortCharacters(ctx, database, campaign, pc, cohortNeeds{rangeFeet: srd521.PassWithoutTraceRadiusFeet}, lock)
		if err != nil {
			return "", err
		}
		plan.Targets = []CohortTarget{self}
		for _, t := range found {
			if t.HP > 0 {
				plan.Targets = append(plan.Targets, t)
			}
		}
		return "", nil
	case srd521.CommuneNatureSpell:
		plan.Targets = []CohortTarget{self}
		answers, reason := readNatureAnswers(pc.Stats, pc.CurrentLocationID, plan.Choice)
		plan.Answers = answers
		return reason, nil
	case srd521.GoodberrySpell:
		plan.Targets = []CohortTarget{self}
	case srd521.FindTrapsSpell:
		plan.Targets = []CohortTarget{self}
		var err error
		plan.Traps, err = readTrapFindings(ctx, database, campaign, pc, rangeFeet, lock)
		return "", err
	}
	return "", nil
}
