//go:build integration

package handlers_test

import (
	"slices"

	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationDruidStaffRouteDisabledAfterDrop(t *testing.T) {
	c := admittedDruid(t, srd521.PrimalOrderWarden)
	c.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,creation_choices,druid_admission,spells,4}','"goodberry"') WHERE id=$1`, c.actor)
	confirmChoiceOnce(t, c, game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"})
	var item uuid.UUID
	c.must(testPool.QueryRow(t.Context(), `SELECT id FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties->>'srd521_id'='druidic-focus-quarterstaff'`, c.campaign, c.actor).Scan(&item))
	hold := game.ActionIntent{Kind: srd521.ItemUse, EntryID: item.String() + ":hold-druid-staff"}
	spell := game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.GoodberrySpell, SlotLevel: 1}
	if c.prepare(hold).Available || c.prepare(spell).Available {
		t.Fatal("the retired action or an unheld focus is available")
	}
	take := game.ActionIntent{Kind: srd521.EquipmentEquip, EntryID: item.String()}
	c.confirm(c.request(take, uuid.Nil))
	if p := c.prepare(spell); !p.Available {
		t.Fatalf("the held staff is not a focus: %+v", p)
	}
	f := &featureTable{spatialFixture: &spatialFixture{t: t, campaign: c.campaign, actor: c.actor}}
	fall := &fallFixture{spatialFixture: f.spatialFixture, faces: &fallFaces{}}
	fall.declare(fallDecl("focus-drop", 50, "solid"))
	_, landed, err := fall.confirmWith(fall.preview(srd521.FallResolve, "focus-drop", ""), 2, 2, 2, 2, 2)
	c.must(err)
	z := fallReceipt(t, landed).ZeroHP
	if z == nil || z.Condition == nil || !slices.Contains(z.Condition.Dropped, item.String()) {
		t.Fatalf("canonical drop %+v", z)
	}
	held, err := game.ReadHeldObjects(t.Context(), testPool, c.campaign, c.actor, false)
	c.must(err)
	if slices.ContainsFunc(held.Drop, func(h game.HeldItem) bool { return h.ID == item }) || c.prepare(hold).Available {
		t.Fatal("dropped or Incapacitated staff could still be held")
	}

	_, _, err = fall.confirmWith(fall.preview(srd521.DeathSave, "", ""), 20)
	c.must(err)
	var hp int
	c.must(testPool.QueryRow(t.Context(), "SELECT hp FROM player_characters WHERE id=$1", c.actor).Scan(&hp))
	if hp != 1 {
		t.Fatalf("natural 20 did not restore 1 HP: %d", hp)
	}
	if c.prepare(hold).Available || c.prepare(spell).Available {
		t.Fatal("dropped staff action or focus still available after recovery")
	}
	c.confirm(c.request(take, uuid.Nil))
	if p := c.prepare(spell); !p.Available {
		t.Fatalf("the staff taken up again is not a focus: %+v", p)
	}
	heal := game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.CureWoundsSpell, SlotLevel: 1}
	r := receiptAs[srd521.CohortCastReceipt](t, c.confirm(c.request(heal, c.actor), 2, 2))
	if r.Spell != srd521.CureWoundsSpell || r.SlotsBefore-r.SlotsAfter != 1 {
		t.Fatalf("ordinary Druid cast %+v", r)
	}
}
