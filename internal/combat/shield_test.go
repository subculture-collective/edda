package combat

import (
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func shieldEncounter(playerFirst bool) (*Encounter, *EncounterActor, *EncounterActor) {
	player := EncounterActor{ID: uuid.New(), Name: "Mira", Player: true, HP: 20, MaxHP: 20, Speed: 30}
	foe := EncounterActor{ID: uuid.New(), Name: "Foe", HP: 10, MaxHP: 10, Speed: 30}
	actors := []EncounterActor{player, foe}
	if !playerFirst {
		actors = []EncounterActor{foe, player}
	}
	e := &Encounter{Reaction: &ReactionState{Available: true}, Status: "active", Round: 1, Actors: actors}
	return e, &player, &foe
}

// Shield lasts until the start of the caster's next turn, whichever side
// acts first, and adds 5 Armor Class meanwhile.
func TestShieldLastsUntilTheCastersNextTurn(t *testing.T) {
	for _, playerFirst := range []bool{true, false} {
		e, player, foe := shieldEncounter(playerFirst)
		// The foe is the active creature when the Reaction is cast.
		for e.Active().ID != foe.ID {
			e.Advance()
		}
		e.AddShield(player.ID, "cast-1")
		if e.ExpireTurnEffects(); !e.Shielded(player.ID) || e.ArmorBonus(player.ID) != srd521.ShieldArmorBonus {
			t.Fatalf("first %t: not shielded", playerFirst)
		}
		// The foe's turn ends and the player's starts: Shield is gone.
		e.Advance()
		ended := e.ExpireTurnEffects()
		if !e.Active().Player || e.Shielded(player.ID) || e.ArmorBonus(player.ID) != 0 || len(ended) != 1 || ended[0].Kind != TurnEffectShield {
			t.Fatalf("first %t: %+v", playerFirst, ended)
		}
	}
}

func TestShieldAndHasteBonusesAdd(t *testing.T) {
	e, player, _ := shieldEncounter(true)
	e.AddSelfSpell(TurnEffect{ID: "h", Kind: TurnEffectHaste, TargetID: player.ID}, 10)
	e.AddShield(player.ID, "s")
	if e.ArmorBonus(player.ID) != srd521.HasteArmorBonus+srd521.ShieldArmorBonus {
		t.Fatalf("bonus %d", e.ArmorBonus(player.ID))
	}
	// A recast is not another bonus.
	e.AddShield(player.ID, "s2")
	if e.ArmorBonus(player.ID) != srd521.HasteArmorBonus+srd521.ShieldArmorBonus {
		t.Fatalf("recast %d", e.ArmorBonus(player.ID))
	}
}

func TestShieldWindowSpendsTheReactionOnce(t *testing.T) {
	e, _, foe := shieldEncounter(false)
	e.Turn = 0
	e.Reaction.Pending = &ReactionTrigger{TargetID: foe.ID, Shield: &ShieldTrigger{Attack: &srd521.AttackReceipt{Outcome: "hit"}}}
	if !e.ShieldPending() || e.DeflectPending() || e.CuttingWordsPending() || e.DamagedPending() {
		t.Fatal("window kind")
	}
	// An Opportunity Attack can't be taken in a Shield window.
	if err := e.SpendReaction(); err == nil {
		t.Fatal("opportunity attack spent the Shield window")
	}
	if err := e.SpendShield(); err != nil || e.Reaction.Available {
		t.Fatalf("spend: %v", err)
	}
	if err := e.SpendShield(); err == nil {
		t.Fatal("spent twice")
	}
}

// Haste's extra action pays for a Utilize before the action does, as it does
// for Dash, Disengage and Hide.
func TestUtilizeSpendsHasteActionFirst(t *testing.T) {
	e, player, _ := shieldEncounter(true)
	e.Budget = TurnBudget{Action: true, BonusAction: true, Movement: 30, HasteAction: true}
	if err := e.Spend(player.ID, EncounterUtilize); err != nil || e.Budget.HasteAction || !e.Budget.Action {
		t.Fatalf("first: %v %+v", err, e.Budget)
	}
	if err := e.Spend(player.ID, EncounterUtilize); err != nil || e.Budget.Action {
		t.Fatalf("second: %v %+v", err, e.Budget)
	}
	if err := e.Spend(player.ID, EncounterUtilize); err == nil {
		t.Fatal("a third Utilize was free")
	}
}

// Haste's end queues the lethargy; the lethargy runs through the end of the
// creature's next turn and takes its Incapacitated instance with it.
func TestHasteEndQueuesLethargyThatEndsAfterTheNextTurn(t *testing.T) {
	e, player, foe := shieldEncounter(true)
	e.AddSelfSpell(TurnEffect{ID: "h", Kind: TurnEffectHaste, Spell: srd521.HasteSpell, CasterID: player.ID, TargetID: player.ID, Concentration: true}, 10)
	e.Hasten(player.ID)
	// The foe's turn: Concentration is lost.
	e.Advance()
	if e.Active().ID != foe.ID {
		t.Fatal("not the foe's turn")
	}
	if e.EndConcentrationEffects(""); len(e.LethargyDue) != 1 || e.LethargyDue[0] != player.ID || e.actor(player.ID).HasteSpell {
		t.Fatalf("due %v", e.LethargyDue)
	}
	for _, id := range e.TakeLethargyDue() {
		instance := srd521.ConditionInstance{ID: "l", Condition: srd521.ConditionIncapacitated, Source: srd521.SourceID(srd521.HasteSpell)}
		var err error
		if e.actor(id).Conditions, err = e.actor(id).Conditions.WithInstance(instance); err != nil {
			t.Fatal(err)
		}
		e.AddLethargy(id, "l", false)
	}
	if len(e.LethargyDue) != 0 || !e.Lethargic(player.ID) || actorSpeed(*e.actor(player.ID)) != 0 || !e.actor(player.ID).IsIncapacitated() {
		t.Fatalf("lethargy: %+v", e.actor(player.ID))
	}
	// The player's next turn begins: still lethargic, no movement.
	e.Advance()
	if e.ExpireTurnEffects(); !e.Active().Player || !e.Lethargic(player.ID) || e.Budget.Movement != 0 || !e.actor(player.ID).IsIncapacitated() {
		t.Fatalf("next turn: %+v budget %+v", e.actor(player.ID), e.Budget)
	}
	// It ends as the following turn starts, with its condition.
	e.Advance()
	e.ExpireTurnEffects()
	if e.Lethargic(player.ID) || e.actor(player.ID).Lethargic || e.actor(player.ID).IsIncapacitated() || actorSpeed(*e.actor(player.ID)) != 30 {
		t.Fatalf("ended: %+v", e.actor(player.ID))
	}
}

// A Haste that is replaced by a new Haste is not an ending.
func TestRecastHasteQueuesNoLethargy(t *testing.T) {
	e, player, _ := shieldEncounter(true)
	e.AddSelfSpell(TurnEffect{ID: "h", Kind: TurnEffectHaste, CasterID: player.ID, TargetID: player.ID}, 10)
	e.AddSelfSpell(TurnEffect{ID: "h2", Kind: TurnEffectHaste, CasterID: player.ID, TargetID: player.ID}, 10)
	if len(e.LethargyDue) != 0 {
		t.Fatalf("due %v", e.LethargyDue)
	}
}

// A Haste cast again on the caster's own turn gives the extra movement once.
func TestRecastHasteDoublesSpeedOnce(t *testing.T) {
	e, player, _ := shieldEncounter(true)
	e.Budget.Movement = 30
	for _, id := range []string{"h", "h2"} {
		e.AddSelfSpell(TurnEffect{ID: id, Kind: TurnEffectHaste, CasterID: player.ID, TargetID: player.ID}, 10)
		e.Hasten(player.ID)
	}
	if e.Budget.Movement != 60 || !e.Budget.HasteAction {
		t.Fatalf("budget %+v", e.Budget)
	}
}

// #2357 I31: a Potion of Speed's Haste ends without the lethargy the spell
// leaves.
func TestPotionHasteLeavesNoLethargy(t *testing.T) {
	e, player, _ := shieldEncounter(true)
	e.AddSelfSpell(TurnEffect{ID: "p", Kind: TurnEffectHaste, Spell: srd521.HasteSpell, CasterID: player.ID, TargetID: player.ID, Choice: HasteFromPotion}, 10)
	own := 30
	e.Budget.Movement = own
	if e.Hasten(player.ID); !e.Hasted(player.ID) || e.Budget.Movement != 2*own || !e.Budget.HasteAction {
		t.Fatalf("the potion doesn't haste: %+v", e.Budget)
	}
	e.EndTurnEffect("p", player.ID)
	if e.Hasted(player.ID) || len(e.LethargyDue) != 0 || e.Budget.Movement != own || e.Budget.HasteAction {
		t.Errorf("after the potion: hasted %v, lethargy due %v, %+v", e.Hasted(player.ID), e.LethargyDue, e.Budget)
	}
	e.AddSelfSpell(TurnEffect{ID: "h", Kind: TurnEffectHaste, Spell: srd521.HasteSpell, CasterID: player.ID, TargetID: player.ID, Concentration: true}, 10)
	if e.EndTurnEffect("h", player.ID); len(e.LethargyDue) != 1 {
		t.Errorf("after the spell: lethargy due %v", e.LethargyDue)
	}
}
