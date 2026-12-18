//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// #1064. The spell attaches to each willing target. Only that target spends
// movement, and only on its own turn.
func TestIntegrationRangerJump(t *testing.T) {
	e := newRangerEnv(t, "Jump", srd521.JumpSpell)
	e.setClock(1000)
	intent := e.spell(srd521.JumpSpell, 2)
	for _, r := range []struct {
		feet    int
		willing bool
	}{{5, false}, {6, true}, {5, true}} {
		e.exec("UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1", e.bram, e.encode(e.targetRuling(r.feet, "none", r.willing)))
		before := campaignSnapshot(t, e.campaign)
		p := e.prepare(intent)
		if !p.Available || p.MaxTargets != 2 || len(p.Costs) == 0 || p.Costs[0].ResourceID != "bonus-action" {
			t.Fatalf("preview: %+v", p)
		}
		if !r.willing || r.feet > 5 {
			if len(p.Targets) != 1 || p.Targets[0].ID != e.mira {
				t.Fatal("offered an ineligible ally")
			}
			e.refused(e.request(intent, e.mira, e.bram))
		} else if len(p.Targets) != 2 {
			t.Fatal("missing willing ally")
		}
		if campaignSnapshot(t, e.campaign) != before {
			t.Fatal("preview or rejected cast wrote state")
		}
	}
	f := &featureTable{spatialFixture: &spatialFixture{t: t, campaign: e.campaign, actor: e.mira}, faces: &fallFaces{}}
	request := e.request(intent, e.mira, e.bram)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	f.replays(request, result)
	if e.slotsLeft() != "[4, 2, 3, 1, 0, 0, 0, 0, 0]" || !e.capability(e.mira, "jump") || !e.capability(e.bram, "jump") {
		t.Fatal("one second-level slot must grant Jump to both targets")
	}
	// The other recipient is a Fighter with no spellcasting of his own.
	ally := *e
	ally.mira = e.bram
	sword := ally.rangerWeapon("longsword", "Longsword")
	id := ally.creature("Armor", 33, 5, "none")
	e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',$2::jsonb) WHERE id=$1`, id, rosterRuling(t, e.bram, srd521.FoeAnimatedArmor, 5))
	e.dice.queue = []int{18, 1}
	e.confirm(e.request(game.ActionIntent{ActorID: e.bram, Kind: combat.EncounterStart, EntryID: sword.String()}, id))
	e.confirm(e.request(game.ActionIntent{ActorID: e.bram, Kind: combat.EncounterJump, EntryID: "30"}))
	if b := e.encounter().Budget; !b.JumpUsed || b.Movement != 20 || b.Moved != 30 || !b.Action || !b.BonusAction {
		t.Fatalf("ally Jump: %+v", b)
	}
}

// #1146. Unequipping prevents another cast but cannot cancel this one.
func TestIntegrationRingJumpMovement(t *testing.T) {
	f := newThiefTable(t, 9, true)
	ring := f.item("Ring of Jumping", `{"srd521_id":"ring-of-jumping","srd521_attuned":true}`, true)
	unattuned := f.item("Ring of Jumping", `{"srd521_id":"ring-of-jumping"}`, true)
	f.refused(game.ActionIntent{Kind: srd521.ItemUse, EntryID: unattuned.String()}, "")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	use := f.previewIntent(game.ActionIntent{Kind: srd521.ItemUse, EntryID: ring.String()})
	beforeCast := campaignSnapshot(t, f.campaign)
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, f.request(use, f.target)); err == nil || campaignSnapshot(t, f.campaign) != beforeCast {
		t.Fatal("ring accepted a different target or changed the encounter")
	}
	jump := game.ActionIntent{Kind: combat.EncounterJump, EntryID: "20"}
	f.refused(jump, "")
	r := f.itemOnce(srd521.ItemUse, ring.String(), nil, actionStages...)
	if r.Jump == nil || r.Jump.ExpiresAt-r.Jump.StartedAt != 60 || f.encounter().Budget.BonusAction || f.encounter().Budget.SpellSlotSpent {
		t.Fatalf("ring: %+v", r)
	}
	f.exec("UPDATE items SET equipped=false WHERE id=$1", ring)
	for _, distance := range []string{"", "0", "-1", "31", "huge"} {
		f.refused(game.ActionIntent{Kind: combat.EncounterJump, EntryID: distance}, "")
	}
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(jump)
	if !p.Available || len(p.Costs) != 1 || p.Costs[0].Amount != 10 || !strings.Contains(strings.Join(p.Options, " "), "20 feet") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages[1:]...)
	request, result := f.races(request)
	f.replays(request, result)
	if b := f.encounter().Budget; !b.JumpUsed || b.Movement != 20 || b.Moved != 20 || !b.Action || b.BonusAction {
		t.Fatalf("movement: %+v", b)
	}
	f.refused(jump, "already")
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 2)
	f.refused(game.ActionIntent{Kind: srd521.ItemUse, EntryID: ring.String()}, "")
	next := f.request(f.previewIntent(jump), uuid.Nil)
	f.exec("UPDATE campaign_time SET minute=minute+1 WHERE campaign_id=$1", f.campaign)
	f.refused(jump, "")
	before = campaignSnapshot(t, f.campaign)
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, next); err == nil || campaignSnapshot(t, f.campaign) != before {
		t.Fatal("stale Jump spent movement after expiry")
	}
}

func TestIntegrationJumpDismissal(t *testing.T) {
	e := newRangerEnv(t, "Jump", srd521.JumpSpell)
	e.setClock(1000)
	cast := e.request(e.spell(srd521.JumpSpell, 2), e.mira, e.bram)
	e.confirm(cast)
	// A second casting on just the other character has its own lifetime.
	another := e.request(e.spell(srd521.JumpSpell, 1), e.bram)
	e.confirm(another)
	f := &featureTable{spatialFixture: &spatialFixture{t: t, campaign: e.campaign, actor: e.mira}, faces: &fallFaces{}}
	dismiss := game.ActionIntent{Kind: game.DismissJump, ActorID: e.mira}
	other := dismiss
	other.ActorID = e.bram
	if p := e.prepare(other); p.Available || len(p.Targets) != 0 {
		t.Fatalf("recipient can dismiss: %+v", p)
	}
	p := e.prepare(dismiss)
	if !p.Available || len(p.Targets) != 2 || len(p.Costs) != 0 {
		t.Fatalf("dismissal: %+v", p)
	}
	e.refused(f.request(p, uuid.New()))
	f.conditions(`{"incapacitated":true}`)
	f.refused(dismiss, "Incapacitated")
	if !e.capability(e.bram, "jump") {
		t.Fatal("Incapacitated ended the spell")
	}
	f.conditions(`{}`)
	req := e.request(dismiss, cast.ActionID)
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	f.replays(req, result)
	if e.capability(e.mira, "jump") || !e.capability(e.bram, "jump") {
		t.Fatal("dismissal did not isolate the selected cast")
	}
	e.confirm(e.request(dismiss, another.ActionID))
	if e.capability(e.bram, "jump") || e.prepare(dismiss).Available {
		t.Fatal("other recipient kept dismissed Jump")
	}
}

func TestIntegrationJumpPrivateWillingness(t *testing.T) {
	e := newRangerEnv(t, "Jump", srd521.JumpSpell)
	intent := e.spell(srd521.JumpSpell, 1)
	ruling := e.targetRuling(5, "none", false)
	ruling["willing_hidden"] = true
	set := func() {
		e.exec("UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1", e.bram, e.encode(ruling))
	}
	set()
	p := e.prepare(intent)
	if len(p.Targets) != 2 || strings.Contains(e.encode(p), "willing_hidden") {
		t.Fatal("private willingness leaked through preview")
	}
	receipt := e.cast(srd521.JumpSpell, 1, e.bram)
	if len(receipt.Results) != 1 || receipt.Results[0].Outcome != srd521.InvalidTargetOutcome("", false) || e.capability(e.bram, "jump") || e.slotsLeft() != "[3, 3, 3, 1, 0, 0, 0, 0, 0]" {
		t.Fatalf("private outcome: %+v slots %s", receipt.Results, e.slotsLeft())
	}
	ruling["willing"] = nil
	set()
	if len(e.prepare(intent).Targets) != 1 {
		t.Fatal("missing willingness accepted")
	}
	ruling["willing"] = true
	set()
	e.cast(srd521.JumpSpell, 1, e.bram)
	if !e.capability(e.bram, "jump") {
		t.Fatal("privately willing target lost Jump")
	}
}
