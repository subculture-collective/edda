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
	FeatureLayOnHands = "lay-on-hands"
	// FeatureChannelDivinity is the Paladin's Channel Divinity (level 3): a
	// pool of uses shared by every class effect, two at levels 3 to 10 and
	// three from 11. A Short Rest regains one, a Long Rest all (#864). The
	// effects that spend a use are not played yet.
	FeatureChannelDivinity  = "channel-divinity"
	ChannelDivinityLevel    = 3
	FeatureAuraOfProtection = "aura-of-protection"
	FeatureRadiantStrikes   = "radiant-strikes"
	FeatureAuraOfCourage    = "aura-of-courage"
	FeatureRestoringTouch   = "restoring-touch"
	FeatureAuraExpansion    = "aura-expansion"
	// FeatureAuraOfDevotion is the Oath of Devotion's level 7 feature: you and
	// allies in your Aura of Protection are immune to Charmed (#879).
	FeatureAuraOfDevotion = "aura-of-devotion"
	// FeaturePaladinSpellcasting is the Spellcasting capability row.
	FeaturePaladinSpellcasting = "paladin-spellcasting"

	// PaladinExtraAttackLevel, AuraOfProtectionLevel, AuraOfCourageLevel,
	// RadiantStrikesLevel, RestoringTouchLevel and AuraExpansionLevel are the
	// Paladin levels that give those features.
	PaladinExtraAttackLevel = 5
	AuraOfProtectionLevel   = 6
	AuraOfCourageLevel      = 10
	// AuraOfDevotionLevel is the Paladin level of the Oath of Devotion's Aura
	// of Devotion.
	AuraOfDevotionLevel = 7
	RadiantStrikesLevel = 11
	RestoringTouchLevel = 14
	AuraExpansionLevel  = 18

	// LayOnHandsPerLevel is the pool's points per Paladin level, and
	// PoisonedRemovalCost the points that remove the Poisoned condition.
	LayOnHandsPerLevel  = 5
	PoisonedRemovalCost = 5
	// AuraRadiusFeet is the Aura of Protection's Emanation until Paladin level
	// 18, whose Emanation is AuraExpandedRadiusFeet instead (AuraRadius).
	AuraRadiusFeet         = 10
	AuraExpandedRadiusFeet = 30
	// RestoringTouchCost is the pool points one condition's removal costs; they
	// heal nothing.
	RestoringTouchCost = 5
	// RadiantStrikesSides is the extra damage die's sides.
	RadiantStrikesSides = 8
	// LayOnHandsTouchFeet is the reach of Lay On Hands.
	LayOnHandsTouchFeet = 5

	layOnHandsSource         = subclassCatalogue + "feature/paladin/lay-on-hands"
	channelDivinitySource    = subclassCatalogue + "feature/paladin/channel-divinity"
	paladinExtraAttackSource = subclassCatalogue + "feature/paladin/extra-attack"
	auraOfProtectionSource   = subclassCatalogue + "feature/paladin/aura-of-protection"
	radiantStrikesSource     = subclassCatalogue + "feature/paladin/radiant-strikes"
	restoringTouchSource     = subclassCatalogue + "feature/paladin/restoring-touch"
	auraOfCourageSource      = subclassCatalogue + "feature/paladin/aura-of-courage"
	auraExpansionSource      = subclassCatalogue + "feature/paladin/aura-expansion"
	paladinSpellcastingSrc   = subclassCatalogue + "feature/paladin/spellcasting"
)

// RestoringTouchConditions are the six conditions Restoring Touch may end
// (PDF p. 55). Restrained, Poisoned and the rest are not among them; Lay On
// Hands' own Poisoned removal is separate.
var RestoringTouchConditions = []string{ConditionBlinded, ConditionCharmed, ConditionDeafened, ConditionFrightened, ConditionParalyzed, ConditionStunned}

// AuraRadius is the Aura of Protection's Emanation radius for a Paladin of
// level: 10 feet, replaced (not added to) by 30 feet from level 18.
func AuraRadius(level int) int {
	if level >= AuraExpansionLevel {
		return AuraExpandedRadiusFeet
	}
	return AuraRadiusFeet
}

// LayOnHandsPool is the pool's capacity: 5 Hit Points of healing per Paladin
// level.
func LayOnHandsPool(level int) int {
	if level < 1 || level > 20 {
		return 0
	}
	return LayOnHandsPerLevel * level
}

// IsPaladinFixture reports a sheet projected from a Paladin.
func IsPaladinFixture(sheet *CharacterSheet) bool { return fixtureClassLevel(sheet, "paladin") > 0 }

// PaladinLevel is the Paladin's class level, or 0 for any other sheet.
func PaladinLevel(sheet *CharacterSheet) int { return fixtureClassLevel(sheet, "paladin") }

// PaladinAttacks is how many attacks a Paladin's Attack action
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
	// NoHealing is why the creature can't regain Hit Points, or "".
	NoHealing string
}

// LayOnHandsReceipt records one Lay On Hands use. Spent is the whole pool cost:
// Healed points of healing plus PoisonedRemovalCost for each removal, and the
// removal's points do not heal.
type LayOnHandsReceipt struct {
	RulesVersion  string `json:"rules_version"`
	Kind          string `json:"kind"`
	TargetID      string `json:"target_id"`
	Target        string `json:"target,omitempty"`
	Healing       int    `json:"healing"`
	RemovedPoison bool   `json:"removed_poisoned"`
	Spent         int    `json:"spent"`
	PoolBefore    int    `json:"pool_before"`
	PoolAfter     int    `json:"pool_after"`
	HPBefore      int    `json:"hp_before"`
	HPAfter       int    `json:"hp_after"`
	// Outcome says what the healing did for another creature.
	Outcome       string               `json:"outcome,omitempty"`
	PoisonedEnded *ConditionEndReceipt `json:"poisoned_ended,omitempty"`
	// RestoringEnded is each condition instance Restoring Touch ended, one
	// receipt each, in the order they were named.
	RestoringEnded []*ConditionEndReceipt `json:"restoring_ended,omitempty"`
	ConditionsPost Conditions             `json:"-"`
	SourceIDs      []string               `json:"source_ids"`
}

// LayOnHandsReason names why the sheet cannot use Lay On Hands, or "". The
// caller checks the turn and the Bonus Action.
func LayOnHandsReason(sheet *CharacterSheet) string {
	pool, _ := resourceUses(sheet, FeatureLayOnHands)
	switch {
	case !HasFeature(sheet, FeatureLayOnHands) || !IsPaladinFixture(sheet):
		return "Lay On Hands needs a Paladin."
	case sheet.HP.Value < 1:
		return "You need at least 1 Hit Point to use Lay On Hands."
	case pool < 1:
		return "The Lay On Hands pool is empty until you finish a Long Rest."
	}
	return ""
}

// LayOnHandsPlan is one Lay On Hands use: healing points, whether to remove
// the Poisoned condition and, from Paladin level 14 (Restoring Touch), the IDs
// of the instances of Blinded, Charmed, Deafened, Frightened, Paralyzed or
// Stunned to end. Each removal costs its own points and heals nothing.
type LayOnHandsPlan struct {
	Healing int
	Poison  bool
	Ends    []string
}

// Cost is the whole pool cost of the plan.
func (p LayOnHandsPlan) Cost() int {
	cost := p.Healing + RestoringTouchCost*len(p.Ends)
	if p.Poison {
		cost += PoisonedRemovalCost
	}
	return cost
}

// ResolveLayOnHands spends the pool on one touched creature: it restores
// healing Hit Points, capped at the target's maximum, and, when removePoison
// is set, removes the Poisoned condition for PoisonedRemovalCost more points
// that heal nothing. See ResolveLayOnHandsPlan for the rules.
func ResolveLayOnHands(b *Build, sheet *CharacterSheet, target LayOnHandsTarget, healing int, removePoison bool) (*LayOnHandsReceipt, error) {
	return ResolveLayOnHandsPlan(b, sheet, target, LayOnHandsPlan{Healing: healing, Poison: removePoison})
}

// ResolveLayOnHandsPlan spends the pool on one touched creature. The target
// must be alive and within touch, another creature may be dying, the pool must cover
// the whole cost, and every point must do something: healing past the maximum
// and removing a condition the target does not have are refused. Restoring
// Touch (Paladin level 14) ends exactly the named instances of its six
// conditions at RestoringTouchCost each, in the same receipt: another
// instance of the same condition, Restrained, Exhaustion and every other
// condition stay. It changes b's spent counter and returns the new conditions
// in ConditionsPost; nothing changes when it refuses.
func ResolveLayOnHandsPlan(b *Build, sheet *CharacterSheet, target LayOnHandsTarget, plan LayOnHandsPlan) (*LayOnHandsReceipt, error) {
	if reason := LayOnHandsReason(sheet); reason != "" || b == nil || b.Features == nil || b.Class != "paladin" {
		return nil, fmt.Errorf("Lay On Hands unavailable: %s", reason)
	}
	pool, _ := resourceUses(sheet, FeatureLayOnHands)
	cost := plan.Cost()
	switch {
	case target.ID == "" || target.HP < 0 || target.Self && target.HP < 1 || target.MaxHP < target.HP:
		return nil, fmt.Errorf("Lay On Hands needs a living creature")
	case !target.Self && (target.DistanceFeet == nil || *target.DistanceFeet > LayOnHandsTouchFeet || *target.DistanceFeet < 0):
		return nil, fmt.Errorf("Lay On Hands touches a creature within %d feet", LayOnHandsTouchFeet)
	case plan.Healing < 0 || (plan.Healing == 0 && !plan.Poison && len(plan.Ends) == 0):
		return nil, fmt.Errorf("Lay On Hands needs healing points or a condition removal")
	case len(plan.Ends) > 0 && (!HasFeature(sheet, FeatureRestoringTouch) || PaladinLevel(sheet) < RestoringTouchLevel):
		return nil, fmt.Errorf("Restoring Touch needs Paladin level %d", RestoringTouchLevel)
	case cost > pool:
		return nil, fmt.Errorf("the Lay On Hands pool has %d points, not the %d this costs", pool, cost)
	case plan.Healing > 0 && target.NoHealing != "":
		return nil, fmt.Errorf("%s", target.NoHealing)
	case plan.Healing > target.MaxHP-target.HP:
		return nil, fmt.Errorf("the creature is missing only %d Hit Points", target.MaxHP-target.HP)
	}
	r := &LayOnHandsReceipt{RulesVersion: "srd-5.2.1", Kind: FeatureLayOnHands, TargetID: target.ID, Healing: plan.Healing, Spent: cost, PoolBefore: pool, PoolAfter: pool - cost, HPBefore: target.HP, HPAfter: target.HP + plan.Healing, ConditionsPost: target.Conditions, SourceIDs: []string{layOnHandsSource}}
	if plan.Poison {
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
	for i, id := range plan.Ends {
		if slices.Contains(plan.Ends[:i], id) {
			return nil, fmt.Errorf("Restoring Touch names each condition instance once")
		}
		j := slices.IndexFunc(r.ConditionsPost.Instances, func(c ConditionInstance) bool { return c.ID == id })
		if j < 0 || !slices.Contains(RestoringTouchConditions, r.ConditionsPost.Instances[j].Condition) {
			return nil, fmt.Errorf("Restoring Touch ends only Blinded, Charmed, Deafened, Frightened, Paralyzed or Stunned that the creature has")
		}
		ended, err := ResolveConditionEnd(r.ConditionsPost, ConditionEndEvent{Source: restoringTouchSource, Conditions: []string{r.ConditionsPost.Instances[j].Condition}, InstanceID: id})
		if err != nil {
			return nil, err
		}
		r.RestoringEnded, r.ConditionsPost = append(r.RestoringEnded, ended), ended.After
		for _, source := range ended.SourceIDs {
			if !slices.Contains(r.SourceIDs, source) {
				r.SourceIDs = append(r.SourceIDs, source)
			}
		}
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
	// Devotion says the Paladin has the Oath of Devotion, whose Aura of
	// Devotion (level 7) makes the aura's members immune to Charmed.
	Devotion bool
}

// AuraBonus is the one Aura of Protection benefit a creature takes.
type AuraBonus struct {
	SourceID string `json:"source_id"`
	Bonus    int    `json:"bonus"`
}

// auraReaches reports whether the aura is active and covers the recipient:
// Paladin level 6 or more, not Incapacitated, the recipient the Paladin or its
// ally, and within the aura's radius (10 feet, or 30 from Paladin level 18).
// An unknown distance covers no one. Aura of Courage and every other feature
// that reads the Aura of Protection's membership calls this, so the expanded
// radius and an Incapacitated source reach them too.
func auraReaches(s AuraSource) bool {
	return s.ID != "" && s.Level >= AuraOfProtectionLevel && s.Level <= 20 && !s.Incapacitated && s.Ally && s.DistanceFeet != nil && *s.DistanceFeet >= 0 && *s.DistanceFeet <= AuraRadius(s.Level)
}

// CourageImmune reports whether a creature is immune to the Frightened
// condition through Aura of Courage (PDF p. 55): a Paladin of level 10 or more
// who is not Incapacitated has the Aura of Protection reach the creature, the
// Paladin itself or an ally. An enemy, a creature outside the radius, an
// Incapacitated Paladin's aura and an unknown distance give nothing.
func CourageImmune(sources []AuraSource) bool {
	return slices.ContainsFunc(sources, func(s AuraSource) bool { return s.Level >= AuraOfCourageLevel && auraReaches(s) })
}

// DevotionImmune reports whether a creature is immune to the Charmed condition
// through Aura of Devotion (PDF p. 56): an Oath of Devotion Paladin of level 7
// or more who is not Incapacitated has the Aura of Protection reach the
// creature, the Paladin itself or an ally. An enemy, a creature outside the
// radius, an Incapacitated Paladin's aura, an unknown distance and a Paladin of
// another oath give nothing.
func DevotionImmune(sources []AuraSource) bool {
	return slices.ContainsFunc(sources, func(s AuraSource) bool { return s.Devotion && s.Level >= AuraOfDevotionLevel && auraReaches(s) })
}

// SelfDevotion reports whether the Paladin's own Aura of Devotion covers it:
// the sheet has the feature and its conditions are known and not Incapacitated.
func SelfDevotion(sheet *CharacterSheet, conditions *Conditions) bool {
	if !HasFeature(sheet, FeatureAuraOfDevotion) || PaladinLevel(sheet) < AuraOfDevotionLevel {
		return false
	}
	source, ok := SelfAuraSource(sheet, conditions, "self")
	if !ok {
		return false
	}
	source.Devotion = true
	return DevotionImmune([]AuraSource{source})
}

// SuppressCharmed returns c as an immune creature in the aura sees it: its
// Charmed instances have no effect while it stays there. The instances are not
// deleted, so the creature is Charmed again, from the same source, when it
// leaves the aura and the source has not expired.
func SuppressCharmed(c Conditions) Conditions {
	if !c.Has(ConditionCharmed) {
		return c
	}
	out, _ := c.Without(func(i ConditionInstance) bool { return i.Condition == ConditionCharmed })
	return out
}

// SelfCourage reports whether the Paladin's own Aura of Courage covers it: the
// sheet has the feature and its conditions are known and not Incapacitated.
func SelfCourage(sheet *CharacterSheet, conditions *Conditions) bool {
	if !HasFeature(sheet, FeatureAuraOfCourage) || PaladinLevel(sheet) < AuraOfCourageLevel {
		return false
	}
	source, ok := SelfAuraSource(sheet, conditions, "self")
	return ok && CourageImmune([]AuraSource{source})
}

// SuppressFrightened returns c as an immune creature in the aura sees it: its
// Frightened instances have no effect while it stays there. The instances are
// not deleted from c, so the creature is Frightened again, with the original
// source, when it leaves the aura and the source has not expired.
func SuppressFrightened(c Conditions) Conditions {
	if !c.Has(ConditionFrightened) {
		return c
	}
	out, _ := c.Without(func(i ConditionInstance) bool { return i.Condition == ConditionFrightened })
	return out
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
// An entry that names a condition to end is not one of these.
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

// LayOnHandsEntry is a parsed choice with Restoring Touch's endings.
type LayOnHandsEntry struct {
	Healing int
	HealMax bool
	Poison  bool
	EndIDs  []string
}

// RestoringEndPrefix starts each Restoring Touch ending in an entry:
// "heal-3+end:blind-1+end:charm-2".
const RestoringEndPrefix = "end:"

// ParseLayOnHandsRestoring reads an entry that may also name condition
// instances for Restoring Touch to end. The grammar is an optional heal part
// ("heal-N" or "heal-max") followed by any of "poison" and
// "end:<instance id>", each once; an ID is not empty and holds no "+". The
// entry must ask for something.
func ParseLayOnHandsRestoring(entry string) (LayOnHandsEntry, bool) {
	var e LayOnHandsEntry
	parts := strings.Split(entry, "+")
	if len(parts) == 0 || entry == "" {
		return e, false
	}
	if heal := parts[0]; strings.HasPrefix(heal, "heal-") {
		n, h, _, ok := ParseLayOnHandsEntry(heal)
		if !ok {
			return LayOnHandsEntry{}, false
		}
		e.Healing, e.HealMax, parts = n, h, parts[1:]
	}
	for _, part := range parts {
		switch {
		case part == "poison" && !e.Poison:
			e.Poison = true
		case strings.HasPrefix(part, RestoringEndPrefix) && len(part) > len(RestoringEndPrefix) && !slices.Contains(e.EndIDs, strings.TrimPrefix(part, RestoringEndPrefix)):
			e.EndIDs = append(e.EndIDs, strings.TrimPrefix(part, RestoringEndPrefix))
		default:
			return LayOnHandsEntry{}, false
		}
	}
	return e, e.Healing > 0 || e.HealMax || e.Poison || len(e.EndIDs) > 0
}

// String writes the entry that ParseLayOnHandsRestoring reads.
func (e LayOnHandsEntry) String() string {
	var parts []string
	switch {
	case e.HealMax:
		parts = append(parts, LayOnHandsHealMax)
	case e.Healing > 0:
		parts = append(parts, fmt.Sprintf("heal-%d", e.Healing))
	}
	if e.Poison {
		parts = append(parts, "poison")
	}
	for _, id := range e.EndIDs {
		parts = append(parts, RestoringEndPrefix+id)
	}
	return strings.Join(parts, "+")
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

// LayOnHandsPlanOf turns an entry that may name Restoring Touch endings into
// the plan to resolve for target. "heal-max" heals the missing Hit Points, up
// to the pool left after every removal.
func LayOnHandsPlanOf(sheet *CharacterSheet, target LayOnHandsTarget, entry string) (LayOnHandsPlan, error) {
	e, ok := ParseLayOnHandsRestoring(entry)
	if !ok {
		return LayOnHandsPlan{}, fmt.Errorf("choose heal-N, heal-max, poison or end:<instance>, joined with +")
	}
	plan := LayOnHandsPlan{Healing: e.Healing, Poison: e.Poison, Ends: e.EndIDs}
	if e.HealMax {
		pool, _ := resourceUses(sheet, FeatureLayOnHands)
		plan.Healing = max(0, min(pool-plan.Cost(), target.MaxHP-target.HP))
	}
	return plan, nil
}

// CheckLayOnHands reports why ResolveLayOnHands would refuse, without changing
// b: a preview's check.
func CheckLayOnHands(b *Build, sheet *CharacterSheet, target LayOnHandsTarget, healing int, removePoison bool) error {
	return CheckLayOnHandsPlan(b, sheet, target, LayOnHandsPlan{Healing: healing, Poison: removePoison})
}

// CheckLayOnHandsPlan reports why ResolveLayOnHandsPlan would refuse, without
// changing b.
func CheckLayOnHandsPlan(b *Build, sheet *CharacterSheet, target LayOnHandsTarget, plan LayOnHandsPlan) error {
	if b == nil || b.Features == nil {
		return fmt.Errorf("Lay On Hands unavailable")
	}
	copied := *b
	features := b.Features.clone()
	copied.Features = &features
	_, err := ResolveLayOnHandsPlan(&copied, sheet, target, plan)
	return err
}

// ChannelDivinityUses is the Paladin's Channel Divinity uses at a class level:
// none before 3, two from 3 to 10, three from 11 (PDF pp. 53-55).
func ChannelDivinityUses(level int) int {
	switch {
	case level < ChannelDivinityLevel:
		return 0
	case level < 11:
		return 2
	}
	return 3
}
