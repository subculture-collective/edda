package srd521

import (
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
)

const SummonDragonSpell = "summon-dragon"
const SummonDragonPlacementKey = "srd521_dragon_placement"
const SummonDragonNPCKey = "srd521_draconic_spirit"
const SummonDragonSeconds = 3600
const SummonDragonComponentID = "dragon-engraved-object"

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
}

func (m DraconicManifest) Record() (Monster, error) {
	if m.Cast == uuid.Nil || m.Caster == uuid.Nil || !m.Placement.Valid() || m.StartedAt < 0 || m.ExpiresAt-m.StartedAt != SummonDragonSeconds || m.Slot < 5 || m.Slot > 9 || m.PB < 4 || m.PB > 6 {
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
	for _, a := range p.Abilities {
		out.Abilities[a.Ability] = MonsterAbility{Score: a.Score, Modifier: a.Modifier, Save: a.Save}
	}
	return out, nil
}
