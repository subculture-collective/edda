//go:build integration

package handlers_test

import (
	"context"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"testing"
)

func TestIntegrationHoodedLanternControl(t *testing.T) {
	f := newResourceTable(t, "fighter", 5, 13)
	f.openFoe()
	f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	row := func(name, slug string) uuid.UUID {
		id := f.item(name, fmt.Sprintf(`{"srd521_id":%q}`, slug), false)
		f.exec(`UPDATE items SET rarity='common',quantity=1 WHERE id=$1`, id)
		return id
	}
	hood := row("Hooded Lantern", "lantern-hooded")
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
	bag := row("Backpack", "backpack")
	f.exec(`UPDATE items SET properties=jsonb_build_object('srd521_item',$2::text) WHERE id=$1`, bag, srd521.BackpackIdentity)
	f.exec(`UPDATE items SET properties=jsonb_set(properties, '{srd521_backpack_contents}', jsonb_build_array($2::uuid)) WHERE id=$1`, bag, hood)
	f.refused(intent(hood, "lower"), "container")
	f.exec(`UPDATE items SET properties=properties-'srd521_backpack_contents' WHERE id=$1`, bag)
	f.refused(intent(uuid.New(), "lower"), "carried")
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
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	once(hood, "lower")
	if f.encounter().Budget.BonusAction {
		t.Fatal("hood did not spend bonus")
	}
}
