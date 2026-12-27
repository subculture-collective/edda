package srd521

import (
	"fmt"
	"slices"
)

// The failed roll window (SRD 5.2.1 PDF pp. 31-35, 48, 63, 87-88 and Rules
// Glossary p. 183; adapted, see Attribution): some features act on the
// character's own ability check or attack roll once it is known to have
// failed. Edda opens the window on the player's own turn in an encounter, for
// a missed weapon attack and a failed Hide or Escape check, the rolls whose
// outcome the player is told. The miss or failure has no effect yet; the
// player chooses one of:
//
//   - bardic-inspiration: roll the Bardic Inspiration die the character holds
//     and add it. The die is expended when rolled.
//   - peerless-skill: a College of Lore Bard of level 14 expends a Bardic
//     Inspiration use, rolls its own die and adds it. On a roll that still
//     fails the use is not expended.
//   - tactical-mind: a Fighter adds 1d10 to a failed ability check. Second
//     Wind is spent only if the check then succeeds.
//   - dark-ones-own-luck: a Fiend Patron Warlock adds 1d10 to a failed ability
//     check. It spends one use.
//   - boon-of-fate: Improve Fate adds 2d4. It spends the one use.
//   - boon-of-combat-prowess: Peerless Aim turns a missed attack into a hit, a
//     natural 1 too. It comes back at the start of the character's next turn.
//   - stroke-of-luck: the Rogue of level 20 turns the d20 into a 20. On an
//     attack roll that is a Critical Hit. It spends the use.
//   - heroic-inspiration: reroll the one d20 and use the new roll, even if it
//     is lower. It spends Heroic Inspiration.
//   - accept: the failure stands. Nothing is rolled or spent.
//
// One choice closes the window. A natural 1 on an attack roll misses whatever
// is added, so the features that add a number are not offered for it.

const (
	// RollChoice is the action kind that settles the window.
	RollChoice = "combat-roll-choice"
	// RollAttack and RollCheck are the kinds of failed roll.
	RollAttack = "attack"
	RollCheck  = "check"

	// The window's choices.
	RollInspiration = "bardic-inspiration"
	RollPeerless    = FeaturePeerlessSkill
	RollTactical    = FeatureTacticalMind
	RollOwnLuck     = FailedSaveOwnLuck
	RollFate        = FeatBoonOfFate
	RollProwess     = FeatBoonOfCombatProwess
	RollLuck        = FeatureStrokeOfLuck
	RollHeroic      = "heroic-inspiration"
	RollAccept      = "accept"

	// FeaturePeerlessSkill is the College of Lore's level 14 feature and
	// FeatureTacticalMind the Fighter's level 2 feature.
	FeaturePeerlessSkill = "peerless-skill"
	FeatureTacticalMind  = TacticalMind
	PeerlessSkillLevel   = 14
	peerlessSkillSource  = prefix + "bard/college-of-lore/peerless-skill"
	tacticalMindSource   = prefix + "fighter/tactical-mind"
)

// RollFacts are the trusted facts the choices read besides the sheet: the
// Bardic Inspiration die the character holds at campaign second Now and
// whether it holds Heroic Inspiration. Aims says that Peerless Aim has not been
// used since the start of the character's last turn in a fight.
type RollFacts struct {
	Held   *HeldInspiration
	Now    int
	Heroic bool
	Aims   bool
}

// FailedRoll is the roll the window holds: its kind, the kept d20, whether
// exactly one d20 was rolled, and the total.
type FailedRoll struct {
	Kind   string
	Die    int
	Single bool
	Total  int
	// LuckUsed says a Halfling's Luck already rerolled a die of this roll.
	LuckUsed bool
	// Least is what a lower d20 counts as (Reliable Talent) and Score what a
	// lower total counts as (Indomitable Might); 0 is neither. Short is how far
	// the rolled total was below Score.
	Least, Score, Short int
}

// with is the total with another d20 and an added number.
func (r FailedRoll) with(die, added int) int {
	total := r.Total - r.Short - max(r.Die, r.Least) + max(die, r.Least) + added
	if r.Score > 0 {
		return max(total, r.Score)
	}
	return total
}

// RollOptions are the choices a character has on its own failed roll, in a
// fixed order, ending with accept. It returns nil when no feature applies, so
// no window opens.
func RollOptions(sheet *CharacterSheet, roll FailedRoll, f RollFacts) []string {
	if sheet == nil || (roll.Kind != RollAttack && roll.Kind != RollCheck) || roll.Die < 1 || roll.Die > 20 {
		return nil
	}
	// A natural 1 on an attack roll misses whatever is added to it.
	adds := roll.Kind == RollCheck || roll.Die != 1
	var options []string
	if adds && f.Held.Live(f.Now) {
		options = append(options, RollInspiration)
	}
	if current, _ := BardicInspirationUsesLeft(sheet); adds && HasFeature(sheet, FeaturePeerlessSkill) && sheet.HP.Value >= 1 && current >= 1 {
		options = append(options, RollPeerless)
	}
	if current, _ := SecondWindUsesLeft(sheet); roll.Kind == RollCheck && hasTacticalMind(sheet) && current >= 1 {
		options = append(options, RollTactical)
	}
	if left, _ := DarkOnesOwnLuckUses(sheet); roll.Kind == RollCheck && HasFeature(sheet, FeatureDarkOnesOwnLuck) && left > 0 {
		options = append(options, RollOwnLuck)
	}
	if adds && FateReason(sheet) == "" {
		options = append(options, RollFate)
	}
	if roll.Kind == RollAttack && f.Aims && PeerlessAimReason(sheet, false) == "" {
		options = append(options, RollProwess)
	}
	if StrokeOfLuckReason(sheet) == "" {
		options = append(options, RollLuck)
	}
	if f.Heroic && roll.Single {
		options = append(options, RollHeroic)
	}
	if len(options) == 0 {
		return nil
	}
	return append(options, RollAccept)
}

// RollChoiceReceipt records what the chosen feature did to the failed roll.
// It never states a hidden DC or Armor Class.
type RollChoiceReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	Roll         string `json:"roll"`
	Choice       string `json:"choice"`
	// Die is the sides of an added die and Rolls its faces.
	Die   int   `json:"die,omitempty"`
	Rolls []int `json:"rolls,omitempty"`
	// GivenBy is the Bard who gave a held Bardic Inspiration die.
	GivenBy string `json:"given_by,omitempty"`
	// OriginalDie is the kept d20; NewDie the d20 that replaced it.
	OriginalDie int `json:"original_d20"`
	NewDie      int `json:"new_d20,omitempty"`
	// CountsAs is what Reliable Talent makes of a lower NewDie.
	CountsAs int `json:"new_d20_counts_as,omitempty"`
	// Luck records the 1 a Halfling's Luck rerolled when Heroic Inspiration's
	// new d20 showed it; NewDie is the final face.
	Luck    *LuckReroll `json:"luck,omitempty"`
	Before  int         `json:"total_before"`
	After   int         `json:"total_after"`
	Success bool        `json:"success"`
	// Critical says the natural attack roll meets the source threshold.
	Critical bool `json:"critical,omitempty"`
	// Spent says the feature's die or use was spent.
	Spent     bool     `json:"spent"`
	SourceIDs []string `json:"source_ids"`
}

// ResolveRollChoice applies the chosen feature to the failed roll against
// target, the DC or Armor Class the server holds. An attack roll's natural 1
// misses and its natural 20 hits. The caller saves what Spent says and
// applies the outcome.
func ResolveRollChoice(sheet *CharacterSheet, roll FailedRoll, target int, choice string, f RollFacts, dice Dice) (*RollChoiceReceipt, error) {
	options := RollOptions(sheet, roll, f)
	if choice != RollAccept && !slices.Contains(options, choice) {
		return nil, fmt.Errorf("that choice is not available for this roll")
	}
	if roll.Kind != RollAttack && roll.Kind != RollCheck {
		return nil, fmt.Errorf("unsupported roll")
	}
	r := &RollChoiceReceipt{RulesVersion: "srd-5.2.1", Kind: RollChoice, Roll: roll.Kind, Choice: choice, OriginalDie: roll.Die, Before: roll.Total, After: roll.Total, SourceIDs: []string{}}
	add := func(sides, count int) error {
		if dice == nil {
			return fmt.Errorf("dice required")
		}
		r.Die = sides
		added := 0
		for range count {
			face := dice.Intn(sides)
			if face < 0 || face >= sides {
				return fmt.Errorf("invalid die")
			}
			r.Rolls = append(r.Rolls, face+1)
			added += face + 1
		}
		r.After = roll.with(roll.Die, added)
		return nil
	}
	turn := func(die int) {
		r.NewDie, r.Spent, r.After = die, true, roll.with(die, 0)
		if die < roll.Least {
			r.CountsAs = roll.Least
		}
	}
	switch choice {
	case RollAccept:
	case RollInspiration:
		if err := add(f.Held.Die, 1); err != nil {
			return nil, err
		}
		r.GivenBy, r.Spent = f.Held.GivenBy, true
		r.SourceIDs = append(r.SourceIDs, bardicInspirationUseSource)
	case RollPeerless:
		_, level := hitDiceResource(sheet)
		if err := add(BardicInspirationDie(level), 1); err != nil {
			return nil, err
		}
		r.SourceIDs = append(r.SourceIDs, peerlessSkillSource, bardicInspirationSource)
	case RollTactical:
		if err := add(10, 1); err != nil {
			return nil, err
		}
		r.SourceIDs = append(r.SourceIDs, tacticalMindSource, secondWindSource)
	case RollOwnLuck:
		if err := add(10, 1); err != nil {
			return nil, err
		}
		r.Spent = true
		r.SourceIDs = append(r.SourceIDs, darkOnesOwnLuckSource)
	case RollFate:
		if err := add(4, 2); err != nil {
			return nil, err
		}
		r.Spent = true
		r.SourceIDs = append(r.SourceIDs, fateSource)
	case RollProwess:
		r.Spent = true
		r.SourceIDs = append(r.SourceIDs, prowessSource)
	case RollLuck:
		turn(20)
		r.SourceIDs = append(r.SourceIDs, strokeOfLuckSource)
	case RollHeroic:
		faces, luck, err := rollD20s(1, roller{lucky: HasLuck(sheet) && !roll.LuckUsed}, dice)
		if err != nil {
			return nil, err
		}
		turn(faces[0])
		r.Luck = luck
		r.SourceIDs = append(r.SourceIDs, heroicInspirationSource)
	}
	die := roll.Die
	if r.NewDie != 0 {
		die = r.NewDie
	}
	r.Success = r.After >= target
	if roll.Kind == RollAttack {
		minimum := ChampionCriticalMinimum(sheet)
		r.Critical = naturalCritical(die, minimum)
		r.Success = r.Critical || (die != 1 && r.After >= target) || choice == RollProwess
		if r.Critical && die < 20 {
			r.SourceIDs = append(r.SourceIDs, championCriticalSource(minimum))
		}
	}
	// Peerless Skill and Tactical Mind spend their use only on a success.
	if (choice == RollPeerless || choice == RollTactical) && r.Success {
		r.Spent = true
	}
	return r, nil
}

// ApplyRollChoiceToCheck returns the check with the choice applied: the new
// d20 or added dice, the new total and the outcome.
func ApplyRollChoiceToCheck(check CheckReceipt, r *RollChoiceReceipt) CheckReceipt {
	next := check
	next.Dice = slices.Clone(check.Dice)
	next.SourceIDs = append(slices.Clone(check.SourceIDs), r.SourceIDs...)
	if r.NewDie != 0 {
		for i := range next.Dice {
			if next.Dice[i].Kept {
				next.Dice[i].Value = r.NewDie
			}
		}
		next.ReliableTalent = nil
		if r.CountsAs != 0 {
			next.ReliableTalent = &ReplacedDie{Rolled: r.NewDie, Used: r.CountsAs}
		}
	}
	if m := next.IndomitableMight; m != nil && r.After > m.Score {
		next.IndomitableMight = nil
	}
	if r.Luck != nil {
		next.Luck = r.Luck
	}
	next.Total, next.Outcome = r.After, "failure"
	if r.Success {
		next.Outcome = "success"
	}
	return next
}

// FailedCheckRoll describes a failed check of the character for the window. It
// needs one known kept d20.
func FailedCheckRoll(sheet *CharacterSheet, check CheckReceipt) (FailedRoll, bool) {
	kept, die := 0, 0
	for _, d := range check.Dice {
		if d.Sides == 20 && d.Kept {
			kept, die = kept+1, d.Value
		}
	}
	if check.Kind != AbilityCheck || check.Outcome != "failure" || check.AutomaticFailure != "" || kept != 1 {
		return FailedRoll{}, false
	}
	roll := FailedRoll{Kind: RollCheck, Die: die, Single: len(check.Dice) == 1, Total: check.Total, LuckUsed: check.Luck != nil}
	if sheet == nil {
		return roll, true
	}
	rolled := Check{Kind: check.Kind, Ability: check.Ability, Skill: check.Skill, trainedTool: hasTerm(check.Modifier, prefix+"character/tool-proficiency")}
	if reliableTalentApplies(sheet, rolled, check.Modifier) {
		roll.Least = reliableTalentLeast
	}
	if check.Ability == "strength" && HasFeature(sheet, FeatureIndomitableMight) {
		roll.Score = sheet.Abilities["strength"].Score
	}
	if m := check.IndomitableMight; m != nil {
		roll.Short = m.Score - m.RolledTotal
	}
	return roll, true
}

// MissedAttackRoll describes a missed attack roll for the window.
func MissedAttackRoll(attack *AttackReceipt) (FailedRoll, bool) {
	if attack == nil || attack.Outcome != "miss" || attack.Die < 1 || attack.Die > 20 {
		return FailedRoll{}, false
	}
	return FailedRoll{Kind: RollAttack, Die: attack.Die, Single: len(attack.D20s) == 0, Total: attack.Total, LuckUsed: attack.Luck != nil}, true
}

// WeaponDamageModifier is what a weapon hit adds to its dice, as
// ResolveWeaponAttack, or ResolveLightAttack for light, computes it.
func WeaponDamageModifier(sheet *CharacterSheet, w Weapon, facts IncomingAttack, light bool) int {
	modifier := sheet.Abilities[attackAbility(sheet, w, facts)].Modifier.Value
	if light && !HasFeat(sheet, "two-weapon-fighting") {
		modifier = min(0, modifier)
	}
	if facts.MagicWeapon > 0 {
		modifier += MagicWeaponTerm(facts.MagicWeapon, facts.MagicItem).Value
	}
	return modifier + w.Damage.Flat + sheet.BowItem(w).Value
}

// HitAfterRollChoice turns a missed weapon attack into the hit the choice
// made: the new d20 and total, and the weapon's damage dice (doubled on a
// Critical Hit) plus damageModifier. criticalOnHit is the target fact that
// makes any hit a Critical Hit, as on the original roll.
func HitAfterRollChoice(attack *AttackReceipt, r *RollChoiceReceipt, w Weapon, damageModifier int, criticalOnHit string, dice Dice) error {
	if attack == nil || r == nil || !r.Success || attack.Outcome != "miss" || dice == nil {
		return fmt.Errorf("a missed attack the choice turned into a hit is required")
	}
	if r.NewDie != 0 {
		attack.Die = r.NewDie
	}
	if r.Luck != nil {
		attack.Luck = r.Luck
	}
	attack.Total = r.After
	attack.Outcome = "hit"
	count := w.Damage.Dice
	if r.Critical || criticalOnHit != "" {
		count *= 2
		attack.Outcome = "critical-hit"
	}
	if !r.Critical && criticalOnHit != "" {
		attack.AutoCritical = criticalOnHit
		attack.SourceIDs = append(attack.SourceIDs, prefix+"rules-glossary/unconscious")
	}
	attack.DamageModifier = damageModifier
	attack.Damage = damageModifier
	attack.DamageDice = []int{}
	for i := 0; i < count && w.Damage.Sides > 0; i++ {
		face := dice.Intn(w.Damage.Sides)
		if face < 0 || face >= w.Damage.Sides {
			return fmt.Errorf("invalid damage die")
		}
		attack.DamageDice = append(attack.DamageDice, face+1)
		attack.Damage += face + 1
	}
	attack.Damage = max(0, attack.Damage)
	attack.SourceIDs = append(attack.SourceIDs, r.SourceIDs...)
	return nil
}

// RollChoiceLabel names a choice for narration.
func RollChoiceLabel(choice string) string {
	switch choice {
	case RollInspiration:
		return "Bardic Inspiration"
	case RollPeerless:
		return "Peerless Skill"
	case RollTactical:
		return "Tactical Mind"
	case RollOwnLuck:
		return "Dark One’s Own Luck"
	case RollFate:
		return "Improve Fate"
	case RollProwess:
		return "Peerless Aim"
	case RollLuck:
		return "Stroke of Luck"
	case RollHeroic:
		return "Heroic Inspiration"
	}
	return "accept the failure"
}

// Note narrates the choice; it never states a hidden DC or Armor Class.
func (r *RollChoiceReceipt) Note() string {
	failed := map[string]string{RollAttack: "missed attack roll", RollCheck: "failed check"}[r.Roll]
	outcome := map[bool]string{true: "succeeds", false: "still fails"}[r.Success]
	if r.Roll == RollAttack {
		outcome = map[bool]string{true: "hits", false: "still misses"}[r.Success]
		if r.Critical {
			outcome = "is a Critical Hit"
		}
	}
	switch r.Choice {
	case RollAccept:
		return fmt.Sprintf("You accept the %s (total %d).", failed, r.Before)
	case RollProwess:
		return fmt.Sprintf("Peerless Aim turns the %s (total %d) into a hit. It can't be used again until the start of your next turn.", failed, r.Before)
	case RollLuck, RollHeroic:
		counts := ""
		if r.CountsAs != 0 {
			counts = fmt.Sprintf(" (counts as %d)", r.CountsAs)
		}
		return fmt.Sprintf("%s on the %s: the d20 %d becomes %d%s, total %d to %d; it %s.", RollChoiceLabel(r.Choice), failed, r.OriginalDie, r.NewDie, counts, r.Before, r.After, outcome)
	}
	note := fmt.Sprintf("%s on the %s: %s added, total %d to %d; it %s.", RollChoiceLabel(r.Choice), failed, rollFaces(r.Rolls, r.Die), r.Before, r.After, outcome)
	if (r.Choice == RollPeerless || r.Choice == RollTactical) && !r.Spent {
		note += " Nothing is spent."
	}
	return note
}

func rollFaces(rolls []int, sides int) string {
	out := ""
	for i, f := range rolls {
		if i > 0 {
			out += " + "
		}
		out += fmt.Sprint(f)
	}
	return fmt.Sprintf("%s (%dd%d)", out, len(rolls), sides)
}
