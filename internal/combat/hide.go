package combat

import (
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// HideState records a successful Hide (SRD 5.2.1 PDF p. 183; adapted, see
// Attribution): the Stealth check total, which is the DC to find the creature.
// The Invisible condition itself is the source-bound instance srd521.HideSource
// on the actor.
type HideState struct {
	DiscoveryDC int `json:"discovery_dc"`
}

// HideReason says why the player can't Hide now, or "". It reads the declared
// scene facts: the player's own Heavy Obscurement from a live area, the cover
// and the line of sight, and the enemy's sight.
func (e *Encounter) HideReason() string {
	p := e.player()
	if p.Hidden != nil || p.Conditions.HasFromSource(srd521.ConditionInvisible, srd521.HideSource) {
		return "You are already hidden."
	}
	if e.Space == nil {
		return "Clarify the line of sight and cover before hiding."
	}
	return srd521.HideReason(srd521.HideScene{Obscurement: e.Obscurement(p.ID), Cover: e.Space.Cover, LineOfSight: e.Space.LineOfSight, EnemyBlinded: e.npc().Has(srd521.ConditionBlinded)})
}

// StartHide gives the player the Invisible condition from Hide and records the
// DC to find it. It changes nothing and returns false when the player already
// holds one.
func (e *Encounter) StartHide(total int) bool {
	p := e.player()
	after, err := p.Conditions.WithInstance(srd521.HideInstance())
	if err != nil || p.Hidden != nil {
		return false
	}
	p.Conditions, p.Hidden = after, &HideState{DiscoveryDC: total}
	return true
}

// EndHide ends the player's Hide, for one of srd521.HideEndReasons, and reports
// whether it was hidden. Any other reason ends nothing.
func (e *Encounter) EndHide(reason string) bool {
	p := e.player()
	known := false
	for _, r := range srd521.HideEndReasons {
		known = known || r == reason
	}
	if !known || p.Hidden == nil {
		return false
	}
	p.Conditions, _ = p.Conditions.Without(func(i srd521.ConditionInstance) bool { return i.Source == srd521.HideSource })
	p.Hidden = nil
	return true
}
