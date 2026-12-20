//go:build integration

package handlers_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationHeldDruidStaffOwnCast(t *testing.T) {
	c := admittedDruid(t, srd521.PrimalOrderWarden)
	c.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,creation_choices,druid_admission,spells,4}','"goodberry"') WHERE id=$1`, c.actor)
	confirmChoiceOnce(t, c, game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"})
	var item uuid.UUID
	c.must(testPool.QueryRow(t.Context(), `SELECT id FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties->>'srd521_id'='druidic-focus-quarterstaff'`, c.campaign, c.actor).Scan(&item))
	intent := func(id uuid.UUID, suffix string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.ItemUse, EntryID: id.String() + suffix}
	}
	hold, stow := intent(item, game.DruidStaffHoldSuffix), intent(item, game.DruidStaffStowSuffix)
	spell := game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.GoodberrySpell, SlotLevel: 1}
	if c.prepare(spell).Available || c.prepare(stow).Available || c.prepare(intent(uuid.New(), game.DruidStaffHoldSuffix)).Available {
		t.Fatal("owned but unheld, ungiven, or foreign route available")
	}
	wrong := c.item("Lookalike", "misc", `{"srd521_id":"druidic-focus-quarterstaff"}`, false)
	if c.prepare(intent(wrong, game.DruidStaffHoldSuffix)).Available {
		t.Fatal("misc lookalike admitted")
	}
	one := c.item("Club", "weapon", `{"srd521_id":"club"}`, true)
	two := c.item("Second Club", "weapon", `{"srd521_id":"club"}`, true)
	if p := c.prepare(hold); p.Available || !strings.Contains(p.Reason, "free hand") {
		t.Fatalf("occupied hands %+v", p)
	}
	c.exec("UPDATE items SET equipped=false WHERE id=ANY($1)", []uuid.UUID{one, two})
	before := campaignSnapshot(t, c.campaign)
	p := c.prepare(hold)
	term, err := c.engine().PreviewDruidStaff(engine.WithActor(t.Context(), c.actor), c.campaign, item, true)
	c.must(err)
	if !p.Available || !reflect.DeepEqual(p, term) || campaignSnapshot(t, c.campaign) != before {
		t.Fatalf("preview %+v terminal %+v", p, term)
	}
	request := c.request(hold, uuid.Nil)
	f := &featureTable{spatialFixture: &spatialFixture{t: t, campaign: c.campaign, actor: c.actor}, faces: &fallFaces{}}
	f.rollsBack(request, nil, [2]string{"items", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	win, first := f.races(request)
	f.replays(win, first)
	if r := receiptAs[srd521.ItemReceipt](t, first); r.Action != "hold" || !slices.Contains(r.SourceIDs, game.DruidStaffSource) {
		t.Fatalf("hold %+v", r)
	}
	held, err := game.ReadHeldObjects(t.Context(), testPool, c.campaign, c.actor, false)
	c.must(err)
	if !slices.ContainsFunc(held.Drop, func(h game.HeldItem) bool { return h.ID == item }) {
		t.Fatalf("canonical hands %+v", held)
	}
	p = c.prepare(spell)
	if !p.Available || !slices.Contains(p.SourceIDs, game.DruidStaffSource) {
		t.Fatalf("material preview %+v", p)
	}
	stale := c.request(spell, c.actor)
	c.confirm(c.request(stow, uuid.Nil))
	c.refused(stale, engine.ErrActionRefresh)
	if c.prepare(spell).Available {
		t.Fatal("stowed staff supplied materials")
	}
	c.confirm(c.request(hold, uuid.Nil))
	cast := c.request(spell, c.actor)
	result := c.confirm(cast)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	if r.Spell != srd521.GoodberrySpell || r.SlotLevel != 1 || r.SlotsBefore-r.SlotsAfter != 1 || !slices.Contains(r.SourceIDs, game.DruidStaffSource) {
		t.Fatalf("cast %+v", r)
	}
	f.replays(cast, result)
	var focused bool
	c.must(testPool.QueryRow(t.Context(), `SELECT COALESCE((stats#>>'{srd521,casting,focus}')::boolean,false) FROM player_characters WHERE id=$1`, c.actor).Scan(&focused))
	if focused {
		t.Fatal("saved a synthetic fixture focus flag")
	}
	fall := &fallFixture{spatialFixture: f.spatialFixture, faces: &fallFaces{}}
	fall.declare(fallDecl("focus-drop", 50, "solid"))
	_, landed, err := fall.confirmWith(fall.preview(srd521.FallResolve, "focus-drop", ""), 2, 2, 2, 2, 2)
	c.must(err)
	z := fallReceipt(t, landed).ZeroHP
	if z == nil || z.Condition == nil || !slices.Contains(z.Condition.Dropped, item.String()) {
		t.Fatalf("canonical drop %+v", z)
	}
	held, err = game.ReadHeldObjects(t.Context(), testPool, c.campaign, c.actor, false)
	c.must(err)
	if slices.ContainsFunc(held.Drop, func(h game.HeldItem) bool { return h.ID == item }) || c.prepare(hold).Available {
		t.Fatal("dropped or Incapacitated staff could still be held")
	}
}
