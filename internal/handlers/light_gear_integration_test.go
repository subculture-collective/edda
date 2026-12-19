//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"strings"
	"testing"
)

func TestIntegrationLightGearI10(t *testing.T) {
	f := newResourceTable(t, "fighter", 5, 13)
	f.openFoe()
	f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	row := func(name, slug string) uuid.UUID {
		id := f.item(name, fmt.Sprintf(`{"srd521_id":%q}`, slug), false)
		f.exec(`UPDATE items SET rarity='common',quantity=1 WHERE id=$1`, id)
		return id
	}
	hood := row("Hooded Lantern", "hooded-lantern")
	torch := row("Torch", "torch")
	row("Tinderbox", "tinderbox")
	row("Oil", "oil")
	intent := func(id uuid.UUID, mode string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.ItemUse, EntryID: id.String() + ":lamp-" + mode}
	}
	once := func(id uuid.UUID, mode string) srd521.ItemReceipt {
		p := f.previewIntent(intent(id, mode))
		if !p.Available {
			t.Fatalf("%s: %+v", mode, p)
		}
		return receiptAs[srd521.ItemReceipt](t, f.roll(f.request(p, uuid.Nil)))
	}
	f.refused(intent(torch, "lower"), "Hooded Lantern")
	f.refused(attackIntent(torch), "equipped")
	once(torch, "hold")
	hands, err := game.ReadUnconsciousObjects(t.Context(), testPool, f.campaign, f.actor, false)
	f.must(err)
	if len(hands.Drop) != 1 || hands.Drop[0].ID != torch {
		t.Fatal(hands)
	}
	once(torch, "stow")
	if f.number(`SELECT count(*) FROM items WHERE id=$1 AND properties ? 'srd521_torch_hold'`, torch) != 0 {
		t.Fatal("stow retained held position")
	}
	held := once(torch, "hold")
	if held.Action != "interaction" || f.number(`SELECT equipped::int FROM items WHERE id=$1`, torch) != 1 {
		t.Fatal(held)
	}
	f.refused(attackIntent(torch), "lit fuel")
	once(hood, "ignite")
	now := f.clock()
	emitter := func() *game.LightEmitter {
		_, pc, err := game.ReadActionSnapshot(t.Context(), testPool, f.campaign, f.actor, testUserID, false)
		f.must(err)
		e, err := game.ReadCarriedIllumination(t.Context(), testPool, f.campaign, pc, f.clock(), false)
		f.must(err)
		return e
	}
	if e := emitter(); e == nil || e.BrightFeet != 30 || e.DimFeet != 30 {
		t.Fatal(e)
	}
	p := f.previewIntent(intent(hood, "lower"))
	if !p.Available || p.Costs[0].ResourceID != "bonus-action" {
		t.Fatal(p)
	}
	tui, err := f.featureEngine().PreviewLanternHood(engine.WithActor(context.Background(), f.actor), f.campaign, hood, true)
	f.must(err)
	if tui.ExpectedRevision != p.ExpectedRevision {
		t.Fatal(tui)
	}
	q := f.request(p, uuid.Nil)
	f.rollsBack(q, nil, [2]string{"items", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	q, result := f.races(q)
	f.replays(q, result)
	r := receiptAs[srd521.ItemReceipt](t, result)
	if !r.Lamp.After.HoodLowered || r.Lamp.Before.Remaining != r.Lamp.After.Remaining || *r.Lamp.Before.LitAt != *r.Lamp.After.LitAt || f.clock() != now {
		t.Fatal(r)
	}
	if e := emitter(); e == nil || e.BrightFeet != 0 || e.DimFeet != 5 {
		t.Fatal(e)
	}
	f.refused(intent(hood, "lower"), "opposite")
	once(hood, "raise")
	if e := emitter(); e == nil || e.BrightFeet != 30 || e.DimFeet != 30 {
		t.Fatal(e)
	}
	once(hood, "extinguish")
	once(torch, "ignite")
	f.refused(attackIntent(torch), "Attack action")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	// Lowering/raising consume the actual Bonus Action; normal attacks remain.
	once(hood, "lower")
	if f.encounter().Budget.BonusAction {
		t.Fatal("hood did not spend bonus")
	}
	f.refused(intent(hood, "raise"), "bonus")
	f.refused(intent(torch, "stow"), "before starting")
	f.refused(attackIntent(torch, "throw"), "")
	p = f.previewIntent(attackIntent(torch))
	if !p.Available || p.Modifier == nil || p.Modifier.Value != 6 || !strings.Contains(strings.Join(p.Options, " "), "1 fire; critical hit: 1") {
		t.Fatal(p)
	}
	terminal, err := f.featureEngine().PreviewWeaponAttack(engine.WithActor(t.Context(), f.actor), f.campaign, torch, "")
	f.must(err)
	if terminal.ExpectedRevision != p.ExpectedRevision || !terminal.Available {
		t.Fatal(terminal)
	}
	q = f.request(p, f.target)
	f.rollsBack(q, []int{20}, actionStages[1:]...)
	q, result = f.races(q, 20)
	f.replays(q, result)
	hit := receiptAs[srd521.AttackReceipt](t, result)
	if hit.Outcome != "critical-hit" || hit.Damage != 1 || hit.DamageType != "fire" || len(hit.DamageDice) != 0 || f.hpOf(f.target) != 99 {
		t.Fatalf("attack %+v hp %d", hit, f.hpOf(f.target))
	}
	miss := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(f.previewIntent(attackIntent(torch)), f.target), 1))
	if miss.Outcome != "miss" || miss.Damage != 0 || f.hpOf(f.target) != 99 || f.previewIntent(attackIntent(torch)).Available {
		t.Fatal(miss)
	}
	// Exact one-hour expiry invalidates the source; cannot substitute a name or raw weapon row.
	f.exec(`UPDATE items SET properties=jsonb_set(properties,'{srd521_lamp_fuel,lit_at}',to_jsonb($2::int)) WHERE id=$1`, torch, f.clock()-3600)
	f.refused(attackIntent(torch), "lit fuel")
	var fuel srd521.LampFuel
	var raw []byte
	f.must(testPool.QueryRow(t.Context(), `SELECT properties->'srd521_lamp_fuel' FROM items WHERE id=$1`, hood).Scan(&raw))
	f.must(json.Unmarshal(raw, &fuel))
	if !fuel.HoodLowered || fuel.LitAt != nil {
		t.Fatal(fuel)
	}
}
