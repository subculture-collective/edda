package srd521

import (
	"fmt"
	"slices"
	"strings"
)

const (
	MagicAuraSpell   = "arcanists-magic-aura"
	MagicAuraSeconds = 24 * 60 * 60
	MagicAuraDays    = 30
)

// MagicAura records the admission and duration of one actual illusion source.
// Mask and False Aura interpretation are separate consumers.
type MagicAura struct {
	MaskType  string `json:"mask_type,omitempty"`
	MaskOrder int    `json:"mask_order,omitempty"`
	Order     int    `json:"false_aura_order,omitempty"`
	FalseAura string `json:"false_aura,omitempty"`
	Cast      string `json:"cast_id"`
	Mode      string `json:"mode"`
	LastAt    int    `json:"last_cast_at"`
	Days      int    `json:"consecutive_days"`
	ExpiresAt int    `json:"expires_at,omitempty"`
	Permanent bool   `json:"until_dispelled,omitempty"`
}

func (a MagicAura) Valid() bool {
	return (a.MaskType == "" && a.MaskOrder == 0 || a.Mode == "mask" && ValidMaskType(a.MaskType) && a.MaskOrder >= 1) && (a.FalseAura == "" && a.Order == 0 || a.Mode == "false-aura" && a.Order >= 1 && ValidFalseAura(a.FalseAura)) && a.Cast != "" && (a.Mode == "mask" || a.Mode == "false-aura") && a.LastAt >= 0 && a.Days >= 1 && a.Days <= MagicAuraDays &&
		a.Permanent == (a.Days == MagicAuraDays) && (!a.Permanent && a.ExpiresAt-a.LastAt == MagicAuraSeconds || a.Permanent && a.ExpiresAt == 0)
}

func (a MagicAura) Live(now int) bool {
	return a.Valid() && a.LastAt <= now && (a.Permanent || now < a.ExpiresAt)
}

func RenewMagicAura(previous *MagicAura, cast, mode string, now int) (*MagicAura, error) {
	a := &MagicAura{Cast: cast, Mode: mode, LastAt: now, Days: 1, ExpiresAt: now + MagicAuraSeconds}
	if previous != nil {
		if !previous.Valid() || previous.Mode != mode || previous.LastAt > now {
			return nil, fmt.Errorf("unsupported Magic Aura history")
		}
		switch {
		case previous.Permanent:
			a.Days = MagicAuraDays
		case previous.LastAt/MagicAuraSeconds == now/MagicAuraSeconds:
			a.Days = previous.Days
		case previous.LastAt/MagicAuraSeconds+1 == now/MagicAuraSeconds:
			a.Days = previous.Days + 1
		}
	}
	if a.Days == MagicAuraDays {
		a.Permanent = true
		a.ExpiresAt = 0
	}
	if !a.Valid() {
		return nil, fmt.Errorf("unsupported Magic Aura cast")
	}
	return a, nil
}

const FalseAuraMagical = "appear-magical"
const FalseAuraNonmagical = "appear-nonmagical"

var auraSchools = strings.Fields("abjuration conjuration divination enchantment evocation illusion necromancy transmutation")

func FalseAuraChoices() []SpellChoice {
	out := []SpellChoice{
		{ID: FalseAuraMagical, Label: "Object: appear magical"},
		{ID: FalseAuraNonmagical, Label: "Object: appear nonmagical"},
	}
	for _, school := range auraSchools {
		out = append(out, SpellChoice{ID: "appear-" + school, Label: "Object: appear to be " + school})
	}
	return out
}

func ValidFalseAura(choice string) bool {
	return choice == FalseAuraMagical || choice == FalseAuraNonmagical || strings.HasPrefix(choice, "appear-") && slices.Contains(auraSchools, strings.TrimPrefix(choice, "appear-"))
}

// ApplyFalseAura projects the apparent aura only. It never changes authoritative
// object facts or the observer's range, path, knowledge or visibility.
func ApplyFalseAura(facts DetectMagicFacts, effect MagicAura, now int) DetectMagicFacts {
	if facts.Bearer != "object" || effect.Mode != "false-aura" || !effect.Live(now) {
		return facts
	}
	switch choice := effect.FalseAura; choice {
	case FalseAuraNonmagical:
		facts.Origin, facts.School = "none", ""
	case FalseAuraMagical:
		if facts.Origin == "none" {
			facts.Origin = "other"
		}
	default:
		if ValidFalseAura(choice) && facts.Origin != "none" {
			facts.Origin, facts.School = "spell", strings.TrimPrefix(choice, "appear-")
		}
	}
	return facts
}

var magicMaskTypes = strings.Fields("aberration beast celestial construct dragon elemental fey fiend giant humanoid monstrosity ooze plant undead")

func ValidMaskType(kind string) bool { return slices.Contains(magicMaskTypes, kind) }
func MagicMaskChoice(choice string) (string, bool) {
	kind, ok := strings.CutPrefix(choice, "mask-as-")
	return kind, ok && ValidMaskType(kind)
}
func MagicMaskChoices() []SpellChoice {
	out := make([]SpellChoice, 0, len(magicMaskTypes))
	for _, t := range magicMaskTypes {
		out = append(out, SpellChoice{ID: "mask-as-" + t, Label: "Creature Mask: " + t})
	}
	return out
}
func ApparentMagicType(marks map[string]MagicAura, actual string, now int) string {
	var best MagicAura
	for _, m := range marks {
		if m.Mode != "mask" || m.MaskType == "" || !m.Live(now) {
			continue
		}
		if best.MaskType == "" || m.LastAt > best.LastAt || m.LastAt == best.LastAt && m.MaskOrder > best.MaskOrder {
			best = m
		}
	}
	if best.MaskType != "" {
		return best.MaskType
	}
	return actual
}
