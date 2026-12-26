package srd521

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sync"
)

// Summon Dragon (SRD 5.2.1 PDF p. 166; adapted, see Attribution): a level 5 spell of
// Concentration that calls forth a Draconic Spirit. It is a summon (summons.go) with the
// stat block printed with the spell, at the caster's spell attack modifier, spell save DC
// and Proficiency Bonus and the slot of the cast. The Dragon Companion of a Draconic
// Sorcerer (dragon_companion.go) changes what one casting costs and how long it lasts.
const (
	SummonDragonSpell = "summon-dragon"
	// DraconicSpiritKind is the bond's kind, and DraconicSpiritRevision pins the stat block
	// in the spell's source record.
	DraconicSpiritKind     = "draconic-spirit"
	DraconicSpiritRevision = "draconic-spirit-1"

	SummonDragonRangeFeet = 60
	SummonDragonSeconds   = 3600
	// DragonCommandFeet is how far Edda lets the caster's words carry in a fight. The rules
	// name no distance.
	DragonCommandFeet = 60

	SummonDragonComponentID = "dragon-engraved-object"
	SummonDragonComponentGP = 500

	// The spirit's attacks. Its breath is part of the same Multiattack.
	DraconicRend       = "rend"
	DraconicRendFeet   = 10
	DraconicBreathFeet = 30
	DraconicBreathDice = 2
	DraconicBreathDie  = 6
)

// DraconicSpiritDamageTypes are what the spirit resists. The caster picks one of them for its
// breath and one that the caster resists too.
var DraconicSpiritDamageTypes = []string{"acid", "cold", "fire", "lightning", "poison"}

// SummonDragonChoice reads the caster's own Resistance and the spirit's breath damage of a
// casting. They are chosen when it is cast and stay until the spell ends.
func SummonDragonChoice(choice string) (resistance, breath string, ok bool) {
	for _, r := range DraconicSpiritDamageTypes {
		for _, b := range DraconicSpiritDamageTypes {
			if choice == r+"-"+b {
				return r, b, true
			}
		}
	}
	return "", "", false
}

func SummonDragonChoices() []SpellChoice {
	out := make([]SpellChoice, 0, len(DraconicSpiritDamageTypes)*len(DraconicSpiritDamageTypes))
	for _, resistance := range DraconicSpiritDamageTypes {
		for _, breath := range DraconicSpiritDamageTypes {
			out = append(out, SpellChoice{ID: resistance + "-" + breath, Label: "Caster Resistance " + damageLabel(resistance) + "; Breath Weapon " + damageLabel(breath)})
		}
	}
	return out
}

// SpiritCaster is what a Draconic Spirit takes from the character that calls it.
type SpiritCaster struct {
	ID, Cast                                    string
	Slot, AttackBonus, SaveDC, ProficiencyBonus int
}

// NewDraconicSpirit is the spirit of this casting, which stays until campaign second until
// at most.
func NewDraconicSpirit(cast DragonCast, by SpiritCaster, until int) (Summon, Monster, error) {
	s := Summon{Profile: SummonProfile, Kind: DraconicSpiritKind, Version: DraconicSpiritRevision, Source: SummonDragonSpell, CasterID: by.ID, CastID: by.Cast,
		ControlledUntil: until, Slot: by.Slot, AttackBonus: by.AttackBonus, SaveDC: by.SaveDC, ProficiencyBonus: by.ProficiencyBonus, Breath: cast.Breath, Brief: cast.Brief}
	if err := s.Validate(); err != nil {
		return Summon{}, Monster{}, err
	}
	m, err := s.Record()
	return s, m, err
}

// Draconic reports the Draconic Spirit of Summon Dragon.
func (s Summon) Draconic() bool { return s.Source == SummonDragonSpell }

// draconicSource is the stat block that the source record prints with the spell.
var draconicSource = sync.OnceValues(func() (SpellDraconicSpirit, error) {
	var spell SpellRecord
	if err := json.Unmarshal([]byte(spell221Pins[SummonDragonSpell]), &spell); err != nil {
		return SpellDraconicSpirit{}, err
	}
	if spell.SourceDetails == nil || spell.SourceDetails.SummonDragon == nil {
		return SpellDraconicSpirit{}, fmt.Errorf("missing Draconic Spirit source")
	}
	return spell.SourceDetails.SummonDragon.StatBlock, nil
})

// draconicRecord is the Draconic Spirit at the spell level of the bond.
func draconicRecord(s Summon) (Monster, error) {
	if s.Kind != DraconicSpiritKind || s.Version != DraconicSpiritRevision || s.Slot < 5 || s.Slot > 9 || s.SaveDC < 1 ||
		s.ProficiencyBonus < 2 || s.ProficiencyBonus > 6 || !slices.Contains(DraconicSpiritDamageTypes, s.Breath) {
		return Monster{}, fmt.Errorf("unsupported summon")
	}
	p, err := draconicSource()
	if err != nil {
		return Monster{}, err
	}
	m := Monster{ID: SummonDragonSpell, Name: "Draconic Spirit", SourcePages: []int{166}, Sizes: []string{p.Size}, Type: p.CreatureType, Alignment: p.Alignment,
		AC: p.ArmorClassBase + s.Slot, HP: MonsterHP{Average: p.HitPointsBase + p.HitPointsPerLevel*(s.Slot-p.HitPointsAboveLevel)},
		Speeds: map[string]int{"walk": p.SpeedFeet, "fly": p.FlySpeedFeet, "swim": p.SwimSpeedFeet}, Abilities: map[string]MonsterAbility{}, ProficiencyBonus: s.ProficiencyBonus,
		Resistances: slices.Clone(p.DamageResistances), ConditionImmunities: slices.Clone(p.ConditionImmunities), Languages: slices.Clone(p.Languages),
		Senses: MonsterSenses{Special: map[string]int{"blindsight": p.BlindsightFeet, "darkvision": p.DarkvisionFeet}, PassivePerception: p.PassivePerception}}
	for _, a := range p.Abilities {
		m.Abilities[a.Ability[:3]] = MonsterAbility{Score: a.Score, Modifier: a.Modifier, Save: a.Save}
	}
	return m, nil
}

// Rends are the spirit's Rend attacks of one Multiattack: as many as half the spell's level,
// rounded down. Its breath comes on top of them.
func (s Summon) Rends() []string {
	return slices.Repeat([]string{DraconicRend}, s.Slot/2)
}

// resolveDraconicRend makes one Rend with the caster's spell attack.
func resolveDraconicRend(s Summon, armorClass int, target IncomingAttack, dice Dice) (*AttackReceipt, error) {
	if _, err := s.Record(); err != nil {
		return nil, err
	}
	if armorClass < 1 || dice == nil {
		return nil, fmt.Errorf("a Draconic Spirit's Rend needs an actual target")
	}
	r, err := resolveAttackRoll("srd-5.2.1", "Rend", derived(term("Rend (your spell attack)", s.AttackBonus, "spells/"+SummonDragonSpell)), 4+s.Slot, 6, "piercing", armorClass, target, dice)
	if err != nil {
		return nil, err
	}
	r.SourceIDs = targetSources(r, SourceID(SummonDragonSpell))
	return r, nil
}

// RollDraconicBreath rolls the damage of the spirit's Breath Weapon once for every creature
// in its Cone.
func RollDraconicBreath(s Summon, dice Dice) (DamageRoll, error) {
	if _, err := s.Record(); err != nil || !s.Draconic() || dice == nil {
		return DamageRoll{}, fmt.Errorf("unsupported Draconic Spirit breath")
	}
	rolls, total, err := RollCohortDice(DraconicBreathDice, DraconicBreathDie, dice)
	if err != nil {
		return DamageRoll{}, err
	}
	return DamageRoll{Type: s.Breath, Dice: rolls, Total: total}, nil
}

// DragonResistances are the Resistances that live castings of Summon Dragon give their caster
// at campaign second now: the one it concentrates on, and each one a Dragon Companion called
// without Concentration. They last until the spell ends, also when the spirit is gone.
func DragonResistances(stats []byte, now int) ([]ResistanceSource, error) {
	var stored struct {
		Build struct {
			Casting struct {
				Concentration *Concentration `json:"concentration"`
			} `json:"casting"`
		} `json:"srd521"`
		Companions map[string]DragonCompanion `json:"srd521_dragon_companions"`
	}
	if err := json.Unmarshal(stats, &stored); err != nil {
		return nil, err
	}
	var out []ResistanceSource
	add := func(cast, choice string, until int) error {
		dragon, ok := ParseDragonCast(choice)
		if !ok || cast == "" {
			return fmt.Errorf("unsupported Summon Dragon record")
		}
		if until > now {
			out = append(out, ResistanceSource{ID: SummonDragonSpell + ":" + cast, DamageType: dragon.Resistance, Name: "Summon Dragon", Origin: SourceID(SummonDragonSpell), Ends: "when Summon Dragon ends"})
		}
		return nil
	}
	if c := stored.Build.Casting.Concentration; c != nil && c.Spell == SummonDragonSpell {
		if err := add(c.ID, c.Choice, c.ExpiresAt); err != nil {
			return nil, err
		}
	}
	for _, cast := range slices.Sorted(maps.Keys(stored.Companions)) {
		if err := add(cast, stored.Companions[cast].Choice, stored.Companions[cast].ExpiresAt); err != nil {
			return nil, err
		}
	}
	return out, nil
}
