package combat

import (
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// What a familiar does in a fight besides the Dodge action (docs/summons.md): an action of
// its stat block that its caster told it to take, and the attacks that Pact of the Chain
// and Investment of the Chain Master allow it. The preview and the engine ask the same
// functions.

// bond is the summoned creature's bond of ally id, or nil.
func (e *Encounter) bond(id uuid.UUID) *srd521.Summon {
	if a := e.actor(id); a != nil && a.Ally && a.Foe != nil {
		return a.Foe.Summon
	}
	return nil
}

// Faced is the first foe, in initiative order, beside familiar id that it sees, or nil.
func (e *Encounter) Faced(id uuid.UUID) *EncounterActor {
	for i := range e.Actors {
		if a := &e.Actors[i]; !a.Player && !a.Ally && a.Standing() && !e.Away(a.ID) && e.within5(id, a.ID) && e.CanSee(id, a.ID) {
			return a
		}
	}
	return nil
}

// SpendFamiliarAction spends the active familiar's action on what its caster told it to do.
func (e *Encounter) SpendFamiliarAction() error {
	if e.Status != "active" || e.bond(e.Active().ID) == nil {
		return fmt.Errorf("not this familiar's turn")
	}
	if err := e.spendAction(false); err != nil {
		return err
	}
	e.Budget.Acted = true
	return nil
}

// OrderReason is why familiar id can't take an action of its stat block on its next turn,
// from where everyone stands now, or "".
func (e *Encounter) OrderReason(id uuid.UUID, order string) string {
	a, s := e.actor(id), e.bond(id)
	if a == nil || s == nil || !s.Familiar() {
		return "Your familiar is not in this encounter."
	}
	told := *s
	told.Command = order
	if told.Order() == nil {
		return a.Name + " has no such action."
	}
	switch order {
	case srd521.FamiliarHelp, srd521.FamiliarStay:
		if len(e.Distractable(id)) == 0 {
			return a.Name + " can't get to a foe."
		}
	case srd521.FoeSting:
		if e.Faced(id) == nil && !e.CanReach(id) {
			return a.Name + " can't get to a foe in one turn."
		}
	case srd521.FoeTacticScare:
		if a.UseSpent(srd521.FoeTacticScare) {
			return a.Name + " has used Scare, and can use it again after a Long Rest."
		}
		if e.InSight(id, srd521.ScareRangeFeet) == nil && !e.CanNear(id, srd521.ScareRangeFeet) {
			return fmt.Sprintf("%s can't get within %d feet of a foe that it sees in one turn.", a.Name, srd521.ScareRangeFeet)
		}
	case srd521.FoeTacticHeartSight:
		if a.UseSpent(srd521.FoeTacticHeartSight) {
			return a.Name + " has already used Heart Sight in this encounter."
		}
		if e.Faced(id) == nil && !e.CanReach(id) {
			return a.Name + " can't get to a foe in one turn."
		}
	case srd521.FoeTacticInvisibility:
		switch {
		case a.FoeInvisibility != nil:
			return a.Name + " is already invisible."
		case a.Quelled:
			return "No spell can be cast inside an Antimagic Field."
		case a.BefuddlementCast != "":
			return a.Name + " can't cast spells while Befuddlement lasts."
		}
	default:
		form := srd521.ShapeShiftForm(order)
		block := a.Foe.Foe
		switch {
		case block == nil:
			return a.Name + " can't change its shape."
		case form == block.Form || form == srd521.FoeTrueForm && block.Form == "":
			return a.Name + " already has that form."
		case e.HeldTrue(id):
			return a.Name + " can't change its shape in the Moonbeam."
		case a.Height > 0 && !srd521.CanFly(srd521.Monster{}, &srd521.FoeStatBlock{Slug: block.Slug, Form: form}, s):
			return a.Name + " is up in the air, and that form can't fly."
		}
	}
	return ""
}

// ShapeShiftFamiliar puts a familiar in a form of its Shape-Shift and gives it that form's
// Speed for the rest of the encounter.
func (e *Encounter) ShapeShiftFamiliar(id uuid.UUID, form string) error {
	a, s := e.actor(id), e.bond(id)
	if s == nil || a.Foe.Foe == nil {
		return fmt.Errorf("a familiar with a roster stat block required")
	}
	block, _, err := a.Foe.Foe.ShapeShift(form)
	if err != nil {
		return err
	}
	pace, err := s.FormPace(form)
	if err != nil {
		return err
	}
	facts := *a.Foe
	facts.Foe = &block
	a.Foe, a.Speed = &facts, pace
	if e.Active().ID == id {
		e.Budget.Movement = max(0, actorSpeed(*a)-e.Budget.Moved)
	}
	return nil
}

// ShotAt is the ranged attack that id, a familiar or a foe, can make at an enemy from where
// it is, and how far away the enemy is. It is "" without one: the enemy is beside it, out
// of sight or range, or behind something.
func (e *Encounter) ShotAt(id, foe uuid.UUID) (string, int) {
	a, t := e.actor(id), e.actor(foe)
	if a == nil || t == nil || t.Player || t.Ally == a.Ally || !t.Standing() || e.Away(foe) || e.within5(id, foe) ||
		e.Parted(id, foe) || e.shelled(id, foe) || e.Mirage.parts(id, foe) || !e.CanSee(id, foe) {
		return "", 0
	}
	along := e.gap(id, foe)
	feet := max(along, e.rise(id, foe))
	if along < 0 {
		return "", 0
	}
	for _, action := range e.shots(id) {
		attack := action.ID
		if !srd521.FoeAttackLegal(action, feet) || !e.armed(id, attack) ||
			srd521.WeaponDamage(action.Attack.DamageType) && (e.StormWind(id, foe) || slices.Contains(e.Walled, id) != slices.Contains(e.Walled, foe)) ||
			e.Underwater() && action.ByWeapon() && feet > action.Attack.Range {
			continue
		}
		return attack, feet
	}
	return "", 0
}

// shots are the ranged attacks in creature id's stat block.
func (e *Encounter) shots(id uuid.UUID) []srd521.MonsterAction {
	var played []srd521.MonsterAction
	facts, _ := e.FactsOf(id)
	switch {
	case facts.Foe != nil:
		for _, attack := range facts.Foe.Attacks() {
			if _, a, err := facts.Foe.FoeAttack(attack); err == nil {
				played = append(played, a)
			}
		}
	case facts.Bandit != nil:
		if m, _, err := facts.Bandit.Record(); err == nil {
			played = m.Actions
		}
	}
	return slices.DeleteFunc(slices.Clone(played), func(a srd521.MonsterAction) bool { return a.Attack == nil || a.Attack.Kind == "melee" })
}

// AllyShot is the companion that a foe with no attack on the player shoots at from where it
// is, the nearest one, or nil. A foe that a companion Charmed can't attack that one.
func (e *Encounter) AllyShot() *EncounterActor {
	foe := e.Active()
	if foe.Player || foe.Ally || !e.Budget.Action || e.Budget.Turned || e.Budget.Commanded != "" || foe.CantTakeActions() {
		return nil
	}
	var nearest *EncounterActor
	least := 0
	for i := range e.Actors {
		a := &e.Actors[i]
		if !a.Ally || a.HP <= 0 || foe.HasFrom(srd521.ConditionCharmed, a.ID.String()) {
			continue
		}
		if shot, feet := e.ShotAt(foe.ID, a.ID); shot != "" && (nearest == nil || feet < least) {
			nearest, least = a, feet
		}
	}
	return nearest
}

// Shot is the nearest foe that familiar id can shoot at from where it is, the first of
// several in initiative order, or nil.
func (e *Encounter) Shot(id uuid.UUID) *EncounterActor {
	var nearest *EncounterActor
	least := 0
	for i := range e.Actors {
		foe := &e.Actors[i]
		if foe.Player || foe.Ally {
			continue
		}
		if shot, feet := e.ShotAt(id, foe.ID); shot != "" && (nearest == nil || feet < least) {
			nearest, least = foe, feet
		}
	}
	return nearest
}

// FamiliarStrikes lists the foes that familiar id can attack from where it is: those beside
// it, and those it can shoot at when nothing stands beside it.
func (e *Encounter) FamiliarStrikes(id uuid.UUID) []uuid.UUID {
	var beside, away []uuid.UUID
	for _, foe := range e.Actors {
		if foe.Player || foe.Ally || !foe.Standing() || e.Away(foe.ID) {
			continue
		}
		if e.within5(id, foe.ID) {
			beside = append(beside, foe.ID)
		} else if shot, _ := e.ShotAt(id, foe.ID); shot != "" {
			away = append(away, foe.ID)
		}
	}
	if len(beside) > 0 {
		if e.Disarmed(id) {
			return nil
		}
		return beside
	}
	return away
}
