package combat

import (
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// The Help action in a fight, and what companions do for a player at 0 Hit Points
// (docs/help-in-fights.md).

const (
	// EncounterHelp is the player's Help action against an enemy within 5 feet: the next
	// attack roll by one of the player's allies against it has Advantage.
	EncounterHelp = "combat-help"
	// HelpSource is the Help action's record.
	HelpSource = "srd-5.2.1:content/actions/help"
	// TurnEffectHelped marks a creature that CasterID distracts. It lasts until the start of
	// that creature's next turn, or until one of its allies has used it for an attack roll.
	TurnEffectHelped = "helped"

	healingWordFeet = 60
)

// distract has helper distract an enemy, for the next attack roll of an ally.
func (e *Encounter) distract(helper, target uuid.UUID) {
	a := e.actor(helper)
	if a == nil {
		return
	}
	round, turn := e.UntilTurnStartOf(helper)
	e.AddRiderUntil(TurnEffect{ID: "help-" + helper.String(), Kind: TurnEffectHelped, CasterID: helper, TargetID: target, Choice: "Help from " + a.Name, Amount: 1}, round, turn)
}

// party reports a creature on the player's side.
func (e *Encounter) party(id uuid.UUID) bool {
	a := e.actor(id)
	return a != nil && (a.Player || a.Ally)
}

// helps reports that attacker can use the opening of a TurnEffectHelped: it is an ally of the
// helper, not the helper itself.
func (e *Encounter) helps(t TurnEffect, attacker uuid.UUID) bool {
	return t.CasterID != attacker && e.actor(attacker) != nil && e.party(attacker) == e.party(t.CasterID)
}

// HelpReason is why the player can't distract foe target now, or "".
func (e *Encounter) HelpReason(target uuid.UUID) string {
	switch {
	case !e.Living(target):
		return "Choose an enemy in this fight."
	case !e.InReach(e.player().ID, target, 5):
		return "You can only distract an enemy within 5 feet of you."
	case !slices.ContainsFunc(e.Allies(), func(a EncounterActor) bool { return a.HP > 0 && !e.Away(a.ID) }):
		return "Nobody fights at your side who could use the opening."
	}
	return ""
}

// Help spends the player's action to distract target.
func (e *Encounter) Help(target uuid.UUID) error {
	if reason := e.HelpReason(target); reason != "" {
		return fmt.Errorf("%s", reason)
	}
	e.distract(e.player().ID, target)
	return nil
}

// OrderBeside tells familiar id to help against this foe or to stay beside it or, without
// one, whichever it can get to first. The order stands until its caster gives another.
func (e *Encounter) OrderBeside(id uuid.UUID, order string, foe uuid.UUID) {
	e.Command([]uuid.UUID{id}, order)
	if a := e.actor(id); foe != uuid.Nil && e.bond(id) != nil {
		a.Foe.Summon.CommandFoe = foe.String()
	}
}

// told is the foe that familiar a was told to help against or to stay beside, while that foe
// still stands.
func (e *Encounter) told(a *EncounterActor) *EncounterActor {
	if a == nil || a.Foe == nil || a.Foe.Summon == nil || !srd521.FamiliarStands(a.Foe.Summon.Command) {
		return nil
	}
	if id, err := uuid.Parse(a.Foe.Summon.CommandFoe); err == nil && e.standing(id) {
		return e.actor(id)
	}
	return nil
}

// Distracted is the foe beside familiar id that it helps against or stays beside: the one it
// was told of, or the first when it was told of none or can't get to that one.
func (e *Encounter) Distracted(id uuid.UUID) *EncounterActor {
	a := e.actor(id)
	if foe := e.told(a); foe != nil && e.way(a, *foe) >= 0 {
		if e.within5(id, foe.ID) && e.CanSee(id, foe.ID) {
			return foe
		}
		return nil
	}
	return e.Faced(id)
}

// Distractable lists the foes that familiar id can get to, in one turn or more, in
// initiative order.
func (e *Encounter) Distractable(id uuid.UUID) []uuid.UUID {
	a := e.actor(id)
	if a == nil || !a.Ally || a.Foe == nil || a.Foe.Space == nil || e.KeepsAway(id) {
		return nil
	}
	var out []uuid.UUID
	for i := range e.Actors {
		if foe := e.Actors[i]; e.standing(foe.ID) && e.way(a, foe) >= 0 {
			out = append(out, foe.ID)
		}
	}
	return out
}

// FamiliarHelps has the active familiar take the Help action against a foe beside it. One
// with Flyby then flies back toward the player with what is left of its movement; the result
// says how far.
func (e *Encounter) FamiliarHelps(target uuid.UUID) (int, error) {
	a := e.Active()
	if err := e.SpendFamiliarAction(); err != nil {
		return 0, err
	}
	e.distract(a.ID, target)
	if a.Foe.Summon.Flyby() && e.flies(a) && !e.Budget.Dazed && e.wayToPlayer(a) > 0 {
		return e.comeBack(a), nil
	}
	return 0, nil
}

// TouchedBy is the player's familiar that can deliver a touch spell to target, or nil when
// none can or the player is near enough: it is beside the target and within 100 feet of the
// player, and has its Reaction.
func (e *Encounter) TouchedBy(target uuid.UUID) *EncounterActor {
	p := e.player()
	if p == nil || e.Away(target) || e.InReach(p.ID, target, 5) {
		return nil
	}
	for i := range e.Actors {
		a := &e.Actors[i]
		if s := e.bond(a.ID); s == nil || !s.Familiar() || s.CasterID != p.ID.String() || a.ID == target || a.HP <= 0 || a.ReactionSpent || a.IsIncapacitated() || e.Away(a.ID) {
			continue
		}
		if e.within5(a.ID, target) && e.InReach(p.ID, a.ID, srd521.FamiliarTouchFeet) && !e.Parted(a.ID, target) && !e.shelled(a.ID, target) {
			return a
		}
	}
	return nil
}

// wayToPlayer is how far ally a has to go to stand beside the player, or -1 when it can't:
// it can't see the player, or something stands between them.
func (e *Encounter) wayToPlayer(a *EncounterActor) int {
	p, feet := e.player(), e.GroundTo(a.ID)
	if p == nil || feet < 0 || a.Foe == nil || a.Foe.Space == nil || e.Away(p.ID) || e.Away(a.ID) {
		return -1
	}
	if w := e.Enclosing(a.ID); w != nil && w.Facts().Rolls {
		return -1
	}
	rise := e.rise(a.ID, p.ID)
	if e.Parted(a.ID, p.ID) || e.shelled(a.ID, p.ID) || e.windBars(a.ID, a.ID, p.ID) || !e.CanSee(a.ID, p.ID) || rise > 5 && !e.flies(a) || e.adrift(a) != "" {
		return -1
	}
	return max(0, (feet-1)/5*5, rise-5)
}

// comeBack moves the active ally toward the player for as long as its movement lasts, and
// returns how far it went.
func (e *Encounter) comeBack(a *EncounterActor) int {
	cost, err := e.moveCost()
	if err != nil {
		return 0
	}
	if e.Headwind(a.ID) {
		cost += 5
	}
	p := e.player()
	return e.walks(a, max(0, e.wayToPlayer(a)), cost, func() bool { return e.advanceTo(a, 0, e.HeightOf(p.ID)) })
}

// CanCome reports that the active ally can make its way to the player, in one turn or more.
func (e *Encounter) CanCome(id uuid.UUID) bool {
	a := e.actor(id)
	return a != nil && a.Ally && a.HP > 0 && !a.IsIncapacitated() && !e.KeepsAway(id) && !e.Budget.Dazed && e.player() != nil && e.wayToPlayer(a) >= 0
}

// Tends reports that the active ally can stand beside the player this turn without the Dash
// action, to see to them.
func (e *Encounter) Tends(id uuid.UUID) bool {
	a := e.actor(id)
	if a == nil || !a.Ally || a.HP <= 0 || a.IsIncapacitated() || e.KeepsAway(id) || e.player() == nil {
		return false
	}
	if e.InReach(id, e.player().ID, 5) {
		return true
	}
	feet := e.wayToPlayer(a)
	if feet < 0 || e.Budget.Dazed {
		return false
	}
	cost, err := e.moveCost()
	left, leftErr := e.MovementLeft()
	if e.Headwind(a.ID) {
		cost += 5
	}
	return err == nil && leftErr == nil && feet/5*cost <= left
}

// ComeToPlayer has the active ally go to the player's side, with the Dash action when dash is
// set. It returns how far it went and whether it got there.
func (e *Encounter) ComeToPlayer(dash bool) (int, bool) {
	a := e.Active()
	if a.IsProne() {
		_ = e.Spend(a.ID, EncounterStand)
	}
	if dash {
		_ = e.Spend(a.ID, EncounterDash)
	}
	went := 0
	if !e.InReach(a.ID, e.player().ID, 5) {
		went = e.comeBack(a)
	}
	return went, e.InReach(a.ID, e.player().ID, 5)
}

// CastsDivineAid reports that the active companion, a Priest Acolyte, can cast its
// Healing Word on target now.
func (e *Encounter) CastsDivineAid(id, target uuid.UUID) bool {
	a := e.actor(id)
	return a != nil && a.Foe != nil && a.Foe.Foe != nil && a.Foe.Foe.Slug == srd521.FoePriestAcolyte && !a.UseSpent(srd521.FoeHealingWord) &&
		e.Budget.BonusAction && !e.Silenced(id) && !a.Quelled && a.BefuddlementCast == "" &&
		(id == target || e.InReach(id, target, healingWordFeet) && e.CanSee(id, target))
}
