package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
)

const SummonDragonSpell = "summon-dragon"
const SummonDragonPlacementKey = "srd521_dragon_placement"
const SummonDragonNPCKey = "srd521_draconic_spirit"
const SummonDragonSeconds = 3600
const DraconicSpiritBlindsight = 30
const DraconicSpiritDarkvision = 60
const SummonDragonComponentID = "dragon-engraved-object"
const SummonDragonComponentGP = 500

var DraconicSpiritDamageTypes = []string{"acid", "cold", "fire", "lightning", "poison"}

// SummonDragonChoice binds the caster's resistance and the spirit's breath damage
// selections at the instant of casting. They cannot change while it lasts.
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

// DragonPlacement is the GM's current ruling for an entire Large footprint.
type DragonPlacement struct {
	SanctumCube
	Distance   *int  `json:"distance_feet"`
	Visible    *bool `json:"visible"`
	ClearPath  *bool `json:"clear_path"`
	Unoccupied *bool `json:"unoccupied"`
}

func (p DragonPlacement) Valid() bool {
	return p.SanctumCube.Valid() && p.Side == 10 && p.Distance != nil && *p.Distance >= 0 && *p.Distance <= 60 &&
		p.Visible != nil && *p.Visible && p.ClearPath != nil && *p.ClearPath && p.Unoccupied != nil && *p.Unoccupied
}

// DraconicManifest binds a real NPC to the exact paid cast and Large footprint.
// Encounter commands, defenses and attacks are not implied by this record.
type DraconicManifest struct {
	Cast      uuid.UUID       `json:"cast_id"`
	Caster    uuid.UUID       `json:"caster_id"`
	Placement DragonPlacement `json:"placement"`
	Slot      int             `json:"slot_level"`
	StartedAt int             `json:"started_at"`
	ExpiresAt int             `json:"expires_at"`
	PB        int             `json:"proficiency_bonus"`
	// Resistance is the one resistance granted to the caster, while Breath is
	// the spirit's separately selected Breath Weapon damage type. They are
	// immutable cast operands.
	Resistance  string `json:"resistance"`
	Breath      string `json:"breath"`
	AttackBonus int    `json:"attack_bonus"`
	SaveDC      int    `json:"save_dc"`
	// NonConcentrating is the Draconic Sorcery level 18 choice made while
	// beginning this one cast. It shortens only this manifestation to one
	// minute and never changes the ordinary Summon Dragon duration.
	NonConcentrating bool `json:"non_concentrating,omitempty"`
}

func (m DraconicManifest) Record() (Monster, error) {
	duration := SummonDragonSeconds
	if m.NonConcentrating {
		duration = DragonCompanionSeconds
	}
	if m.Cast == uuid.Nil || m.Caster == uuid.Nil || !m.Placement.Valid() || m.StartedAt < 0 || m.ExpiresAt-m.StartedAt != duration || m.Slot < 5 || m.Slot > 9 || m.PB < 4 || m.PB > 6 {
		return Monster{}, fmt.Errorf("invalid Draconic Spirit manifestation")
	}
	selected := slices.Contains(DraconicSpiritDamageTypes, m.Resistance) && slices.Contains(DraconicSpiritDamageTypes, m.Breath) && m.AttackBonus > 0 && m.SaveDC >= 10
	legacy := m.Resistance == "" && m.Breath == "" && m.AttackBonus == 0 && m.SaveDC == 0
	if !selected && !legacy {
		return Monster{}, fmt.Errorf("invalid Draconic Spirit manifestation")
	}
	var spell SpellRecord
	if err := json.Unmarshal([]byte(spell221Pins[SummonDragonSpell]), &spell); err != nil {
		return Monster{}, err
	}
	if spell.SourceDetails == nil || spell.SourceDetails.SummonDragon == nil {
		return Monster{}, fmt.Errorf("missing Draconic Spirit source")
	}
	p := spell.SourceDetails.SummonDragon.StatBlock
	out := Monster{ID: SourceID(SummonDragonSpell), Name: p.Name, SourcePages: []int{166}, Sizes: []string{p.Size}, Type: p.CreatureType, Alignment: p.Alignment, AC: p.ArmorClassBase + m.Slot, HP: MonsterHP{Average: p.HitPointsBase + p.HitPointsPerLevel*(m.Slot-p.HitPointsAboveLevel)}, Speeds: map[string]int{"walk": p.SpeedFeet, "fly": p.FlySpeedFeet, "swim": p.SwimSpeedFeet}, Abilities: map[string]MonsterAbility{}, ProficiencyBonus: m.PB}
	if selected {
		out.Resistances = p.DamageResistances
		out.ConditionImmunities = p.ConditionImmunities
		out.Senses = MonsterSenses{Special: map[string]int{"blindsight": p.BlindsightFeet, "darkvision": p.DarkvisionFeet}, PassivePerception: p.PassivePerception}
		out.Languages = p.Languages
	}
	for _, a := range p.Abilities {
		out.Abilities[a.Ability] = MonsterAbility{Score: a.Score, Modifier: a.Modifier, Save: a.Save}
	}
	return out, nil
}

// CasterResistance returns the single resistance the current, matching
// Summon Dragon concentration grants its caster. The caller looks up the
// stored manifestation by Caster, including a spirit at 0 HP, then checks the
// live concentration time before recording this with the other resistance
// facts. Legacy records without a selected caster resistance grant none.
func (m DraconicManifest) CasterResistance(c *Concentration, now int) *ResistanceSource {
	if now < m.StartedAt || now >= m.ExpiresAt || !slices.Contains(DraconicSpiritDamageTypes, m.Resistance) {
		return nil
	}
	if !m.NonConcentrating && (c == nil || c.Spell != SummonDragonSpell || c.ID != m.Cast.String() || c.StartedAt != m.StartedAt || c.ExpiresAt != m.ExpiresAt) {
		return nil
	}
	return &ResistanceSource{ID: "summon-dragon:" + m.Cast.String(), DamageType: m.Resistance, Name: "Summon Dragon", Origin: SourceID(SummonDragonSpell), Ends: "when Summon Dragon ends"}
}

// DraconicSpiritUnderstands reports languages a Draconic Spirit can
// understand. It understands Draconic and every language its caster knows,
// but it can speak only Draconic.
func DraconicSpiritUnderstands(language string, casterLanguages []string) bool {
	if strings.EqualFold(strings.TrimSpace(language), "draconic") {
		return true
	}
	for _, known := range casterLanguages {
		if strings.EqualFold(strings.TrimSpace(language), strings.TrimSpace(known)) && strings.TrimSpace(language) != "" {
			return true
		}
	}
	return false
}

func DraconicSpiritSpeaks(language string) bool {
	return strings.EqualFold(strings.TrimSpace(language), "draconic")
}
