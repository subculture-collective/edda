package combat

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// PackTacticsReason is the Advantage another foe next to the target gives a
// Pack Tactics beast.
const PackTacticsReason = "Pack Tactics: another foe that isn't Incapacitated is within 5 feet of the target"

// AllyPackTacticsReason is the same Advantage of a beast that fights beside the
// player.
const AllyPackTacticsReason = "Pack Tactics: someone on its side who isn't Incapacitated is within 5 feet of the target"

// PackAllyOf reports a foe, other than attacker, that is alive, not
// Incapacitated and stands within 5 feet of target: of the player by its
// declared distance, of an ally by a within_5_feet ruling. Pack Tactics reads
// it between NPCs, so a wolf needs no declared pack_ally in a multi-creature
// encounter.
func (e *Encounter) PackAllyOf(attacker, target uuid.UUID) bool {
	player := e.player().ID
	for _, a := range e.Actors {
		if a.Player || a.Ally || a.ID == attacker || a.HP <= 0 || a.IsIncapacitated() {
			continue
		}
		if target == player {
			if d := e.DistanceTo(a.ID); d >= 0 && d <= 5 {
				return true
			}
		} else if e.within5(a.ID, target) {
			return true
		}
	}
	return false
}

// BeastFacts validates what a Wolf or Brown Bear encounter needs to start: the
// pinned revision and action, a declared target size, spatial rulings and, for
// Pack Tactics, a resolved ally fact. It does not require reach.
func BeastFacts(profile *srd521.BeastProfile, space *Space) error {
	return BeastFactsWith(profile, space, false)
}

// BeastFactsWith is BeastFacts for a beast that fights beside other foes of
// its encounter: with packNPCs, an unresolved pack_ally is read from them.
func BeastFactsWith(profile *srd521.BeastProfile, space *Space, packNPCs bool) error {
	if profile == nil || space == nil {
		return fmt.Errorf("explicit beast and spatial facts required")
	}
	if _, _, err := profile.Record(); err != nil {
		return err
	}
	if err := space.Validate(); err != nil {
		return err
	}
	if profile.PackTactics() && !(packNPCs && space.PackAlly == nil) {
		if _, err := space.PackAlly.Eligible(); err != nil {
			return err
		}
	}
	return nil
}

// BeastAttack validates the pinned action against the encounter's facts before
// any roll: BeastFacts, and every attack needs visible five-foot reach.
func BeastAttack(profile *srd521.BeastProfile, space *Space) error {
	return beastAttack(profile, space, false)
}

func beastAttack(profile *srd521.BeastProfile, space *Space, packNPCs bool) error {
	if err := BeastFactsWith(profile, space, packNPCs); err != nil {
		return err
	}
	return space.Melee()
}

// BeastAttackNow is BeastAttack for the focus beast, which in a
// multi-creature encounter reads Pack Tactics from the other foes.
func (e *Encounter) BeastAttackNow() error { return beastAttack(e.Beast, e.Space, e.Multi()) }

// BeastAdvantage names the durable facts that give the beast's melee attacks
// Advantage. Both reasons together still grant a single Advantage.
func (e *Encounter) BeastAdvantage() ([]string, error) {
	if err := e.BeastAttackNow(); err != nil {
		return nil, err
	}
	reasons := []string{}
	if e.Beast.PackTactics() {
		if ok, _ := e.Space.PackAlly.Eligible(); ok {
			reasons = append(reasons, "Pack Tactics: a non-Incapacitated ally is within 5 feet of the target")
		} else if e.Multi() && e.PackAllyOf(e.npc().ID, e.player().ID) {
			reasons = append(reasons, PackTacticsReason)
		}
	}
	// Every beast attack is a melee attack within 5 feet, so a Prone or
	// Unconscious target only ever gives Advantage here.
	target, err := e.IncomingAttack()
	if err != nil {
		return nil, err
	}
	// Elusive: no attack roll against the Rogue has Advantage.
	if p := e.player(); p.Elusive && !p.IsIncapacitated() {
		return []string{}, nil
	}
	return append(reasons, target.Advantage...), nil
}
