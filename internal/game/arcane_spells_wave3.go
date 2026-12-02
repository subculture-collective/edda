package game

import (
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
		srd521.ThunderwaveSpell:      "Each creature in a 15-foot Cube from you makes a Constitution saving throw, taking 2d8 Thunder damage and being pushed 10 feet away from you on a failure, or half damage and no push on a success; +1d8 for each slot level above 1. Unsecured objects ruled entirely inside are pushed 10 feet, and the boom is heard 300 feet away. Edda has no coordinates, so a push is stated in the receipt, not played.",
		srd521.SunbeamSpell:          "A 5-foot-wide, 60-foot-long Line from you; concentration up to 1 minute. Each creature in it makes a Constitution saving throw, taking 6d8 Radiant damage and becoming Blinded until the start of your next turn on a failure, or half damage and no condition on a success. A higher slot adds no damage. Until the spell ends you shed sunlight, Bright Light 30 feet and Dim Light 30 feet beyond, and a Magic action creates a new line (the repeat option, no slot). Blinded is tracked in an encounter only.",
		srd521.VampiricTouchSpell:    "A melee spell attack against a creature within reach: 3d6 Necrotic damage, and you regain half the Necrotic damage actually dealt, rounded down; +1d6 for each slot level above 3. Concentration up to 1 minute; while it lasts a Magic action attacks again (the repeat option, no slot), at the same or another creature. A miss heals nothing.",
		srd521.FleshToStoneSpell:     "A creature you can see within 60 feet makes a Constitution saving throw; concentration up to 1 minute. On a failure it is Restrained while you concentrate; on a success its Speed is 0 until the start of your next turn. A Construct succeeds without rolling and its ruling must state that it is or isn't one. A Restrained creature saves again at the end of each of its turns: three successes end the spell on it, and three failures, not necessarily in a row, give it the Petrified condition. Held for the whole minute, Petrified lasts until an effect such as Greater Restoration ends it; otherwise it ends with your Concentration. Encounter only.",
		srd521.PrestidigitationSpell: "A Magic action, one option per cast: a harmless sensory effect, lighting or snuffing a candle, a torch or a small campfire, cleaning or soiling one object of up to 1 cubic foot, or a lasting Minor Sensation or Magic Mark (1 hour) or Minor Creation (until the end of your next turn). You keep at most three lasting effects across casts; a fourth is refused until one ends. Outside encounters only.",
		srd521.AugurySpell:           "Casting takes 1 minute or is a Ritual. You receive an omen of weal, woe, weal and woe, or indifference about a plan for the next 30 minutes; the GM's ruling chooses it. Each casting after the first since a Long Rest has a cumulative 25 percent chance of no answer. It needs divinatory tokens you own recorded at 25 GP or more, which the cast doesn't use up. Outside encounters only.",
		srd521.DivinationSpell:       "An Action or a Ritual: you ask one question about a goal, event or activity within the next 7 days, and the GM's ruling gives a truthful reply. Each casting after the first since a Long Rest has a cumulative 25 percent chance of no answer. Consumes incense you own recorded at 25 GP or more, even when it gives no answer. Outside encounters only.",
		srd521.ThaumaturgySpell:      "A Magic action, one option per cast: altered eyes, a booming voice (Advantage on Charisma (Intimidation) checks), fire play or harmless tremors for 1 minute, or an instant invisible hand on an unlocked door or window or a phantom sound. You keep at most three one-minute effects across casts; a fourth is refused until one ends. Outside encounters only.",
		srd521.CommuneSpell:          "Casting takes 1 minute or is a Ritual. You ask up to three yes-or-no questions of a deity or its servants, and the GM's ruling gives the answers: yes, no, or a short phrase when the answer is unclear. Each casting after the first since a Long Rest has a cumulative 25 percent chance of no answer. Outside encounters only.",
		srd521.ContinualFlameSpell:   "A flame springs from an object you carry or a carried object you touch, until dispelled: Bright Light in a 20-foot radius and Dim Light 20 feet beyond, no heat, no fuel, covered or hidden but never smothered or quenched. Consumes ruby dust you own recorded at 50 GP or more. Dispelling is not played. Outside encounters only.",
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
func prepareUtility(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, casting *srd521.CastingBuild, rangeFeet, now int, lock bool) (string, error) {
	spell, choice := plan.Spell, plan.Choice
	self := CohortTarget{ID: pc.ID, Kind: "self", Name: pc.Name, HP: pc.HP, MaxHP: pc.MaxHP, Raw: pc.Stats}
	plan.Targets = []CohortTarget{self}
	owned := func(id string, minGP int, label string) (string, error) {
		var err error
		if plan.Material, err = readCostlyItem(ctx, database, campaign.ID, pc.ID, id, minGP, lock); err == nil && plan.Material == nil {
			return fmt.Sprintf("%s needs %s you own recorded at %d GP or more.", spell.Label, label, minGP), nil
		}
		return "", err
	}
	switch spell.ID {
	case srd521.PrestidigitationSpell:
		return srd521.PrestidigitationRoom(casting.SpellCohort.Prestidigitation, choice, now), nil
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
