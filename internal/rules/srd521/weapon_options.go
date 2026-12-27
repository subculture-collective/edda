package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// A weapon attack's entry is the equipped item's ID, optionally followed by
// "+option" choices made before the roll:
//
//	no-mastery                  decline the weapon's mastery property
//	divine-radiant, divine-necrotic   Divine Strike's damage type
//	primal-cold, primal-fire, primal-lightning, primal-thunder   Primal Strike's damage type
//	cunning-<effect>            a Cunning Strike effect; with Improved Cunning
//	                            Strike a second one: +cunning-trip+cunning-poison
//	shillelagh-force            Force damage from a live Shillelagh
//	pact-necrotic, pact-psychic, pact-radiant   the bonded pact weapon's damage type
//	elemental-acid, elemental-cold, elemental-fire, elemental-lightning   Conjure Minor Elementals' extra damage type
//	overwhelming                    Boon of Irresistible Offense: extra damage on a natural 20
//	peerless                        Boon of Combat Prowess: a miss becomes a hit
//	lifedrinker, lifedrinker-heal   Lifedrinker's extra damage, and a Hit Die to heal
//	eldritch-smite, eldritch-smite-prone   Eldritch Smite's Force damage, and the Prone condition
//	hurl-through-hell, hurl-through-hell-slot   Hurl Through Hell on a hit; -slot first restores its use with a Pact Magic slot
//	cleave-<creature ID>        Cleave's second creature, if the attack hits
//	horde-<creature ID>         Horde Breaker's second attack against another creature
//	superior-<creature ID>      Superior Hunter's Prey's extra damage to another creature
//	light                       the Light property's extra attack, a Bonus Action
//	nick                        the same extra attack as part of the Attack action (Nick)
//	speed                       a Scimitar of Speed's attack, a Bonus Action
//	two-hands                   a Versatile weapon gripped in both hands: its two-handed die
//	throw                       a Thrown weapon thrown at its Thrown range; it leaves the hand
//	knock-out                   a melee hit that would drop the creature knocks it out instead
//	finesse-strength, finesse-dexterity   the ability a Finesse weapon's attack uses
//	reckless                    declares a Barbarian's Reckless Attack with this first attack roll of the turn
//	brutal-<effect>             a Brutal Strike effect; from Barbarian level 17 a second, different one
//	follow-<feet>               the move toward a creature that Forceful Blow pushed
//	stun                        a Monk weapon's hit also uses Stunning Strike
type WeaponOptions struct {
	// Finesse chooses a Finesse weapon's physical ability before the roll.
	TrueStrike     string
	Finesse        string
	NoMastery      bool
	TacticalMaster string
	// Divine is Divine Strike's chosen damage type, or "".
	Divine string
	// Primal is Primal Strike's chosen damage type, or "".
	Primal string
	// Cunning lists the chosen Cunning Strike effects, in order.
	Cunning []string
	// Force chooses Force damage for a live Shillelagh's attack.
	Force bool
	// Sacred says the hit deals Radiant damage instead of the weapon's normal
	// type (a live Sacred Weapon).
	Sacred bool
	// Pact is the damage type a bonded pact weapon's attack deals in place of
	// the weapon's own, or "".
	Pact string
	// Lifedrinker asks for the invocation's extra damage on this hit, and
	// LifedrinkerHeal also spends a Hit Die to heal.
	Lifedrinker, LifedrinkerHeal bool
	// EldritchSmite expends a Pact Magic slot on this hit for Eldritch
	// Smite's Force damage, and SmiteProne also knocks the target Prone.
	EldritchSmite, SmiteProne bool
	// Hurl uses Hurl Through Hell on a hit, and HurlSlot first expends a
	// Pact Magic slot to restore its spent use.
	Hurl, HurlSlot bool
	// Elemental is the damage type of a live Conjure Minor Elementals' extra
	// damage on this attack, or "".
	Elemental string
	// Overwhelming asks for the Boon of Irresistible Offense's extra damage
	// when the attack roll's d20 is a 20.
	Overwhelming bool
	// Peerless asks to turn a miss into a hit (Boon of Combat Prowess).
	Peerless bool
	// Cleave is the ID of the second creature a Cleave hit attacks, or "".
	Cleave string
	// Horde is the ID of the creature Horde Breaker's second attack with the same
	// weapon is made against, or "".
	Horde string
	// SuperiorPrey is the ID of the creature Superior Hunter's Prey's extra
	// Hunter's Mark damage goes to.
	SuperiorPrey string
	// Light and Nick mark the Light property's extra attack, made with the
	// Bonus Action or, with Nick, as part of the Attack action.
	Light, Nick bool
	// Speed marks a Scimitar of Speed's attack with the Bonus Action.
	Speed bool
	// TwoHands grips a Versatile weapon in both hands; Throw throws a Thrown
	// weapon (see AttackWeapon).
	TwoHands, Throw bool
	// KnockOut leaves the creature Unconscious at 1 Hit Point when a melee hit
	// would reduce it to 0 (knock_out.go).
	KnockOut bool
	// Reckless declares a Reckless Attack with this attack roll.
	Reckless bool
	// Brutal lists the chosen Brutal Strike effects, in order, and Follow is
	// the move toward the target after a Forceful Blow, in feet.
	Brutal []string
	Follow int
	// Stun uses Stunning Strike if the attack hits.
	Stun bool
}

// Extra reports the Light property's extra attack.
func (o WeaponOptions) Extra() bool { return o.Light || o.Nick }

// OutsideAttack reports an attack that isn't part of the Attack action.
func (o WeaponOptions) OutsideAttack() bool { return o.Extra() || o.Speed }

// ParseWeaponEntry splits a weapon attack's entry into the item ID and its
// options. A repeated, conflicting or unknown option fails.
func ParseWeaponEntry(entry string) (string, WeaponOptions, bool) {
	parts := strings.Split(entry, "+")
	var o WeaponOptions
	seen := map[string]bool{}
	for _, part := range parts[1:] {
		kind, _, _ := strings.Cut(part, "-")
		// Cunning Strike and Brutal Strike may repeat: Improved Cunning Strike
		// pays for two effects, and a level 17 Barbarian chooses two.
		if seen[kind] && kind != "cunning" && kind != "brutal" {
			return "", o, false
		}
		seen[kind] = true
		switch part {
		case "true-strike-normal", "true-strike-radiant":
			o.TrueStrike = strings.TrimPrefix(part, "true-strike-")
		case "tactical-push", "tactical-sap", "tactical-slow":
			o.TacticalMaster = strings.TrimPrefix(part, "tactical-")
		case "no-mastery":
			o.NoMastery = true
		case "two-hands":
			o.TwoHands = true
		case "throw":
			o.Throw = true
		case KnockOutOption:
			o.KnockOut = true
		case "finesse-strength", "finesse-dexterity":
			o.Finesse = strings.TrimPrefix(part, "finesse-")
		case "reckless":
			o.Reckless = true
		case UnarmedStun:
			o.Stun = true
		case unarmedBrutal + strings.TrimPrefix(part, unarmedBrutal):
			effect := strings.TrimPrefix(part, unarmedBrutal)
			if !slices.Contains(BrutalStrikeEffects, effect) || slices.Contains(o.Brutal, effect) || len(o.Brutal) == 2 {
				return "", o, false
			}
			o.Brutal = append(o.Brutal, effect)
		case followPrefix + strings.TrimPrefix(part, followPrefix):
			feet, ok := parseFollow(part)
			if !ok {
				return "", o, false
			}
			o.Follow = feet
		case "light":
			o.Light = true
		case "nick":
			o.Nick = true
		case SpeedOption:
			o.Speed = true
		case "divine-radiant", "divine-necrotic":
			o.Divine = strings.TrimPrefix(part, "divine-")
		case "primal-cold", "primal-fire", "primal-lightning", "primal-thunder":
			o.Primal = strings.TrimPrefix(part, "primal-")
		case "shillelagh-force":
			o.Force = true
		case "elemental-acid", "elemental-cold", "elemental-fire", "elemental-lightning":
			o.Elemental = strings.TrimPrefix(part, "elemental-")
		case "overwhelming":
			o.Overwhelming = true
		case "peerless":
			o.Peerless = true
		case "lifedrinker", "lifedrinker-heal":
			o.Lifedrinker, o.LifedrinkerHeal = true, part == "lifedrinker-heal"
		case "eldritch-smite", "eldritch-smite-prone":
			o.EldritchSmite, o.SmiteProne = true, part == "eldritch-smite-prone"
		case "hurl-through-hell", "hurl-through-hell-slot":
			o.Hurl, o.HurlSlot = true, part == "hurl-through-hell-slot"
		case SacredRadiantOption:
			o.Sacred = true
		case "pact-necrotic", "pact-psychic", "pact-radiant":
			o.Pact = strings.TrimPrefix(part, "pact-")
		case "cunning-" + strings.TrimPrefix(part, "cunning-"):
			effect := strings.TrimPrefix(part, "cunning-")
			if CunningCost(effect) == 0 || slices.Contains(o.Cunning, effect) {
				return "", o, false
			}
			o.Cunning = append(o.Cunning, effect)
		case "horde-" + strings.TrimPrefix(part, "horde-"):
			if o.Horde = strings.TrimPrefix(part, "horde-"); o.Horde == "" {
				return "", o, false
			}
		case "superior-" + strings.TrimPrefix(part, "superior-"):
			if o.SuperiorPrey = strings.TrimPrefix(part, "superior-"); o.SuperiorPrey == "" {
				return "", o, false
			}
		case "cleave-" + strings.TrimPrefix(part, "cleave-"):
			if o.Cleave = strings.TrimPrefix(part, "cleave-"); o.Cleave == "" {
				return "", o, false
			}
		default:
			return "", o, false
		}
	}
	if o.Follow > 0 && !slices.Contains(o.Brutal, BrutalForcefulBlow) {
		return "", o, false
	}
	if o.TrueStrike != "" {
		for _, other := range parts[1:] {
			if !strings.HasPrefix(other, "true-strike-") && !strings.HasPrefix(other, HurlOption) && other != "throw" && other != "two-hands" && other != KnockOutOption {
				return "", o, false
			}
		}
	}
	return parts[0], o, parts[0] != "" && !(o.Light && o.Nick) && !(o.Speed && (o.Extra() || o.Throw)) && !(o.TacticalMaster != "" && (o.NoMastery || o.Nick || o.Cleave != ""))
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
		return "Divine Strike needs a Cleric of level 7 or higher that chose it for Blessed Strikes."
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

// ClericLevel is a Cleric's level, or 0.
func ClericLevel(sheet *CharacterSheet) int {
	if !IsClassFeatureFixture(sheet) || !strings.HasPrefix(sheet.Scope, "cleric-") {
		return 0
	}
	_, level := hitDiceResource(sheet)
	return level
}
