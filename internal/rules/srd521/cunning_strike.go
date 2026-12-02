package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Cunning Strike (SRD 5.2.1 PDF p. 63; adapted, see Attribution): from Rogue
// level 5, when the Rogue deals Sneak Attack damage it may forgo some of the
// Sneak Attack d6s, before rolling them, for one effect the target resists
// with a saving throw against 8 + Dexterity modifier + Proficiency Bonus.
//
//	Poison    1d6  Poisoner's Kit on person; Constitution save or Poisoned for
//	               1 minute, a new save at the end of each of its turns
//	Trip      1d6  a Large or smaller target; Dexterity save or Prone
//	Withdraw  1d6  no save: move up to half Speed without Opportunity Attacks
//
// Improved Cunning Strike (level 11) allows two effects, each paid. Devious
// Strikes (level 14) adds:
//
//	Daze      2d6  Constitution save or, on its next turn, only one of a move, an
//	               action or a Bonus Action
//	Knock Out 6d6  Constitution save or Unconscious for 1 minute or until it
//	               takes damage, a new save at the end of each of its turns
//	Obscure   3d6  Dexterity save or Blinded until the end of its next turn
//
// The Thief's Supreme Sneak (level 9) adds Stealth Attack (1d6, no save): Hide's
// Invisible condition survives the attack if the Rogue ends the turn behind
// Three-Quarters or Total Cover (thief.go).
const (
	FeatureCunningStrike         = "cunning-strike"
	FeatureImprovedCunningStrike = "improved-cunning-strike"
	FeatureDeviousStrikes        = "devious-strikes"
	CunningStrikeLevel           = 5
	ImprovedCunningStrikeLevel   = 11
	DeviousStrikesLevel          = 14
	// CunningStrikeCost is the d6s the basic effects cost.
	CunningStrikeCost = 1

	// PoisonersKitID is the srd521_id of the kit Poison needs.
	PoisonersKitID = "poisoners-kit"

	// CunningStrikeSeconds is how long Poison and Knock Out last: 1 minute.
	CunningStrikeSeconds = 60

	cunningStrikeSource  = prefix + "rogue/cunning-strike"
	improvedStrikeSource = prefix + "rogue/improved-cunning-strike"
	deviousStrikesSource = prefix + "rogue/devious-strikes"
)

// Cunning Strike effects Edda plays.
const (
	CunningTrip     = "trip"
	CunningWithdraw = "withdraw"
	CunningPoison   = "poison"
	CunningDaze     = "daze"
	CunningKnockOut = "knock-out"
	CunningObscure  = "obscure"
)

// Trusted sources of the conditions the effects give.
const (
	CunningPoisonSource   = prefix + "rogue/cunning-strike/poison"
	CunningKnockOutSource = prefix + "rogue/cunning-strike/knock-out"
	CunningObscureSource  = prefix + "rogue/cunning-strike/obscure"
)

// CunningCost is the Sneak Attack d6s an effect costs, or 0 for a name that is
// not an effect.
func CunningCost(effect string) int {
	switch effect {
	case CunningTrip, CunningWithdraw, CunningPoison:
		return 1
	case CunningDaze:
		return 2
	case CunningObscure:
		return 3
	case CunningKnockOut:
		return 6
	case CunningStealth:
		return 1
	}
	return 0
}

// cunningDevious reports an effect Devious Strikes adds.
func cunningDevious(effect string) bool {
	return effect == CunningDaze || effect == CunningKnockOut || effect == CunningObscure
}

// CunningLabel is the effect's printed name.
func CunningLabel(effect string) string {
	return map[string]string{CunningTrip: "Trip", CunningWithdraw: "Withdraw", CunningPoison: "Poison", CunningDaze: "Daze", CunningKnockOut: "Knock Out", CunningObscure: "Obscure", CunningStealth: "Stealth Attack"}[effect]
}

// CunningSave is the ability of the effect's saving throw, or "" for none.
func CunningSave(effect string) string {
	switch effect {
	case CunningTrip, CunningObscure:
		return "dexterity"
	case CunningPoison, CunningDaze, CunningKnockOut:
		return "constitution"
	}
	return ""
}

// CunningStrikeDice is the d6s the chosen effects forgo together.
func CunningStrikeDice(effects []string) int {
	total := 0
	for _, e := range effects {
		total += CunningCost(e)
	}
	return total
}

// CunningStrikeReceipt records the Cunning Strike effects of one hit. Effect
// and the fields after it describe the first effect, as before Improved
// Cunning Strike; Effects lists each effect chosen.
type CunningStrikeReceipt struct {
	Effect string `json:"effect"`
	// Forgone is the Sneak Attack d6s removed before rolling, for all effects.
	Forgone int         `json:"forgone"`
	DC      int         `json:"dc,omitempty"`
	Save    *TargetSave `json:"save,omitempty"`
	// Applied reports the effect took hold; MovedFeet is Withdraw's movement.
	Applied   bool            `json:"applied"`
	MovedFeet int             `json:"moved_feet,omitempty"`
	Note      string          `json:"note"`
	SourceIDs []string        `json:"source_ids"`
	Effects   []CunningEffect `json:"effects,omitempty"`
}

// CunningEffect is one effect of a hit.
type CunningEffect struct {
	Effect    string      `json:"effect"`
	Save      *TargetSave `json:"save,omitempty"`
	Applied   bool        `json:"applied"`
	MovedFeet int         `json:"moved_feet,omitempty"`
	Note      string      `json:"note"`
}

// CunningStrikeReason names why the effects can't be chosen, or "". kit says
// the Rogue has a Poisoner's Kit on its person.
func CunningStrikeReason(sheet *CharacterSheet, effects []string, kit bool) string {
	limit := 1
	if HasFeature(sheet, FeatureImprovedCunningStrike) {
		limit = 2
	}
	dice := SneakAttackDice(RogueLevel(sheet))
	switch {
	case !HasFeature(sheet, FeatureCunningStrike):
		return "Cunning Strike needs the isolated Rogue of level 5 or higher."
	case len(effects) == 0:
		return "Choose a Cunning Strike effect."
	case len(effects) > limit && limit == 1:
		return "Choosing two Cunning Strike effects needs Improved Cunning Strike, from Rogue level 11."
	case len(effects) > limit:
		return "Improved Cunning Strike allows at most two effects."
	}
	for i, e := range effects {
		switch {
		case CunningCost(e) == 0:
			return fmt.Sprintf("%q is not a Cunning Strike effect Edda plays.", e)
		case slices.Contains(effects[:i], e):
			return "Choose each Cunning Strike effect once."
		case cunningDevious(e) && !HasFeature(sheet, FeatureDeviousStrikes):
			return CunningLabel(e) + " needs Devious Strikes, from Rogue level 14."
		case e == CunningStealth && !thiefHas(sheet, FeatureSupremeSneak):
			return "Stealth Attack needs the Thief's Supreme Sneak, from Rogue level 9."
		case e == CunningPoison && !kit:
			return "Poison needs a Poisoner's Kit on your person, and you carry none."
		}
	}
	if cost := CunningStrikeDice(effects); cost >= dice {
		return fmt.Sprintf("These effects forgo %dd6, which leaves no Sneak Attack die of your %dd6.", cost, dice)
	}
	return ""
}

// CunningStrikeDC is 8 + the Dexterity modifier + the Proficiency Bonus.
func CunningStrikeDC(sheet *CharacterSheet) int {
	return 8 + sheet.Abilities["dexterity"].Modifier.Value + sheet.Proficiency.Value
}

// NewCunningStrike starts the receipt of the chosen effects.
func NewCunningStrike(sheet *CharacterSheet, effects []string) *CunningStrikeReceipt {
	c := &CunningStrikeReceipt{Effect: strings.Join(effects, "+"), Forgone: CunningStrikeDice(effects), SourceIDs: []string{cunningStrikeSource}}
	for _, e := range effects {
		if CunningSave(e) != "" {
			c.DC = CunningStrikeDC(sheet)
		}
		switch {
		case cunningDevious(e) && !slices.Contains(c.SourceIDs, deviousStrikesSource):
			c.SourceIDs = append(c.SourceIDs, deviousStrikesSource)
		}
	}
	if len(effects) > 1 {
		c.SourceIDs = append(c.SourceIDs, improvedStrikeSource)
	}
	return c
}
