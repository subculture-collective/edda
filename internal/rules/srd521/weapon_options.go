package srd521

import (
	"fmt"
	"strings"
)

// A weapon attack's entry is the equipped item's ID, optionally followed by
// "+option" choices made before the roll:
//
//	no-mastery                  decline the weapon's mastery property
//	divine-radiant, divine-necrotic   Divine Strike's damage type
//	cunning-trip, cunning-withdraw    one Cunning Strike effect
//	cleave-<creature ID>        Cleave's second creature, if the attack hits
//	light                       the Light property's extra attack, a Bonus Action
//	nick                        the same extra attack as part of the Attack action (Nick)
type WeaponOptions struct {
	NoMastery bool
	// Divine is Divine Strike's chosen damage type, or "".
	Divine string
	// Cunning is the chosen Cunning Strike effect, or "".
	Cunning string
	// Cleave is the ID of the second creature a Cleave hit attacks, or "".
	Cleave string
	// Light and Nick mark the Light property's extra attack, made with the
	// Bonus Action or, with Nick, as part of the Attack action.
	Light, Nick bool
}

// Cunning Strike effects Edda plays. Poison needs a Poisoner's Kit, which no
// Rogue fixture carries.
const (
	CunningTrip     = "trip"
	CunningWithdraw = "withdraw"
)

// ParseWeaponEntry splits a weapon attack's entry into the item ID and its
// options. A repeated, conflicting or unknown option fails.
func ParseWeaponEntry(entry string) (string, WeaponOptions, bool) {
	parts := strings.Split(entry, "+")
	var o WeaponOptions
	seen := map[string]bool{}
	for _, part := range parts[1:] {
		kind, _, _ := strings.Cut(part, "-")
		if seen[kind] {
			return "", o, false
		}
		seen[kind] = true
		switch part {
		case "no-mastery":
			o.NoMastery = true
		case "light":
			o.Light = true
		case "nick":
			o.Nick = true
		case "divine-radiant", "divine-necrotic":
			o.Divine = strings.TrimPrefix(part, "divine-")
		case "cunning-trip", "cunning-withdraw":
			o.Cunning = strings.TrimPrefix(part, "cunning-")
		case "cleave-" + strings.TrimPrefix(part, "cleave-"):
			if o.Cleave = strings.TrimPrefix(part, "cleave-"); o.Cleave == "" {
				return "", o, false
			}
		default:
			return "", o, false
		}
	}
	return parts[0], o, parts[0] != "" && !(o.Light && o.Nick)
}

// Divine Strike (SRD 5.2.1 PDF p. 38, Blessed Strikes; adapted, see
// Attribution): once on each of the Cleric's turns, a weapon attack roll hit
// deals an extra 1d8 Necrotic or Radiant damage, 2d8 from Cleric level 14
// (Improved Blessed Strikes).
const (
	FeatureDivineStrike = "divine-strike"
	DivineStrikeLevel   = 7
	ImprovedStrikeLevel = 14
	// BlessedStrikesDivine is the Blessed Strikes option a fixture records.
	BlessedStrikesDivine = "divine-strike"

	divineStrikeSource = prefix + "cleric/blessed-strikes"
)

// DivineStrikeDice is the d8 count at Cleric level.
func DivineStrikeDice(level int) int {
	switch {
	case level >= ImprovedStrikeLevel:
		return 2
	case level >= DivineStrikeLevel:
		return 1
	}
	return 0
}

// DivineStrikeReason names why the hit gets no Divine Strike, or "".
func DivineStrikeReason(sheet *CharacterSheet, r *AttackReceipt, ownTurn, usedThisTurn bool) string {
	switch {
	case !HasFeature(sheet, FeatureDivineStrike):
		return "Divine Strike needs the isolated Cleric of level 7 or higher that chose it for Blessed Strikes."
	case !ownTurn:
		return "Divine Strike works only on your own turn."
	case usedThisTurn:
		return "Divine Strike was already used this turn."
	case r == nil || r.Outcome == "miss":
		return "Divine Strike needs a hit."
	}
	return ""
}

// ApplyDivineStrike rolls Divine Strike's d8s as a separate damage part of
// damageType ("radiant" or "necrotic"), twice the dice on a Critical Hit. Like
// Radiant Strikes it is not added to r.Damage.
func ApplyDivineStrike(sheet *CharacterSheet, r *AttackReceipt, damageType string, dice Dice) error {
	if damageType != "radiant" && damageType != "necrotic" {
		return fmt.Errorf("Divine Strike deals Necrotic or Radiant damage")
	}
	before := r.Damage
	extra, err := rollExtra(r, 8, DivineStrikeDice(ClericLevel(sheet)), dice)
	if err != nil {
		return err
	}
	r.Damage = before
	extra.DamageType = damageType
	r.DivineStrike = extra
	r.SourceIDs = append(r.SourceIDs, divineStrikeSource)
	return nil
}

// ClericLevel is the isolated Cleric's level, or 0.
func ClericLevel(sheet *CharacterSheet) int {
	if !IsClassFeatureFixture(sheet) || !strings.HasPrefix(sheet.Scope, "cleric-") {
		return 0
	}
	_, level := hitDiceResource(sheet)
	return level
}

// Cunning Strike (SRD 5.2.1 PDF p. 63; adapted, see Attribution): from Rogue
// level 5, when the Rogue deals Sneak Attack damage it may forgo one of the
// Sneak Attack d6s, before rolling them, for one effect the target resists
// with a saving throw against 8 + Dexterity modifier + Proficiency Bonus.
const (
	FeatureCunningStrike = "cunning-strike"
	CunningStrikeLevel   = 5
	// CunningStrikeCost is the d6s each played effect costs.
	CunningStrikeCost = 1

	cunningStrikeSource = prefix + "rogue/cunning-strike"
)

// CunningStrikeReceipt records one Cunning Strike effect.
type CunningStrikeReceipt struct {
	Effect string `json:"effect"`
	// Forgone is the Sneak Attack d6s removed before rolling.
	Forgone int         `json:"forgone"`
	DC      int         `json:"dc,omitempty"`
	Save    *TargetSave `json:"save,omitempty"`
	// Applied reports the effect took hold; MovedFeet is Withdraw's movement.
	Applied   bool     `json:"applied"`
	MovedFeet int      `json:"moved_feet,omitempty"`
	Note      string   `json:"note"`
	SourceIDs []string `json:"source_ids"`
}

// CunningStrikeReason names why effect can't be chosen, or "".
func CunningStrikeReason(sheet *CharacterSheet, effect string) string {
	switch {
	case !HasFeature(sheet, FeatureCunningStrike):
		return "Cunning Strike needs the isolated Rogue of level 5 or higher."
	case effect != CunningTrip && effect != CunningWithdraw:
		return "Choose Trip or Withdraw: Poison needs a Poisoner's Kit, which this Rogue does not carry."
	case SneakAttackDice(RogueLevel(sheet)) <= CunningStrikeCost:
		return "Cunning Strike needs more Sneak Attack dice than it costs."
	}
	return ""
}

// CunningStrikeDC is 8 + the Dexterity modifier + the Proficiency Bonus.
func CunningStrikeDC(sheet *CharacterSheet) int {
	return 8 + sheet.Abilities["dexterity"].Modifier.Value + sheet.Proficiency.Value
}

// NewCunningStrike starts the receipt of effect.
func NewCunningStrike(sheet *CharacterSheet, effect string) *CunningStrikeReceipt {
	c := &CunningStrikeReceipt{Effect: effect, Forgone: CunningStrikeCost, SourceIDs: []string{cunningStrikeSource}}
	if effect == CunningTrip {
		c.DC = CunningStrikeDC(sheet)
	}
	return c
}
