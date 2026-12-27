package srd521

import (
	"fmt"
	"strings"
)

// The Monk features that spend Focus Points (SRD 5.2.1 PDF pp. 50-52; adapted,
// see Attribution) on a Monk: Flurry of Blows, Uncanny Metabolism,
// Stunning Strike, the Deflect Attacks redirect, Disciplined Survivor,
// Superior Defense and the Open Hand's Quivering Palm. Each is an explicit,
// previewed choice; the engine spends Focus only when the choice resolves.

const (
	FeatureFlurryOfBlows       = "flurry-of-blows"
	FeatureUncannyMetabolism   = "uncanny-metabolism"
	FeatureStunningStrike      = "stunning-strike"
	FeatureDisciplinedSurvivor = "disciplined-survivor"
	FeatureSuperiorDefense     = "superior-defense"
	FeatureQuiveringPalm       = "quivering-palm"

	flurrySource     = prefix + "monk/flurry-of-blows"
	metabolismSource = prefix + "monk/uncanny-metabolism"
	// StunningStrikeSource is the trusted source of the Stunned condition a
	// failed Stunning Strike save applies.
	StunningStrikeSource = prefix + "monk/stunning-strike"
	redirectSource       = prefix + "monk/deflect-attacks"
	survivorSource       = prefix + "monk/disciplined-survivor"
	superiorSource       = prefix + "monk/superior-defense"
	quiveringPalmSource  = subclassCatalogue + "feature/monk/warrior-of-the-open-hand/quivering-palm"

	// UncannyMetabolismEntry is the entry of a combat-start intent that also
	// uses Uncanny Metabolism with the Initiative roll.
	UncannyMetabolismEntry = "uncanny-metabolism"
	// RedirectEntry is the entry of a combat-deflect intent that also redirects
	// the hit if Deflect Attacks reduces it to 0.
	RedirectEntry = "redirect"
	// SurvivorEntry is the suffix of a declared saving throw's entry that makes
	// the standing instruction to reroll it with Disciplined Survivor.
	SurvivorEntry = ":survivor"

	flurryLevel     = 2
	metabolismLevel = 2
	stunLevel       = 5
	survivorLevel   = 14
	superiorLevel   = 18
	palmLevel       = 17

	FlurryFocus   = 1
	StunFocus     = 1
	RedirectFocus = 1
	SurvivorFocus = 1
	SuperiorFocus = 3
	PalmFocus     = 4

	// SuperiorDefenseRounds is one minute of six-second rounds.
	SuperiorDefenseRounds = 10
	// RedirectRangeFeet is the farthest a ranged attack may come from.
	RedirectRangeFeet = 60
	secondsPerDay     = 86400
)

// HeightenedFocusLevel is the Monk level from which Flurry of Blows makes three
// Unarmed Strikes instead of two.
const HeightenedFocusLevel = 10

// FlurryStrikes is how many Unarmed Strikes one Flurry of Blows makes: two, or
// three from Monk level 10. They are the strikes of one Flurry, not additional
// to it, and it still costs 1 Focus Point.
func FlurryStrikes(monkLevel int) int {
	if monkLevel >= HeightenedFocusLevel {
		return 3
	}
	return 2
}

const (
	// FeaturePerfectFocus is the Monk's level 15 Initiative recovery.
	FeaturePerfectFocus   = "perfect-focus"
	perfectFocusSource    = prefix + "monk/perfect-focus"
	perfectFocusLevel     = 15
	perfectFocusThreshold = 3
	// PerfectFocusTarget is the Focus Points the Monk has again after it.
	PerfectFocusTarget = 4
)

// PerfectFocus is what rolling Initiative gives a Monk with Perfect Focus: when
// it does not use Uncanny Metabolism and has 3 or fewer Focus Points, it
// regains expended Focus Points until it has 4. It returns the change, or nil
// when the feature is missing, Metabolism is used with this Initiative, or the
// Monk already has 4 or more.
func PerfectFocus(sheet *CharacterSheet, usingMetabolism bool) *UsesChange {
	current := FocusLeft(sheet)
	if !IsMonkFixture(sheet) || !HasFeature(sheet, FeaturePerfectFocus) || usingMetabolism || current > perfectFocusThreshold {
		return nil
	}
	return &UsesChange{Before: current, After: PerfectFocusTarget}
}

// FocusLeft is the Focus Points the sheet still has.
func FocusLeft(sheet *CharacterSheet) int {
	current, _ := resourceUses(sheet, FeatureMonksFocus)
	return current
}

// featureReason names why a Monk can't use feature, which needs
// focus Focus Points, or "".
func featureReason(sheet *CharacterSheet, feature, label string, level, focus int) string {
	switch {
	case !IsMonkFixture(sheet) || !HasFeature(sheet, feature):
		return fmt.Sprintf("%s needs a Monk of level %d.", label, level)
	case FocusLeft(sheet) < focus:
		return fmt.Sprintf("%s needs %d Focus Point%s; you have %d.", label, focus, map[bool]string{true: "s", false: ""}[focus != 1], FocusLeft(sheet))
	}
	return ""
}

// FlurryReason names why the Monk can't make a Flurry of Blows (the cost of
// both strikes, plus extra Focus the same choice may spend), or "".
func FlurryReason(sheet *CharacterSheet, extra int) string {
	return featureReason(sheet, FeatureFlurryOfBlows, "Flurry of Blows", flurryLevel, FlurryFocus+extra)
}

// StunReason names why the Monk can't choose Stunning Strike for a strike,
// given Focus the same choice already needs, or "".
func StunReason(sheet *CharacterSheet, extra int) string {
	return featureReason(sheet, FeatureStunningStrike, "Stunning Strike", stunLevel, StunFocus+extra)
}

// PalmReason names why the Monk can't choose Quivering Palm for a strike at
// campaign second now, or "". Only one creature at a time is vibrating.
func PalmReason(sheet *CharacterSheet, now int) string {
	switch reason := featureReason(sheet, FeatureQuiveringPalm, "Quivering Palm", palmLevel, PalmFocus); {
	case reason != "":
		return reason + " It also needs a Warrior of the Open Hand."
	case sheet.QuiveringPalm.Live(now):
		return "You can have only one creature under Quivering Palm at a time."
	}
	return ""
}

// QuiveringPalm is the one creature the Open Hand Monk's vibrations are in,
// until the campaign second ExpiresAt.
type QuiveringPalm struct {
	TargetID  string `json:"target_id"`
	Target    string `json:"target"`
	StartedAt int    `json:"started_at"`
	ExpiresAt int    `json:"expires_at"`
}

// Live reports vibrations that haven't expired or been ended at second now.
func (q *QuiveringPalm) Live(now int) bool { return q != nil && now < q.ExpiresAt }

// PalmDays is how long the vibrations last: one day per Monk level.
func PalmDays(monkLevel int) int { return monkLevel }

// FocusSpend is the Focus Points one confirmed choice spent.
type FocusSpend struct {
	Before int `json:"before"`
	After  int `json:"after"`
}

// StunningStrikeReceipt is the player-visible account of one Stunning Strike.
// The target's Constitution modifier and total stay on the server.
type StunningStrikeReceipt struct {
	DC   int         `json:"dc"`
	Save *TargetSave `json:"save"`
	// Stunned says the failed save applied the Stunned condition; Immune says
	// a failed save found the creature immune to it.
	Stunned     bool     `json:"stunned"`
	Immune      bool     `json:"immune,omitempty"`
	SpeedBefore int      `json:"speed_before,omitempty"`
	SpeedAfter  int      `json:"speed_after,omitempty"`
	SourceIDs   []string `json:"source_ids"`
}

// ResolveStunningStrike rolls the target's Constitution saving throw against
// the Monk's Focus save DC. The caller applies the outcome.
func ResolveStunningStrike(sheet *CharacterSheet, modifier int, conditions Conditions, bless string, dice Dice) (*StunningStrikeReceipt, error) {
	if sheet.FocusSaveDC == nil {
		return nil, fmt.Errorf("Stunning Strike needs the Focus save DC")
	}
	save, err := ResolveTargetSaveOf("constitution", modifier, conditions, bless, sheet.FocusSaveDC.Value, dice)
	if err != nil {
		return nil, err
	}
	r := &StunningStrikeReceipt{DC: sheet.FocusSaveDC.Value, Save: save, SourceIDs: []string{StunningStrikeSource}}
	r.Stunned = save.Outcome == "failure"
	return r, nil
}

// UncannyMetabolismReceipt is the account of one Uncanny Metabolism.
type UncannyMetabolismReceipt struct {
	RulesVersion string   `json:"rules_version"`
	Kind         string   `json:"kind"`
	Sides        int      `json:"sides"`
	Die          int      `json:"die"`
	MonkLevel    int      `json:"monk_level"`
	Healing      int      `json:"healing"`
	HPBefore     int      `json:"hp_before"`
	HPAfter      int      `json:"hp_after"`
	FocusBefore  int      `json:"focus_before"`
	FocusAfter   int      `json:"focus_after"`
	SourceIDs    []string `json:"source_ids"`
}

// MetabolismReason names why the Monk can't use Uncanny Metabolism, or "".
func MetabolismReason(sheet *CharacterSheet) string {
	current, _ := resourceUses(sheet, FeatureUncannyMetabolism)
	switch {
	case !IsMonkFixture(sheet) || !HasFeature(sheet, FeatureUncannyMetabolism):
		return "Uncanny Metabolism needs a Monk of level 2."
	case current < 1:
		return "Uncanny Metabolism is spent until you finish a Long Rest."
	}
	return ""
}

// ResolveMetabolism spends the use, restores every expended Focus Point and
// heals the Monk by its level plus one roll of its Martial Arts die, up to its
// maximum. It changes the build and rolls one die.
func ResolveMetabolism(b *Build, sheet *CharacterSheet, dice Dice) (*UncannyMetabolismReceipt, error) {
	if reason := MetabolismReason(sheet); reason != "" || b == nil || b.Monk == nil || dice == nil {
		return nil, fmt.Errorf("Uncanny Metabolism unavailable: %s", reason)
	}
	sides := MartialArtsDie(sheet.MonkLevel)
	roll := BeaconDice(sheet.BeaconOfHope, dice).Intn(sides)
	if roll < 0 || roll >= sides {
		return nil, fmt.Errorf("invalid Martial Arts die")
	}
	current := FocusLeft(sheet)
	r := &UncannyMetabolismReceipt{RulesVersion: "srd-5.2.1", Kind: FeatureUncannyMetabolism, Sides: sides, Die: roll + 1, MonkLevel: sheet.MonkLevel, HPBefore: sheet.HP.Value, FocusBefore: current, FocusAfter: FocusPoints(sheet.MonkLevel), SourceIDs: []string{metabolismSource, martialArtsSource, monksFocusSource}}
	r.Healing = r.Die + r.MonkLevel
	if sheet.NoHealing() != "" {
		r.Healing = 0
	}
	r.HPAfter = sheet.healed(r.Healing)
	b.Monk.FocusSpent = 0
	b.Monk.MetabolismSpent = true
	return r, nil
}

// RedirectReceipt is the account of one redirected hit.
type RedirectReceipt struct {
	DC        int         `json:"dc"`
	Save      *TargetSave `json:"save"`
	Sides     int         `json:"sides"`
	Dice      []int       `json:"dice"`
	Dexterity int         `json:"dexterity"`
	// Damage is what the redirect rolled; it applies only on a failed save.
	Damage     int                `json:"damage"`
	DamageType string             `json:"damage_type"`
	Taken      int                `json:"taken"`
	Resistance *ResistanceReceipt `json:"resistance,omitempty"`
	SourceIDs  []string           `json:"source_ids"`
}

// RedirectReason names why a hit reduced to 0 can't be redirected at an
// attacker at distance feet: the Monk needs a Focus Point, a melee attacker
// within 5 feet or a ranged one within 60, who it can see and who has no
// Total Cover. The caller checks sight and cover.
func RedirectReason(sheet *CharacterSheet, distance int) string {
	switch {
	case !IsMonkFixture(sheet) || !HasFeature(sheet, FeatureDeflectAttacks):
		return "Deflect Attacks needs a Monk of level 3."
	case FocusLeft(sheet) < RedirectFocus:
		return "Redirecting an attack needs 1 Focus Point."
	case distance > RedirectRangeFeet:
		return "The attacker is more than 60 feet away."
	}
	return ""
}

// ResolveRedirect rolls two Martial Arts dice plus the Monk's Dexterity
// modifier as the damage and the attacker's Dexterity saving throw against the
// Focus save DC. The damage keeps the redirected attack's type and applies
// only to a failed save; the caller applies it.
func ResolveRedirect(sheet *CharacterSheet, attack *AttackReceipt, dexterity int, conditions Conditions, bless string, dice Dice) (*RedirectReceipt, error) {
	sides := MartialArtsDie(sheet.MonkLevel)
	if sheet.FocusSaveDC == nil || attack == nil || sides == 0 || dice == nil {
		return nil, fmt.Errorf("unsupported redirect")
	}
	r := &RedirectReceipt{DC: sheet.FocusSaveDC.Value, Sides: sides, Dice: []int{}, Dexterity: sheet.Abilities["dexterity"].Modifier.Value, DamageType: attack.DamageType, SourceIDs: []string{redirectSource, martialArtsSource, monksFocusSource}}
	for range 2 {
		roll := dice.Intn(sides)
		if roll < 0 || roll >= sides {
			return nil, fmt.Errorf("invalid Martial Arts die")
		}
		r.Dice = append(r.Dice, roll+1)
		r.Damage += roll + 1
	}
	r.Damage = max(0, r.Damage+r.Dexterity)
	save, err := ResolveTargetSaveOf("dexterity", dexterity, conditions, bless, r.DC, dice)
	if err != nil {
		return nil, err
	}
	r.Save = save
	return r, nil
}

// SurvivorReroll is the account of one failed save the Monk rerolled with
// Disciplined Survivor. The original roll is kept; the declared saving
// throw's check is the new, binding one.
type SurvivorReroll struct {
	Original    CheckReceipt `json:"original"`
	FocusBefore int          `json:"focus_before"`
	FocusAfter  int          `json:"focus_after"`
	SourceIDs   []string     `json:"source_ids"`
}

// SurvivorReason names why the Monk can't choose Disciplined Survivor for a
// saving throw whose DC the player knows or not, or "".
func SurvivorReason(sheet *CharacterSheet, dcKnown bool) string {
	switch reason := featureReason(sheet, FeatureDisciplinedSurvivor, "Disciplined Survivor", survivorLevel, SurvivorFocus); {
	case reason != "":
		return reason
	case !dcKnown:
		return "Disciplined Survivor needs a saving throw whose result you can see: this DC is hidden."
	}
	return ""
}

// rerollSurvivor rolls the failed save again with no change to its modifier.
// The new roll stands, even if it is worse.
func rerollSurvivor(sheet *CharacterSheet, effect SaveDamage, conditions Conditions, luckUsed bool, dice Dice) (*SurvivorReroll, *CheckReceipt, bool, error) {
	if reason := SurvivorReason(sheet, effect.DCKnown); reason != "" {
		return nil, nil, false, fmt.Errorf("%s", reason)
	}
	resolution, err := ResolveCheck(sheet, Check{Kind: SavingThrow, Ability: effect.Ability, Bless: effect.Bless, Conditions: &conditions, LuckUsed: luckUsed}, Difficulty{Value: effect.DC, PlayerKnown: effect.DCKnown, OutcomeKnown: true}, dice)
	if err != nil {
		return nil, nil, false, err
	}
	receipt := resolution.PlayerReceipt()
	current := FocusLeft(sheet)
	return &SurvivorReroll{FocusBefore: current, FocusAfter: current - SurvivorFocus, SourceIDs: []string{survivorSource}}, &receipt, resolution.Success(), nil
}

// SuperiorDefense is the player's active Superior Defense on its encounter
// actor: Resistance to every damage type except Force until the Monk's turn in
// round EndsRound starts, or until the Monk is Incapacitated.
type SuperiorDefense struct {
	StartRound int `json:"start_round"`
	EndsRound  int `json:"ends_round"`
}

// SuperiorResistances are the Resistances an active Superior Defense gives:
// every damage type except Force.
func SuperiorResistances(startRound int) []ResistanceSource {
	var out []ResistanceSource
	for _, damageType := range strings.Fields(damageTypeNames) {
		if damageType == "force" {
			continue
		}
		out = append(out, ResistanceSource{ID: fmt.Sprintf("superior-defense-%d-%s", startRound, damageType), DamageType: damageType, Name: "Superior Defense", Origin: "Superior Defense", Ends: "after 1 minute or when you are Incapacitated"})
	}
	return out
}

// SuperiorDefenseReason names why the Monk can't enter Superior Defense, or "".
// The caller checks that the turn has just started.
func SuperiorDefenseReason(sheet *CharacterSheet) string {
	return featureReason(sheet, FeatureSuperiorDefense, "Superior Defense", superiorLevel, SuperiorFocus)
}

// SuperiorDefenseReceipt is the account of one Superior Defense.
type SuperiorDefenseReceipt struct {
	RulesVersion string   `json:"rules_version"`
	Kind         string   `json:"kind"`
	StartRound   int      `json:"start_round"`
	EndsRound    int      `json:"ends_round"`
	FocusBefore  int      `json:"focus_before"`
	FocusAfter   int      `json:"focus_after"`
	SourceIDs    []string `json:"source_ids"`
}

// PalmReceipt is the account of one Quivering Palm start or ending.
type PalmReceipt struct {
	Target      string `json:"target"`
	StartedAt   int    `json:"started_at,omitempty"`
	ExpiresAt   int    `json:"expires_at,omitempty"`
	Days        int    `json:"days,omitempty"`
	FocusBefore int    `json:"focus_before,omitempty"`
	// Ended says the Monk ended the vibrations harmlessly: no damage.
	Ended bool `json:"ended,omitempty"`
	// Detonation is set when the Monk ended them with an action or a forgone
	// attack, Via naming which.
	Detonation *PalmDetonation `json:"detonation,omitempty"`
	Via        string          `json:"via,omitempty"`
	SourceIDs  []string        `json:"source_ids"`
}
