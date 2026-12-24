//go:build integration

package handlers_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// aloft has the GM rule the actor 30 feet up, and returns the landing's ID.
func (f *featureTable) aloft() string {
	f.t.Helper()
	no, yes, height := false, true, 30
	landing, err := f.featureEngine().DeclareFall(f.t.Context(), f.campaign, testUserID, f.actor, game.DeclaredFall{Landing: srd521.FallSolid, Flying: &yes, OntoCreature: &no, FallPrevention: &no, HeightFeet: &height})
	f.must(err)
	return landing.ID
}

// falling is the ID of the fall the actor has to resolve, and whether it is still
// ruled in the air.
func (f *featureTable) falling() (fall string, aloft bool) {
	f.t.Helper()
	f.must(testPool.QueryRow(f.t.Context(), `SELECT COALESCE(stats#>>'{srd521_fall,id}',''),stats ? 'srd521_fly_landing' FROM player_characters WHERE id=$1`, f.actor).Scan(&fall, &aloft))
	return fall, aloft
}

// #2357 I34: Winged Boots give a Fly Speed of 30 feet for an hour and a charge, and
// set their wearer down unharmed when it is over.
func TestIntegrationWingedBoots(t *testing.T) {
	f := newPotionTable(t)
	boots := f.ring(srd521.WingedBootsID)
	p := f.previewIntent(use(boots))
	if !p.Available || !slices.Equal(p.Costs, []game.ActionCost{{ResourceID: "magic-action", Amount: 1}, {ResourceID: "item-charge:" + boots.String(), Amount: 1}}) {
		t.Fatalf("preview: %+v", p)
	}
	r := f.itemOnce(srd521.ItemUse, boots.String(), nil, append([][2]string{{"items", "UPDATE"}, {"player_characters", "UPDATE"}}, actionStages...)...)
	if r.Effect == nil || r.Effect.ExpiresAt != f.clock()+3600 || r.Action != srd521.ActionMagic || !strings.Contains(r.Reason, "Charges left: 3.") || f.itemProperty(boots, srd521.ItemChargesKey) != "3" || f.sheet().FlySpeed != 30 {
		t.Fatalf("receipt: %+v, Fly Speed %d", r, f.sheet().FlySpeed)
	}

	f.aloft()
	f.refused(game.ActionIntent{Kind: srd521.EquipmentRemove, EntryID: boots.String()}, "land before you take it off")
	if f.advance(0, 59); f.sheet().FlySpeed != 30 {
		t.Fatal("the boots stopped early")
	}
	f.advance(0, 1)
	if fall, aloft := f.falling(); fall != "" || aloft || f.sheet().FlySpeed != 0 || f.livePotions() != 0 {
		t.Fatalf("the hour is over: fall %q, aloft %v, Fly Speed %d", fall, aloft, f.sheet().FlySpeed)
	}

	// Using them again starts another hour, and they come off with it.
	f.act(srd521.ItemUse, boots.String(), uuid.Nil)
	if result := f.act(srd521.EquipmentRemove, boots.String(), uuid.Nil); !strings.Contains(result.Narrative, "The effect of the Winged Boots on ") || f.livePotions() != 0 || f.sheet().FlySpeed != 0 {
		t.Fatalf("off: %s", result.Narrative)
	}
}

// #2357 I34: Wings of Flying give a Fly Speed of 60 feet until a Magic action or an
// hour ends them. Their wearer falls, and they rest for 1d12 hours.
func TestIntegrationWingsOfFlying(t *testing.T) {
	f := newPotionTable(t)
	wings := f.ring(srd521.WingsOfFlyingID)
	r := f.itemOnce(srd521.ItemUse, wings.String(), []int{5}, append([][2]string{{"items", "UPDATE"}, {"player_characters", "UPDATE"}}, actionStages...)...)
	ready := func() int {
		t.Helper()
		at, err := strconv.Atoi(f.itemProperty(wings, srd521.ItemReadyKey))
		f.must(err)
		return at - f.clock()
	}
	if f.sheet().FlySpeed != 60 || ready() != 6*3600 || strings.Contains(r.Reason, "5") {
		t.Fatalf("Fly Speed %d, ready in %d: %s", f.sheet().FlySpeed, ready(), r.Reason)
	}

	landing := f.aloft()
	p := f.previewIntent(use(wings))
	if !p.Available || !slices.Equal(p.Costs, []game.ActionCost{{ResourceID: "magic-action", Amount: 1}}) || !strings.Contains(strings.Join(p.Options, " "), "you fall") {
		t.Fatalf("ending them: %+v", p)
	}
	r = receiptAs[srd521.ItemReceipt](t, f.act(srd521.ItemUse, wings.String(), uuid.Nil))
	fall, aloft := f.falling()
	if fall != landing || aloft || f.sheet().FlySpeed != 0 || ready() != 5*3600 || !strings.Contains(r.Reason, "resolve the fall") {
		t.Fatalf("ended: fall %q, aloft %v, ready in %d: %s", fall, aloft, ready(), r.Reason)
	}
	f.act(srd521.FallResolve, landing, uuid.Nil, 1, 1, 1)
	f.refused(use(wings), "at most 5 more hours")
	f.advance(5, 0)
	f.act(srd521.ItemUse, wings.String(), uuid.Nil, 1)

	// Their hour runs out in the air.
	landing = f.aloft()
	f.advance(1, 0)
	if fall, _ := f.falling(); fall != landing || ready() != 3600 {
		t.Fatalf("an hour later: fall %q, ready in %d", fall, ready())
	}
}

// #2357 I34: a flying item that starts or ends in a fight changes the wearer's
// movement on that turn.
func TestIntegrationFlyingItemInAFight(t *testing.T) {
	f := newPotionTable(t)
	wings := f.ring(srd521.WingsOfFlyingID)
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, f.weapon.String(), f.target, 18, 1)
	speeds := func(movement, speed, walk int) {
		t.Helper()
		if e := f.encounter(); e.Budget.Movement != movement || e.Active().Speed != speed || e.Active().WalkBeforeFlight != walk {
			t.Fatalf("%d feet left, Speed %d over %d; want %d, %d over %d", e.Budget.Movement, e.Active().Speed, e.Active().WalkBeforeFlight, movement, speed, walk)
		}
	}
	speeds(30, 30, 0)
	f.act(srd521.ItemUse, wings.String(), uuid.Nil, 5)
	speeds(60, 60, 30)
	f.refused(use(wings), "")
	f.passTurn(1)
	speeds(60, 60, 30)
	f.act(srd521.ItemUse, wings.String(), uuid.Nil)
	speeds(30, 30, 0)
}

// A Fly spell cast or ended in a fight changes the caster's movement too.
func TestIntegrationFlySpellInAFight(t *testing.T) {
	f := newWizardCastTable(t, srd521.FlySpell)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	walk := f.encounter().Budget.Movement
	f.roll(f.request(f.previewIntent(castIntent(srd521.FlySpell, 3)), f.actor))
	if e := f.encounter(); e.Budget.Movement != 60 || e.Active().Speed != 60 || e.Active().WalkBeforeFlight != walk {
		t.Fatalf("in the air: %+v, Speed %d over %d", e.Budget, e.Active().Speed, e.Active().WalkBeforeFlight)
	}
	f.act(srd521.EndConcentration, "", uuid.Nil)
	if e := f.encounter(); e.Budget.Movement != walk || e.Active().WalkBeforeFlight != 0 {
		t.Fatalf("on the ground: %+v, Speed %d", e.Budget, e.Active().Speed)
	}
}

// #2357 I38: a Cloak of Invisibility hides its wearer for an hour or until they
// pull the hood down, which takes no action. Attacks don't end it.
func TestIntegrationCloakOfInvisibility(t *testing.T) {
	f := newPotionTable(t)
	cloak := f.ring(srd521.CloakOfInvisibilityID)
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, f.weapon.String(), f.target, 18, 1)
	f.act(srd521.ItemUse, cloak.String(), uuid.Nil)
	if f.itemProperty(cloak, srd521.ItemChargesKey) != "2" || f.encounter().Budget.Action {
		t.Fatalf("charges %s, budget %+v", f.itemProperty(cloak, srd521.ItemChargesKey), f.encounter().Budget)
	}
	bite := func() srd521.AttackReceipt {
		t.Helper()
		turn := payloadOf(t, f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 1, 1))
		if len(turn.NPC) != 1 {
			t.Fatalf("the Wolf's turn: %+v", turn.NPC)
		}
		return turn.NPC[0]
	}
	if b := bite(); !slices.Contains(b.Disadvantage, srd521.TargetInvisible) {
		t.Fatalf("the Wolf's bite: %+v", b)
	}
	hit := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(f.previewIntent(attackIntent(f.weapon)), f.target), 2, 15, 4))
	if hit.Outcome != "hit" || !slices.Contains(hit.Advantage, srd521.AttackerInvisible) || f.livePotions() != 1 {
		t.Fatalf("the attack: %+v, %d live", hit, f.livePotions())
	}
	if !slices.ContainsFunc(f.sheet().Capabilities, func(c srd521.Capability) bool { return c.Label == "Invisible (Cloak of Invisibility)" }) {
		t.Fatalf("the sheet: %+v", f.sheet().Capabilities)
	}

	// The action is spent, and pulling the hood down still works.
	before := f.encounter().Budget
	p := f.previewIntent(use(cloak))
	if !p.Available || len(p.Costs) != 0 {
		t.Fatalf("hood down: %+v", p)
	}
	r := receiptAs[srd521.ItemReceipt](t, f.act(srd521.ItemUse, cloak.String(), uuid.Nil))
	if after := f.encounter().Budget; r.Action != srd521.EndsFreely || after.Action != before.Action || after.BonusAction != before.BonusAction || after.Movement != before.Movement || f.livePotions() != 0 || f.itemProperty(cloak, srd521.ItemChargesKey) != "2" {
		t.Fatalf("hood down: %+v, budget %+v", r, after)
	}
	turn := payloadOf(t, f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 1))
	if slices.Contains(turn.NPC[0].Disadvantage, srd521.TargetInvisible) {
		t.Fatalf("still hidden: %+v", turn.NPC[0])
	}
}

// #2357 I29: a Ring of Invisibility hides its wearer until it comes off or a Bonus
// Action ends it.
func TestIntegrationRingOfInvisibility(t *testing.T) {
	f := newThiefTable(t, 5, true)
	ring := f.ring(srd521.RingOfInvisibilityID)
	invisible := func() bool {
		return slices.ContainsFunc(f.sheet().Capabilities, func(c srd521.Capability) bool { return c.Label == "Invisible (Ring of Invisibility)" })
	}
	f.act(srd521.ItemUse, ring.String(), uuid.Nil)
	if f.advance(24*30, 0); !invisible() {
		t.Fatal("visible after a month")
	}
	if f.act(srd521.EquipmentRemove, ring.String(), uuid.Nil); invisible() || f.livePotions() != 0 {
		t.Fatal("invisible without the ring")
	}
	f.act(srd521.EquipmentEquip, ring.String(), uuid.Nil)
	if invisible() {
		t.Fatal("invisible with the ring back on")
	}

	f.act(combat.EncounterStart, "", f.target, 18, 1)
	fast := game.ActionIntent{Kind: srd521.ItemUse, EntryID: ring.String() + ":fast-hands"}
	f.act(fast.Kind, fast.EntryID, uuid.Nil)
	if b := f.encounter().Budget; !b.Action || b.BonusAction || !invisible() {
		t.Fatalf("Fast Hands: %+v", b)
	}
	f.refused(use(ring), "")
	f.passTurn(2)
	f.refused(fast, "already takes a Bonus Action")
	f.act(srd521.ItemUse, ring.String(), uuid.Nil)
	if b := f.encounter().Budget; !b.Action || b.BonusAction || invisible() {
		t.Fatalf("visible again: %+v", b)
	}
}

// A Wild Shape form takes the ring in, and its effect ends.
func TestIntegrationWornPowerMergesIntoWildShape(t *testing.T) {
	f := newDruidTable(t)
	ring := f.ring(srd521.RingOfInvisibilityID)
	f.act(srd521.ItemUse, ring.String(), uuid.Nil)
	// The Invisible condition gives Advantage on Initiative.
	f.act(combat.EncounterStart, "", f.target, 18, 17, 1)
	result := f.act(combat.EncounterWildShape, "wolf", uuid.Nil)
	if !strings.Contains(result.Narrative, "The effect of the Ring of Invisibility on ") || f.livePotions() != 0 || f.encounter().Budget.Movement != 40 {
		t.Fatalf("%s, %d live, %+v", result.Narrative, f.livePotions(), f.encounter().Budget)
	}
	f.refused(use(ring), "")
}
