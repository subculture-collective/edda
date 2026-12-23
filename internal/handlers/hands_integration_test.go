//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func holdIntent(item uuid.UUID) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.EquipmentEquip, EntryID: item.String()}
}

func stowIntent(item uuid.UUID) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.EquipmentRemove, EntryID: item.String()}
}

func (f *featureTable) inHand(item uuid.UUID) bool {
	f.t.Helper()
	return f.number(`SELECT equipped::int FROM items WHERE id=$1`, item) == 1
}

// stowed adds a carried weapon that no hand holds.
func (f *featureTable) stowed(id, name string) uuid.UUID {
	f.t.Helper()
	item := f.alsoEquip(id, name)
	f.exec(`UPDATE items SET equipped=false WHERE id=$1`, item)
	return item
}

// handsTable is a Fighter with no Shield that holds a Longsword and carries a
// Mace and a Handaxe, 5 feet from a Wolf with 100 Hit Points.
func handsTable(t *testing.T) (f *featureTable, mace, handaxe uuid.UUID) {
	t.Helper()
	f = &featureTable{spatialFixture: newSpatialFixture(t), faces: &fallFaces{}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,shield}','false') WHERE id=$1`, f.actor)
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	return f, f.stowed("mace", "Mace"), f.stowed("handaxe", "Handaxe")
}

func TestIntegrationHoldAndPutAwayWeapons(t *testing.T) {
	f, mace, handaxe := handsTable(t)
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(stowIntent(f.weapon))
	if !p.Available || len(p.Costs) != 0 || !slices.Contains(p.Options, "Put the Longsword away. That frees one hand.") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, append([][2]string{{"items", "UPDATE"}}, actionStages[1:]...)...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.EquipmentReceipt](t, result)
	if receipt.Held != "Longsword" || !receipt.EquippedBefore || receipt.EquippedAfter || receipt.TimeAfter != receipt.TimeBefore || receipt.ACAfter != receipt.ACBefore || f.inHand(f.weapon) {
		t.Fatalf("receipt: %+v", receipt)
	}
	f.replays(request, result)

	f.refused(stowIntent(f.weapon), "You aren't holding the Longsword.")
	f.roll(f.request(f.previewIntent(holdIntent(mace)), uuid.Nil))
	f.refused(holdIntent(mace), "You are already holding the Mace.")
	stale := f.request(f.previewIntent(holdIntent(f.weapon)), uuid.Nil)
	f.roll(f.request(f.previewIntent(holdIntent(handaxe)), uuid.Nil))
	f.refused(holdIntent(f.weapon), "Both of your hands are full with Handaxe and Mace: put something away first.")
	before = campaignSnapshot(t, f.campaign)
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, stale); err == nil || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("a third weapon went into a full hand: %v", err)
	}

	// Another character's weapon can't be taken in hand.
	f.exec(`UPDATE items SET player_character_id=NULL WHERE id=$1`, f.weapon)
	if p := f.previewIntent(holdIntent(f.weapon)); p.Available {
		t.Fatalf("held an item the character doesn't own: %+v", p)
	}
}

// In an encounter the first object handled each turn is free, each attack of
// the Attack action also draws or puts away one weapon, and anything more takes
// the Utilize action.
func TestIntegrationHandlingWeaponsOnATurn(t *testing.T) {
	f, mace, handaxe := handsTable(t)
	f.refused(attackIntent(mace), "Hold the Mace first")
	f.act(combat.EncounterStart, f.weapon.String(), f.target, 18, 1)
	costs := func(intent game.ActionIntent, want ...string) *game.ActionPreview {
		t.Helper()
		p := f.previewIntent(intent)
		got := []string{}
		for _, cost := range p.Costs {
			got = append(got, cost.ResourceID)
		}
		if !p.Available || !slices.Equal(got, want) {
			t.Fatalf("%+v costs %v, want %v: %s", intent, got, want, p.Reason)
		}
		return p
	}
	f.roll(f.request(costs(stowIntent(f.weapon), "object-interaction"), uuid.Nil))
	if b := f.encounter().Budget; !b.Interacted || !b.Action || !b.BonusAction {
		t.Fatalf("free interaction: %+v", b)
	}
	costs(holdIntent(mace), "utilize-action")

	// The attack draws the Mace, and the same attack then also puts it away.
	p := f.previewIntent(attackIntent(mace))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "You draw the Mace as part of this attack") {
		t.Fatalf("draw: %+v", p)
	}
	request := f.request(p, f.target)
	f.rollsBack(request, []int{15, 4}, append([][2]string{{"items", "UPDATE"}}, actionStages[1:]...)...)
	request, result := f.races(request, 15, 4)
	if r := receiptAs[srd521.AttackReceipt](t, result); r.Outcome != "hit" || r.DamageType != "bludgeoning" || !f.inHand(mace) {
		t.Fatalf("drawn attack: %+v, in hand %t", r, f.inHand(mace))
	}
	f.replays(request, result)
	if b := f.encounter().Budget; b.Action || b.WeaponSwap {
		t.Fatalf("the draw must use the attack's swap: %+v", b)
	}
	f.refused(stowIntent(mace), "none is left")

	// The next turn brings the interaction back; an attack with what is already
	// in hand leaves its swap.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	f.act(srd521.MartialAttack, mace.String(), f.target, 1)
	f.roll(f.request(costs(holdIntent(handaxe)), uuid.Nil))
	f.roll(f.request(costs(stowIntent(handaxe), "object-interaction"), uuid.Nil))
	if b := f.encounter().Budget; b.WeaponSwap || !b.Interacted || f.inHand(handaxe) || !f.inHand(mace) {
		t.Fatalf("second turn: %+v", b)
	}
}

// Leaving the reach of the weapon in hand provokes with that weapon, whatever
// it is; an empty hand has none to answer with.
func TestIntegrationOpportunityAttackUsesTheWeaponInHand(t *testing.T) {
	e := newCircleEnv(t, "Mace opportunity")
	e.entitle(srd521.CommandSpell)
	rival := startWaveEncounter(t, e, false)
	add := func(name, id string, equipped bool) uuid.UUID {
		var item uuid.UUID
		e.must(testPool.QueryRow(t.Context(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties)VALUES($1,$2,$3,'weapon','common',$4,jsonb_build_object('srd521_id',$5::text))RETURNING id`, e.campaign, e.mira, name, equipped, id).Scan(&item))
		return item
	}
	mace := add("Mace", "mace", true)
	add("Longsword", "longsword", false)
	e.cast("command:flee", 1, rival)
	e.dice.face = 3
	e.action(combat.EncounterEndTurn)
	pending := e.encounter().Reaction.Pending
	if pending == nil || pending.WeaponID != mace {
		t.Fatalf("trigger: %+v, want the Mace %s", pending, mace)
	}
	p, err := e.engine().PreviewFight(t.Context(), e.campaign, game.ActionIntent{Kind: combat.EncounterReact})
	e.must(err)
	if !p.Available || p.Intent.EntryID != mace.String() || len(p.Targets) != 1 || p.Targets[0].ID != rival {
		t.Fatalf("terminal reaction: %+v", p)
	}
}

// A Somatic component needs a free hand, or the hand that holds the spell's
// focus.
func TestIntegrationCastingNeedsAHand(t *testing.T) {
	f := newWarlockTable(t, 5, map[string]any{}, "hex", "eldritch-blast", "charm-person")
	f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.spellRuled(f.target)
	blast, hex := castIntent("eldritch-blast", 0), castIntent("hex:strength", 3)
	if p := f.previewIntent(blast); !p.Available {
		t.Fatalf("free hands: %+v", p)
	}
	sickle := f.alsoEquip("sickle", "Sickle")
	if p := f.previewIntent(blast); !p.Available {
		t.Fatalf("one free hand: %+v", p)
	}
	dagger := f.alsoEquip("dagger", "Dagger")
	f.refused(blast, "This spell needs a free hand for its Somatic component. Both of your hands are full with Dagger and Sickle: put something away first.")

	// An Orb in one hand serves a spell with a Material component, not one
	// without.
	f.exec(`DELETE FROM items WHERE id=$1`, sickle)
	var orb uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties)VALUES($1,$2,'Arcane Focus (Orb)','misc','common',false,'{"srd521_id":"arcane-focus-orb"}')RETURNING id`, f.campaign, f.actor).Scan(&orb))
	p := f.previewIntent(holdIntent(orb))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "it is your Spellcasting Focus") {
		t.Fatalf("orb: %+v", p)
	}
	f.roll(f.request(p, uuid.Nil))
	f.refused(blast, "needs a free hand for its Somatic component")
	if p := f.previewIntent(hex); !p.Available {
		t.Fatalf("Hex with the Orb in hand: %+v", p)
	}
	f.roll(f.request(f.previewIntent(stowIntent(dagger)), uuid.Nil))
	if p := f.previewIntent(blast); !p.Available {
		t.Fatalf("the Dagger is away: %+v", p)
	}
}
