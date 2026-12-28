package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// The Evoker's cast features (SRD 5.2.1 PDF p. 82; adapted, see Attribution),
// and the Draconic Sorcerer's Elemental Affinity, which changes a cast's damage
// the same way:
//
//   - Sculpt Spells (level 6): a cast of a Wizard Evocation spell that affects
//     other creatures the caster can see protects up to 1 plus the spell's
//     level of them. They succeed on their saves against the spell and take no
//     damage where a success would halve it.
//   - Empowered Evocation (level 10): the Intelligence modifier is added to one
//     damage roll of a Wizard Evocation spell.
//   - Overchannel (level 14): a Wizard spell cast with a slot of level 1 to 5
//     deals maximum damage on the turn it is cast. The first use since a Long
//     Rest is free; each later one deals 2d12 Necrotic for each slot level to
//     the caster, and 1d12 more for each slot level every time, past Resistance
//     and Immunity.
//   - Elemental Affinity (Draconic Sorcery level 6): the Charisma modifier is
//     added to one damage roll of a spell that deals the chosen type.
//
// An entry names the first and the third after a "+", beside Metamagic:
//
//	<spell>[:<choice>]+sculpt-spells=<creature id>[,<creature id>…]
//	<spell>[:<choice>]+overchannel
//
// The two bonuses apply by themselves to the first roll that can take one.
const (
	SculptOption              = "sculpt-spells"
	OverchannelOption         = "overchannel"
	FeatureSculptSpells       = "sculpt-spells"
	FeatureEmpoweredEvocation = "empowered-evocation"
	FeatureOverchannel        = "overchannel"
	overchannelLevel          = 14
	overchannelMaxSlot        = 5
	overchannelDie            = 12
	EvocationSchool           = "evocation"
	OverchannelDamagePrefix   = "overchannel-"
)

// evokerSource is the source ID of one Evoker feature.
func evokerSource(feature string) string {
	subclass, _ := classSubclass("wizard")
	return subclass.FeatureSourceID(feature)
}

// SculptSource, EmpoweredEvocationSource and OverchannelSource name the three
// features' printed rules.
func SculptSource() string             { return evokerSource(FeatureSculptSpells) }
func EmpoweredEvocationSource() string { return evokerSource(FeatureEmpoweredEvocation) }
func OverchannelSource() string        { return evokerSource(FeatureOverchannel) }

// evokerFeature reports an Evoker with the feature.
func evokerFeature(sheet *CharacterSheet, feature string) bool {
	return fixtureClassLevel(sheet, "wizard") > 0 && HasFeature(sheet, feature)
}

// EvokerPick is what a cast entry asks of the Evoker's features.
type EvokerPick struct {
	Sculpting   bool
	Sculpt      []string
	Overchannel bool
}

// evokerPart reads one "+" part of an entry into the pick. mine says the part
// belongs to an Evoker feature, and valid that it is well formed and new.
func (p *EvokerPick) evokerPart(part string) (mine, valid bool) {
	option, ids, named := strings.Cut(part, "=")
	switch option {
	case OverchannelOption:
		valid = !named && !p.Overchannel
		p.Overchannel = true
	case SculptOption:
		valid = !p.Sculpting
		p.Sculpting = true
		if named {
			p.Sculpt = strings.Split(ids, ",")
			for i, id := range p.Sculpt {
				valid = valid && id != "" && !slices.Contains(p.Sculpt[:i], id)
			}
		}
	default:
		return false, false
	}
	return true, valid
}

// EvokerEntry is the Evoker options of a cast entry.
func EvokerEntry(entry string) EvokerPick {
	var pick EvokerPick
	for _, part := range strings.Split(entry, "+")[1:] {
		pick.evokerPart(part)
	}
	return pick
}

// wizardEvocation reports a spell on the Wizard's list from the Evocation
// school.
//
// The class tables of SRD 5.2.1 list Flaming Sphere under Evocation, but its own entry
// (p. 132) makes it a Conjuration spell.
func wizardEvocation(id string) bool {
	if id == FlamingSphereSpell {
		return false
	}
	listed, ok := WizardListSpell(id)
	return ok && strings.EqualFold(listed.School, EvocationSchool)
}

// areaSaves reports a spell whose cast makes the creatures in an area save.
func areaSaves(id string) bool {
	area, ok := AreaSpellByID(id)
	return ok && area.Ability != "" || id == PrismaticSpraySpell
}

// SculptLimit is how many creatures Sculpt Spells protects from a spell cast at
// level: one, and one for each spell level.
func SculptLimit(level int) int { return 1 + level }

// SculptReason names why Sculpt Spells can't shape this cast, or "".
func SculptReason(sheet *CharacterSheet, spell CohortSpell, choice string) string {
	switch {
	case !evokerFeature(sheet, FeatureSculptSpells):
		return "Sculpt Spells needs an Evoker Wizard of level 6 or higher."
	case !wizardEvocation(spell.ID):
		return "Sculpt Spells shapes Wizard spells of the Evocation school."
	case !spell.NeedsComponents(choice):
		return "Sculpt Spells shapes a spell as you cast it; this option casts nothing."
	case !areaSaves(spell.ID):
		return "Sculpt Spells protects creatures from a saving throw in the spell's area, and this cast calls for none."
	}
	return ""
}

// otherDamageSpells are the spells outside the attack and area tables that deal
// damage when they are cast.
var otherDamageSpells = []string{ChainLightningSpell, MagicMissileSpell, PhantasmalKillerSpell, PrismaticSpraySpell}

// CastDealsDamage reports a spell that rolls damage on the turn it is cast.
func CastDealsDamage(id string) bool {
	if attack, ok := AttackSpellByID(id); ok && attack.Sides > 0 {
		return true
	}
	if area, ok := AreaSpellByID(id); ok && len(area.Damage) > 0 {
		// These roll their damage on later turns or for another creature.
		return id != DragonsBreathSpell && !area.Waits
	}
	return slices.Contains(otherDamageSpells, id)
}

// ChoiceDealsDamage is CastDealsDamage for the option the caster chose. A Freezing Sphere
// held back deals its damage later.
func ChoiceDealsDamage(spell, choice string) bool {
	return CastDealsDamage(spell) && (spell != ArcaneHandSpell || choice == HandFist) && choice != HoldGlobe
}

// OverchannelReason names why Overchannel can't maximize this cast, or "".
// paid says the cast spends a spell slot.
func OverchannelReason(sheet *CharacterSheet, spell CohortSpell, choice string, slot int, paid bool) string {
	_, listed := WizardListSpell(spell.ID)
	switch {
	case !evokerFeature(sheet, FeatureOverchannel):
		return "Overchannel needs an Evoker Wizard of level 14 or higher."
	case !listed:
		return "Overchannel maximizes a Wizard spell."
	case !spell.NeedsComponents(choice):
		return "Overchannel maximizes a spell as you cast it; this option casts nothing."
	case !ChoiceDealsDamage(spell.ID, choice):
		return "Overchannel maximizes damage dealt on the turn you cast, and this cast deals none."
	case spell.Level == 0 || !paid || slot < 1 || slot > overchannelMaxSlot:
		return fmt.Sprintf("Overchannel needs a spell cast with a spell slot of level 1 to %d.", overchannelMaxSlot)
	}
	return ""
}

// OverchannelUses is how many times the Wizard used Overchannel since its last
// Long Rest.
func (f *FeatureFixture) OverchannelUses() int {
	if f == nil {
		return 0
	}
	return f.OverchannelSpent + f.OverchannelRepeats
}

// OverchannelBacklash is how many d12 a cast with slot deals its caster after
// prior uses since the last Long Rest: none the first time, then two for each
// slot level, and one more for each slot level with every further use.
func OverchannelBacklash(prior, slot int) int {
	if prior < 1 {
		return 0
	}
	return (1 + prior) * slot
}

// useOverchannel records one use and returns how many came before it.
func (f *FeatureFixture) useOverchannel() int {
	prior := f.OverchannelUses()
	if f.OverchannelSpent == 0 {
		f.OverchannelSpent = 1
	} else {
		f.OverchannelRepeats++
	}
	return prior
}

// validOverchannel checks the further uses, which the resource ledger does not
// hold because they have no maximum.
func (f *FeatureFixture) validOverchannel() error {
	if f.OverchannelRepeats < 0 || f.OverchannelRepeats > 0 && f.OverchannelSpent != 1 {
		return fmt.Errorf("the saved Overchannel uses don’t match the class level")
	}
	return nil
}

// SpellPower is the damage dice of one cast that a feature changes: Overchannel
// makes every die its highest face, and one damage roll takes a bonus. Every
// other roll of the cast (attacks, saves, Concentration) uses the dice inside.
type SpellPower struct {
	Dice
	// Maximum is Overchannel.
	Maximum bool
	// Bonus is added once, to the first damage roll of BonusType, or of any
	// type when that is "". Feature names it.
	Bonus     int
	BonusType string
	Feature   string
	Source    string
	// Metamagic says how Transmuted Spell changes a roll's type.
	Metamagic *MetamagicPlan
	// Spent says a roll took the bonus.
	Spent bool
}

// NoteLuck passes a Halfling's Luck to the dice inside.
func (p *SpellPower) NoteLuck(l LuckReroll) {
	if noter, ok := p.Dice.(LuckNoter); ok {
		noter.NoteLuck(l)
	}
}

// PowerSpell is the damage dice of a cast of spell. It returns dice unchanged
// when no feature applies.
func PowerSpell(b *Build, sheet *CharacterSheet, spell CohortSpell, metamagic *MetamagicPlan, overchannel bool, dice Dice) Dice {
	p := &SpellPower{Dice: dice, Maximum: overchannel, Metamagic: metamagic}
	if bonus := EmpoweredEvocationBonus(sheet, spell); bonus > 0 {
		p.Bonus, p.Feature, p.Source = bonus, "Empowered Evocation", evokerSource(FeatureEmpoweredEvocation)
	}
	if bonus, damageType := affinityBonus(b, sheet); bonus > 0 {
		p.Bonus, p.BonusType, p.Feature, p.Source = bonus, damageType, "Elemental Affinity", elementalAffinityResistance(damageType).Origin
	}
	if !p.Maximum && p.Bonus == 0 {
		return dice
	}
	return p
}

// EmpoweredEvocationBonus is what Empowered Evocation adds to one damage roll of
// the spell, or 0.
func EmpoweredEvocationBonus(sheet *CharacterSheet, spell CohortSpell) int {
	if !evokerFeature(sheet, FeatureEmpoweredEvocation) || !wizardEvocation(spell.ID) {
		return 0
	}
	return max(0, sheet.Abilities["intelligence"].Modifier.Value)
}

// affinityBonus is what Elemental Affinity adds to one damage roll of the
// chosen type, and that type.
func affinityBonus(b *Build, sheet *CharacterSheet) (int, string) {
	b = b.sorcererRecord()
	if b == nil || b.Features == nil || b.Features.ElementalAffinity == "" {
		return 0, ""
	}
	applied, err := ApplyElementalAffinity(b, sheet.all(), b.Features.ElementalAffinity, []int{0}, 0)
	if err != nil {
		return 0, ""
	}
	return applied.Bonus, applied.DamageType
}

// Overchannels reports a cast whose damage dice show their highest face.
func Overchannels(dice Dice) bool {
	p, ok := dice.(*SpellPower)
	return ok && p.Maximum
}

// damageDice is the source of a cast's damage dice: Overchannel makes each die
// its highest face.
func damageDice(dice Dice) Dice {
	if Overchannels(dice) {
		return maximizedDice{}
	}
	return dice
}

// TakeDamageBonus is the bonus a damage roll of damageType takes from the
// cast's feature, once for the cast.
func TakeDamageBonus(dice Dice, damageType string) int {
	p, ok := dice.(*SpellPower)
	if !ok || p.Spent || p.Bonus == 0 || p.BonusType != "" && TransmutedDamageType(p.Metamagic, damageType) != p.BonusType {
		return 0
	}
	p.Spent = true
	return p.Bonus
}

// RollSpellDamage rolls one damage roll of a cast, with what a feature changes
// about it. bonus is the part of the total no die shows.
func RollSpellDamage(count, sides int, damageType string, dice Dice) (rolls []int, total, bonus int, err error) {
	if rolls, total, err = RollCohortDice(count, sides, damageDice(dice)); err != nil {
		return nil, 0, 0, err
	}
	bonus = TakeDamageBonus(dice, damageType)
	return rolls, total + bonus, bonus, nil
}

// PowerReceipt is the public account of the features that changed a cast's
// damage or protected creatures from it.
type PowerReceipt struct {
	// Feature added Bonus to one damage roll.
	Feature string `json:"feature,omitempty"`
	Bonus   int    `json:"bonus,omitempty"`
	// Sculpted are the creatures Sculpt Spells protected.
	Sculpted []string `json:"sculpted,omitempty"`
	// OverchannelUse is this use of Overchannel since the last Long Rest, from
	// 1. Backlash holds the d12s it dealt the caster and Necrotic their total.
	OverchannelUse int   `json:"overchannel_use,omitempty"`
	Backlash       []int `json:"backlash,omitempty"`
	Necrotic       int   `json:"necrotic,omitempty"`
}

// SpendOverchannel records the use on the build and the receipt and returns the
// d12s the caster then takes.
func SpendOverchannel(b *Build, r *CohortCastReceipt) (int, error) {
	if b == nil || b.Features == nil || r.SlotLevel < 1 || r.SlotLevel > overchannelMaxSlot {
		return 0, fmt.Errorf("Overchannel needs a spell slot of level 1 to %d", overchannelMaxSlot)
	}
	prior := b.Features.useOverchannel()
	r.power().OverchannelUse = prior + 1
	r.SourceIDs = append(r.SourceIDs, evokerSource(FeatureOverchannel))
	r.Reason += " Overchannel makes every damage die its highest face."
	return OverchannelBacklash(prior, r.SlotLevel), nil
}

// RollBacklash rolls Overchannel's damage to its caster.
func RollBacklash(count int, r *CohortCastReceipt, dice Dice) (DamagePart, error) {
	rolls, total, err := RollCohortDice(count, overchannelDie, dice)
	if err != nil {
		return DamagePart{}, err
	}
	p := r.power()
	p.Backlash, p.Necrotic = rolls, total
	return DamagePart{Type: "necrotic", Amount: total}, nil
}

// NoteSculpted records the creatures Sculpt Spells protects from the cast.
func NoteSculpted(r *CohortCastReceipt, ids, names []string) {
	if len(ids) == 0 {
		return
	}
	r.power().Sculpted = ids
	r.SourceIDs = append(r.SourceIDs, evokerSource(FeatureSculptSpells))
	r.Reason += " Sculpt Spells protects " + strings.Join(names, ", ") + "."
}

// NotePower records the bonus one of the cast's damage rolls took.
func NotePower(r *CohortCastReceipt, dice Dice) {
	p, ok := dice.(*SpellPower)
	if !ok || !p.Spent {
		return
	}
	r.power().Feature, r.power().Bonus = p.Feature, p.Bonus
	r.SourceIDs = append(r.SourceIDs, p.Source)
	r.Reason += fmt.Sprintf(" %s adds %d to one damage roll.", p.Feature, p.Bonus)
}

func (r *CohortCastReceipt) power() *PowerReceipt {
	if r.Power == nil {
		r.Power = &PowerReceipt{}
	}
	return r.Power
}

// IgnoresResistance reports damage that Resistance and Immunity don't touch:
// Overchannel's to its caster, and a spell's under the stress of Wish.
func IgnoresResistance(source string) bool {
	return strings.HasPrefix(source, OverchannelDamagePrefix) || strings.HasPrefix(source, WishStressPrefix)
}

// OverchannelPreview says what using Overchannel on a cast with slot does.
func OverchannelPreview(b *Build, slot int) string {
	text := "Overchannel: every damage die on this turn shows its highest face."
	if n := OverchannelBacklash(b.Features.OverchannelUses(), slot); n > 0 {
		return text + fmt.Sprintf(" You used it since your last Long Rest, so the cast then deals you %dd%d Necrotic damage, which ignores Resistance and Immunity.", n, overchannelDie)
	}
	return text + " This first use since your last Long Rest is free."
}

// Necromancy reports a spell on the Wizard's list from that school.
func Necromancy(id string) bool {
	listed, ok := WizardListSpell(id)
	return ok && strings.EqualFold(listed.School, "necromancy")
}
