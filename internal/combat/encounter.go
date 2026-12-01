package combat

import (
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const (
	EncounterStart    = "combat-start"
	EncounterEndTurn  = "combat-end-turn"
	EncounterMove     = "combat-move"
	EncounterDash     = "combat-dash"
	EncounterApproach = "combat-approach"
	EncounterRetreat  = "combat-retreat"
	EncounterStand    = "combat-stand"
	EncounterDodge    = "combat-dodge"
)

// Labels for the Disadvantage the Dodge action gives an attack, and its source.
const (
	DodgeDisadvantage = "target is Dodging"
	DodgeSource       = "srd-5.2.1:content/rules-glossary/dodge"
)

// EncounterActor is public state for the explicitly known two-actor fixture.
type EncounterActor struct {
	ID            uuid.UUID `json:"id"`
	Name          string    `json:"name"`
	Player        bool      `json:"player"`
	HP            int       `json:"hp,omitempty"`
	MaxHP         int       `json:"max_hp,omitempty"`
	Initiative    int       `json:"initiative"`
	InitiativeDie int       `json:"initiative_die"`
	// InitiativeRoll records the dice when Advantage or Disadvantage touched
	// the player's roll.
	InitiativeRoll *srd521.InitiativeRoll `json:"initiative_roll,omitempty"`
	Speed          int                    `json:"speed,omitempty"`
	// Dodging is set by the Dodge action until the start of the actor's next
	// turn. Dodge reads it with the actor's current conditions and Speed.
	Dodging bool `json:"dodging,omitempty"`
	// Conditions holds the actor's Prone, Incapacitated and Unconscious state
	// under the same JSON keys as stats.srd521_conditions. Standing from Prone
	// costs half its speed.
	srd521.Conditions
}

// Public returns a detached preview without NPC HP or its unplayed tactic.
// The durable engine state retains these private mechanical inputs.
func (e *Encounter) Public() *Encounter {
	copy := *e
	copy.NPCTactic = ""
	copy.Actors = append([]EncounterActor(nil), e.Actors...)
	for i := range copy.Actors {
		if !copy.Actors[i].Player {
			copy.Actors[i].HP, copy.Actors[i].MaxHP = 0, 0
		}
	}
	return &copy
}

// TurnBudget persists the current actor's remaining turn resources.
type TurnBudget struct {
	SurgeAction    bool `json:"surge_action,omitempty"`
	SurgeUsed      bool `json:"surge_used,omitempty"`
	SpellSlotSpent bool `json:"spell_slot_spent,omitempty"`
	Action         bool `json:"action"`
	BonusAction    bool `json:"bonus_action"`
	// Movement is what remains at the actor's unprojected Speed.
	Movement int `json:"movement"`
	// Moved is the distance in feet stepped this turn.
	Moved int `json:"moved,omitempty"`
}

// Encounter is the supported two-actor fixture, separate from legacy combat.
// Initiative is rolled once. Equal totals put the player first (declared tie choice).
type Encounter struct {
	Bandit    *srd521.BanditProfile `json:"bandit,omitempty"`
	Beast     *srd521.BeastProfile  `json:"beast,omitempty"`
	Reaction  *ReactionState        `json:"reaction,omitempty"`
	NPCTactic string                `json:"npc_tactic,omitempty"`
	Space     *Space                `json:"space,omitempty"`
	ID        uuid.UUID             `json:"id"`
	Status    string                `json:"status"`
	Round     int                   `json:"round"`
	Turn      int                   `json:"turn"`
	Actors    []EncounterActor      `json:"actors"`
	Budget    TurnBudget            `json:"budget"`
	// Delayed holds the durable damage events waiting for a turn to end.
	Delayed []srd521.DelayedDamage `json:"delayed,omitempty"`
	// Emanation is the active Spirit Guardians, if any.
	Emanation *Emanation `json:"emanation,omitempty"`
	// Sapped is the creature a player's Sap hit gave Disadvantage on its next
	// attack roll. Its first attack roll consumes it; otherwise it ends at the
	// start of the player's next turn.
	Sapped *uuid.UUID `json:"sapped,omitempty"`

	// clock and clockRound are set by SetClock and never saved.
	clock, clockRound int
	// onStep observes approach steps and is never saved.
	onStep func() error
}

// NewEncounter rolls the ordinary fixture's initiative without model input.
// advantage names what gives the player's roll Advantage; an Incapacitated
// player rolls with Disadvantage, and the two cancel.
func NewEncounter(player, foe EncounterActor, dexterity int, dice srd521.Dice, advantage ...string) (*Encounter, error) {
	var disadvantage []string
	if player.IsIncapacitated() {
		disadvantage = []string{srd521.IncapacitatedDisadvantage}
	}
	p, roll, err := srd521.RollInitiativeDie(advantage, disadvantage, dice)
	if err != nil {
		return nil, err
	}
	player.InitiativeRoll = roll
	n := dice.Intn(20) + 1
	if n < 1 || n > 20 {
		return nil, fmt.Errorf("invalid initiative dice")
	}
	player.Player, player.Initiative, player.InitiativeDie = true, p+dexterity, p
	foe.Initiative, foe.InitiativeDie = n+foe.Initiative, n
	actors := []EncounterActor{player, foe}
	if foe.Initiative > player.Initiative {
		actors[0], actors[1] = foe, player
	}
	return &Encounter{Reaction: &ReactionState{Available: true}, ID: uuid.New(), Status: "active", Round: 1, Actors: actors, Budget: TurnBudget{Action: true, BonusAction: true, Movement: actorSpeed(actors[0])}}, nil
}

// Active returns the actor whose turn owns the budget.
func (e *Encounter) Active() *EncounterActor { return &e.Actors[e.Turn] }

// Spend validates and consumes one supported resource. A move spends five feet;
// scene/range adjudication remains a separate boundary.
func (e *Encounter) Spend(actor uuid.UUID, kind string) error {
	// A player at 0 HP stays in the encounter but can only end its turn.
	if e.Status != "active" || e.Active().ID != actor || (e.Active().HP <= 0 && kind != EncounterEndTurn) {
		return fmt.Errorf("not this actor's turn")
	}
	move := kind == EncounterMove || kind == EncounterApproach || kind == EncounterRetreat || kind == EncounterStand
	if reason := e.Active().UnavailableReason(move); reason != "" && kind != EncounterEndTurn {
		return fmt.Errorf("%s", reason)
	}
	switch kind {
	case srd521.ActionSurge:
		if e.Budget.SurgeUsed {
			return fmt.Errorf("Action Surge already used this turn")
		}
		e.Budget.SurgeUsed, e.Budget.SurgeAction = true, true
	case srd521.SpellCast, srd521.MartialAttack, EncounterDash, EncounterDodge:
		if e.Budget.Action {
			e.Budget.Action = false
		} else if kind != srd521.SpellCast && e.Budget.SurgeAction {
			e.Budget.SurgeAction = false
		} else {
			return fmt.Errorf("no eligible action remains")
		}
		if kind == EncounterDash {
			e.Budget.Movement += actorSpeed(*e.Active())
		}
		if kind == EncounterDodge {
			e.Active().Dodging = true
		}
	case srd521.ConsumableUse:
		if !e.Budget.BonusAction {
			return fmt.Errorf("bonus action already spent")
		}
		e.Budget.BonusAction = false
	case EncounterStand:
		half := e.StandCost()
		if !e.Active().Prone {
			return fmt.Errorf("You are not Prone.")
		}
		if e.Budget.Movement < half {
			return fmt.Errorf("Standing up requires %d feet of movement.", half)
		}
		e.Budget.Movement -= half
		e.Active().Prone = false
	case EncounterMove, EncounterApproach, EncounterRetreat:
		cost := e.MoveCost()
		// The step is paid at the Speed in force in the space being left.
		halved, err := e.Halved(actor)
		if err != nil {
			return err
		}
		if left := srd521.SwitchingMovementLeft(e.Budget.Movement, e.BaseSpeed(), halved); halved && left < cost {
			return fmt.Errorf("Inside Spirit Guardians, Speed is %d: %d feet of movement are left this turn, and this step needs %d.", srd521.HalvedSpeed(e.BaseSpeed()), max(0, left), cost)
		}
		if e.Budget.Movement < cost {
			if e.Active().Prone {
				return fmt.Errorf("Crawling 5 feet while Prone costs %d feet of movement; stand up or end your turn.", cost)
			}
			return fmt.Errorf("insufficient movement")
		}
		if kind != EncounterMove {
			if e.Space == nil {
				return fmt.Errorf("Clarify spatial facts before moving.")
			}
			space := *e.Space
			if err := space.Move(kind); err != nil {
				return err
			}
			e.Space = &space
		}
		e.Budget.Movement -= cost
		e.Budget.Moved += 5
	case EncounterEndTurn:
	default:
		return fmt.Errorf("unsupported encounter action")
	}
	return nil
}

// Approach moves the active NPC toward the player in 5-foot steps along the
// declared distance while it is beyond within feet and its movement and a
// clear path allow. It returns the feet closed and whether it ended within
// that distance. Unresolved spatial facts return an error before moving.
func (e *Encounter) Approach(within int) (int, bool, error) {
	if e.Space == nil {
		return 0, false, fmt.Errorf("Clarify spatial facts before moving.")
	}
	if err := e.Space.Validate(); err != nil {
		return 0, false, err
	}
	start := *e.Space.DistanceFeet
	for e.Status == "active" && *e.Space.DistanceFeet > within {
		// A blocked path, an unseen target or spent movement ends the approach.
		if e.Spend(e.Active().ID, EncounterApproach) != nil {
			break
		}
		if e.onStep != nil {
			if err := e.onStep(); err != nil {
				return 0, false, err
			}
		}
	}
	return start - *e.Space.DistanceFeet, *e.Space.DistanceFeet <= within, nil
}

// Advance ends a turn, resets its budget, and increments the round on wrap.
func (e *Encounter) Advance() {
	if e.Status != "active" {
		return
	}
	e.markDue()
	e.Turn++
	if e.Turn == len(e.Actors) {
		e.Turn = 0
		e.Round++
	}
	e.ResetBudget()
	// Dodge and a player's Sap last until the start of the actor's next turn.
	e.Active().Dodging = false
	if e.Active().Player {
		e.Sapped = nil
	}
	if e.Active().Player && e.Reaction != nil {
		e.Reaction.Available = true
	}
}

// ResetBudget gives the active actor a fresh turn budget. A player who
// regains Hit Points at the start of its turn gets its Speed back this way.
func (e *Encounter) ResetBudget() {
	e.Budget = TurnBudget{Action: true, BonusAction: true, Movement: actorSpeed(*e.Active())}
}

// SetHP synchronizes a committed actor change and finishes the fixture when
// the NPC is defeated. A player at 0 HP stays in it, Unconscious; the engine
// completes the encounter when the player dies.
func (e *Encounter) SetHP(id uuid.UUID, hp int) {
	for i := range e.Actors {
		if e.Actors[i].ID == id {
			e.Actors[i].HP = hp
		}
	}
	for _, a := range e.Actors {
		if a.HP <= 0 && !a.Player {
			e.Status = "completed"
		}
	}
}

// IncomingAttack names the player's durable facts that change an NPC attack
// made from the declared distance: Advantage against an Unconscious target,
// Advantage against a Prone target within 5 feet and Disadvantage beyond it,
// and a Critical Hit on any hit against an Unconscious target within 5 feet.
func (e *Encounter) IncomingAttack() (srd521.IncomingAttack, error) {
	var target srd521.IncomingAttack
	if e.Space == nil || e.Space.DistanceFeet == nil {
		return target, fmt.Errorf("Clarify spatial facts before attacking.")
	}
	within := *e.Space.DistanceFeet <= 5
	for _, a := range e.Actors {
		if !a.Player {
			continue
		}
		if a.Unconscious {
			target.Advantage = append(target.Advantage, "target is Unconscious")
			if within {
				target.CriticalOnHit = "target is Unconscious within 5 feet"
			}
		}
		if reason := e.dodgeDisadvantage(a); reason != "" {
			target.Disadvantage = append(target.Disadvantage, reason)
		}
		switch {
		case a.Prone && within:
			target.Advantage = append(target.Advantage, "target is Prone within 5 feet")
		case a.Prone:
			target.Disadvantage = append(target.Disadvantage, "target is Prone beyond 5 feet")
		}
	}
	return target, nil
}

// dodgeDisadvantage is DodgeDisadvantage while a's Dodge works against the
// active attacker: a is Dodging, can see the attacker, is not Incapacitated
// and its Speed is not 0. Each fact is read at attack time. In this two-actor
// fixture sight is symmetric, so the declared line of sight decides it; an
// unresolved sight ruling gives no benefit.
func (e *Encounter) dodgeDisadvantage(a EncounterActor) string {
	if !a.Dodging || a.IsIncapacitated() || actorSpeed(a) == 0 || e.Space == nil || e.Space.LineOfSight == nil || !*e.Space.LineOfSight || e.Space.Cover == "total" {
		return ""
	}
	return DodgeDisadvantage
}

// Sap records that the player's Sap hit target.
func (e *Encounter) Sap(target uuid.UUID) { e.Sapped = &target }

// TakeSap consumes the Sap on attacker and returns its Disadvantage label, or
// "" when attacker is not Sapped.
func (e *Encounter) TakeSap(attacker uuid.UUID) string {
	if e.Sapped == nil || *e.Sapped != attacker {
		return ""
	}
	e.Sapped = nil
	return srd521.SapDisadvantage
}

// NPCAttackDisadvantage previews, without consuming anything, why the active
// NPC's next attack roll has Disadvantage.
func (e *Encounter) NPCAttackDisadvantage() []string {
	var reasons []string
	if e.Sapped != nil && *e.Sapped == e.Active().ID {
		reasons = append(reasons, srd521.SapDisadvantage)
	}
	for _, a := range e.Actors {
		if a.Player {
			if reason := e.dodgeDisadvantage(a); reason != "" {
				reasons = append(reasons, reason)
			}
		}
	}
	return reasons
}

// SpendSpell enforces the SRD one-spell-slot-per-turn limit independently of
// action versus Bonus Action costs. It resets with the actor's turn budget.
func (e *Encounter) SpendSpell(actor uuid.UUID, bonus bool) error {
	if e.Budget.SpellSlotSpent {
		return fmt.Errorf("one spell slot can be spent per turn")
	}
	kind := srd521.SpellCast
	if bonus {
		kind = srd521.ConsumableUse
	}
	if err := e.Spend(actor, kind); err != nil {
		return err
	}
	e.Budget.SpellSlotSpent = true
	return nil
}

// MoveCost is the movement one 5-foot step costs the active actor. A Prone
// actor crawls: each foot costs 1 extra foot. The fixture declares no
// Difficult Terrain, so the 2-extra-feet case never arises.
func (e *Encounter) MoveCost() int {
	if e.Active().Prone {
		return 10
	}
	return 5
}

// PlayerAttackDisadvantage names the durable facts that give the player's
// attack rolls Disadvantage, on its own turn or as a reaction.
func (e *Encounter) PlayerAttackDisadvantage() []string {
	for _, a := range e.Actors {
		if a.Player && a.Prone {
			return []string{"attacker is Prone"}
		}
	}
	return nil
}

// StandCost is the movement the active actor spends to end its Prone condition.
func (e *Encounter) StandCost() int { return actorSpeed(*e.Active()) / 2 }

// actorSpeed keeps historical fixtures at 30 feet while honoring pinned actors.
// An Unconscious actor's Speed is 0.
func actorSpeed(actor EncounterActor) int {
	if actor.Unconscious {
		return 0
	}
	if actor.Speed > 0 {
		return actor.Speed
	}
	return 30
}
