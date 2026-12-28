package srd521

import (
	"fmt"
	"slices"
	"strings"
)

const MartialAttack = "martial-attack"

// AttackReceipt describes supported ordinary weapon and fixture attacks.
// It never contains a target's private stats or raw stored properties.
type AttackReceipt struct {
	RulesVersion   string `json:"rules_version"`
	Kind           string `json:"kind"`
	Weapon         string `json:"weapon"`
	TargetID       string `json:"target_id"`
	Target         string `json:"target"`
	Die            int    `json:"die"`
	Modifier       Value  `json:"modifier"`
	Total          int    `json:"total"`
	Outcome        string `json:"outcome"`
	DamageDice     []int  `json:"damage_dice"`
	DamageModifier int    `json:"damage_modifier"`
	Damage         int    `json:"damage"`
	// Softened names what turned a Critical Hit into this normal hit, or "".
	Softened   string   `json:"softened,omitempty"`
	DamageType string   `json:"damage_type"`
	SourceIDs  []string `json:"source_ids"`
	// Missile says what a foe's ranged attack roll threw or shot: MissileWeapon or
	// MissileOther.
	Missile string `json:"missile,omitempty"`
	// WindWall says a Wind Wall turned the missile aside: an automatic miss.
	WindWall bool `json:"wind_wall,omitempty"`
	// FoeExtra are a roster foe's further damage parts (the Ghoul's Necrotic
	// damage after its Piercing): parts of the same instance, not included in
	// DamageModifier. Damage is what the target took once the whole instance
	// has applied.
	FoeExtra []FoeDamage `json:"foe_extra,omitempty"`
	// FormHit is what a Beast form's hit put on the target beyond damage.
	FormHit *FormHit `json:"form_hit,omitempty"`
	// SaveRider is the saving throw the hit forces (the Ghoul's Claw).
	SaveRider *FoeSaveRider `json:"save_rider,omitempty"`
	// RageDamage is the Rage Damage included in DamageModifier and Damage.
	RageDamage int `json:"rage_damage,omitempty"`
	// BrutalStrike and Frenzy are extra damage dice included in Damage.
	BrutalStrike *ExtraDamage `json:"brutal_strike,omitempty"`
	Frenzy       *ExtraDamage `json:"frenzy,omitempty"`
	// Stun is the Monk's Stunning Strike on this weapon hit, and Focus the
	// Focus Point it spent.
	Stun  *StunningStrikeReceipt `json:"stun,omitempty"`
	Focus *FocusSpend            `json:"focus,omitempty"`
	// RadiantStrikes is the Paladin's extra Radiant damage: a separate damage
	// part, not included in Damage.
	RadiantStrikes *ExtraDamage `json:"radiant_strikes,omitempty"`
	TrueStrike     *ExtraDamage `json:"true_strike,omitempty"`
	// Scroll is the Spell Scroll True Strike was cast from, and TrueStrikeLevel
	// the level its Radiant dice are read at.
	Scroll          *ScrollReceipt       `json:"scroll,omitempty"`
	TrueStrikeLevel int                  `json:"true_strike_level,omitempty"`
	Reduce          *ReduceDamageReceipt `json:"reduce,omitempty"`
	// Enlarge is the extra 1d4 an enlarged weapon or Unarmed Strike dealt on a
	// hit (spell_coverage5.go), in the attack's own damage type.
	Enlarge *ExtraDamage `json:"enlarge,omitempty"`
	// Resized is what Enlarge or Reduce on a foe or an ally changed about the damage of
	// its hit. It is included in Damage.
	Resized *ResizedDamage `json:"resized,omitempty"`
	// MinorElementals is the extra Acid, Cold, Fire or Lightning damage a hit
	// inside a live Conjure Minor Elementals Emanation dealt, a separate damage
	// instance.
	MinorElementals *ExtraDamage `json:"minor_elementals,omitempty"`
	// DivineFavor is a live Divine Favor's extra Radiant damage on a weapon
	// hit, also its own damage part (divine_smite.go).
	DivineFavor *ExtraDamage `json:"divine_favor,omitempty"`
	// SneakAttack is the Rogue's Sneak Attack dice included in Damage.
	SneakAttack *ExtraDamage `json:"sneak_attack,omitempty"`
	// CunningStrike is the Rogue's Cunning Strike on this hit.
	CunningStrike *CunningStrikeReceipt `json:"cunning_strike,omitempty"`
	// DivineStrike is the Cleric's extra damage: a separate damage part, not
	// included in Damage.
	DivineStrike *ExtraDamage `json:"divine_strike,omitempty"`
	// ColossusSlayer is the Hunter's extra 1d8 damage of the weapon's type: a
	// separate damage part, not included in Damage.
	ColossusSlayer *ExtraDamage `json:"colossus_slayer,omitempty"`
	// Poison is the extra damage of Basic Poison on the weapon or its ammunition.
	Poison *ExtraDamage `json:"poison,omitempty"`
	// HordeBreaker is the Hunter's second attack with the same weapon against a
	// different creature near the first (horde_breaker.go in the engine).
	HordeBreaker *AttackReceipt `json:"horde_breaker,omitempty"`
	// SuperiorPrey is Superior Hunter's Prey's extra damage to a second creature.
	SuperiorPrey *SuperiorPrey `json:"superior_hunters_prey,omitempty"`
	// Lifedrinker is the extra 1d6 a Warlock's pact weapon hit dealt, and
	// LifedrinkerHealed the Hit Points a Hit Die it spent restored.
	Lifedrinker *ExtraDamage `json:"lifedrinker,omitempty"`
	// EldritchSmite is the Force damage a Warlock's Eldritch Smite dealt with
	// the Pact Magic slot of level EldritchSmiteSlot it expended, and
	// EldritchSmiteProne says the smite knocked the target Prone.
	EldritchSmite      *ExtraDamage `json:"eldritch_smite,omitempty"`
	EldritchSmiteSlot  int          `json:"eldritch_smite_slot,omitempty"`
	EldritchSmiteProne bool         `json:"eldritch_smite_prone,omitempty"`
	// HurlThroughHell is the Fiend Patron's Hurl Through Hell on this hit.
	HurlThroughHell *HurlReceipt `json:"hurl_through_hell,omitempty"`
	// KnockOut is set when the hit would have dropped its target and the
	// attacker chose to knock it out instead (knock_out.go).
	KnockOut *KnockOutReceipt `json:"knock_out,omitempty"`
	// Overwhelming is the Boon of Irresistible Offense's extra damage on a
	// natural 20: a separate damage part, not included in Damage.
	Overwhelming *ExtraDamage `json:"overwhelming_strike,omitempty"`
	// WeaponItem is what a named magic weapon did with this attack
	// (weapon_items.go). Its damage parts are not included in Damage.
	WeaponItem *WeaponItemReceipt `json:"weapon_item,omitempty"`
	// Shot is the magic ammunition of this attack and what it did. Its damage is not
	// included in Damage.
	Shot *MagicShot `json:"shot,omitempty"`
	// Answered is what a feature did to the missed roll while the action waited.
	Answered          *RollChoiceReceipt `json:"answered,omitempty"`
	LifedrinkerHealed int                `json:"lifedrinker_healed,omitempty"`
	// GreatWeaponFighting records the weapon dice whose 1s and 2s counted as 3s
	// (Raw is what was rolled); SavageAttacker the two rolls of a hit that
	// used the feat. Both are included in Damage.
	GreatWeaponFighting *WeaponDamageRoll      `json:"great_weapon_fighting,omitempty"`
	SavageAttacker      *SavageAttackerReceipt `json:"savage_attacker,omitempty"`
	// PrimalStrike is the Druid's extra damage: a separate damage part, not
	// included in Damage (elemental_fury.go).
	PrimalStrike *ExtraDamage `json:"primal_strike,omitempty"`
	// PotentSpellcasting is the Wisdom modifier a Druid cantrip's damage
	// includes (elemental_fury.go).
	PotentSpellcasting int `json:"potent_spellcasting,omitempty"`
	// SpellModifier is the spellcasting ability modifier a spell adds to its
	// damage (Flame Blade); a Critical Hit doesn't double it.
	SpellModifier int `json:"spell_modifier,omitempty"`
	// AgonizingBlast is the Charisma modifier Agonizing Blast added to the
	// chosen Warlock cantrip's damage, included in Damage.
	AgonizingBlast int `json:"agonizing_blast,omitempty"`
	// SpellBonus is what Empowered Evocation or Elemental Affinity added to the
	// damage of this spell attack. LeapDice are the d8s an Overchanneled
	// Chromatic Orb leaps on; its damage dice all show an 8.
	SpellBonus int   `json:"spell_bonus,omitempty"`
	LeapDice   []int `json:"leap_dice,omitempty"`
	// UncannyDodge records the Rogue's Reaction that halved this hit.
	UncannyDodge *HalvedDamage `json:"uncanny_dodge,omitempty"`
	// HuntersMark is the extra Force damage of a hit on the marked creature. It
	// is a separate damage instance and is not included in Damage.
	HuntersMark *ExtraDamage `json:"hunters_mark,omitempty"`
	// Hex is the extra Necrotic damage of a hit on the cursed creature, a
	// separate damage instance as well.
	Hex *ExtraDamage `json:"hex,omitempty"`
	// BestowCurse is the extra Necrotic damage of a hit on a creature cursed
	// with Bestow Curse's necrotic curse, a separate damage instance too.
	BestowCurse *ExtraDamage `json:"bestow_curse,omitempty"`

	// Advantage and Disadvantage list the durable facts that granted each.
	// When only one applies, D20s holds both rolled dice and Die the kept one
	// (higher for Advantage, lower for Disadvantage). When both apply they
	// cancel: one d20 is rolled and D20s is empty.
	Advantage    []string `json:"advantage,omitempty"`
	Disadvantage []string `json:"disadvantage,omitempty"`
	D20s         []int    `json:"d20s,omitempty"`
	// Luck records the 1 a Halfling's Luck rerolled; Die and D20s hold the new
	// face.
	Luck *LuckReroll `json:"luck,omitempty"`
	// Condition records a size-gated condition outcome on a hit: "prone-applied",
	// "already-prone", "size-exempt" or "prone-immune". It is empty when no condition applies.
	Condition string `json:"condition,omitempty"`
	// AutoCritical names the target fact that made this hit a Critical Hit,
	// such as an Unconscious target within 5 feet.
	AutoCritical string `json:"auto_critical,omitempty"`
	// Bless is the attacker's Bless d4, included in Total. It does not change
	// the natural 1 and natural 20 rules.
	Bless *BlessRoll `json:"bless,omitempty"`
	// Bane is the d4 a Bane on the attacker subtracts from Total, under the
	// same rules.
	Bane *BlessRoll `json:"bane,omitempty"`
	// Inspiration is the Bardic Inspiration die a creature added to its missed roll,
	// included in Total.
	Inspiration *InspirationRoll `json:"inspiration,omitempty"`
	// Enfeebled is the d8 Ray of Enfeeblement subtracted from the damage roll;
	// Damage is what remains.
	Enfeebled *DamagePenalty `json:"enfeebled,omitempty"`
	// Resistance names the target's halving of this damage; Damage is what
	// the target takes after it.
	Resistance *ResistanceReceipt `json:"resistance,omitempty"`
	// ZeroHP records what this attack's damage did at or to 0 HP.
	ZeroHP *ZeroHPReceipt `json:"zero_hp,omitempty"`
	// Defense names the target's stat block Vulnerability or Immunity that
	// changed the damage, and UndeadFortitude a Zombie's save against dropping
	// to 0 Hit Points (summons.go).
	Defense         string                  `json:"defense,omitempty"`
	UndeadFortitude *UndeadFortitudeReceipt `json:"undead_fortitude,omitempty"`
	// Mastery records the weapon's mastery property, when the attacker uses one.
	Mastery *MasteryReceipt `json:"mastery,omitempty"`
	// Deflect records the target's Deflect Attacks Reaction against this hit.
	Deflect *DeflectReceipt `json:"deflect,omitempty"`
	// CuttingWords records the target's Cutting Words Reaction against this roll.
	CuttingWords *CuttingWordsReceipt `json:"cutting_words,omitempty"`
	// Shield records the target's Shield Reaction against this hit.
	Shield *ShieldReceipt `json:"shield,omitempty"`
	// RollChoice is the feature the attacker chose on its missed roll
	// (roll_window.go).
	RollChoice *RollChoiceReceipt `json:"roll_choice,omitempty"`
	// Fate records the target's Improve Fate penalty to this roll.
	Fate *FateReceipt `json:"improve_fate,omitempty"`
	// MirrorImage records the d6s a target's Mirror Image duplicates rolled
	// against this hit, and FireShield the eruption a Fire Shield dealt the
	// attacker for it.
	MirrorImage *MirrorImageReceipt `json:"mirror_image,omitempty"`
	FireShield  *FireShieldEruption `json:"fire_shield,omitempty"`
	// HolyAura is the save the target's Holy Aura forced on the attacker for
	// this hit.
	HolyAura *FoeSaveRider `json:"holy_aura,omitempty"`
}

// IncomingAttack lists the durable target facts that change an attack against
// it: reasons for Advantage and Disadvantage, and the reason a hit is a
// Critical Hit (an Unconscious target within 5 feet).
type IncomingAttack struct {
	// Only the physical attack entry points set this from the authorized
	// Champion projection. Spell and opponent rolls leave it unset.
	championCriticalMinimum int
	// lucky is set the same way for a Halfling's own attack roll (Luck).
	lucky         bool
	Advantage     []string
	Disadvantage  []string
	CriticalOnHit string
	// AttackerBless names the live Bless cast on the attacking creature.
	AttackerBless string
	// AttackerBane names the live Bane cast on the attacking creature.
	AttackerBane string
	// Held is the attacking creature's Bardic Inspiration die, or nil.
	Held *HeldDie `json:"-"`
	// MagicWeapon is the attacking weapon's bonus from a live Magic Weapon
	// spell, or its own when MagicItem names the magic item's family.
	MagicWeapon int
	MagicItem   string
	// Shot is the piece of magic ammunition the attack shoots, or nil.
	Shot *MagicShot
	// SacredWeapon is a live Sacred Weapon's bonus to this weapon's attack
	// rolls only (never its damage).
	SacredWeapon int
	// SpellAbility is the ability a live Shillelagh has the attack and damage
	// rolls use in place of Strength, or "".
	SpellAbility string
	// PactWeapon says the weapon is the attacker's bonded Pact of the Blade
	// weapon: proficiency, and Charisma when it is higher.
	PactWeapon bool
	// Sundering is a Sundering Blow's bonus to this attack roll by another
	// creature against the Barbarian's target.
	Sundering int
	// By is who makes the roll. A feature of the acting character may answer its
	// own miss, and Improve Fate or Cutting Words another creature's roll
	// (held_rolls.go).
	By Roller
	// WindWall says the missile crosses a Wind Wall and so misses.
	WindWall bool
	// NoCritical names what turns a Critical Hit against the target into a normal
	// hit, or "".
	NoCritical string
	// Struck is what the attacker's stat block asks about the target.
	Struck StruckCreature
	// Shaped is the character that attacks with a Beast's stat block, whose
	// Exhaustion lowers the roll, or nil.
	Shaped *CharacterSheet
}

// MagicWeaponTerm is a weapon's bonus to attack and damage: from the Magic
// Weapon spell, or its own as a magic item of this family. The spell needs a
// nonmagical weapon, so no weapon has both.
func MagicWeaponTerm(bonus int, item string) Term {
	if item != "" {
		return term("Magic item", bonus, "items/"+item)
	}
	return term("Magic Weapon", bonus, "spells/magic-weapon")
}

// LongswordModifier uses Fighter martial proficiency and Strength.
func LongswordModifier(sheet *CharacterSheet) Value {
	return derived(term("Strength", sheet.Abilities["strength"].Modifier.Value, "character/ability-modifiers"), term("Fighter martial weapon proficiency", sheet.Proficiency.Value, "fighter/core-traits"))
}

// ResolveLongsword handles an ordinary attack with no mastery, conditions,
// resistance or other situational effects. Callers must validate that scope.
func ResolveLongsword(sheet *CharacterSheet, armorClass int, dice Dice) (*AttackReceipt, error) {
	return ResolveLongswordRoll(sheet, armorClass, nil, nil, dice)
}

// ResolveLongswordRoll is ResolveLongsword with the durable facts that give
// the roll Advantage or Disadvantage, such as the attacker's Prone condition.
func ResolveLongswordRoll(sheet *CharacterSheet, armorClass int, advantage, disadvantage []string, dice Dice) (*AttackReceipt, error) {
	return ResolveLongswordAgainst(sheet, armorClass, IncomingAttack{Advantage: advantage, Disadvantage: disadvantage}, dice)
}

// ResolveLongswordAgainst is ResolveLongswordRoll with every durable fact that
// changes the attack, including the attacker's Bless. It is the shared weapon
// attack with the Longsword in one hand.
func ResolveLongswordAgainst(sheet *CharacterSheet, armorClass int, facts IncomingAttack, dice Dice) (*AttackReceipt, error) {
	w, ok := LookupWeapon("longsword")
	if !ok {
		return nil, fmt.Errorf("the pinned Weapons table is unreadable")
	}
	return ResolveWeaponAttack(sheet, w, armorClass, facts, dice)
}

// ResolveFixtureUnarmed resolves the declared Strength 10, proficiency +2 NPC
// fixture. Its ordinary Unarmed Strike deals 1 bludgeoning damage on a hit.
func ResolveFixtureUnarmed(armorClass int, dice Dice) (*AttackReceipt, error) {
	return ResolveFixtureUnarmedAgainst(armorClass, IncomingAttack{}, dice)
}

// ResolveFixtureUnarmedAgainst is ResolveFixtureUnarmed against a target whose
// durable facts change the attack. A Critical Hit adds no damage: the strike
// has no damage dice to double.
func ResolveFixtureUnarmedAgainst(armorClass int, target IncomingAttack, dice Dice) (*AttackReceipt, error) {
	if armorClass < 1 || dice == nil {
		return nil, fmt.Errorf("target and dice required")
	}
	return resolveAttackRoll("srd-5.2.1", "Unarmed Strike", derived(term("Attack proficiency", 2, "d20-tests/attack-rolls")), 1, 0, "bludgeoning", armorClass, target, dice)
}

// resolveAttackRoll rolls two d20s when only Advantage or only Disadvantage
// names a reason, keeping the higher or lower die. Neither stacks: several
// reasons still roll twice. When both name a reason they cancel and one d20
// is rolled, however many reasons each side has. A hit is a Critical Hit on
// a 20 or when target.CriticalOnHit names a reason.
func resolveAttackRoll(version, weapon string, modifier Value, damageModifier, damageDie int, damageType string, armorClass int, target IncomingAttack, dice Dice) (*AttackReceipt, error) {
	return resolveAttackRollN(version, weapon, modifier, damageModifier, 1, damageDie, damageType, armorClass, target, dice)
}

// resolveAttackRollN is resolveAttackRoll with damageCount dice of damageDie
// sides, such as a Greatsword's 2d6. A Critical Hit doubles the count.
func resolveAttackRollN(version, weapon string, modifier Value, damageModifier, damageCount, damageDie int, damageType string, armorClass int, target IncomingAttack, dice Dice) (*AttackReceipt, error) {
	advantage, disadvantage := target.Advantage, target.Disadvantage
	count := 1
	if (len(advantage) > 0) != (len(disadvantage) > 0) {
		count = 2
	}
	faces, luck, err := rollD20s(count, roller{lucky: target.lucky}, dice)
	if err != nil {
		return nil, err
	}
	r := &AttackReceipt{RulesVersion: version, Kind: MartialAttack, Weapon: weapon, Die: faces[0], Luck: luck, Modifier: modifier, Outcome: "miss", DamageType: damageType, DamageDice: []int{}, SourceIDs: []string{prefix + "d20-tests/attack-rolls", prefix + "weapons/longsword", prefix + "damage/critical-hits"}}
	if len(advantage) > 0 {
		r.Advantage = append([]string(nil), advantage...)
	}
	if len(disadvantage) > 0 {
		r.Disadvantage = append([]string(nil), disadvantage...)
	}
	if count == 2 {
		r.D20s, r.Die = faces, slices.Max(faces)
		if len(disadvantage) > 0 {
			r.Die = slices.Min(faces)
		}
	}
	if damageDie == 0 {
		r.SourceIDs = []string{prefix + "d20-tests/attack-rolls", prefix + "rules-glossary/unarmed-strike"}
	}
	if len(advantage) > 0 || len(disadvantage) > 0 {
		r.SourceIDs = append(r.SourceIDs, prefix+"d20-tests/advantage-disadvantage")
	}
	bless, err := rollBless(target.AttackerBless, dice)
	if err != nil {
		return nil, err
	}
	if r.Bless = bless; bless != nil {
		r.SourceIDs = append(r.SourceIDs, blessSource)
	}
	bane, err := rollBane(target.AttackerBane, dice)
	if err != nil {
		return nil, err
	}
	if r.Bane = bane; bane != nil {
		r.SourceIDs = append(r.SourceIDs, BaneSource)
	}
	if target.Sundering != 0 {
		r.Modifier = derived(append(append([]Term(nil), r.Modifier.Derivation...), term("Sundering Blow", target.Sundering, "barbarian/improved-brutal-strike"))...)
		r.SourceIDs = append(r.SourceIDs, improvedBrutalStrikeSource)
	}
	r.Total = r.Die + r.Modifier.Value + r.Bless.Bonus() - r.Bane.Bonus()
	naturalCritical := naturalCritical(r.Die, target.championCriticalMinimum)
	if r.Die != 1 && !naturalCritical && !target.WindWall {
		if r.Inspiration, err = target.Held.turn(r.Total, armorClass, dice); err != nil {
			return nil, err
		}
		if r.Inspiration != nil {
			r.Total += r.Inspiration.Die
			r.SourceIDs = append(r.SourceIDs, bardicInspirationSource)
		}
	}
	if r.Die >= 18 && r.Die < 20 && naturalCritical {
		r.SourceIDs = append(r.SourceIDs, championCriticalSource(target.championCriticalMinimum))
		if damageDie == 0 {
			r.SourceIDs = append(r.SourceIDs, prefix+"damage/critical-hits")
		}
	}
	if target.WindWall {
		r.WindWall = true
		r.SourceIDs = append(r.SourceIDs, WindWallSource)
		return r, nil
	}
	hit := naturalCritical || r.Die != 1 && r.Total >= armorClass
	if !hit {
		if r.Answered, err = answerMiss(target.By, r, armorClass, dice); err != nil {
			return nil, err
		}
		if did := r.Answered; did != nil {
			if did.NewDie != 0 {
				r.Die = did.NewDie
			}
			if did.Luck != nil {
				r.Luck = did.Luck
			}
			r.Total, hit, naturalCritical = did.After, did.Success, did.Critical
			r.SourceIDs = append(r.SourceIDs, did.SourceIDs...)
		}
	}
	var cut *SaveChoice
	if r.Die != 1 {
		var change int
		harms := hit && (damageCount > 0 && damageDie > 0 || damageModifier > 0)
		if change, cut, err = answerNearby(NearbyTest{Roller: target.By, Test: AttackRollTest, Success: hit, Damage: harms}, r.Total, armorClass, naturalCritical, dice); err != nil {
			return nil, err
		}
		r.Total += change
		hit = r.Total >= armorClass || hit && change == 0
	}
	if !hit {
		return r, nil
	}
	r.Outcome = "hit"
	count = damageCount
	if target.NoCritical != "" && (naturalCritical || target.CriticalOnHit != "") {
		r.Softened = target.NoCritical
		naturalCritical, target.CriticalOnHit = false, ""
	}
	if naturalCritical || target.CriticalOnHit != "" {
		count *= 2
		r.Outcome = "critical-hit"
	}
	if !naturalCritical && target.CriticalOnHit != "" {
		r.AutoCritical = target.CriticalOnHit
		r.SourceIDs = append(r.SourceIDs, prefix+"rules-glossary/unconscious")
	}
	r.DamageModifier = damageModifier
	r.Damage = r.DamageModifier
	for i := 0; i < count && damageDie > 0; i++ {
		value := dice.Intn(damageDie)
		if value < 0 || value >= damageDie {
			return nil, fmt.Errorf("invalid damage die")
		}
		r.DamageDice = append(r.DamageDice, value+1)
		r.Damage += value + 1
	}
	if r.Damage < 0 {
		r.Damage = 0
	}
	if r.Damage, err = cutDamage(target.By, cut, r.Damage, dice); err != nil {
		return nil, err
	}
	return r, nil
}

// targetSources lists a monster attack's sources: its stat block, the attack
// and Critical Hit rules, and the rules for any Advantage, Disadvantage or
// automatic Critical Hit it received.
func targetSources(r *AttackReceipt, monster string) []string {
	sources := []string{monster, prefix + "d20-tests/attack-rolls", prefix + "damage/critical-hits"}
	if len(r.Advantage) > 0 || len(r.Disadvantage) > 0 {
		sources = append(sources, prefix+"d20-tests/advantage-disadvantage")
	}
	if r.AutoCritical != "" {
		sources = append(sources, prefix+"rules-glossary/unconscious")
	}
	if r.Bless != nil {
		sources = append(sources, blessSource)
	}
	if r.Bane != nil {
		sources = append(sources, BaneSource)
	}
	if r.Inspiration != nil {
		sources = append(sources, bardicInspirationSource)
	}
	if r.Luck != nil {
		sources = append(sources, HalflingSource)
	}
	if slices.Contains(r.SourceIDs, improvedBrutalStrikeSource) {
		sources = append(sources, improvedBrutalStrikeSource)
	}
	return sources
}

// RollNote explains how the attack was rolled, for narration. It is empty for
// an ordinary single roll without Bless.
func (r *AttackReceipt) RollNote() string {
	note := r.d20Note()
	if r.Bless != nil {
		note = strings.TrimSpace(fmt.Sprintf("%s Bless added %d (1d4).", note, r.Bless.Die))
	}
	if r.Bane != nil {
		note = strings.TrimSpace(fmt.Sprintf("%s Bane subtracted %d (1d4).", note, r.Bane.Die))
	}
	if r.Inspiration != nil {
		note = strings.TrimSpace(fmt.Sprintf("%s Bardic Inspiration added %d (1d%d).", note, r.Inspiration.Die, r.Inspiration.Sides))
	}
	if r.WindWall {
		note = strings.TrimSpace(note + " The Wind Wall throws it upward, so it misses.")
	}
	if r.Answered != nil {
		note = strings.TrimSpace(note + " " + r.Answered.Note())
	}
	if r.Softened != "" {
		note = strings.TrimSpace(fmt.Sprintf("%s %s turns the Critical Hit into a normal hit.", note, r.Softened))
	}
	if e := r.Enfeebled; e != nil {
		note = strings.TrimSpace(fmt.Sprintf("%s Ray of Enfeeblement subtracted %d (1d8) from the damage: %d to %d.", note, e.Die, e.Before, e.After))
	}
	if c := r.Resized; c != nil {
		does := "Enlarge adds %s (1d4) to the damage: %d to %d."
		if c.Choice == ReduceChoice {
			does = "Reduce subtracts %s (1d4) from the damage: %d to %d."
		}
		note = strings.TrimSpace(note + " " + fmt.Sprintf(does, strings.ReplaceAll(strings.Trim(fmt.Sprint(c.Dice), "[]"), " ", " and "), c.Before, c.After))
	}
	return note
}

func (r *AttackReceipt) d20Note() string {
	switch {
	case len(r.Advantage) > 0 && len(r.Disadvantage) > 0:
		return fmt.Sprintf("Advantage (%s) and Disadvantage (%s) cancel: one d20.", strings.Join(r.Advantage, "; "), strings.Join(r.Disadvantage, "; "))
	case len(r.D20s) == 2 && len(r.Disadvantage) > 0:
		return fmt.Sprintf("Disadvantage (%s): rolled %d and %d, kept %d.", strings.Join(r.Disadvantage, "; "), r.D20s[0], r.D20s[1], r.Die)
	case len(r.D20s) == 2:
		return fmt.Sprintf("Advantage (%s): rolled %d and %d.", strings.Join(r.Advantage, "; "), r.D20s[0], r.D20s[1])
	}
	return ""
}
