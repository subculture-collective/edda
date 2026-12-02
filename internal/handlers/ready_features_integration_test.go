//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// A level 7 Barbarian's Armor Class is derived by Unarmored Defense, and its
// Attack action makes two attacks on its own turn (#438, #446).
func TestIntegrationBarbarianUnarmoredDefenseAndExtraAttack(t *testing.T) {
	f := newFeatureTable(t, "barbarian7")
	f.openFoe()
	sheet := f.sheet()
	if ac := sheet.Defenses["armor-class"]; ac.Value != 14 || ac.Derivation[0].SourceID != "srd-5.2.1:content/barbarian/unarmored-defense" {
		t.Fatalf("Armor Class %+v", ac)
	}
	// Feral Instinct gives the Barbarian's Initiative two d20s.
	f.act(combat.EncounterStart, "", f.target, 18, 17, 1)
	if got := f.playerActor().AttacksPerAction; got != 2 {
		t.Fatalf("attacks per action %d", got)
	}
	strike := game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: srd521.UnarmedDamage}
	first := f.previewIntent(strike)
	if !first.Available || first.Costs[0].ResourceID != "attack-action" || !strings.Contains(strings.Join(first.Options, " "), "makes 2 attacks") || !slices.Contains(first.SourceIDs, "srd-5.2.1:content/barbarian/extra-attack") {
		t.Fatalf("first preview: %+v", first)
	}
	f.roll(f.request(first, f.target), 15)
	second := f.previewIntent(strike)
	if !second.Available || second.Costs[0].ResourceID != "extra-attack" {
		t.Fatalf("second preview: %+v", second)
	}
	f.roll(f.request(second, f.target), 15)
	f.refused(strike, "no eligible action")
}

// Studied Attacks: a miss gives Advantage on the next attack roll against that
// creature, which spends it (#745).
func TestIntegrationStudiedAttacks(t *testing.T) {
	f := newFighterTable(t, 13)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	if f.playerActor().Studied != nil {
		t.Fatal("a window before any attack")
	}
	// A natural 1 misses and opens the window on the foe.
	request := f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: srd521.UnarmedDamage}), f.target)
	f.rollsBack(request, []int{1}, actionStages[1:]...)
	if f.playerActor().Studied != nil {
		t.Fatal("a rolled-back miss opened a window")
	}
	request, result := f.races(request, 1)
	miss := receiptAs[srd521.UnarmedReceipt](t, result)
	if miss.Attack.Outcome != "miss" || len(miss.Attack.Advantage) != 0 {
		t.Fatalf("first attack: %+v", miss.Attack)
	}
	window := f.playerActor().Studied
	if window == nil || window.TargetID != f.target {
		t.Fatalf("window: %+v", window)
	}
	f.replays(request, result)
	if f.playerActor().Studied == nil {
		t.Fatal("a replay changed the window")
	}
	// The next roll has Advantage (two d20s) and spends the window.
	next := f.act(combat.EncounterUnarmed, srd521.UnarmedDamage, f.target, 3, 15)
	rolled := receiptAs[srd521.UnarmedReceipt](t, next).Attack
	if !slices.Contains(rolled.Advantage, srd521.StudiedAdvantage) || rolled.Die != 15 || !slices.Contains(rolled.SourceIDs, srd521.StudiedSource) {
		t.Fatalf("Advantage attack: %+v", rolled)
	}
	if f.playerActor().Studied != nil {
		t.Fatal("the window was not spent")
	}
	// The third attack of the Action has no Advantage: one d20.
	third := receiptAs[srd521.UnarmedReceipt](t, f.act(combat.EncounterUnarmed, srd521.UnarmedDamage, f.target, 15)).Attack
	if len(third.Advantage) != 0 {
		t.Fatalf("third attack: %+v", third)
	}
}

// Hide: a DC 15 Dexterity (Stealth) check out of the foe's sight and behind
// Three-Quarters Cover gives the Invisible condition until an attack roll
// (#1137).
func TestIntegrationHide(t *testing.T) {
	f := newFighterTable(t, 4)
	hide := game.ActionIntent{Kind: combat.EncounterHide}
	f.refused(hide, "No supported encounter")
	f.act(combat.EncounterStart, "", f.target, 18, 1)

	// The open scene, Half Cover and Three-Quarters Cover in plain sight refuse.
	f.refused(hide, "Heavily Obscured or behind Three-Quarters")
	f.facts(`"distance_feet":10,"line_of_sight":true,"cover":"half"`)
	f.refused(hide, "Half Cover is not enough")
	f.facts(`"distance_feet":10,"line_of_sight":true,"cover":"three-quarters"`)
	f.refused(hide, "line of sight")
	f.facts(`"distance_feet":10,"line_of_sight":false,"cover":"three-quarters"`)

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(hide)
	if !p.Available || p.Modifier == nil || p.Modifier.Value != 2 || len(p.Costs) != 1 || p.Costs[0].ResourceID != "action" || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, []int{13}, actionStages[1:]...)
	if f.playerActor().Hidden != nil {
		t.Fatal("a rolled-back Hide took effect")
	}
	// 12 + 2 = 14 fails and changes nothing; the Action is still spent. The
	// Fighter's Tactical Mind may act on the failure, so it waits until the
	// Fighter accepts it.
	failed := f.roll(f.request(p, uuid.Nil), 12)
	if r := receiptAs[engine.HideReceipt](t, failed); r.Hidden || r.DiscoveryDC != 0 || r.Check.Total != 14 {
		t.Fatalf("failed Hide: %+v", r)
	}
	if w := f.encounter().Active().Roll; w == nil || !slices.Equal(w.Options, []string{srd521.RollTactical, srd521.RollAccept}) {
		t.Fatalf("Tactical Mind window: %+v", w)
	}
	accepted := receiptAs[engine.HideReceipt](t, f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterRollChoice, EntryID: srd521.RollAccept}), uuid.Nil)))
	if accepted.Hidden || accepted.Check.Total != 14 || accepted.RollChoice == nil || accepted.RollChoice.Spent {
		t.Fatalf("accepted Hide: %+v", accepted)
	}
	if player := f.playerActor(); player.Hidden != nil || player.Conditions.Has(srd521.ConditionInvisible) {
		t.Fatalf("a failed Hide changed the player: %+v", player)
	}
	f.endTurn()

	// 13 + 2 = 15 succeeds; the total is the DC to find the creature.
	request = f.request(f.previewIntent(hide), uuid.Nil)
	request, result := f.races(request, 13)
	r := receiptAs[engine.HideReceipt](t, result)
	if !r.Hidden || r.DiscoveryDC != 15 || r.Check.Total != 15 {
		t.Fatalf("Hide: %+v", r)
	}
	player := f.playerActor()
	if player.Hidden == nil || player.Hidden.DiscoveryDC != 15 || !player.Conditions.HasFromSource(srd521.ConditionInvisible, srd521.HideSource) {
		t.Fatalf("player: %+v", player)
	}
	f.replays(request, result)
	if f.playerActor().Hidden == nil {
		t.Fatal("a replay changed Hide")
	}
	// Hiding again is refused while hidden.
	f.refused(hide, "already hidden")

	// An attack roll ends it, and the roll itself had Advantage as an unseen
	// attacker (two d20s).
	f.endTurn()
	if f.playerActor().Hidden == nil {
		t.Fatal("a turn ended Hide")
	}
	f.facts(`"distance_feet":5,"line_of_sight":true,"cover":"none"`)
	strike := f.act(combat.EncounterUnarmed, srd521.UnarmedDamage, f.target, 3, 15)
	attack := receiptAs[srd521.UnarmedReceipt](t, strike).Attack
	if !slices.Contains(attack.Advantage, srd521.AttackerInvisible) || attack.Die != 15 {
		t.Fatalf("attack from hiding: %+v", attack)
	}
	if player := f.playerActor(); player.Hidden != nil || player.Conditions.Has(srd521.ConditionInvisible) {
		t.Fatalf("the attack roll did not end Hide: %+v", player)
	}
}
