package srd521

import (
	_ "embed"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
)

// The Thief (SRD 5.2.1 PDF p. 64; adapted, see Attribution): the Rogue
// subclass chosen at Rogue level 3. It is played on the isolated Rogue class
// feature fixture (`features.subclass: "thief"`) and in the creation choice
// fixture. The Thief's Fast Hands, Second-Story Work, Supreme Sneak, Use Magic
// Device and Thief’s Reflexes are rules here: each function takes the
// sheet, the trusted facts the caller adjudicated and an injectable Dice, and
// never reads a hidden fact. No player can reach the fixture.
const (
	// Thief is the Rogue subclass.
	Thief = "thief"

	FeatureFastHands       = "fast-hands"
	FeatureSecondStoryWork = "second-story-work"
	FeatureSupremeSneak    = "supreme-sneak"
	FeatureUseMagicDevice  = "use-magic-device"
	FeatureThiefsReflexes  = "thiefs-reflexes"

	// The Rogue levels of the Thief's features.
	FastHandsLevel       = 3
	SecondStoryWorkLevel = 3
	SupremeSneakLevel    = 9
	UseMagicDeviceLevel  = 13
	ThiefsReflexesLevel  = 17

	// ThiefReflexesOffset is how far below its Initiative the second turn sits.
	ThiefReflexesOffset = 10
	// ObjectCheckDC is the Difficulty Class the trusted lock, trap and pocket
	// fixtures use; a fixture states its own DC and Edda reads it, never
	// guesses it.
	ObjectCheckDC = 15
)

//go:embed testdata/character-thief.json
var thiefCatalogueJSON []byte

var thiefFeatures = sync.OnceValues(func() ([]draconicFeature, error) {
	return catalogueClassLevelFeatures(thiefCatalogueJSON, "srd-5.2.1:character/feature/rogue/thief/")
})

var thiefRequirement = sync.OnceValues(func() (CharacterRequirement, error) {
	catalogue, err := DecodeCharacterCatalogue(strings.NewReader(string(thiefCatalogueJSON)))
	if err != nil {
		return CharacterRequirement{}, err
	}
	for _, r := range catalogue.Records {
		if r.ID == "srd-5.2.1:character/prerequisite/rogue/thief/identity-level" && r.Requirement != nil {
			return *r.Requirement, nil
		}
	}
	return CharacterRequirement{}, fmt.Errorf("the Thief identity predicate is missing")
})

// ThiefIdentity reports whether the standing is a Rogue who chose the Thief
// and has Rogue level 3 or more in that class alone. It runs the catalogue's
// predicate, so total character level and an unchosen subclass grant nothing.
func ThiefIdentity(standing ClassStanding, subclass string) (bool, error) {
	if standing.Class != "rogue" || subclass != Thief {
		return false, nil
	}
	req, err := thiefRequirement()
	if err != nil {
		return false, err
	}
	return ExecuteRequirement(&req, standing)
}

// ThiefGrants returns the Thief features the standing reaches (Rogue level 3,
// 9, 13 and 17), by running the catalogue's class-level predicates. A standing
// that is not a Rogue, or whose subclass is not the Thief, gets none.
func ThiefGrants(standing ClassStanding, subclass string) ([]SubclassFeature, error) {
	if standing.Class != "rogue" || subclass != Thief {
		return nil, nil
	}
	if met, err := ThiefIdentity(standing, subclass); err != nil || !met {
		return nil, err
	}
	features, err := thiefFeatures()
	if err != nil {
		return nil, err
	}
	var granted []SubclassFeature
	for _, f := range features {
		met := true
		for _, req := range f.requires {
			ok, err := ExecuteRequirement(&req, standing)
			if err != nil {
				return nil, err
			}
			met = met && ok
		}
		if met {
			granted = append(granted, SubclassFeature{ID: f.id, Name: f.name, Level: req0(f.requires)})
		}
	}
	return granted, nil
}

// thiefHas reports a Thief feature the sheet lists. The features have no
// activation of their own, so they are read from the sheet, not from
// Playable.
func thiefHas(sheet *CharacterSheet, id string) bool {
	return IsRogueFixture(sheet) && slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == id })
}

// ---- Second-Story Work (PDF p. 64) ----

// thiefSpeed is the Thief's walking Speed: the 30-foot Human fixture Speed. A
// creature at 0 Hit Points is Unconscious and its Speed is 0.
func thiefSpeed(hp int) *Value {
	speed := []Term{term("Walking Speed (Human fixture)", humanSpeedFeet, "species/human")}
	if hp == 0 {
		speed = append(speed, term("Unconscious: Speed is 0", -humanSpeedFeet, "rules-glossary/unconscious"))
	}
	value := derived(speed...)
	return &value
}

// ClimbSpeedFeet is the Climb Speed the sheet has. Second-Story Work makes it
// equal to the current Speed, so a Speed of 30 gives 30, a Speed of 0 gives 0
// and a later change to Speed moves it. A sheet without the feature has none.
func ClimbSpeedFeet(sheet *CharacterSheet) int {
	if !thiefHas(sheet, FeatureSecondStoryWork) || sheet.Speed == nil {
		return 0
	}
	return sheet.Speed.Value
}

// JumpDistance is a jump in feet: Long Jump covers the ability score, High
// Jump 3 + its modifier, both halved without a 10-foot running start (PDF pp.
// 183 and 185). ability is "strength", or "dexterity" when the Thief chooses
// Second-Story Work's substitution. The two are never added, and the jump
// still needs the movement, the run-up and the clear path the caller checks.
func JumpDistance(sheet *CharacterSheet, ability string, running bool) (long, high int, err error) {
	if sheet == nil || (ability != "strength" && ability != "dexterity") {
		return 0, 0, fmt.Errorf("jump with Strength, or Dexterity for a Thief")
	}
	if ability == "dexterity" && !thiefHas(sheet, FeatureSecondStoryWork) {
		return 0, 0, fmt.Errorf("Dexterity replaces Strength in jumping only with Second-Story Work")
	}
	a := sheet.Abilities[ability]
	long, high = a.Score, max(0, 3+a.Modifier.Value)
	if !running {
		long, high = long/2, high/2
	}
	return long, high, nil
}

// ---- Fast Hands (PDF p. 64) ----

// Object kinds Fast Hands and the ordinary object check act on.
const (
	ObjectLock   = "lock"
	ObjectTrap   = "trap"
	ObjectPocket = "pocket"
)

// ObjectFacts are the trusted facts of one object check. The caller states
// them from durable server state; nothing is inferred from a name or a
// catalogue.
type ObjectFacts struct {
	// Kind is one lock, mechanical trap or pocket.
	Kind string
	// DC is the fixture's Difficulty Class; 0 says it is unknown.
	DC int
	// Trusted says the fixture is a server-owned one in the actor's campaign.
	Trusted bool
	// Tools says the actor holds Thieves’ Tools.
	Tools bool
}

// ObjectCheckReason names why the object check can't be made, or "". A lock or
// a trap needs Thieves’ Tools; a pocket does not. An unknown or foreign
// fixture, or an unknown DC, makes it unavailable before any die is rolled.
func ObjectCheckReason(f ObjectFacts) string {
	switch {
	case f.Kind != ObjectLock && f.Kind != ObjectTrap && f.Kind != ObjectPocket:
		return "Only a lock, a mechanical trap or a pocket can be checked here."
	case !f.Trusted || f.DC < 1:
		return "That object's difficulty is not known."
	case f.Kind != ObjectPocket && !f.Tools:
		return "Picking a lock or disarming a trap needs Thieves’ Tools."
	}
	return ""
}

// thievesToolsProficient reports a Rogue, in its own fixture or as a
// multiclass fixture's class, which grants Thieves’ Tools proficiency.
func thievesToolsProficient(sheet *CharacterSheet) bool {
	return IsRogueFixture(sheet) || IsMulticlassFixture(sheet) && slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == FeatureSneakAttack })
}

// FastHandsReason names why Fast Hands can't be used now, or "": it needs the
// feature and an unspent Bonus Action.
func FastHandsReason(sheet *CharacterSheet, bonusAction bool) string {
	switch {
	case !thiefHas(sheet, FeatureFastHands):
		return "Fast Hands needs the isolated Thief of Rogue level 3 or higher."
	case !bonusAction:
		return "Your Bonus Action is already spent this turn."
	}
	return ""
}

// ResolveObjectCheck rolls the check for one object. An ordinary lock or trap
// check is a Dexterity check with Thieves’ Tools, adding the Proficiency Bonus
// when the Rogue has the proficiency. With fastHands it is the Thief's
// Dexterity (Sleight of Hand) check as a Bonus Action instead, which also
// takes Expertise and Reliable Talent; a pocket is always that check. It is
// not a spell: Knock and the like are not accepted here.
func ResolveObjectCheck(sheet *CharacterSheet, f ObjectFacts, fastHands bool, dice Dice) (*CheckResolution, error) {
	if reason := ObjectCheckReason(f); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	check := Check{Kind: AbilityCheck, Ability: "dexterity"}
	switch {
	case fastHands && !thiefHas(sheet, FeatureFastHands):
		return nil, fmt.Errorf("Fast Hands needs the isolated Thief of Rogue level 3 or higher")
	case fastHands || f.Kind == ObjectPocket:
		check.Skill = "sleight-of-hand"
	case thievesToolsProficient(sheet):
		check.Tool = ThievesToolsID
	}
	return ResolveCheck(sheet, check, Difficulty{Value: f.DC, PlayerKnown: true, OutcomeKnown: true}, dice)
}

// Item activations: the action that uses an item.
const (
	ActionUtilize = "utilize"
	ActionMagic   = "magic"
)

// itemActivations are the items Edda knows how to activate, with the action
// each needs. An item not listed is unsupported.
var itemActivations = map[string]string{SignalWhistleID: ActionUtilize, WandOfMagicDetectionID: ActionMagic}

// ItemActivation is the action that uses item, or "" for an item Edda does not
// activate.
func ItemActivation(item string) string { return itemActivations[item] }

// FastHandsObjectReason names why Fast Hands' Use an Object can't take item
// with action now, or "". It takes the Utilize action, or the Magic action to
// use a magic item that needs that action: only an item Edda activates, by the
// action it needs. It is not an arbitrary spell, and the item's own checks and
// costs still apply.
func FastHandsObjectReason(sheet *CharacterSheet, bonusAction bool, item, action string) string {
	if reason := FastHandsReason(sheet, bonusAction); reason != "" {
		return reason
	}
	want := ItemActivation(item)
	switch {
	case action != ActionUtilize && action != ActionMagic:
		return "Fast Hands uses an object with the Utilize or Magic action."
	case want == "":
		return "Edda does not activate that item."
	case want != action:
		return fmt.Sprintf("That item needs the %s action.", want)
	}
	return ""
}

// ---- Supreme Sneak (PDF p. 64) ----

// CunningStealth is the Stealth Attack Cunning Strike option (1d6).
const CunningStealth = "stealth-attack"

// StealthAttackKeepsHide says whether a Stealth Attack lets Hide's Invisible
// condition outlast the attack. It does only if the Rogue ends the turn behind
// Three-Quarters or Total Cover: Half Cover, no cover and an unknown fact do
// not. The Invisible condition must be Hide's own (a different source's is not
// kept by this feature). Hide still ends for its other reasons.
func StealthAttackKeepsHide(held Conditions, endOfTurnCover string) bool {
	return held.HasFromSource(ConditionInvisible, HideSource) && (endOfTurnCover == "three-quarters" || endOfTurnCover == "total")
}

// ---- Thief’s Reflexes (PDF p. 64) ----

// ReflexTurn is one turn in the first round: its Initiative and whether it is
// the extra turn.
type ReflexTurn struct {
	Initiative int  `json:"initiative"`
	Extra      bool `json:"extra"`
}

// ReflexTurns are the Thief's turns in a round of a combat. Only the first
// round of a combat has two: the normal Initiative and that minus 10, each a
// distinct turn with its own action economy. granted says the extra turn was
// already given in this combat, so a reload never gives a third.
func ReflexTurns(sheet *CharacterSheet, round, initiative int, granted bool) ([]ReflexTurn, error) {
	if round < 1 {
		return nil, fmt.Errorf("a round number is required")
	}
	turns := []ReflexTurn{{Initiative: initiative}}
	if thiefHas(sheet, FeatureThiefsReflexes) && round == 1 && !granted {
		turns = append(turns, ReflexTurn{Initiative: initiative - ThiefReflexesOffset, Extra: true})
	}
	return turns, nil
}

// TurnEntry is one creature's turn in the order.
type TurnEntry struct {
	ID         string
	Initiative int
	// Player marks a player character's turn, which wins a tie.
	Player bool
}

// OrderTurns sorts turns by Initiative, highest first. Equal totals put the
// player first, as the encounter declares, and otherwise keep their given
// order, so the result never depends on map or sort instability.
func OrderTurns(turns []TurnEntry) []TurnEntry {
	out := slices.Clone(turns)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Initiative != out[j].Initiative {
			return out[i].Initiative > out[j].Initiative
		}
		return out[i].Player && !out[j].Player
	})
	return out
}
