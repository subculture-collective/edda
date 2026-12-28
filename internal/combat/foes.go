package combat

import (
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// An encounter holds the player and one or more foes (docs/multi-creature-encounters.md).
// The encounter's Space, Bandit, Beast, Foe and NPCTactic are the facts of its
// focus: the foe the player's current action targets, or the NPC whose turn
// it is. Each other foe keeps its own facts in its actor's Foe until the
// focus moves to it. A two-actor encounter never moves its focus and saves
// neither Focus nor Foe, so its stored form is unchanged.

// FoeFacts are one foe's declared facts while another foe is the focus.
type FoeFacts struct {
	Horse  *HorseFacts           `json:"riding_horse,omitempty"`
	Space  *Space                `json:"space,omitempty"`
	Bandit *srd521.BanditProfile `json:"bandit,omitempty"`
	Beast  *srd521.BeastProfile  `json:"beast,omitempty"`
	Foe    *srd521.FoeStatBlock  `json:"foe,omitempty"`
	Tactic string                `json:"tactic,omitempty"`
	// Summon is a summoned ally's bond and stat block (docs/summons.md).
	Summon *srd521.Summon `json:"summon,omitempty"`
}

// FoeStart is a foe joining a new encounter with its own facts.
type FoeStart struct {
	Actor EncounterActor
	Facts FoeFacts
	// Incapacitated is a foe that joins with that condition, which gives its
	// Initiative roll Disadvantage.
	Incapacitated bool
	// Warned is an ally close to the player's Weapon of Warning, which gives its
	// Initiative roll Advantage.
	Warned bool
}

// NewEncounterWith rolls initiative for the player and every foe, in that
// order. Higher totals go first; equal totals keep the player first and the
// foes in the given order. The first foe is the focus.
func NewEncounterWith(player EncounterActor, foes []FoeStart, dexterity int, dice srd521.Dice, advantage ...string) (*Encounter, error) {
	if len(foes) == 0 || foes[0].Actor.Ally {
		return nil, fmt.Errorf("an encounter needs a foe")
	}
	e, err := NewEncounter(player, foes[0].Actor, dexterity, dice, advantage...)
	if err != nil {
		return nil, err
	}
	e.Space, e.Bandit, e.Beast, e.Foe, e.NPCTactic = foes[0].Facts.Space, foes[0].Facts.Bandit, foes[0].Facts.Beast, foes[0].Facts.Foe, foes[0].Facts.Tactic
	if foes[0].slowed() {
		first := e.actor(foes[0].Actor.ID)
		if err := secondInitiative(first, true, dice); err != nil {
			return nil, err
		}
		if p := e.player(); first.Initiative <= p.Initiative {
			e.Actors = []EncounterActor{*p, *first}
		}
		e.ResetBudget()
	}
	if len(foes) == 1 {
		return e, nil
	}
	e.Focus, e.Target = foes[0].Actor.ID, foes[0].Actor.ID
	for _, f := range foes[1:] {
		n := dice.Intn(20) + 1
		if n < 1 || n > 20 {
			return nil, fmt.Errorf("invalid initiative dice")
		}
		foe := f.Actor
		foe.Player = false
		foe.Initiative, foe.InitiativeDie = n+foe.Initiative, n
		facts := f.Facts
		foe.Foe = &facts
		// Advantage and Disadvantage cancel each other.
		if slowed := f.slowed(); slowed != f.Warned {
			if err := secondInitiative(&foe, slowed, dice); err != nil {
				return nil, err
			}
		}
		// After every actor with an equal or higher total.
		at := len(e.Actors)
		for i, a := range e.Actors {
			if foe.Initiative > a.Initiative {
				at = i
				break
			}
		}
		e.Actors = append(e.Actors[:at], append([]EncounterActor{foe}, e.Actors[at:]...)...)
	}
	e.ResetBudget()
	return e, nil
}

// slowed reports a foe that rolls Initiative with Disadvantage.
func (f FoeStart) slowed() bool {
	return f.Incapacitated || f.Facts.Foe != nil && f.Facts.Foe.SunlightSensitive() && (f.Actor.Sunlit || f.Facts.Space != nil && f.Facts.Space.Sunlight)
}

// secondInitiative rolls the second d20 of Advantage or Disadvantage on a creature's
// Initiative, a Dexterity check, and keeps the higher or the lower.
func secondInitiative(a *EncounterActor, lower bool, dice srd521.Dice) error {
	n := dice.Intn(20) + 1
	if n < 1 || n > 20 {
		return fmt.Errorf("invalid initiative dice")
	}
	if lower && n < a.InitiativeDie || !lower && n > a.InitiativeDie {
		a.Initiative, a.InitiativeDie = a.Initiative-a.InitiativeDie+n, n
	}
	return nil
}

// SunlightSensitive reports a creature that has Disadvantage on attack rolls
// and ability checks because it stands in sunlight, by a ruling or a live Daylight. An
// Antimagic Field keeps the spell's sunlight out.
func (e *Encounter) SunlightSensitive(id uuid.UUID) bool {
	foe, space, a := e.RosterOf(id), e.SpaceOf(id), e.actor(id)
	return foe != nil && foe.SunlightSensitive() && (space != nil && space.Sunlight || a != nil && a.Sunlit && !a.Quelled)
}

// Foes lists the foes in initiative order, defeated ones included.
func (e *Encounter) Foes() []EncounterActor {
	var foes []EncounterActor
	for _, a := range e.Actors {
		if !a.Player && !a.Ally {
			foes = append(foes, a)
		}
	}
	return foes
}

// Multi reports an encounter with more than one foe, or with an ally: any
// encounter beyond the player and one foe.
func (e *Encounter) Multi() bool { return len(e.Actors) > 2 }

// Living reports a foe still in the fight and not away from it.
func (e *Encounter) Living(id uuid.UUID) bool {
	a := e.actor(id)
	return a != nil && !a.Player && !a.Ally && a.HP > 0 && !e.Away(id)
}

// Standing reports a creature still in the fight: it has Hit Points and no
// melee hit has knocked it out (srd521.KnockOutSource). Cunning Strike's Knock
// Out, Sleep and the like only take turns away.
func (a EncounterActor) Standing() bool { return a.HP > 0 && !a.KnockedOut() }

// standing reports a foe that Living reports and no melee hit knocked out.
func (e *Encounter) standing(id uuid.UUID) bool {
	return e.Living(id) && e.actor(id).Standing()
}

// Facing is the foe the player's move is measured from when it names none.
func (e *Encounter) Facing() uuid.UUID { return e.npc().ID }

// FocusOn makes foe id the focus: the current focus's facts move to its actor
// and id's facts become the encounter's. It refuses a creature that is not a
// foe here.
func (e *Encounter) FocusOn(id uuid.UUID) error {
	current := e.npc()
	if current.ID == id && !current.Player {
		return nil
	}
	next := e.actor(id)
	if next == nil || next.Player || next.Ally || next.Foe == nil {
		return fmt.Errorf("that creature is not a foe in this encounter")
	}
	current.Foe = &FoeFacts{Space: e.Space, Bandit: e.Bandit, Beast: e.Beast, Foe: e.Foe, Tactic: e.NPCTactic}
	f := next.Foe
	e.Space, e.Bandit, e.Beast, e.Foe, e.NPCTactic = f.Space, f.Bandit, f.Beast, f.Foe, f.Tactic
	next.Foe = nil
	e.Focus = id
	return nil
}

// Aim focuses the foe the player's action targets and remembers it, so the
// focus returns to it when the player's next turn starts.
func (e *Encounter) Aim(id uuid.UUID) error {
	if err := e.FocusOn(id); err != nil {
		return err
	}
	if e.Multi() {
		e.Target = id
	}
	return nil
}

// Refocus moves the focus off a defeated foe: to the player's remembered
// target while it stands, otherwise to the first foe that does. A foe whose turn waits for
// the player's Reaction stays the focus, because the rest of its turn is still its own.
func (e *Encounter) Refocus() {
	if !e.Multi() {
		return
	}
	if id := e.Active().ID; !e.AlertSwap && e.standing(id) {
		_ = e.FocusOn(id)
		return
	}
	if e.standing(e.Target) {
		_ = e.FocusOn(e.Target)
		return
	}
	if e.standing(e.npc().ID) {
		return
	}
	// A foe that is away becomes the focus only when no other is left.
	for _, away := range []bool{false, true} {
		for _, a := range e.Actors {
			if !a.Player && !a.Ally && a.Standing() && e.Away(a.ID) == away {
				_ = e.FocusOn(a.ID)
				e.Target = a.ID
				return
			}
		}
	}
}

// SpaceOf is the declared space between the player and foe id: the focus's
// Space, or the foe's own. Any other creature gets the focus's Space, as in
// the two-actor encounter.
func (e *Encounter) SpaceOf(id uuid.UUID) *Space {
	if a := e.actor(id); a != nil && !a.Player && a.Foe != nil {
		return a.Foe.Space
	}
	return e.Space
}

// DistanceTo is the declared distance between the player and foe id, or -1
// while unresolved.
func (e *Encounter) DistanceTo(id uuid.UUID) int {
	if s := e.SpaceOf(id); s != nil && s.DistanceFeet != nil {
		return *s.DistanceFeet
	}
	return -1
}

// SetFoeSpace replaces foe id's declared space after a new ruling.
func (e *Encounter) SetFoeSpace(id uuid.UUID, space Space) {
	if feet := space.along(); feet >= 0 {
		space.put(feet, e.rise(id, e.player().ID))
	}
	space = e.walled(id, space)
	if a := e.actor(id); a != nil && !a.Player && a.Foe != nil {
		a.Foe.Space = &space
		return
	}
	e.Space = &space
}

// FoeProfile is foe id's declared stat block.
func (e *Encounter) FoeProfile(id uuid.UUID) (*srd521.BanditProfile, *srd521.BeastProfile) {
	if a := e.actor(id); a != nil && !a.Player && a.Foe != nil {
		return a.Foe.Bandit, a.Foe.Beast
	}
	return e.Bandit, e.Beast
}

// spaceBetween is the declared space between two creatures of the encounter.
// One of them must be the player; foes have no declared space between them.
// A single-foe encounter keeps its one symmetric space.
func (e *Encounter) spaceBetween(a, b string) *Space {
	if !e.Multi() {
		return e.Space
	}
	player := e.player().ID.String()
	switch player {
	case a:
		if id, err := uuid.Parse(b); err == nil {
			return e.SpaceOf(id)
		}
	case b:
		if id, err := uuid.Parse(a); err == nil {
			return e.SpaceOf(id)
		}
	}
	return nil
}

// Within5 reports whether creatures a and b stand within 5 feet of each other:
// by a declared ruling (Space.Near) on either of them, or because one is an ally
// that went to the other. An unresolved ruling returns an error.
func (e *Encounter) Within5(a, b uuid.UUID) (bool, error) {
	if e.Parted(a, b) || e.shelled(a, b) {
		return false, nil
	}
	if e.Paired(a, b) {
		return true, nil
	}
	sa, sb := e.SpaceOf(a), e.SpaceOf(b)
	if sa == nil || sb == nil || (sa.Near == nil && sb.Near == nil) {
		return false, fmt.Errorf("Clarify which creatures stand within 5 feet of each other.")
	}
	for _, id := range sa.Near {
		if id == b {
			return true, nil
		}
	}
	for _, id := range sb.Near {
		if id == a {
			return true, nil
		}
	}
	return false, nil
}

// Within30 reports whether foes a and b stand within 30 feet of each other by
// a declared ruling on either of them: Space.Within30, or Space.Near for a
// creature within 5 feet. Without a ruling they do not.
func (e *Encounter) Within30(a, b uuid.UUID) bool {
	if near, err := e.Within5(a, b); err == nil && near {
		return true
	}
	sa, sb := e.SpaceOf(a), e.SpaceOf(b)
	return sa != nil && sb != nil && (slices.Contains(sa.Within30, b) || slices.Contains(sb.Within30, a))
}

// nextTurn moves the turn cursor to the next actor still in the fight,
// wrapping into a new round. Defeated foes take no turns.
func (e *Encounter) nextTurn() {
	// Multiattack Defense and Superior Hunter's Defense last for one turn.
	e.HitYou, e.Defense = nil, nil
	e.endReflexes()
	for range e.Actors {
		if e.startReflexes() {
			return
		}
		e.Turn++
		if e.Turn == len(e.Actors) {
			e.Turn = 0
			e.Round++
		}
		if m := e.Mount; m != nil && e.Active().ID == m.Horse && (m.Controlled || m.Round == e.Round) {
			continue
		}
		if a := e.Active(); a.Player || a.HP > 0 || !e.Multi() {
			return
		}
		e.clearTurnStart()
	}
}

// Defeated reports that no foe is left standing: each one is dead or was
// knocked out by a melee hit.
func (e *Encounter) Defeated() bool {
	for _, a := range e.Actors {
		if !a.Player && !a.Ally && a.Standing() {
			return false
		}
	}
	return true
}

// FocusFoe is the foe that is the encounter's focus.
func (e *Encounter) FocusFoe() *EncounterActor { return e.npc() }

// Focused is a detached copy of the encounter focused on foe id, for a
// preview. It shares nothing it changes with e.
func (e *Encounter) Focused(id uuid.UUID) (*Encounter, error) {
	copy := *e
	copy.Actors = append([]EncounterActor(nil), e.Actors...)
	if err := copy.FocusOn(id); err != nil {
		return nil, err
	}
	return &copy, nil
}

// FactsOf is the declared facts of a creature other than the player: the
// focus foe's own, or the ones its actor keeps. A creature that is not in the
// encounter, or the player, has none.
func (e *Encounter) FactsOf(id uuid.UUID) (FoeFacts, bool) {
	a := e.actor(id)
	switch {
	case a == nil || a.Player:
		return FoeFacts{}, false
	case a.Foe != nil:
		return *a.Foe, true
	case a.Ally:
		return FoeFacts{}, false
	}
	return FoeFacts{Space: e.Space, Bandit: e.Bandit, Beast: e.Beast, Foe: e.Foe, Tactic: e.NPCTactic}, true
}
