package combat

import (
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// HideState records a successful Hide (SRD 5.2.1 PDF p. 183; adapted, see
// Attribution): the Stealth check total, which is the DC to find the creature.
// The Invisible condition itself is the source-bound instance srd521.HideSource
// on the actor.
type HideState struct {
	DiscoveryDC int `json:"discovery_dc"`
	// StealthAttack says the Thief's Stealth Attack (Supreme Sneak) held Hide
	// through an attack; the end of that turn decides whether it lasts.
	StealthAttack bool `json:"stealth_attack,omitempty"`
}

// HideReason says why the player can't Hide now, or "". It reads the declared
// scene facts: the player's own Heavy Obscurement from a live area, the cover
// and the line of sight, the enemy's sight, and the larger creature a Halfling
// may hide behind.
func (e *Encounter) HideReason() string {
	p := e.player()
	if p.Hidden != nil || p.Conditions.HasFromSource(srd521.ConditionInvisible, srd521.HideSource) {
		return "You are already hidden."
	}
	reason := e.hideReason(*e.npc(), e.Space)
	if reason == "" {
		return ""
	}
	if behind, refused := e.HiddenBehind(); behind != "" {
		return ""
	} else if refused != "" {
		return refused
	}
	return reason
}

// hideReason says why the player can't Hide from one foe, or "".
func (e *Encounter) hideReason(foe EncounterActor, space *Space) string {
	if space == nil {
		return "Clarify the line of sight and cover before hiding."
	}
	seen := space.sighted()
	space = &seen
	return srd521.HideReason(srd521.HideScene{Obscurement: e.Obscurement(e.player().ID), Cover: space.Cover, LineOfSight: space.LineOfSight, EnemyBlinded: foe.Has(srd521.ConditionBlinded)})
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

// PlayerHidden is the player's Hide, or nil.
func (e *Encounter) PlayerHidden() *HideState { return e.player().Hidden }

// PlayerUnnoticed names the item that gives checks to notice the player Disadvantage,
// or is "".
func (e *Encounter) PlayerUnnoticed() string { return e.player().Worn.Unnoticed }

// SeeksPlayer says what the foe whose turn it is knows of a hidden player. found
// means nothing hides the player from it any more: they stand in the open where it
// sees them, or it senses them without sight. seeks means it has to look for them
// first, which takes the Search action. Neither is true while nobody hides, and
// for a creature that can't or won't go after the player.
func (e *Encounter) SeeksPlayer() (found, seeks bool) {
	p, foe := e.player(), e.Active()
	space := e.SpaceOf(foe.ID)
	if p.Hidden == nil || foe.Player || foe.Ally || space == nil || foe.IsIncapacitated() {
		return false, false
	}
	cover := space.sighted().Cover
	bare := *p
	bare.Hidden = nil
	bare.Conditions, _ = p.Without(func(i srd521.ConditionInstance) bool { return i.Source == srd521.HideSource })
	inSight, _ := e.Sees(foe.ID.String(), p.ID.String())
	switch behind, _ := e.HiddenBehind(); {
	case !inSight, behind != "" && slices.Contains(e.between.Foes, foe.ID):
	case e.blindsees(foe.ID, p.ID):
		found = true
	case cover == "none" || cover == "half":
		found = srd521.CanSee(e.seenBy(*foe, bare), e.seenBy(bare, *foe))
	}
	seeks = !found && e.Budget.Action && !e.Budget.Turned && e.Budget.Commanded == "" && !foe.CantTakeActions() && !e.NPCCharmed()
	return found, seeks
}

// HoldHide lets a Stealth Attack's roll leave Hide in place until the end of
// the player's turn, and reports whether the player was hidden. Hide still ends
// for its other reasons in the meantime.
func (e *Encounter) HoldHide() bool {
	p := e.player()
	if p.Hidden == nil {
		return false
	}
	p.Hidden.StealthAttack = true
	return true
}

// ReleaseHold ends the hold a Stealth Attack put on Hide, and with it Hide, for
// an attack that dealt no Sneak Attack damage for the option to ride on.
func (e *Encounter) ReleaseHold() bool {
	p := e.player()
	if p.Hidden == nil || !p.Hidden.StealthAttack {
		return false
	}
	return e.EndHide(srd521.HideEndAttack)
}

// settleStealthAttack decides, as the player's turn ends, whether a Stealth
// Attack's hold keeps Hide: only if Hide's own Invisible condition is there and
// the player ends the turn behind Three-Quarters or Total Cover. An unknown
// scene keeps nothing.
func (e *Encounter) settleStealthAttack() {
	p := e.player()
	if !e.Active().Player || p.Hidden == nil || !p.Hidden.StealthAttack {
		return
	}
	cover := ""
	if e.Space != nil {
		cover = e.Space.Cover
	}
	if srd521.StealthAttackKeepsHide(p.Conditions, cover) {
		p.Hidden.StealthAttack = false
		return
	}
	e.EndHide(srd521.HideEndAttack)
}
