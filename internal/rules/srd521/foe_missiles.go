package srd521

import (
	"fmt"
	"regexp"
)

// Magic Missile cast by a foe (docs/foe-roster.md): of the source's stat blocks the
// Night Hag's Spellcasting has it, at will.

const (
	// FoeMissiles is the kind of its receipt. Among a foe's spent uses it says that
	// the foe saw its darts do nothing to a target and casts them no more.
	FoeMissiles = "foe-magic-missile"

	// MissileRangeFeet is how far Magic Missile reaches.
	MissileRangeFeet = 120

	// missilesLeft follows the name of a Spellcasting of which Edda plays only this.
	missilesLeft = " other than Magic Missile"
)

var missilesAtWill = regexp.MustCompile(`At Will: [^:]*\bMagic Missile(?: \(level (\d) version\))?`)

// MissileLevel is the level at which the creature casts Magic Missile at will, or 0.
func (m Monster) MissileLevel() int {
	for _, a := range m.Actions {
		if found := missilesAtWill.FindStringSubmatch(a.Text); found != nil {
			return max(1, atoi(found[1]))
		}
	}
	return 0
}

// MissileLevel is the level at which the foe casts Magic Missile at will, or 0.
func (p *FoeStatBlock) MissileLevel() int {
	if p == nil {
		return 0
	}
	m, err := p.Record()
	if err != nil {
		return 0
	}
	return m.MissileLevel()
}

// ResolveFoeMissiles settles a Magic Missile that a foe casts at one target, against a
// Counterspell with save DC dc (0 for none). shielded names what keeps the darts from
// harming the target, or is "". Every dart that harms it deals 1d4 + 1 Force damage, and
// all of them strike at the same time.
func ResolveFoeMissiles(p FoeStatBlock, name, id, target, targetID, shielded string, dc int, dice Dice) (*FoeSpellReceipt, error) {
	m, err := p.Record()
	if err != nil {
		return nil, err
	}
	level := m.MissileLevel()
	if level == 0 || dice == nil || dc < 0 || dc > 30 {
		return nil, fmt.Errorf("unsupported foe spell")
	}
	r := &FoeSpellReceipt{RulesVersion: "srd-5.2.1", Kind: FoeMissiles, Caster: name, CasterID: id, Spell: MagicMissileSpell, Target: target, TargetID: targetID,
		Darts: StrikeCount(MagicMissileSpell, level), SourceIDs: []string{m.ID, SourceID(MagicMissileSpell)}}
	if err := r.counter(m, dc, dice); err != nil || r.Countered {
		return r, err
	}
	if r.Shielded = shielded; shielded != "" {
		return r, nil
	}
	if r.Dice, err = RollMissiles(r.Darts, dice); err != nil {
		return nil, err
	}
	for _, face := range r.Dice {
		r.Damage += MissileDamage(face)
	}
	r.DamageType = "force"
	return r, nil
}

// Hurt settles what the darts did to their target: the damage it took after its
// Resistances, and what followed.
func (r *FoeSpellReceipt) Hurt(taken int, resisted *ResistanceReceipt, zero *ZeroHPReceipt, effects []*EffectReceipt) {
	r.Damage, r.Resistance, r.ZeroHP, r.Effects = taken, resisted, zero, effects
}

// missileNote words Magic Missile cast by a foe.
func (r *FoeSpellReceipt) missileNote() string {
	note := fmt.Sprintf(" %s casts Magic Missile at %s (Action): %d darts.", r.Caster, r.Target, r.Darts) + r.Save.note()
	switch {
	case r.Countered:
		return note + " The spell dissipates with no effect; its Action is wasted."
	case r.Shielded != "":
		return note + fmt.Sprintf(" %s takes no damage from them (%s).", r.Target, r.Shielded)
	}
	rolled := 0
	for _, face := range r.Dice {
		rolled += MissileDamage(face)
	}
	note += fmt.Sprintf(" %s takes %d Force damage (%dd4 %v + %d).", r.Target, r.Damage, r.Darts, r.Dice, r.Darts) + ResistanceNote(r.Resistance)
	if r.ZeroHP != nil {
		note += " " + r.ZeroHP.Reason
	}
	for _, effect := range r.Effects {
		note += " " + effect.Reason
	}
	return note
}

// FoeSpellKind is the kind of receipt a foe's spell has.
func FoeSpellKind(spell string) string {
	switch spell {
	case HoldPersonSpell:
		return FoeHoldPersonKind
	case MagicMissileSpell:
		return FoeMissiles
	}
	return FoeHealingWord
}
