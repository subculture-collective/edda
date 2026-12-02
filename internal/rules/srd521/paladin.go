package srd521

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// The isolated Paladin's features (SRD 5.2.1 PDF pp. 53-55; adapted, see
// Attribution): Lay On Hands, Extra Attack, Aura of Protection and Radiant
// Strikes. They run only on the entitled class feature fixture
// (class_features.go) and grant no class eligibility, spellcasting or
// production access.
const (
	FeatureLayOnHands       = "lay-on-hands"
	FeatureAuraOfProtection = "aura-of-protection"
	FeatureRadiantStrikes   = "radiant-strikes"

	// PaladinExtraAttackLevel, AuraOfProtectionLevel and RadiantStrikesLevel
	// are the Paladin levels that give those features.
	PaladinExtraAttackLevel = 5
	AuraOfProtectionLevel   = 6
	RadiantStrikesLevel     = 11

	// LayOnHandsPerLevel is the pool's points per Paladin level, and
	// PoisonedRemovalCost the points that remove the Poisoned condition.
	LayOnHandsPerLevel  = 5
	PoisonedRemovalCost = 5
	// AuraRadiusFeet is the Aura of Protection's Emanation until Paladin level
	// 18, whose larger radius is not modelled.
	AuraRadiusFeet = 10
	// RadiantStrikesSides is the extra damage die's sides.
	RadiantStrikesSides = 8
	// LayOnHandsTouchFeet is the reach of Lay On Hands.
	LayOnHandsTouchFeet = 5

	layOnHandsSource         = subclassCatalogue + "feature/paladin/lay-on-hands"
	paladinExtraAttackSource = subclassCatalogue + "feature/paladin/extra-attack"
	auraOfProtectionSource   = subclassCatalogue + "feature/paladin/aura-of-protection"
	radiantStrikesSource     = subclassCatalogue + "feature/paladin/radiant-strikes"
	restoringTouchSource     = subclassCatalogue + "feature/paladin/restoring-touch"
)

// LayOnHandsPool is the pool's capacity: 5 Hit Points of healing per Paladin
// level.
func LayOnHandsPool(level int) int {
	if level < 1 || level > 20 {
		return 0
	}
	return LayOnHandsPerLevel * level
}

// IsPaladinFixture reports a sheet projected from the isolated Paladin.
func IsPaladinFixture(sheet *CharacterSheet) bool { return fixtureClassLevel(sheet, "paladin") > 0 }

// PaladinLevel is the Paladin's class level, or 0 for any other sheet.
func PaladinLevel(sheet *CharacterSheet) int { return fixtureClassLevel(sheet, "paladin") }

// PaladinAttacks is how many attacks the isolated Paladin's Attack action
// makes on its own turn: 2 from level 5 (Extra Attack), otherwise 1. Like the
// Fighter's count it is a total, so it never adds to another class's.
func PaladinAttacks(sheet *CharacterSheet) int {
	if HasFeature(sheet, FeatureExtraAttack) && PaladinLevel(sheet) >= PaladinExtraAttackLevel {
		return 2
	}
	return 1
}

// LayOnHandsTarget is the creature a Lay On Hands touch reaches, from the
// server's ruling and never from the client. Self is the Paladin itself;
// DistanceFeet is nil when the distance is unknown.
type LayOnHandsTarget struct {
	ID           string
	Self         bool
	HP, MaxHP    int
	DistanceFeet *int
	Conditions   Conditions
}

// LayOnHandsReceipt records one Lay On Hands use. Spent is the whole pool cost:
// Healed points of healing plus PoisonedRemovalCost for each removal, and the
// removal's points do not heal.
type LayOnHandsReceipt struct {
	RulesVersion   string               `json:"rules_version"`
	Kind           string               `json:"kind"`
	TargetID       string               `json:"target_id"`
	Target         string               `json:"target,omitempty"`
	Healing        int                  `json:"healing"`
	RemovedPoison  bool                 `json:"removed_poisoned"`
	Spent          int                  `json:"spent"`
	PoolBefore     int                  `json:"pool_before"`
	PoolAfter      int                  `json:"pool_after"`
	HPBefore       int                  `json:"hp_before"`
	HPAfter        int                  `json:"hp_after"`
	PoisonedEnded  *ConditionEndReceipt `json:"poisoned_ended,omitempty"`
	ConditionsPost Conditions           `json:"-"`
	SourceIDs      []string             `json:"source_ids"`
}

// LayOnHandsReason names why the sheet cannot use Lay On Hands, or "". The
// caller checks the turn and the Bonus Action.
func LayOnHandsReason(sheet *CharacterSheet) string {
	pool, _ := resourceUses(sheet, FeatureLayOnHands)
	switch {
	case !HasFeature(sheet, FeatureLayOnHands) || !IsPaladinFixture(sheet):
		return "Lay On Hands needs the isolated Paladin."
	case sheet.HP.Value < 1:
		return "You need at least 1 Hit Point to use Lay On Hands."
	case pool < 1:
		return "The Lay On Hands pool is empty until you finish a Long Rest."
	}
	return ""
}

// ResolveLayOnHands spends the pool on one touched creature: it restores
// healing Hit Points, capped at the target's maximum, and, when removePoison
// is set, removes the Poisoned condition for PoisonedRemovalCost more points
// that heal nothing. The target must be conscious (at least 1 Hit Point) and
// within touch, the pool must cover the whole cost, and every point must do
// something: healing past the maximum and removing a condition the target does
// not have are refused. It changes b's spent counter and returns the new
// conditions in ConditionsPost.
func ResolveLayOnHands(b *Build, sheet *CharacterSheet, target LayOnHandsTarget, healing int, removePoison bool) (*LayOnHandsReceipt, error) {
	if reason := LayOnHandsReason(sheet); reason != "" || b == nil || b.Features == nil || b.Class != "paladin" {
		return nil, fmt.Errorf("Lay On Hands unavailable: %s", reason)
	}
	pool, _ := resourceUses(sheet, FeatureLayOnHands)
	cost := healing
	if removePoison {
		cost += PoisonedRemovalCost
	}
	switch {
	case target.ID == "" || target.HP < 1 || target.MaxHP < target.HP:
		return nil, fmt.Errorf("Lay On Hands needs a conscious creature")
	case !target.Self && (target.DistanceFeet == nil || *target.DistanceFeet > LayOnHandsTouchFeet || *target.DistanceFeet < 0):
		return nil, fmt.Errorf("Lay On Hands touches a creature within %d feet", LayOnHandsTouchFeet)
	case healing < 0 || (healing == 0 && !removePoison):
		return nil, fmt.Errorf("Lay On Hands needs healing points or a Poisoned removal")
	case cost > pool:
		return nil, fmt.Errorf("the Lay On Hands pool has %d points, not the %d this costs", pool, cost)
	case healing > target.MaxHP-target.HP:
		return nil, fmt.Errorf("the creature is missing only %d Hit Points", target.MaxHP-target.HP)
	}
	r := &LayOnHandsReceipt{RulesVersion: "srd-5.2.1", Kind: FeatureLayOnHands, TargetID: target.ID, Healing: healing, Spent: cost, PoolBefore: pool, PoolAfter: pool - cost, HPBefore: target.HP, HPAfter: target.HP + healing, ConditionsPost: target.Conditions, SourceIDs: []string{layOnHandsSource}}
	if removePoison {
		ended, err := ResolveConditionEnd(target.Conditions, ConditionEndEvent{Source: layOnHandsSource, Conditions: []string{ConditionPoisoned}})
		if err != nil {
			return nil, err
		}
		if len(ended.Ended) == 0 {
			return nil, fmt.Errorf("the creature is not Poisoned")
		}
		r.RemovedPoison, r.PoisonedEnded, r.ConditionsPost = true, ended, ended.After
		r.SourceIDs = append(r.SourceIDs, ended.SourceIDs[1:]...)
	}
	b.Features.LayOnHandsSpent += cost
	return r, nil
}

// AuraSource is one Paladin whose Aura of Protection may reach a creature: its
// level, Charisma modifier, whether it is Incapacitated, whether it is the
// recipient or an ally of it, and the recipient's distance from it (nil when
// unknown).
type AuraSource struct {
	ID            string
	Level         int
	Charisma      int
	Incapacitated bool
	Ally          bool
	DistanceFeet  *int
}

// AuraBonus is the one Aura of Protection benefit a creature takes.
type AuraBonus struct {
	SourceID string `json:"source_id"`
	Bonus    int    `json:"bonus"`
}

// auraReaches reports whether the aura is active and covers the recipient:
// Paladin level 6 or more, not Incapacitated, the recipient the Paladin or its
// ally, and within 10 feet. An unknown distance covers no one.
func auraReaches(s AuraSource) bool {
	return s.ID != "" && s.Level >= AuraOfProtectionLevel && s.Level <= 20 && !s.Incapacitated && s.Ally && s.DistanceFeet != nil && *s.DistanceFeet >= 0 && *s.DistanceFeet <= AuraRadiusFeet
}

// ChooseAura returns the one Aura of Protection benefit a creature takes from
// the Paladins around it. Each aura gives the Charisma modifier, at least +1.
// Auras never stack: a creature in several chooses exactly one by its ID, and
// that choice is refused unless it names an active aura that covers the
// creature. With a single active aura no choice is needed, and a choice that
// names another Paladin is refused. With none, it returns nil.
func ChooseAura(sources []AuraSource, chosen string) (*AuraBonus, error) {
	var active []AuraSource
	for _, s := range sources {
		if auraReaches(s) {
			active = append(active, s)
		}
	}
	i := slices.IndexFunc(active, func(s AuraSource) bool { return s.ID == chosen })
	switch {
	case len(active) == 0:
		if chosen != "" {
			return nil, fmt.Errorf("that Paladin's Aura of Protection does not reach you")
		}
		return nil, nil
	case len(active) > 1 && chosen == "":
		return nil, fmt.Errorf("you are in more than one Aura of Protection; choose one")
	case chosen != "" && i < 0:
		return nil, fmt.Errorf("that Paladin's Aura of Protection does not reach you")
	case len(active) == 1:
		i = 0
	}
	return &AuraBonus{SourceID: active[i].ID, Bonus: max(1, active[i].Charisma)}, nil
}

// SelfAuraSource is the Paladin's own aura as it covers itself, or nothing
// when it lacks the feature or its conditions are unknown (nil). A Paladin is
// always within 0 feet of itself.
func SelfAuraSource(sheet *CharacterSheet, conditions *Conditions, id string) (AuraSource, bool) {
	if !HasFeature(sheet, FeatureAuraOfProtection) || conditions == nil || PaladinLevel(sheet) < AuraOfProtectionLevel {
		return AuraSource{}, false
	}
	zero := 0
	return AuraSource{ID: id, Level: PaladinLevel(sheet), Charisma: sheet.Abilities["charisma"].Modifier.Value, Incapacitated: conditions.IsIncapacitated(), Ally: true, DistanceFeet: &zero}, true
}

// AuraTerm is the saving throw term an aura gives.
func AuraTerm(b AuraBonus) Term {
	return Term{Label: "Aura of Protection (Charisma modifier, at least +1)", Value: b.Bonus, SourceID: auraOfProtectionSource}
}

// ApplyAuraOfProtection adds the Paladin's own Aura of Protection to every
// saving throw of sheet when the aura is active. Unknown conditions give
// nothing, and an Incapacitated Paladin's aura is inactive. It never adds a
// second Aura term. It reports whether it applied.
func ApplyAuraOfProtection(sheet *CharacterSheet, conditions *Conditions) bool {
	source, ok := SelfAuraSource(sheet, conditions, "self")
	if !ok {
		return false
	}
	bonus, err := ChooseAura([]AuraSource{source}, "")
	if err != nil || bonus == nil {
		return false
	}
	for _, save := range sheet.Saves {
		if hasTerm(save, auraOfProtectionSource) {
			return false
		}
	}
	term := AuraTerm(*bonus)
	saves := make(map[string]Value, len(sheet.Saves))
	for ability, save := range sheet.Saves {
		save.Derivation = append(slices.Clone(save.Derivation), term)
		save.Value += term.Value
		saves[ability] = save
	}
	sheet.Saves = saves
	return true
}

// RadiantStrikesKind is the kind of hit Radiant Strikes reads.
const (
	StrikeMeleeWeapon  = "melee-weapon"
	StrikeUnarmed      = "unarmed-strike"
	StrikeRangedWeapon = "ranged-weapon"
	StrikeSaveEffect   = "save-effect"
)

// RadiantStrikesApplies reports whether a hit gets Radiant Strikes' extra
// damage: Paladin level 11 or more, an attack roll that hit with a melee
// weapon or an Unarmed Strike. A miss, a ranged weapon and an effect that
// forces a saving throw instead get nothing. There is no once-per-turn limit.
func RadiantStrikesApplies(sheet *CharacterSheet, kind, outcome string) bool {
	return HasFeature(sheet, FeatureRadiantStrikes) && PaladinLevel(sheet) >= RadiantStrikesLevel &&
		(kind == StrikeMeleeWeapon || kind == StrikeUnarmed) && (outcome == "hit" || outcome == "critical-hit")
}

// ApplyRadiantStrikes rolls the extra 1d8 Radiant damage of a hit that
// RadiantStrikesApplies to, twice the dice on a Critical Hit. The damage is a
// separate Radiant part, so the target's Resistance to the weapon's own type
// does not reduce it and it is not added to r.Damage.
func ApplyRadiantStrikes(sheet *CharacterSheet, r *AttackReceipt, kind string, dice Dice) error {
	if r == nil || !RadiantStrikesApplies(sheet, kind, r.Outcome) {
		return fmt.Errorf("Radiant Strikes needs a Paladin of level %d and a melee weapon or Unarmed Strike hit", RadiantStrikesLevel)
	}
	before := r.Damage
	extra, err := rollExtra(r, RadiantStrikesSides, 1, dice)
	if err != nil {
		return err
	}
	r.Damage = before
	extra.DamageType = "radiant"
	r.RadiantStrikes = extra
	r.SourceIDs = append(r.SourceIDs, radiantStrikesSource)
	return nil
}

// LayOnHandsHealMax asks for as many healing points as the creature is missing,
// up to what the pool can pay.
const LayOnHandsHealMax = "heal-max"

// ParseLayOnHandsEntry reads a Lay On Hands choice: "heal-N" (N points, 1 or
// more, no sign or leading zero), "heal-max", "poison", or either heal form
// joined to "poison" with a plus ("heal-3+poison"). healMax is set for "heal-max".
func ParseLayOnHandsEntry(entry string) (healing int, healMax, poison, ok bool) {
	rest, hasPoison := strings.CutSuffix(entry, "+poison")
	switch {
	case entry == "poison":
		return 0, false, true, true
	case rest == LayOnHandsHealMax:
		return 0, true, hasPoison, true
	case strings.HasPrefix(rest, "heal-"):
		n, err := strconv.Atoi(strings.TrimPrefix(rest, "heal-"))
		if err != nil || n < 1 || strconv.Itoa(n) != strings.TrimPrefix(rest, "heal-") {
			return 0, false, false, false
		}
		return n, false, hasPoison, true
	}
	return 0, false, false, false
}

// LayOnHandsEntryPlan turns a parsed entry into the healing points and
// Poisoned removal to resolve for target. "heal-max" heals the missing Hit
// Points, up to the pool left after any removal.
func LayOnHandsEntryPlan(sheet *CharacterSheet, target LayOnHandsTarget, entry string) (healing int, poison bool, err error) {
	healing, healMax, poison, ok := ParseLayOnHandsEntry(entry)
	if !ok {
		return 0, false, fmt.Errorf("choose heal-N, heal-max or poison, optionally with +poison")
	}
	if healMax {
		pool, _ := resourceUses(sheet, FeatureLayOnHands)
		left := pool
		if poison {
			left -= PoisonedRemovalCost
		}
		healing = max(0, min(left, target.MaxHP-target.HP))
	}
	return healing, poison, nil
}

// CheckLayOnHands reports why ResolveLayOnHands would refuse, without changing
// b: a preview's check.
func CheckLayOnHands(b *Build, sheet *CharacterSheet, target LayOnHandsTarget, healing int, removePoison bool) error {
	if b == nil || b.Features == nil {
		return fmt.Errorf("Lay On Hands unavailable")
	}
	copied := *b
	features := b.Features.clone()
	copied.Features = &features
	_, err := ResolveLayOnHands(&copied, sheet, target, healing, removePoison)
	return err
}
