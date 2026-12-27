package srd521

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// The class feature fixtures' Short and Long Rests (SRD 5.2.1 PDF pp. 185
// and 187; adapted, see Attribution). For a Short Rest the player confirms
// one completed hour of downtime and how many Hit Dice to spend. Edda rolls
// them one at a time and stops once HP is full. An active encounter blocks
// either rest: rolling Initiative interrupts it. A completed rest emits one
// recharge event, which Rage reads (RecoverRage).

// The recharge events a completed Short Rest and Long Rest emit.
const (
	RestCompleted     = "short-rest-completed"
	LongRestCompleted = "long-rest-completed"
)

// Long Rest entries: "" is an uninterrupted rest. "resumed-N" is a rest
// interrupted N times and resumed each time, which adds an hour per
// interruption. "stopped-after-N" is a rest abandoned after N whole hours,
// which gives a Short Rest's benefits instead.
const (
	longRestResumed = "resumed-"
	longRestStopped = "stopped-after-"
	// LongRestMaxResumes bounds the interruptions one confirmation records.
	LongRestMaxResumes = 8
)

// ParseLongRestEntry reads a Long Rest entry into its resumed interruptions
// and the hours after which it stopped.
func ParseLongRestEntry(entry string) (resumed, stopped int, ok bool) {
	parse := func(prefix string, low, high int) (int, bool) {
		n, err := strconv.Atoi(strings.TrimPrefix(entry, prefix))
		return n, err == nil && n >= low && n <= high && prefix+strconv.Itoa(n) == entry
	}
	switch {
	case entry == "":
		return 0, 0, true
	case strings.HasPrefix(entry, longRestResumed):
		resumed, ok = parse(longRestResumed, 1, LongRestMaxResumes)
		return resumed, 0, ok
	case strings.HasPrefix(entry, longRestStopped):
		stopped, ok = parse(longRestStopped, 1, 7)
		return 0, stopped, ok
	}
	return 0, 0, false
}

// LongRestWait is why a Long Rest can't start at now, or "": it needs 16
// hours after the last one finished.
func LongRestWait(last *int, now int) string {
	if last != nil && now-*last < 16*3600 {
		return "Wait 16 hours after your last Long Rest finished before starting another."
	}
	return ""
}

// FeatureLongRest completes one Long Rest for a class feature fixture under
// the caller's transaction: at least 8 hours, at least 6 of them asleep, or an
// Elf's 4 hours in a Trance. It needs at least 1 HP and 16 hours since the
// last one finished. A completed
// rest restores all HP and Hit Dice and emits LongRestCompleted. A rest
// stopped after at least one hour gives a Short Rest's benefits without
// spending Hit Dice, and emits RestCompleted. The caller restores a lowered Hit
// Point maximum and lowered ability scores and removes a level of Exhaustion. A
// character whose curse stops healing gets its Hit Dice and no Hit Points.
func FeatureLongRest(b *Build, sheet *CharacterSheet, entry, actionID string, now int) (*EffectReceipt, error) {
	if reason := RestCantripReason(sheet, LongRest, entry); reason != "" {
		return nil, fmt.Errorf("lineage cantrip refused: %s", reason)
	}
	entry, cantrip, _ := SplitRestCantrip(entry)
	if reason := RestResilienceReason(b, sheet, entry); reason != "" {
		return nil, fmt.Errorf("Fiendish Resilience refused: %s", reason)
	}
	entry, resilience, _ := SplitRestResilience(entry)
	if reason := RestBookReason(b, entry); reason != "" {
		return nil, fmt.Errorf("Book of Shadows refused: %s", reason)
	}
	entry, book, _ := SplitRestBook(entry)
	base, choices, parsed := ParseLongRestChoices(entry)
	resumed, stopped, ok := ParseLongRestEntry(base)
	last := restingLastLongRest(b)
	if last == nil || !restingFixture(sheet) || b.HitDieSides() == 0 || !parsed || !ok || actionID == "" || now < 0 {
		return nil, fmt.Errorf("unsupported Long Rest")
	}
	if sheet.HP.Value < 1 {
		return nil, fmt.Errorf("a Long Rest needs at least 1 Hit Point")
	}
	if reason := LongRestWait(*last, now); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if reason := LongRestStopReason(sheet, stopped); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	// The Wizard changes its spells as the rest finishes, so a refused choice
	// refuses the whole rest before anything changes.
	if err := applyLongRestChoices(b, sheet, choices); err != nil {
		return nil, fmt.Errorf("Long Rest spell change refused: %w", err)
	}
	r := &EffectReceipt{RulesVersion: "srd-5.2.1", Kind: LongRest, TimeBefore: now, HPBefore: sheet.HP.Value, HPAfter: sheet.HP.Value, HitDiceBefore: b.HitDice, Resumed: resumed, StoppedAfterHours: stopped, SourceIDs: []string{prefix + "rules-glossary/long-rest"}}
	if stopped > 0 {
		r.TimeAfter = now + stopped*3600
		r.Reason = fmt.Sprintf("The Long Rest stopped after %d hours, so it gives a Short Rest's benefits; no Hit Die was spent.", stopped)
		r.Recharge = &RechargeEvent{Event: RestCompleted, ActionID: actionID, CompletedAt: r.TimeAfter}
		r.SourceIDs = append(r.SourceIDs, prefix+"rules-glossary/short-rest")
	} else {
		r.TimeAfter = now + (LongRestHours(sheet)+resumed)*3600
		r.HPAfter = sheet.healed(sheet.MaxHP.Value)
		b.restoreHitDice(sheet)
		*last = &r.TimeAfter
		recovered := "all HP and Hit Dice recovered."
		if reason := sheet.NoHealing(); reason != "" {
			recovered = "all Hit Dice recovered. " + reason
		}
		r.Reason = "Completed an eight-hour Long Rest, at least six hours asleep; " + recovered
		if HasSpeciesTrait(sheet, TraitTrance) {
			r.Reason = "Completed a four-hour Long Rest in a Trance, awake throughout; " + recovered
			r.SourceIDs = append(r.SourceIDs, sheet.species.source())
		}
		if resumed > 0 {
			r.Reason = fmt.Sprintf("Completed a Long Rest resumed after %d interruptions, one extra hour each; ", resumed) + recovered
		}
		r.Recharge = &RechargeEvent{Event: LongRestCompleted, ActionID: actionID, CompletedAt: r.TimeAfter}
		r.SourceIDs = append(r.SourceIDs, prefix+"character/hit-dice")
	}
	if choices.druid() {
		if choices.FormDrop != "" {
			r.SourceIDs = append(r.SourceIDs, wildShapeSource)
			r.Reason += fmt.Sprintf(" Known Wild Shape form %s replaced by %s.", choices.FormDrop, choices.FormAdd)
		}
		if choices.Land != "" {
			r.SourceIDs = append(r.SourceIDs, circleLandSource)
			r.Reason += fmt.Sprintf(" The current land is %s.", choices.Land)
		}
	}
	if choices.wizard() {
		r.SourceIDs = append(r.SourceIDs, wizardSpellcastingSource)
		if len(choices.Prepare) > 0 {
			r.Reason += fmt.Sprintf(" Prepared spells changed to %s.", strings.Join(choices.Prepare, ", "))
		}
		if choices.Drop != "" {
			r.Reason += fmt.Sprintf(" Cantrip %s replaced by %s.", choices.Drop, choices.Add)
		}
		if choices.MasteryDrop != "" {
			r.Reason += fmt.Sprintf(" Spell Mastery spell %s replaced by %s.", choices.MasteryDrop, choices.MasteryAdd)
		}
	}
	r.HitDiceAfter = b.HitDice
	recoverOnRest(b, sheet, r)
	if err := applyRestBook(b, book, r); err != nil {
		return nil, err
	}
	if err := applyRestResilience(b, sheet, resilience, r); err != nil {
		return nil, err
	}
	if err := applyRestCantrip(b, sheet, cantrip, r); err != nil {
		return nil, err
	}
	return r, nil
}

// restingLastLongRest is where a fixture that rests saves its last Long
// Rest's finish: the class feature fixture or a Monk. It is nil
// for any other build.
func restingLastLongRest(b *Build) **int {
	switch {
	case b == nil:
		return nil
	case b.Features != nil:
		return &b.Features.LastLongRest
	case b.Monk != nil:
		return &b.Monk.LastLongRest
	case b.FeatSelection != nil:
		return &b.FeatSelection.LastLongRest
	}
	return nil
}

// RestedAt reports a character whose last Long Rest ended at campaign second now.
func RestedAt(b *Build, now int) bool {
	last := restingLastLongRest(b)
	return last != nil && *last != nil && **last == now
}

// recoverOnRest hands the rest's one recharge event to each feature that
// recovers on it.
func recoverOnRest(b *Build, sheet *CharacterSheet, r *EffectReceipt) {
	if r.Rage = RecoverRage(b, sheet, r.Recharge); r.Rage != nil {
		r.SourceIDs = append(r.SourceIDs, rageSource)
	}
	if r.RelentlessDC, r.PersistentRage = RecoverBarbarian(b, r.Recharge); r.RelentlessDC != nil {
		r.SourceIDs = append(r.SourceIDs, relentlessRageSource)
	}
	if r.PersistentRage {
		r.SourceIDs = append(r.SourceIDs, persistentRageSource)
	}
	r.recoverClassResources(b, sheet)
	if r.Focus, r.Wholeness = RecoverMonk(b, sheet, r.Recharge); r.Focus != nil {
		r.SourceIDs = append(r.SourceIDs, monksFocusSource)
	}
	if r.Wholeness != nil {
		r.SourceIDs = append(r.SourceIDs, wholenessOfBodySource)
	}
	if changes := recoverInitiate(b, sheet, r.Recharge); len(changes) > 0 {
		r.Recovered = append(r.Recovered, changes...)
		r.SourceIDs = append(r.SourceIDs, initiateSource)
	}
	if change := recoverFate(b, r.Recharge); change != nil {
		r.Recovered = append(r.Recovered, *change)
		r.SourceIDs = append(r.SourceIDs, fateSource)
	}
	if change := recoverMetabolism(b, sheet, r.Recharge); change != nil {
		r.Recovered = append(r.Recovered, *change)
		r.SourceIDs = append(r.SourceIDs, metabolismSource)
	}
}

// recoverClassResources applies the rest's recharge event to the class's use
// counters and slots and records what changed.
func (r *EffectReceipt) recoverClassResources(b *Build, sheet *CharacterSheet) {
	_, level := hitDiceResource(sheet)
	r.Recovered = RecoverClassResources(b, sheet, r.Recharge)
	r.SourceIDs = append(r.SourceIDs, ClassResourceSources(b, level, r.Recovered)...)
}

// hitDiceResource is the sheet's remaining Hit Dice and the character's level, which is
// also its maximum of them unless it is in a host.
func hitDiceResource(sheet *CharacterSheet) (current, level int) {
	for _, r := range sheet.Resources {
		if r.ID == "hit-dice" {
			return r.Current, cmp.Or(sheet.levels, r.Maximum)
		}
	}
	return 0, 0
}

// CharacterLevel is the level that a sheet's features go by.
func CharacterLevel(sheet *CharacterSheet) int { return cmp.Or(sheet.total, hitDiceLevel(sheet)) }

// mostHitDice is how many Hit Dice a Long Rest leaves the character with.
func mostHitDice(sheet *CharacterSheet) int {
	for _, r := range sheet.Resources {
		if r.ID == "hit-dice" {
			return r.Maximum
		}
	}
	return 0
}

// RechargeEvent is the single event a completed rest publishes. Features that
// recover on a rest consume it; the rest itself recovers no feature use.
type RechargeEvent struct {
	Event       string `json:"event"`
	ActionID    string `json:"action_id"`
	CompletedAt int    `json:"completed_at"`
}

// HitDiceEntry is a Short Rest entry spending n Hit Dice.
func HitDiceEntry(n int) string { return fmt.Sprintf("hit-dice-%d", n) }

// ParseHitDiceEntry reads a Short Rest entry that only spends Hit Dice; ""
// spends none.
func ParseHitDiceEntry(entry string) (int, bool) {
	spend, restore, ok := ParseShortRestEntry(entry)
	return spend, ok && restore == 0
}

// RestoreEntry is the part of a Short Rest entry that regains n Sorcery Points
// with Sorcerous Restoration.
func RestoreEntry(n int) string { return fmt.Sprintf("restore-%d", n) }

// ParseShortRestEntry reads a Short Rest entry: "", "hit-dice-N", "restore-M"
// or "hit-dice-N+restore-M". It returns the Hit Dice spent and the Sorcery
// Points to regain. A character with several classes names dice of another size
// than its first class's as "hit-dice-d6-N", after the others.
func ParseShortRestEntry(entry string) (spend, restore int, ok bool) {
	pools, restore, ok := parseShortRest(entry)
	for _, p := range pools {
		spend += p.Dice
	}
	return spend, restore, ok
}

// RestHitDice are the Hit Dice that a Short Rest entry spends, by size.
func RestHitDice(entry string) []HitDicePool {
	pools, _, _ := parseShortRest(entry)
	return pools
}

func parseShortRest(entry string) (pools []HitDicePool, restore int, ok bool) {
	if entry == "" {
		return nil, 0, true
	}
	for _, part := range strings.Split(entry, "+") {
		switch {
		case strings.HasPrefix(part, "hit-dice-d"):
			size, count, _ := strings.Cut(strings.TrimPrefix(part, "hit-dice-d"), "-")
			sides, err := strconv.Atoi(size)
			n, bad := strconv.Atoi(count)
			if err != nil || bad != nil || n < 1 || sides < 1 || (HitDicePool{sides, n}).entry() != part ||
				slices.ContainsFunc(pools, func(p HitDicePool) bool { return p.Sides == sides }) {
				return nil, 0, false
			}
			pools = append(pools, HitDicePool{sides, n})
		case strings.HasPrefix(part, "hit-dice-") && len(pools) == 0:
			n, err := strconv.Atoi(strings.TrimPrefix(part, "hit-dice-"))
			if err != nil || n < 1 || HitDiceEntry(n) != part {
				return nil, 0, false
			}
			pools = append(pools, HitDicePool{0, n})
		case strings.HasPrefix(part, "restore-") && restore == 0:
			n, err := strconv.Atoi(strings.TrimPrefix(part, "restore-"))
			if err != nil || n < 1 || RestoreEntry(n) != part {
				return nil, 0, false
			}
			restore = n
		default:
			return nil, 0, false
		}
	}
	return pools, restore, entry == shortRestEntry(pools, restore)
}

// shortRestEntry is the one canonical spelling of a Short Rest entry.
func shortRestEntry(pools []HitDicePool, restore int) string {
	var parts []string
	for _, p := range pools {
		parts = append(parts, p.entry())
	}
	if restore > 0 {
		parts = append(parts, RestoreEntry(restore))
	}
	return strings.Join(parts, "+")
}

// FeatureHitDie is the class feature fixture's Hit Die size, or 0.
func FeatureHitDie(class string) int {
	for _, level := range featureFixtureLevels[class] {
		return level.hitDie
	}
	return creationChoiceClasses[class].hitDie
}

// restingFixture reports a sheet that rests through FeatureShortRest and
// FeatureLongRest: a class feature fixture or the feat selection fixture.
func restingFixture(sheet *CharacterSheet) bool {
	return IsClassFeatureFixture(sheet) || IsFeatSelectionFixture(sheet)
}

// FeatureShortRest completes one Short Rest for a class feature fixture under
// the caller's transaction. It needs at least 1 HP.
func FeatureShortRest(b *Build, sheet *CharacterSheet, entry, actionID string, now int, dice Dice) (*EffectReceipt, error) {
	if reason := RestResilienceReason(b, sheet, entry); reason != "" {
		return nil, fmt.Errorf("Fiendish Resilience refused: %s", reason)
	}
	// Fiendish Resilience's choice always comes last.
	entry, resilience, _ := SplitRestResilience(entry)
	if reason := RestBookReason(b, entry); reason != "" {
		return nil, fmt.Errorf("Book of Shadows refused: %s", reason)
	}
	entry, book, _ := SplitRestBook(entry)
	entry, arcane, arcaneOK := ParseShortRestArcaneRecovery(entry)
	if !arcaneOK {
		return nil, fmt.Errorf("unsupported Arcane Recovery choice")
	}
	entry, natural, naturalOK := ParseShortRestNaturalRecovery(entry)
	if !naturalOK {
		return nil, fmt.Errorf("unsupported Short Rest")
	}
	base, memorize, parsed := ParseShortRestMemorize(entry)
	spend, restore, ok := ParseShortRestEntry(base)
	ok = ok && parsed
	if restingLastLongRest(b) == nil || !restingFixture(sheet) || b.HitDieSides() == 0 || !ok || actionID == "" || now < 0 {
		return nil, fmt.Errorf("unsupported Short Rest")
	}
	if sheet.HP.Value < 1 {
		return nil, fmt.Errorf("a Short Rest needs at least 1 Hit Point")
	}
	pools, err := b.restHitDice(RestHitDice(base))
	if err != nil {
		return nil, err
	}
	if reason := HitDiceReason(sheet, spend); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if spend > 0 && dice == nil {
		return nil, fmt.Errorf("dice source required")
	}
	if restore > 0 {
		if reason := restorationReason(b, sheet, restore); reason != "" {
			return nil, fmt.Errorf("Sorcerous Restoration unavailable: %s", reason)
		}
	}
	if reason := NaturalRecoveryRecoverReason(b, sheet, natural); reason != "" {
		return nil, fmt.Errorf("Natural Recovery unavailable: %s", reason)
	}
	if reason := ArcaneRecoveryRecoverReason(b, sheet, arcane); reason != "" {
		return nil, fmt.Errorf("Arcane Recovery unavailable: %s", reason)
	}
	// The Wizard studies its book as the rest finishes, so a refused swap
	// refuses the whole rest before anything changes.
	if reason := MemorizeReason(b, sheet, entry); reason != "" {
		return nil, fmt.Errorf("Memorize Spell refused: %s", reason)
	}
	r := &EffectReceipt{RulesVersion: "srd-5.2.1", Kind: ShortRest, TimeBefore: now, TimeAfter: now + 3600, HPBefore: sheet.HP.Value, HPAfter: sheet.HP.Value, HitDiceBefore: b.HitDice, SourceIDs: []string{prefix + "rules-glossary/short-rest", prefix + "character/hit-dice"}}
	if err := spendRestHitDice(b, sheet, pools, r, dice); err != nil {
		return nil, err
	}
	r.Reason = fmt.Sprintf("Completed one-hour Short Rest; spent %s Hit Dice.", hitDiceSpent(b, len(r.HealingDice), pools))
	if len(r.HealingDice) < spend {
		r.Reason += " HP reached its maximum, so the rest were kept."
	}
	r.Recharge = &RechargeEvent{Event: RestCompleted, ActionID: actionID, CompletedAt: r.TimeAfter}
	recoverOnRest(b, sheet, r)
	if restore > 0 {
		applySorcerousRestoration(b, sheet, restore, r)
	}
	if len(natural) > 0 {
		applyNaturalRecovery(b, sheet, natural, r)
		total := 0
		for _, l := range natural {
			total += l
		}
		r.Reason += fmt.Sprintf(" Natural Recovery: recovered %d expended spell slot(s) of combined level %d.", len(natural), total)
	}
	if len(arcane) > 0 {
		applyArcaneRecovery(b, sheet, arcane, r)
		r.Reason += fmt.Sprintf(" Arcane Recovery: studied your spellbook and recovered %d expended spell slot(s).", len(arcane))
	}
	if memorize != (MemorizeSwap{}) {
		if err := MemorizeSpell(b, LevelIn(sheet, "wizard"), memorize.Old, memorize.New); err != nil {
			return nil, fmt.Errorf("Memorize Spell refused: %w", err)
		}
		r.SourceIDs = append(r.SourceIDs, memorizeSpellSource)
		r.Reason += fmt.Sprintf(" Memorized %s in place of %s.", memorize.New, memorize.Old)
	}
	if err := applyRestBook(b, book, r); err != nil {
		return nil, err
	}
	if err := applyRestResilience(b, sheet, resilience, r); err != nil {
		return nil, err
	}
	return r, nil
}

// HitDiceReason is why spending Hit Dice would give the character nothing, or "".
func HitDiceReason(sheet *CharacterSheet, spend int) string {
	if reason := sheet.NoHealing(); reason != "" && spend > 0 {
		return reason + " Rest without spending Hit Dice."
	}
	return ""
}

// spendRestHitDice records only actual Hit Dice rolled, with no recovery or elapsed time.
func spendRestHitDice(b *Build, sheet *CharacterSheet, pools []HitDicePool, r *EffectReceipt, dice Dice) error {
	constitution := sheet.Abilities["constitution"].Modifier.Value
	for _, p := range pools {
		for range p.Dice {
			if r.HPAfter >= sheet.MaxHP.Value {
				break
			}
			v := sheet.HitDice(dice).Intn(p.Sides)
			if v < 0 || v >= p.Sides {
				return fmt.Errorf("invalid d%d", p.Sides)
			}
			r.HealingDice = append(r.HealingDice, v+1)
			b.spendHitDie(p.Sides)
			r.HPAfter = min(sheet.MaxHP.Value, r.HPAfter+sheet.HitDieHeals(max(1, v+1+constitution)))
		}
	}
	r.HitDiceAfter = b.HitDice
	return nil
}
