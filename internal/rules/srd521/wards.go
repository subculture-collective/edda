package srd521

import (
	"fmt"
	"slices"
)

// Wards: spells that protect a creature for as long as they last (SRD 5.2.1
// PDF pp. 131, 138, 139-140, 149 and 168; adapted, see Attribution). Foresight
// and Mind Blank are timed effects on their target, Heroes' Feast is a stored
// Hit Point bonus like Aid's, and Holy Aura is the caster's Concentration with
// an Emanation. Spider Climb is a buff spell (buff_state.go), and so is Gaseous
// Form (gaseous_form.go), whose mist is a ward too.
const (
	ForesightSpell   = "foresight"
	ForesightSeconds = 8 * 3600
	// ForesightAdvantage and ForesightDisadvantage label what the spell gives
	// its target's D20 Tests and attack rolls against it.
	ForesightAdvantage    = "Foresight"
	ForesightDisadvantage = "Foresight: attack rolls against the target have Disadvantage"

	MindBlankSpell   = "mind-blank"
	MindBlankSeconds = 24 * 3600

	HeroesFeastSpell = "heroes-feast"
	// HeroesFeastMeal is how long the feast takes to eat, and HeroesFeastSeconds
	// how long its benefits last after it.
	HeroesFeastMeal    = 3600
	HeroesFeastSeconds = 24 * 3600
	HeroesFeastGuests  = 12
	// HeroesFeastRange is how near the guests are: the feast appears on a
	// surface in an unoccupied 10-foot Cube next to the caster.
	HeroesFeastRange = 15
	// HeroesFeastBowl is the material the spell consumes.
	HeroesFeastBowl   = "gem-encrusted-bowl"
	HeroesFeastBowlGP = 1000

	HolyAuraSpell   = "holy-aura"
	HolyAuraFeet    = 30
	HolyAuraSeconds = 60
	// HolyAuraReliquary is the material the spell needs and keeps.
	HolyAuraReliquary   = "reliquary"
	HolyAuraReliquaryGP = 1000
	// HolyAuraAdvantage and HolyAuraDisadvantage label what the aura gives a
	// chosen creature's saving throws and attack rolls against it.
	HolyAuraAdvantage    = "Holy Aura"
	HolyAuraDisadvantage = "Holy Aura: attack rolls against the target have Disadvantage"

	SpiderClimbSpell   = "spider-climb"
	SpiderClimbSeconds = 3600

	// SanctuarySpell guards its target against attack rolls and damaging spells
	// with a Wisdom save of the attacker.
	SanctuarySpell   = "sanctuary"
	SanctuarySeconds = 60
	SanctuaryFeet    = 30
)

func init() {
	rangerEffectRules[ForesightSpell] = struct{ Potency, Seconds int }{1, ForesightSeconds}
	rangerEffectRules[MindBlankSpell] = struct{ Potency, Seconds int }{1, MindBlankSeconds}
	rangerEffectRules[SanctuarySpell] = struct{ Potency, Seconds int }{1, SanctuarySeconds}
}

// IsWardSpell reports a spell of this file that wards its targets.
func IsWardSpell(id string) bool {
	return id == ForesightSpell || id == MindBlankSpell || id == HeroesFeastSpell || id == HolyAuraSpell || id == SanctuarySpell
}

// Wards are the live ward spells on one creature, each by the ID of its cast.
type Wards struct {
	Foresight string
	MindBlank string
	Feast     string
	HolyAura  string
	// Mist is a live Gaseous Form or the potion's.
	Mist string
	// Cloud is the Wind Walk that makes the creature a cloud now.
	Cloud string
	// Sanctuary guards the creature, and SanctuaryDC is its caster's spell save DC.
	Sanctuary   string
	SanctuaryDC int
	// Shut holds the IDs of the spells that a Wish makes the creature immune to, each with
	// a comma after it, and ShutOther the other effects in the player's words.
	Shut      string
	ShutOther string
	// Antidote is a worn item, or a shape, that gives Immunity to the Poisoned condition.
	Antidote string
}

// DeathSavingThrow is the Death Saving Throw as Wards.Advantage names it.
const DeathSavingThrow = "death_save"

// Advantage lists what gives the warded creature Advantage on a D20 Test of
// kind (AbilityCheck, SavingThrow or DeathSavingThrow, or "" for any other)
// with ability, with the rule of each.
func (w Wards) Advantage(kind, ability string) (labels, sources []string) {
	if w.Foresight != "" {
		labels, sources = append(labels, ForesightAdvantage), append(sources, SourceID(ForesightSpell))
	}
	if w.HolyAura != "" && (kind == SavingThrow || kind == DeathSavingThrow) {
		labels, sources = append(labels, HolyAuraAdvantage), append(sources, SourceID(HolyAuraSpell))
	}
	if w.Mist != "" && gaseousFormSave(kind, ability) {
		labels, sources = append(labels, GaseousFormAdvantage), append(sources, SourceID(GaseousFormSpell))
	}
	return labels, sources
}

// AttackDisadvantage lists what gives attack rolls against the warded creature
// Disadvantage.
func (w Wards) AttackDisadvantage() []string {
	var labels []string
	if w.Foresight != "" {
		labels = append(labels, ForesightDisadvantage)
	}
	if w.HolyAura != "" {
		labels = append(labels, HolyAuraDisadvantage)
	}
	return labels
}

// WardSource is the rule a ward's label comes from, or "".
func WardSource(label string) string {
	switch label {
	case ForesightAdvantage, ForesightDisadvantage:
		return SourceID(ForesightSpell)
	case HolyAuraAdvantage, HolyAuraDisadvantage:
		return SourceID(HolyAuraSpell)
	case GaseousFormAdvantage:
		return SourceID(GaseousFormSpell)
	}
	return ""
}

// Immune names the ward that gives immunity to a condition, or "": Mind Blank
// to Charmed, Heroes' Feast to Frightened and Poisoned, Gaseous Form and Wind Walk
// to Prone, and what the creature wears to Poisoned.
func (w Wards) Immune(condition string) string {
	switch condition {
	case ConditionCharmed:
		if w.MindBlank != "" {
			return MindBlankSpell
		}
	case ConditionFrightened, ConditionPoisoned:
		if w.Feast != "" {
			return HeroesFeastSpell
		}
		if condition == ConditionPoisoned {
			return w.Antidote
		}
	case ConditionProne:
		if w.Mist != "" {
			return GaseousFormSpell
		}
		if w.Cloud != "" {
			return WindWalkSpell
		}
	}
	return ""
}

// Suppress returns c without the conditions a ward gives immunity to, or whose spell
// the creature is immune to. The instances stay on the creature and act again when the
// ward ends first.
func (w Wards) Suppress(c Conditions) Conditions {
	out, _ := c.Without(func(i ConditionInstance) bool { return w.Immune(i.Condition) != "" || w.shutsCondition(i) })
	return out
}

// PsychicImmunity records the Psychic damage Mind Blank keeps off its target.
func PsychicImmunity(amount int) *ResistanceReceipt {
	return &ResistanceReceipt{RulesVersion: "srd-5.2.1", Before: amount, Applied: []ResistedDamage{}, Reason: fmt.Sprintf("Immunity to Psychic damage (Mind Blank): %d becomes 0.", amount), SourceIDs: []string{SourceID(MindBlankSpell)}}
}

// Resistances are the damage Resistances the wards give: Heroes' Feast's to
// Poison, and Gaseous Form's and Wind Walk's to weapons.
func (w Wards) Resistances() []ResistanceSource {
	var out []ResistanceSource
	if w.Feast != "" {
		out = append(out, ResistanceSource{ID: "heroes-feast:" + w.Feast, DamageType: "poison", Name: "Heroes' Feast", Origin: SourceID(HeroesFeastSpell), Ends: "when the feast's 24 hours end"})
	}
	if w.Mist != "" {
		out = append(out, GaseousFormResistances(w.Mist)...)
	}
	if w.Cloud != "" {
		out = append(out, WindWalkResistances(w.Cloud)...)
	}
	return out
}

// StoredWards reads the ward spells saved on a character that are live at
// campaign second now. Holy Aura and Gaseous Form are not: they are the caster's
// Concentration.
func StoredWards(stats []byte, recipient string, now int) (Wards, error) {
	effects, err := DecodeRangerEffects(stats)
	if err != nil {
		return Wards{}, err
	}
	var w Wards
	if e, ok := governingRangerEffect(effects, ForesightSpell, recipient, now); ok {
		w.Foresight = e.CastID
	}
	if e, ok := governingRangerEffect(effects, MindBlankSpell, recipient, now); ok {
		w.MindBlank = e.CastID
	}
	if e, ok := governingRangerEffect(effects, SanctuarySpell, recipient, now); ok {
		w.Sanctuary, w.SanctuaryDC = e.CastID, e.DC
	}
	feast, err := DecodeFeast(stats)
	if err != nil {
		return Wards{}, err
	}
	if feast != nil && feast.StartedAt <= now && now < feast.ExpiresAt {
		w.Feast = feast.CastID
	}
	if walk := WindWalkOn(stats, now); walk.IsCloud(now) {
		w.Cloud = walk.Cast
	}
	w.Antidote, _ = WornImmunity(stats, ConditionPoisoned, now)
	immunities, err := DecodeSpellImmunities(stats, now)
	w.shut(immunities)
	return w, err
}

// EndForesight drops one caster's Foresight from a character's effects: the
// spell ends early when that caster casts it again.
func EndForesight(effects []RangerEffect, caster string) ([]RangerEffect, bool) {
	kept := slices.DeleteFunc(slices.Clone(effects), func(e RangerEffect) bool { return e.Spell == ForesightSpell && e.CasterID == caster })
	return kept, len(kept) != len(effects)
}

// HolyAuraRebukes reports a creature type the aura Blinds when it hits a
// warded creature with a melee attack roll.
func HolyAuraRebukes(creatureType string) bool {
	return creatureType == "fiend" || creatureType == "undead"
}

// Capabilities say on the sheet what each live ward does.
func (w Wards) Capabilities() []Capability {
	var out []Capability
	add := func(live, spell, label string) {
		if live != "" {
			out = append(out, Capability{ID: spell, Label: label, SourceID: SourceID(spell)})
		}
	}
	add(w.Foresight, ForesightSpell, "Foresight: Advantage on D20 Tests, and other creatures have Disadvantage on attack rolls against you.")
	add(w.MindBlank, MindBlankSpell, "Mind Blank: Immunity to Psychic damage and the Charmed condition. Nothing senses your emotions or alignment, reads your thoughts or finds you by magic; the narrator applies that part.")
	add(w.Feast, HeroesFeastSpell, "Heroes' Feast: Resistance to Poison damage and Immunity to the Frightened and Poisoned conditions.")
	add(w.Mist, GaseousFormSpell, "Gaseous Form: you are a cloud of mist. You only drift, at a Fly Speed of 10 feet, and can hover, pass through narrow openings and share another creature's space; liquids are solid to you. Resistance to Bludgeoning, Piercing and Slashing damage, Immunity to Prone, and Advantage on Strength, Dexterity and Constitution saving throws. You can't talk, attack, cast spells, or use or drop what you carry.")
	add(w.Sanctuary, SanctuarySpell, fmt.Sprintf("Sanctuary: a creature that targets you with an attack roll or a damaging spell must succeed on a Wisdom saving throw (DC %d) or lose it. Areas of effect still reach you. The spell ends when you make an attack roll, cast a spell or deal damage.", w.SanctuaryDC))
	if immune := w.Immunities(); immune != "" {
		out = append(out, Capability{ID: SpellImmunitiesKey, Label: "Spell Immunity (Wish): nothing of this affects you: " + immune + ".", SourceID: SourceID(WishSpell)})
	}
	add(w.HolyAura, HolyAuraSpell, "Holy Aura: Advantage on all saving throws, and other creatures have Disadvantage on attack rolls against you.")
	return out
}
