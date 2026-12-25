package combat

import (
	"bytes"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// UnmarshalJSON reads a stored encounter. One stored before Hold Person, Hold
// Monster and Sleep became afflictions kept them in fields of their own, which it
// turns into afflictions.
func (e *Encounter) UnmarshalJSON(raw []byte) error {
	type plain Encounter
	if err := json.Unmarshal(raw, (*plain)(e)); err != nil {
		return err
	}
	if !bytes.Contains(raw, []byte(`"hold"`)) && !bytes.Contains(raw, []byte(`"sleep"`)) {
		return nil
	}
	var old struct {
		Hold *struct {
			CastID     string      `json:"cast_id"`
			Spell      string      `json:"spell"`
			CasterID   uuid.UUID   `json:"caster_id"`
			DC         int         `json:"dc"`
			Targets    []uuid.UUID `json:"targets"`
			Heightened string      `json:"heightened"`
		} `json:"hold"`
		Sleep *struct {
			CastID   string    `json:"cast_id"`
			CasterID uuid.UUID `json:"caster_id"`
			TargetID uuid.UUID `json:"target_id"`
			DC       int       `json:"dc"`
			Stage    string    `json:"stage"`
		} `json:"sleep"`
	}
	if err := json.Unmarshal(raw, &old); err != nil {
		return err
	}
	if h := old.Hold; h != nil {
		spell := h.Spell
		if spell == "" {
			spell = srd521.HoldPersonSpell
		}
		contract, _ := srd521.AfflictionByID(spell)
		for _, id := range h.Targets {
			e.StartAffliction(Affliction{CastID: h.CastID, Spell: spell, CasterID: h.CasterID, TargetID: id, InstanceID: spell + ":" + h.CastID, Source: contract.Source, Ability: contract.Ability, DC: h.DC, Concentration: true, Heightened: h.Heightened == id.String()}, srd521.EncounterRoundsPerMinute)
		}
	}
	if s := old.Sleep; s != nil {
		a := Affliction{CastID: s.CastID, Spell: srd521.SleepSpell, CasterID: s.CasterID, TargetID: s.TargetID, InstanceID: "sleep:" + s.CastID + ":" + s.Stage, Source: srd521.SleepSource, DC: s.DC, DamageEnds: true, Concentration: true}
		if s.Stage == srd521.ConditionIncapacitated {
			a.Ability = "wisdom"
		}
		e.StartAffliction(a, srd521.EncounterRoundsPerMinute)
	}
	return nil
}
