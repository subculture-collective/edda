package srd521

import "fmt"

const (
	EndConcentration = "concentration-end"
	WaitMinute       = "wait-minute"
	ShortRest        = "rest-short"
	LongRest         = "rest-long"
)

// Concentration identifies one caster-owned effect. Absolute campaign seconds
// survive reloads; the action ID identifies precisely which effect was removed.
type Concentration struct {
	BlessSlot   int    `json:"bless_slot,omitempty"`
	RecipientID string `json:"recipient_id,omitempty"`
	// RecipientIDs are the one to three creatures one Bless cast affects.
	RecipientIDs  []string `json:"recipient_ids,omitempty"`
	ID            string   `json:"id"`
	Spell         string   `json:"spell"`
	CastSlotLevel int      `json:"cast_slot_level,omitempty"`
	// SpellLabel is the spell's name, set only on data sent to clients.
	// Saved state leaves it empty.
	SpellLabel string `json:"spell_label,omitempty"`
	StartedAt  int    `json:"started_at"`
	ExpiresAt  int    `json:"expires_at"`
	// Choice is the skill of Guidance or the damage type of Resistance.
	Choice string `json:"choice,omitempty"`
	// ReducedTurn is the turn in which Resistance last reduced damage.
	ReducedTurn string `json:"reduced_turn,omitempty"`
	// SpiritGuardians holds that spell's committed operands and designation.
	SpiritGuardians *SpiritGuardiansEffect `json:"spirit_guardians,omitempty"`
	// Extended marks a spell Extended Spell lengthened: Advantage on the saves
	// that keep its concentration.
	Extended bool `json:"extended,omitempty"`
	// ItemDC and ItemAttack are the save DC and attack bonus of the item the
	// spell was cast from, which its later saves and attacks keep.
	ItemDC     int `json:"item_dc,omitempty"`
	ItemAttack int `json:"item_attack,omitempty"`
}

// EffectReceipt is a public, saved account of timing, costs and required checks.
type EffectReceipt struct {
	ActionSurgeBefore int            `json:"action_surge_before,omitempty"`
	ActionSurgeAfter  int            `json:"action_surge_after,omitempty"`
	RulesVersion      string         `json:"rules_version"`
	Kind              string         `json:"kind"`
	Mechanic          string         `json:"mechanic,omitempty"`
	Reason            string         `json:"reason"`
	Before            *Concentration `json:"before,omitempty"`
	After             *Concentration `json:"after,omitempty"`
	TimeBefore        int            `json:"time_before"`
	TimeAfter         int            `json:"time_after"`
	SlotsBefore       int            `json:"slots_before"`
	SlotsAfter        int            `json:"slots_after"`
	HPBefore          int            `json:"hp_before"`
	HPAfter           int            `json:"hp_after"`
	HitDiceBefore     int            `json:"hit_dice_before"`
	HitDiceAfter      int            `json:"hit_dice_after"`
	HealingDie        int            `json:"healing_die,omitempty"`
	// Scroll is the reading of the Spell Scroll the spell was cast from.
	Scroll *ScrollReceipt `json:"scroll,omitempty"`
	// WeaponMastery records the confirmed new selection after replacement.
	WeaponMastery []string `json:"weapon_mastery,omitempty"`
	// HunterChoice records the replacement made on a completed rest.
	HunterChoice *HunterChoiceChange `json:"hunter_choice,omitempty"`
	// HealingDice are the Hit Dice a class feature fixture's Short Rest
	// rolled, in order.
	HealingDice []int `json:"healing_dice,omitempty"`
	// Recharge is the one event a completed class feature fixture rest emits.
	Recharge *RechargeEvent `json:"recharge,omitempty"`
	// Rage is the Rage uses that event recovered.
	Rage *UsesChange `json:"rage,omitempty"`
	// RelentlessDC is the Relentless Rage DC the event reset, and
	// PersistentRage says a Long Rest made Persistent Rage's Initiative
	// recovery available again.
	RelentlessDC   *UsesChange `json:"relentless_rage_dc,omitempty"`
	PersistentRage bool        `json:"persistent_rage_restored,omitempty"`
	// Recovered is the other class resources and spell slots it recovered.
	Recovered []ResourceChange `json:"recovered,omitempty"`
	// Focus and Wholeness are the Monk's Focus Points and Wholeness of Body
	// uses that event recovered.
	Focus     *UsesChange `json:"focus,omitempty"`
	Wholeness *UsesChange `json:"wholeness_of_body,omitempty"`
	// Resumed counts the interruptions a Long Rest resumed after, one extra
	// hour each. StoppedAfterHours is the hours an abandoned Long Rest lasted;
	// it gave a Short Rest's benefits instead.
	Resumed           int `json:"resumed,omitempty"`
	StoppedAfterHours int `json:"stopped_after_hours,omitempty"`
	// Resilience is the damage type Fiendish Resilience chose as the rest
	// finished, and ResilienceBefore the type it replaced.
	Resilience       string `json:"fiendish_resilience,omitempty"`
	ResilienceBefore string `json:"fiendish_resilience_before,omitempty"`
	// Book is the Book of Shadows the rest conjured as it finished.
	Book *BookReceipt `json:"book_of_shadows,omitempty"`
	// TempHPRemoved is the Temporary Hit Points a completed Long Rest ended.
	TempHPRemoved int `json:"temporary_hp_removed,omitempty"`
	// Exhaustion is the Exhaustion level a completed rest removed.
	Exhaustion *ExhaustionReceipt `json:"exhaustion,omitempty"`
	// RaiseDead is the change a completed Long Rest made to a revived
	// character's penalty.
	RaiseDead *RaiseDeadChange `json:"raise_dead_penalty,omitempty"`
	// ItemRecharges are the wand charges the dawns the rest passed gave back.
	ItemRecharges []ItemRecharge `json:"item_recharges,omitempty"`
	Check         *CheckReceipt  `json:"check,omitempty"`
	SourceIDs     []string       `json:"source_ids"`
}

func IsLifecycle(kind string) bool {
	return kind == EndConcentration || kind == WaitMinute || kind == ShortRest || kind == LongRest
}

// endFeatureConcentration ends a created character's Concentration, which it
// can do at any time without an action. The receipt shows the slots left at
// the level the spell was cast with.
func endFeatureConcentration(b *Build, sheet *CharacterSheet, entry string, now int) (*EffectReceipt, error) {
	c := b.Casting.Concentration
	if sheet == nil || sheet.HP.Value <= 0 || now < 0 || entry != "" {
		return nil, fmt.Errorf("no %s concentration to end", ConcentrationLabel(c.Spell))
	}
	level := max(1, c.CastSlotLevel)
	switch c.Spell {
	case ScryingSpell, MisleadSpell, SummonDragonSpell, EyebiteSpell:
		level = max(5, c.CastSlotLevel)
	case ClairvoyanceSpell:
		level = 3
	case FlamingSphereSpell:
		level = max(2, c.CastSlotLevel)
	case EnthrallSpell:
		level = PactSlotLevel(WarlockLevel(sheet))
	}
	left, _ := resourceUses(sheet, fmt.Sprintf("spell-slot-%d", level))
	reason := ConcentrationLabel(c.Spell) + " concentration ended voluntarily; no action or slot cost."
	if c.Spell == ClairvoyanceSpell {
		reason = "Clairvoyance sensor concentration ended voluntarily; no action or slot cost."
	}
	b.Casting.Concentration = nil
	if b.Casting.SpellCohort != nil {
		b.Casting.SpellCohort.Locate = nil
	}
	return &EffectReceipt{RulesVersion: "srd-5.2.1", Kind: EndConcentration, Before: c, TimeBefore: now, TimeAfter: now, SlotsBefore: left, SlotsAfter: left, HPBefore: sheet.HP.Value, HPAfter: sheet.HP.Value, HitDiceBefore: b.HitDice, HitDiceAfter: b.HitDice, SourceIDs: []string{prefix + "rules-glossary/concentration", SourceID(c.Spell)}, Reason: reason}, nil
}

// Lifecycle mutates a detached build under the caller's transaction. Rest means
// explicitly confirmed uninterrupted downtime; interruptions are not simulated.
func Lifecycle(b *Build, sheet *CharacterSheet, kind, entry, actionID string, now int, dice Dice) (*EffectReceipt, error) {
	if b != nil && b.Class == "fighter" && b.Features == nil && b.FeatSelection == nil {
		return RestActionSurge(b, sheet, kind, entry, now)
	}
	if kind == EndConcentration && entry == "" && (CanDismissMajorImage(b, sheet, now) || CanDismissSilentImage(b, sheet, now)) {
		return DismissMajorImage(b, sheet, now), nil
	}
	if b != nil && (b.Features != nil || b.FeatSelection != nil) && b.Casting != nil && b.Casting.Concentration != nil && kind == EndConcentration {
		return endFeatureConcentration(b, sheet, entry, now)
	}
	if b != nil && (b.Features != nil || b.Monk != nil || b.FeatSelection != nil) {
		switch kind {
		case ShortRest:
			return FeatureShortRest(b, sheet, entry, actionID, now, dice)
		case LongRest:
			return FeatureLongRest(b, sheet, entry, actionID, now)
		}
		return nil, fmt.Errorf("this character can take only a Short or Long Rest")
	}
	if b == nil || (b.Class != "cleric" && !isCohortBuild(b)) || b.Casting == nil || sheet == nil || sheet.Spellcasting == nil || sheet.HP.Value <= 0 || now < 0 {
		return nil, fmt.Errorf("conscious supported caster and campaign clock required")
	}
	// The Spirit Guardians fixture has no rest, preparation or other casting.
	if IsSpiritGuardiansFixture(sheet) && kind != EndConcentration && kind != WaitMinute {
		return nil, fmt.Errorf("unsupported action for the isolated Spirit Guardians fixture")
	}
	if IsSpellCohortFixture(sheet) && kind != EndConcentration && kind != WaitMinute {
		return nil, fmt.Errorf("unsupported action for the isolated spell cohort fixture")
	}
	c := b.Casting
	r := &EffectReceipt{RulesVersion: "srd-5.2.1", Kind: kind, Before: c.Concentration, TimeBefore: now, TimeAfter: now, SlotsBefore: c.SlotsLeft(), SlotsAfter: c.SlotsLeft(), HPBefore: sheet.HP.Value, HPAfter: sheet.HP.Value, HitDiceBefore: b.HitDice, HitDiceAfter: b.HitDice, SourceIDs: []string{prefix + "rules-glossary/concentration"}}
	switch kind {
	case SpellCast:
		if entry != "shield-of-faith" || !c.ShieldPrepared || !c.Focus || !c.Verbal || !c.Somatic || c.Slots <= 0 || actionID == "" {
			return nil, fmt.Errorf("Shield of Faith or slot unavailable")
		}
		c.Concentration = &Concentration{ID: actionID, Spell: "shield-of-faith", CastSlotLevel: 1, StartedAt: now, ExpiresAt: now + 600}
		c.Slots--
		r.Reason = "Shield of Faith on self; +2 AC; one level 1 slot and Bonus Action."
		r.SourceIDs = append(r.SourceIDs, prefix+"spells/shield-of-faith", prefix+"cleric/spellcasting")
	case EndConcentration:
		if entry != "" || c.Concentration == nil {
			return nil, fmt.Errorf("no concentration to end")
		}
		c.Concentration = nil
		if c.SpellCohort != nil {
			c.SpellCohort.Locate = nil
		}
		r.Reason = "Concentration ended voluntarily; no action or slot cost."
	case WaitMinute:
		if entry != "" {
			return nil, fmt.Errorf("unsupported wait")
		}
		r.TimeAfter += 60
		r.Reason = "One minute of quiet downtime elapsed."
	case ShortRest:
		if entry != "" && entry != "hit-die" {
			return nil, fmt.Errorf("unsupported rest choice")
		}
		r.TimeAfter += 3600
		r.Reason = "Uninterrupted one-hour Short Rest; no spell slots recovered."
		r.SourceIDs = append(r.SourceIDs, prefix+"rules-glossary/short-rest")
		if entry == "hit-die" {
			if b.HitDice < 1 || dice == nil {
				return nil, fmt.Errorf("no Hit Die available")
			}
			v := sheet.HitDice(dice).Intn(8)
			if v < 0 || v >= 8 {
				return nil, fmt.Errorf("invalid d8")
			}
			r.HealingDie = v + 1
			b.HitDice--
			r.HPAfter = min(sheet.MaxHP.Value, r.HPBefore+sheet.HitDieHeals(max(0, v+1+sheet.Abilities["constitution"].Modifier.Value)))
		}
	case LongRest:
		if entry != "" || (c.LastLongRest != nil && now-*c.LastLongRest < 16*3600) {
			return nil, fmt.Errorf("wait 16 hours after the previous Long Rest before starting another")
		}
		r.TimeAfter += 8 * 3600
		c.LastLongRest = &r.TimeAfter
		c.Slots = 2
		b.HitDice = 1
		c.Concentration = nil
		if c.Choices != nil {
			c.Choices.FeatUses = 1
		}
		r.HPAfter = sheet.MaxHP.Value
		r.Reason = "Uninterrupted eight-hour Long Rest, including six hours of sleep; HP, Hit Die, Cleric slots and recorded Magic Initiate use recovered."
		r.SourceIDs = append(r.SourceIDs, prefix+"rules-glossary/long-rest", prefix+"cleric/spellcasting", prefix+"feats/magic-initiate")
	default:
		return nil, fmt.Errorf("unsupported lifecycle action")
	}
	if c.Concentration != nil && c.Concentration.ExpiresAt <= r.TimeAfter {
		r.Reason += " " + ConcentrationLabel(c.Concentration.Spell) + " expired."
		c.Concentration = nil
	}
	r.After = c.Concentration
	r.SlotsAfter = c.SlotsLeft()
	r.HitDiceAfter = b.HitDice
	return r, nil
}

// ConcentrationDamage resolves one damage instance through
// ResolveConcentrationEvents and returns its receipt, or nil when no save or
// ending applies.
func ConcentrationDamage(b *Build, sheet *CharacterSheet, damage, hp, now int, dice Dice) (*EffectReceipt, error) {
	receipts, err := ResolveConcentrationEvents(b, sheet, []ConcentrationEvent{{Kind: ConcentrationDamageSource, SourceID: "damage", Damage: damage, HPAfter: hp}}, now, dice)
	if err != nil || len(receipts) == 0 {
		return nil, err
	}
	return receipts[0], nil
}

// FaithACTerm is the fixed source-attributed Shield of Faith AC bonus.
func FaithACTerm() Term { return term("Shield of Faith", 2, "spells/shield-of-faith") }
