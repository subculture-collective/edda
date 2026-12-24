package srd521

import (
	"slices"
	"strings"
)

// Transmuted Spell (SRD 5.2.1 PDF pp.66-67): one listed damage type of
// an actual spell cast becomes another listed type for one Sorcery Point.
type DamageTransmutation struct {
	From string `json:"from"`
	To   string `json:"to"`
}

var transmutedTypes = []string{"acid", "cold", "fire", "lightning", "poison", "thunder"}

func parseTransmutation(value string) (*DamageTransmutation, bool) {
	from, to, ok := strings.Cut(value, ">")
	return &DamageTransmutation{From: from, To: to}, ok && slices.Contains(transmutedTypes, from) && slices.Contains(transmutedTypes, to) && from != to
}

// transmutedReason permits only the already executable instantaneous direct
// damage owners. Delayed, ongoing, and differently routed sources remain
// unavailable rather than changing only an initial part of their damage.
func transmutedReason(cast MetamagicCast) string {
	t := cast.Transmutation
	if t == nil || !slices.Contains(transmutedTypes, t.From) || !slices.Contains(transmutedTypes, t.To) || t.From == t.To {
		return "Choose two different listed damage types (acid, cold, fire, lightning, poison or thunder)."
	}
	var types []string
	switch cast.Spell.ID {
	case AcidSplashSpell, BurningHandsSpell, DelayedBlastSpell, FireballSpell, LightningBoltSpell, IceStormSpell, ThunderwaveSpell, ShatterSpell:
		area, ok := AreaSpellByID(cast.Spell.ID)
		if ok {
			for _, d := range area.Damage {
				types = append(types, d.Type)
			}
		}
	case FireBoltSpell, RayOfFrostSpell, ShockingGraspSpell, PoisonSpraySpell, RayOfSicknessSpell, ScorchingRaySpell:
		attack, ok := AttackSpellByID(cast.Spell.ID)
		if ok {
			types = append(types, attack.Type)
		}
	default:
		return "Transmuted Spell is unavailable for this spell's damage owner."
	}
	if !slices.Contains(types, t.From) {
		return "The spell does not deal the chosen source damage type."
	}
	return ""
}

// TransmutedDamageType changes only the one type identified by the paid
// canonical plan, before the shared damage resolver applies mitigation.
func TransmutedDamageType(plan *MetamagicPlan, original string) string {
	if plan != nil && plan.Transmutation != nil && plan.Transmutation.From == original && slices.ContainsFunc(plan.Charges, func(c MetamagicCharge) bool { return c.Option == "transmuted-spell" }) {
		return plan.Transmutation.To
	}
	return original
}
