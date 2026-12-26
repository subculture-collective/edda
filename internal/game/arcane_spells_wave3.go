package game

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// The trusted facts the third wave's utility spells read, in the caster's own
// stats. The model can write neither: the GM rules the omen and the answer, and
// a cast reveals them only when it is confirmed.
const (
	omenKey            = "srd521_omen"
	omenProfile        = "omen-v1"
	divinationKey      = "srd521_divination"
	divinationProfile  = "divination-v1"
	communeKey         = "srd521_commune"
	communeProfile     = "commune-v1"
	continualFlameItem = "srd521_continual_flame"
)

func init() {
	for id, text := range map[string]string{
		srd521.ThunderwaveSpell:        "Each creature in a 15-foot Cube from you makes a Constitution saving throw, taking 2d8 Thunder damage and being pushed 10 feet away from you on a failure, or half damage and no push on a success; +1d8 for each slot level above 1. Unsecured objects ruled entirely inside are pushed 10 feet, and the boom is heard 300 feet away. Edda has no coordinates, so a push is stated in the receipt, not played.",
		srd521.SunbeamSpell:            "A 5-foot-wide, 60-foot-long Line from you; concentration up to 1 minute. Each creature in it makes a Constitution saving throw, taking 6d8 Radiant damage and becoming Blinded until the start of your next turn on a failure, or half damage and no condition on a success. A higher slot adds no damage. Until the spell ends you shed sunlight, Bright Light 30 feet and Dim Light 30 feet beyond, and a Magic action creates a new line (the repeat option, no slot). Blinded is tracked in an encounter only.",
		srd521.VampiricTouchSpell:      "A melee spell attack against a creature within reach: 3d6 Necrotic damage, and you regain half the Necrotic damage actually dealt, rounded down; +1d6 for each slot level above 3. Concentration up to 1 minute; while it lasts a Magic action attacks again (the repeat option, no slot), at the same or another creature. A miss heals nothing.",
		srd521.FleshToStoneSpell:       "A creature you can see within 60 feet makes a Constitution saving throw; concentration up to 1 minute. On a failure it is Restrained while you concentrate; on a success its Speed is 0 until the start of your next turn. A Construct succeeds without rolling and its ruling must state that it is or isn't one. A Restrained creature saves again at the end of each of its turns: three successes end the spell on it, and three failures, not necessarily in a row, give it the Petrified condition. Held for the whole minute, Petrified lasts until an effect such as Greater Restoration ends it; otherwise it ends with your Concentration. Encounter only.",
		srd521.PrestidigitationSpell:   "A Magic action, one option per cast: a harmless sensory effect, lighting or snuffing a candle, a torch or a small campfire, cleaning or soiling one object of up to 1 cubic foot, or a lasting Minor Sensation or Magic Mark (1 hour) or Minor Creation (until the end of your next turn). You keep at most three lasting effects across casts; a fourth is refused until one ends. Outside encounters only.",
		srd521.AugurySpell:             "Casting takes 1 minute or is a Ritual. You receive an omen of weal, woe, weal and woe, or indifference about a plan for the next 30 minutes; the GM's ruling chooses it. Each casting after the first since a Long Rest has a cumulative 25 percent chance of no answer. It needs divinatory tokens you own recorded at 25 GP or more, which the cast doesn't use up. Outside encounters only.",
		srd521.DivinationSpell:         "An Action or a Ritual: you ask one question about a goal, event or activity within the next 7 days, and the GM's ruling gives a truthful reply. Each casting after the first since a Long Rest has a cumulative 25 percent chance of no answer. Consumes incense you own recorded at 25 GP or more, even when it gives no answer. Outside encounters only.",
		srd521.ThaumaturgySpell:        "A Magic action, one option per cast: altered eyes, a booming voice (Advantage on Charisma (Intimidation) checks), fire play or harmless tremors for 1 minute, or an instant invisible hand on an unlocked door or window or a phantom sound. You keep at most three one-minute effects across casts; a fourth is refused until one ends. Outside encounters only.",
		srd521.CreateFoodAndWaterSpell: "A Magic action: 45 pounds of bland but nourishing food of your choice and 30 gallons of clean water appear in an open space or container you can see within 30 feet, as the GM rules it. Uneaten food spoils after 24 hours, and nothing created is worth money. Edda tracks neither food nor water: the receipt states what appeared. Outside encounters only.",
		srd521.PurifyFoodAndDrinkSpell: "A Magic action or a Ritual: poison and rot leave the nonmagical food and drink the GM rules to be in a 5-foot-radius Sphere within 10 feet. Magical food and drink, such as a potion, is unaffected, and the Poisoned condition on a creature is not cured. Outside encounters only.",
		srd521.ClairvoyanceSpell:       "Confirm ten uninterrupted minutes and pay a slot while retaining the matching 100+ GP focus. A GM-validated familiar or obvious location within 1 mile receives one invisible, intangible, invulnerable, immobile sensor for your Concentration, up to 10 minutes. Your chosen sense relays only a current authorized observation; switch senses with a Bonus Action.",
		srd521.ScryingSpell:            "Ten uninterrupted minutes and a slot, retaining a 1,000+ GP focus. A privately GM-authorized known creature on your plane makes a Wisdom save, modified by your knowledge and actual physical connection. A success blocks your recast on that creature for 24 hours. With an authorized relative point at 10 feet or less, failure creates a moving invisible, intangible sensor; only current privately authorized observations are readable.",
		srd521.ProgrammedIllusionSpell: "Place an imperceptible scripted object, creature or phenomenon in a known cube up to 30 feet wide. Retain the 25-GP jade dust. An authenticated visual or audible trigger within 30 feet of the area activates up to five minutes of performance, followed by ten minutes of dormancy.",
		srd521.SeemingSpell:            "Choose known visible creatures within 30 feet. Each receives its selected visual body and gear appearance for eight hours; an unwilling creature can save with Charisma. No actual change to anatomy, weight or stats.",
		srd521.DisguiseSelfSpell:       "Self: visual appearance of your body and current carried gear for one hour, without changing actual anatomy, height, weight or statistics.",
		srd521.SilentImageSpell:        "A Magic action with V/S/M fleece, one clear-path point within 60 feet, a visual-only object, creature or phenomenon no larger than 15 feet in each dimension for ten minutes of concentration. The live illusion can move with a separate Magic action. No sound, smell, physical obstruction or damage.",
		srd521.MajorImageSpell:         "A Magic action, V/S/M fleece, one visible clear-path point within 120 feet; 20-foot cube maximum. Slot 3: Concentration up to 10 minutes. Slots 4–9: until dispelled, without Concentration. Depicts a harmless appearance, sound, smell and temperature, without physical effects or conditions.",
		srd521.MinorIllusionSpell:      "A Magic action with Somatic and Material components only, no slot. Create one GM-ruled continuous/discrete sound or static object image no larger than 5 feet in each dimension, at a point within 30 feet for up to one minute. A recast replaces the earlier illusion. An image has no sound, light, smell, physical obstruction or damage.",
		srd521.MagicMouthSpell:         "Spend one minute or eleven as a Ritual. Speak up to 25 words over at most ten minutes in a GM-attested declaration, choose the visual or audible triggering circumstance, and implant the message in your known visible object within 30 feet. Consume jade dust worth 10+ GP. A separately authorized visual or audible event within 30 feet of the object can trigger playback.",
		srd521.InstantSummonsSpell:     "Touch an object of yours, at most 10 pounds and 6 feet long, and a sapphire worth 1,000+ GP while you cast for one minute, or eleven as a Ritual. The object gets an Invisible mark, and the sapphire its name. Later you can speak the name and crush the sapphire as a Magic action: the object appears in your hand, however far away it is. If another creature holds or carries it, you learn who and where instead. You keep the sapphire until then, and each casting needs a different one.",
		srd521.GlibnessSpell:           "A Magic action, Verbal only, grants one hour of Glibness on yourself. After each own Charisma check, optionally replace the kept rolled number with 15, not the total. Edda doesn’t play magic that detects lies.",
		srd521.SpeakDeadSpell:          "A Magic action grants a corpse within 10 feet the semblance of life for ten minutes, not its soul. Ask up to five private GM-authorized questions in languages it knew in life; no new, post-death, or future knowledge. Mouth and death type required; targeting within ten days causes failure.",
		srd521.MisleadSpell:            "Become Invisible and create an intangible illusory double at your authorized occupied point; concentration up to 1 hour. Attacking, dealing damage or casting ends only Invisible. Direct the double with a Magic action. Movement and sensory observations require the double's actual authorized point.",
		srd521.IllusoryScriptSpell:     "Write on one actual suitable material in continuous touch over a minute or eleven as a Ritual, consuming 10+ GP ink. Your designated reader identities are fixed on casting. The original text or the chosen alternate known-language text appears to an authorized physical reader; otherwise an unintelligible script. Ten days or voluntary dismissal; outside encounters, actual Truesight with authorized measured clear reading reveals the original. Dispel Magic targeting the authorized specific effect erases both writings.",
		srd521.ContactOtherPlaneSpell:  "Spend one minute or eleven as a Ritual, then make a DC 15 Intelligence saving throw. On success, ask up to five GM-authorized questions within the next minute, no extra slot. On failure, take 6d6 Psychic damage and become Incapacitated until your completed Long Rest or Greater Restoration. Only the private receipt discloses an answer.",
		srd521.IdentifySpell:           "Touch something you carry, yourself or a willing creature for the whole casting: a minute, or 11 minutes as a Ritual. Of an object you learn its magic properties, whether it requires Attunement, how many charges it has left, which ongoing spells affect it and which spell made it. Of a creature you learn only which ongoing spells are affecting it. The pearl worth 100+ GP isn't used up. A creature under Nondetection or Mind Blank can't be chosen. Outside encounters only.",
		srd521.LegendLoreSpell:         "Name or describe one person, place or object from your GM-ruled choices. Ten uninterrupted minutes and one spell slot; consume incense worth 250+ GP, retain four separate ivory strips each worth 50+ GP. The GM alone gives accurate lore appropriate to your prior knowledge. Unfamous subjects give no lore.",
		srd521.CommuneSpell:            "Casting takes 1 minute or is a Ritual. You ask up to three yes-or-no questions of a deity or its servants, and the GM's ruling gives the answers: yes, no, or a short phrase when the answer is unclear. Each casting after the first since a Long Rest has a cumulative 25 percent chance of no answer. Outside encounters only.",
		srd521.ContinualFlameSpell:     "A flame springs from an object you carry or a carried object you touch, until dispelled: Bright Light in a 20-foot radius and Dim Light 20 feet beyond, no heat, no fuel, covered or hidden but never smothered or quenched. Consumes ruby dust you own recorded at 50 GP or more. Dispelling is not played. Outside encounters only.",
	} {
		cohortRules[id] = text
	}
}

type omenRuling struct {
	Profile  string    `json:"profile"`
	Location uuid.UUID `json:"location_id"`
	Omen     string    `json:"omen"`
}

type divinationRuling struct {
	Profile  string    `json:"profile"`
	Location uuid.UUID `json:"location_id"`
	Answer   string    `json:"answer"`
}

// readOmen reads the GM's ruled omen for the caster's scene, or "".
func readOmen(stats []byte, location *uuid.UUID) string {
	var stored map[string]json.RawMessage
	var r omenRuling
	if location == nil || json.Unmarshal(stats, &stored) != nil || !exactFields(stored[omenKey], "profile", "location_id", "omen") || json.Unmarshal(stored[omenKey], &r) != nil {
		return ""
	}
	if _, ok := srd521.AuguryOmens[r.Omen]; !ok || r.Profile != omenProfile || r.Location != *location {
		return ""
	}
	return r.Omen
}

// readDivinationAnswer reads the GM's ruled reply for the caster's scene, or "".
func readDivinationAnswer(stats []byte, location *uuid.UUID) string {
	var stored map[string]json.RawMessage
	var r divinationRuling
	if location == nil || json.Unmarshal(stats, &stored) != nil || !exactFields(stored[divinationKey], "profile", "location_id", "answer") || json.Unmarshal(stored[divinationKey], &r) != nil {
		return ""
	}
	if !srd521.DivinationAnswerValid(r.Answer) || r.Profile != divinationProfile || r.Location != *location {
		return ""
	}
	return r.Answer
}

// readPlacement reads the GM's ruled space for the caster's scene, or nil.
func readPlacement(stats []byte, location *uuid.UUID, maxFeet int) *srd521.PlacementRuling {
	var stored map[string]json.RawMessage
	var r srd521.PlacementRuling
	if location == nil || json.Unmarshal(stats, &stored) != nil || !exactFields(stored[srd521.PlacementKey], "profile", "location_id", "hidden", "distance_feet", "line_of_sight", "unoccupied") || json.Unmarshal(stored[srd521.PlacementKey], &r) != nil || !r.ValidPlacement(location.String(), maxFeet) {
		return nil
	}
	return &r
}

// readProvisions reads the GM's ruled Sphere for the caster's scene, or nil.
// Every field, including each entry's, must be known and present.
func readProvisions(stats []byte, location *uuid.UUID) *srd521.SphereProvisions {
	var stored map[string]json.RawMessage
	if location == nil || json.Unmarshal(stats, &stored) != nil {
		return nil
	}
	var r srd521.SphereProvisions
	d := json.NewDecoder(bytes.NewReader(stored[srd521.ProvisionsKey]))
	d.DisallowUnknownFields()
	if d.Decode(&r) != nil || !r.ValidProvisions(location.String()) {
		return nil
	}
	return &r
}

type communeRuling struct {
	Profile  string    `json:"profile"`
	Location uuid.UUID `json:"location_id"`
	Answers  []string  `json:"answers"`
}

// readCommuneAnswers reads the GM's ruled answers for the caster's scene, or
// nil. Only a ruling with exactly its fields and one to three plain answers
// counts.
func readCommuneAnswers(stats []byte, location *uuid.UUID) []string {
	var stored map[string]json.RawMessage
	var r communeRuling
	if location == nil || json.Unmarshal(stats, &stored) != nil || !exactFields(stored[communeKey], "profile", "location_id", "answers") || json.Unmarshal(stored[communeKey], &r) != nil {
		return nil
	}
	if r.Profile != communeProfile || r.Location != *location || !srd521.CommuneAnswers(r.Answers) {
		return nil
	}
	return r.Answers
}

// ContinualFlameOn reports an item that already holds a continual flame.
func ContinualFlameOn(properties []byte) bool {
	var stored map[string]json.RawMessage
	return json.Unmarshal(properties, &stored) == nil && len(stored[continualFlameItem]) > 0
}

// prepareUtility offers the targets and names what blocks a cast of the third
// wave's utility spells. They act on the caster or on an object it carries, and
// they read the GM's rulings and the caster's owned components.
func prepareUtility(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, casting *srd521.CastingBuild, rangeFeet, now, slot int, lock bool) (string, error) {
	spell, choice := plan.Spell, plan.Choice
	self := CohortTarget{ID: pc.ID, Kind: "self", Name: pc.Name, HP: pc.HP, MaxHP: pc.MaxHP, Raw: pc.Stats}
	plan.Targets = []CohortTarget{self}
	owned := func(id string, minGP int, label string) (string, error) {
		var err error
		if plan.Material, err = plan.costly(ctx, database, campaign.ID, pc.ID, id, minGP, lock); err == nil && plan.Material == nil {
			return fmt.Sprintf("%s needs %s you own recorded at %d GP or more.", spell.Label, label, minGP), nil
		}
		return "", err
	}
	switch spell.ID {
	case srd521.SeemingSpell:
		return prepareSeeming(ctx, database, campaign, pc, plan, rangeFeet, lock)
	case srd521.DisguiseSelfSpell:
		return prepareDisguiseSelf(ctx, database, campaign, pc, plan, lock)
	case srd521.SilentImageSpell, srd521.MajorImageSpell:
		return prepareMajorImage(ctx, database, campaign, pc, plan, slot)
	case srd521.MinorIllusionSpell:
		return prepareMinorIllusion(ctx, database, campaign, pc, plan, lock)
	case srd521.ProgrammedIllusionSpell:
		return prepareProgrammedIllusion(ctx, database, campaign, pc, plan, now, lock)
	case srd521.ClairvoyanceSpell:
		if srd521.ClairvoyanceFollowUp(choice) {
			return prepareClairvoyancePerception(ctx, database, campaign, pc, plan, casting, now, lock)
		}
		return prepareClairvoyance(ctx, database, campaign, pc, plan, now, lock)
	case srd521.TeleportCircleSpell:
		return prepareCircleTeleport(ctx, database, campaign, pc, plan, now, lock)
	case srd521.ScryingSpell:
		if choice == srd521.ScryingLocationChoice {
			return prepareScryingLocation(ctx, database, campaign, pc, plan, now, lock)
		}
		if choice == srd521.ScryingObserve {
			return prepareScryingObservation(ctx, database, campaign, pc, plan, now, lock)
		}
		return prepareScrying(ctx, database, campaign, pc, plan, now, lock)
	case srd521.MagicMouthSpell:
		return prepareMagicMouth(ctx, database, campaign, pc, plan, lock)
	case srd521.InstantSummonsSpell:
		return prepareInstantSummons(ctx, database, campaign, pc, plan, lock)
	case srd521.GlibnessSpell:
		return prepareGlibness(ctx, database, campaign, pc, plan, now)
	case srd521.SpeakDeadSpell:
		return prepareSpeakDead(ctx, database, campaign, pc, plan, now, lock)
	case srd521.MisleadSpell:
		return prepareMislead(ctx, database, campaign, pc, plan, now)
	case srd521.IllusoryScriptSpell:
		return prepareScript(ctx, database, campaign, pc, plan, now, lock)
	case srd521.ContactOtherPlaneSpell:
		return prepareContact(pc, plan, now)
	case srd521.IdentifySpell:
		return prepareIdentify(ctx, database, campaign, pc, plan, now, lock)
	case srd521.LegendLoreSpell:
		ruling := readLoreRuling(pc.Stats, pc.CurrentLocationID)
		if ruling == nil {
			return "Legend Lore needs a current GM ruling for your named subject.", nil
		}
		subject, ok := ruling.Select(choice)
		if !ok {
			return "Legend Lore needs a current GM ruling for your named subject.", nil
		}
		plan.Lore = subject
		if reason, err := owned(srd521.IncenseID, srd521.LegendLoreIncenseGP, "incense"); reason != "" || err != nil {
			return reason, err
		}
		if plan.Item != nil {
			return "", nil
		}
		strips, err := readIvoryStrips(ctx, database, campaign.ID, pc.ID, lock)
		if err != nil {
			return "", err
		}
		if len(strips) != srd521.IvoryStripCount {
			return "Legend Lore needs four ivory strips, each worth 50 GP or more.", nil
		}
		plan.IvoryStrips = strips
		return "", nil
	case srd521.PrestidigitationSpell:
		return srd521.PrestidigitationRoom(casting.SpellCohort.Prestidigitation, choice, now), nil
	case srd521.CreateFoodAndWaterSpell:
		if plan.Placement = readPlacement(pc.Stats, pc.CurrentLocationID, srd521.CreateFoodRangeFeet); plan.Placement == nil {
			return "Create Food and Water needs an open space or container you can see within 30 feet, ruled by the GM.", nil
		}
		return "", nil
	case srd521.PurifyFoodAndDrinkSpell:
		if plan.Provisions = readProvisions(pc.Stats, pc.CurrentLocationID); plan.Provisions == nil {
			return "Purify Food and Drink needs the food and drink in a 5-foot Sphere within 10 feet, ruled by the GM.", nil
		}
		return "", nil
	case srd521.ThaumaturgySpell:
		return srd521.ThaumaturgyRoom(casting.SpellCohort.Prestidigitation, choice, now), nil
	case srd521.CommuneSpell:
		if plan.Answers = readCommuneAnswers(pc.Stats, pc.CurrentLocationID); len(plan.Answers) == 0 {
			return "Commune needs answers the GM has ruled for your questions.", nil
		}
		return "", nil
	case srd521.AugurySpell:
		if plan.Omen = readOmen(pc.Stats, pc.CurrentLocationID); plan.Omen == "" {
			return "Augury needs an omen the GM has ruled for your plan.", nil
		}
		return owned(srd521.DivinatoryTokensID, srd521.DivinatoryTokensMinGP, "divinatory tokens")
	case srd521.DivinationSpell:
		if plan.Answer = readDivinationAnswer(pc.Stats, pc.CurrentLocationID); plan.Answer == "" {
			return "Divination needs a reply the GM has ruled for your question.", nil
		}
		return owned(srd521.IncenseID, srd521.IncenseMinGP, "incense")
	case srd521.ContinualFlameSpell:
		plan.Targets = nil
		holders, err := readCohortCharacters(ctx, database, campaign, pc, cohortNeeds{rangeFeet: rangeFeet, willing: true}, lock)
		if err != nil {
			return "", err
		}
		items, err := readCohortItems(ctx, database, campaign, pc, `NOT properties ? '`+continualFlameItem+`'`, holders, lock)
		if err != nil {
			return "", err
		}
		plan.Targets = items
		return owned(srd521.RubyDustID, srd521.RubyDustMinGP, "ruby dust")
	}
	return "", nil
}
