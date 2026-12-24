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

// newSteedPaladin is a level 5 Paladin with Charisma 16: slots 4 and 2, spell
// attack +6, save DC 14, and Find Steed from Faithful Steed.
func newSteedPaladin(t *testing.T) *featureTable {
	t.Helper()
	f := newResourceTable(t, "paladin", 5, 16)
	f.entitlePaladinCasting(srd521.CureWoundsSpell)
	return f
}

// steedScene is the GM's ruling around the caster and the steed.
func (f *featureTable) steedScene(parts map[string]any) {
	f.t.Helper()
	ruling := map[string]any{"profile": srd521.SteedSceneProfile, "location_id": f.location()}
	for k, v := range parts {
		ruling[k] = v
	}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{`+srd521.SteedSceneKey+`}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(f.t, ruling))
}

func steedSpace(feet int, unoccupied bool) map[string]any {
	return map[string]any{"space": map[string]any{"distance_feet": feet, "line_of_sight": true, "unoccupied": unoccupied}}
}

func steedSighted(id uuid.UUID, feet int) map[string]any {
	return map[string]any{"target_id": id, "distance_feet": feet, "line_of_sight": true}
}

func (f *featureTable) steeds() int {
	f.t.Helper()
	return f.number(`SELECT count(*) FROM npcs WHERE campaign_id=$1 AND properties->'`+srd521.SummonKey+`'->>'source'='find-steed'`, f.campaign)
}

func (f *featureTable) steedID() uuid.UUID {
	f.t.Helper()
	var id uuid.UUID
	f.must(testPool.QueryRow(f.t.Context(), `SELECT id FROM npcs WHERE campaign_id=$1 AND properties->'`+srd521.SummonKey+`'->>'source'='find-steed'`, f.campaign).Scan(&id))
	return id
}

func (f *featureTable) steedHP(id uuid.UUID) int {
	f.t.Helper()
	return f.number(`SELECT hp FROM npcs WHERE id=$1`, id)
}

func (f *featureTable) castSteed(choice string, slot int) *game.ActionPreview {
	f.t.Helper()
	return f.cast(srd521.FindSteedSpell+":"+choice, slot)
}

func (f *featureTable) steedCast(p *game.ActionPreview, faces ...int) srd521.CohortCastReceipt {
	f.t.Helper()
	if !p.Available || len(p.Targets) == 0 {
		f.t.Fatalf("preview: %s %+v", p.Reason, p.Targets)
	}
	return receiptAs[srd521.CohortCastReceipt](f.t, f.roll(f.request(p, p.Targets[0].ID), faces...))
}

func steedBonusIntent() game.ActionIntent {
	return familiarIntent(srd521.FindSteedSpell+":"+srd521.CohortSteedBonus, 0)
}

// Find Steed (#918, #919, #920): an Action summons the one steed in a ruled
// space within 30 feet, with the stat block of the slot; a recast moves it or
// replaces it.
func TestIntegrationFindSteedCast(t *testing.T) {
	f := newSteedPaladin(t)
	celestial := familiarIntent(srd521.FindSteedSpell+":celestial", 2)

	f.refused(celestial, "Large unoccupied space within 30 feet")
	f.steedScene(steedSpace(31, true))
	f.refused(celestial, "Large unoccupied space within 30 feet")
	f.steedScene(steedSpace(30, false))
	f.refused(celestial, "Large unoccupied space within 30 feet")
	f.steedScene(steedSpace(30, true))
	f.refused(familiarIntent(srd521.FindSteedSpell+":dragon", 2), "")

	before := campaignSnapshot(t, f.campaign)
	p := f.castSteed("celestial", 2)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-2", Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, p.Targets[0].ID)
	f.rollsBack(request, nil, append(slices.Clone(actionStages), [2]string{"npcs", "INSERT"})...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if receipt.SlotLevel != 2 || len(receipt.Results) != 1 || !strings.Contains(receipt.Results[0].Outcome, "AC 12 and 25 Hit Points") || strings.Contains(receipt.Results[0].Outcome, "Fly") {
		t.Fatalf("receipt: %+v", receipt)
	}
	f.replays(request, result)
	id := f.steedID()
	if f.steeds() != 1 || f.steedHP(id) != 25 {
		t.Fatalf("steeds %d hp %d", f.steeds(), f.steedHP(id))
	}
	s := f.summonOf(id)
	if s.Type != "celestial" || s.Slot != 2 || s.AttackBonus != 6 || s.SaveDC != 14 || s.CasterID != f.actor.String() {
		t.Fatalf("bond: %+v", s)
	}

	// The same type again moves the same steed, at full Hit Points.
	f.exec(`UPDATE npcs SET hp=4 WHERE id=$1`, id)
	f.refused(celestial, "Large unoccupied space within 30 feet")
	f.steedScene(steedSpace(30, true))
	f.steedCast(f.castSteed("celestial", 2))
	if f.steeds() != 1 || f.steedID() != id || f.steedHP(id) != 25 {
		t.Fatalf("recast: %d %s", f.steeds(), f.steedID())
	}

	// A different one replaces it: there is never a second steed. A level 4
	// slot would give it flight, but a level 5 Paladin has none.
	f.spend(map[string]any{"slots_spent": []int{0, 0}})
	f.steedScene(steedSpace(30, true))
	got := f.steedCast(f.castSteed(srd521.CohortSteedNew+"fiend", 2))
	replaced := f.steedID()
	if f.steeds() != 1 || replaced == id || !strings.Contains(got.Results[0].Outcome, "replaces your earlier steed") || f.number(`SELECT alive::int FROM npcs WHERE id=$1`, id) != 0 {
		t.Fatalf("replace: %+v", got)
	}
}

// Faithful Steed (#869): one cast without a slot per Long Rest.
func TestIntegrationFaithfulSteed(t *testing.T) {
	young := newResourceTable(t, "paladin", 4, 16)
	young.entitlePaladinCasting()
	young.steedScene(steedSpace(5, true))
	young.refused(familiarIntent(srd521.FindSteedSpell+":"+srd521.CohortSteedFaithful+"fey", 0), "")

	f := newSteedPaladin(t)
	f.steedScene(steedSpace(5, true))
	if got := f.resources(f.sheet()); got[srd521.ResourceFaithfulSteed] != "1/1" {
		t.Fatalf("resource: %v", got)
	}
	choice := srd521.CohortSteedFaithful + "fey"
	p := f.castSteed(choice, 0)
	if !p.Available || slices.ContainsFunc(p.Costs, func(c game.ActionCost) bool { return strings.HasPrefix(c.ResourceID, "spell-slot") }) {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, p.Targets[0].ID)
	f.rollsBack(request, nil, append(slices.Clone(actionStages), [2]string{"npcs", "INSERT"})...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	ledger := f.ledger()
	if receipt.SlotLevel != 2 || ledger.FaithfulSteedSpent != 1 || len(ledger.SlotsSpent) != 0 && ledger.SlotsSpent[0] != 0 || f.steeds() != 1 {
		t.Fatalf("receipt %+v ledger %+v", receipt, ledger)
	}
	f.replays(request, result)
	f.refused(familiarIntent(srd521.FindSteedSpell+":"+choice, 0), "since your last Long Rest")
	f.restOnce(game.ActionIntent{Kind: srd521.LongRest})
	f.steedScene(steedSpace(5, true))
	if f.ledger().FaithfulSteedSpent != 0 || !f.castSteed(choice, 0).Available {
		t.Fatalf("after rest: %+v", f.ledger())
	}
}

// The steed shares the encounter (#920): it joins after the caster and can be
// ridden; Life Bond (#919) heals it within 5 feet; the caster's death removes
// it.
func TestIntegrationFindSteedInEncounter(t *testing.T) {
	f := newSteedPaladin(t)
	f.wolfFoe()
	f.exec(`UPDATE player_characters SET stats=stats||'{"srd521_size":"medium"}',hp=10 WHERE id=$1`, f.actor)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.steedScene(steedSpace(5, true))
	f.steedCast(f.castSteed("celestial", 2))
	id := f.steedID()
	e := f.encounter()
	steed := e.Steed()
	if steed == nil || steed.ID != id || !steed.Ally || e.Actors[e.Turn].ID != f.actor || e.Actors[e.Turn+1].ID != id || steed.Initiative != e.Actors[e.Turn].Initiative {
		t.Fatalf("join: %+v", e.Actors)
	}
	mounted := f.previewIntent(game.ActionIntent{Kind: combat.EncounterMount, EntryID: "ride"})
	if !mounted.Available {
		t.Fatalf("mount: %s", mounted.Reason)
	}
	f.roll(f.request(mounted, uuid.Nil))
	e = f.encounter()
	if !e.RidingHorse(f.actor) || e.Mount.Horse != id {
		t.Fatalf("mount: %+v", e.Mount)
	}
}

func TestIntegrationFindSteedLifeBondAndDeath(t *testing.T) {
	f := newSteedPaladin(t)
	f.exec(`UPDATE player_characters SET hp=10 WHERE id=$1`, f.actor)
	for _, mode := range []struct {
		feet, want int
	}{{6, 4}, {5, 15}} {
		f.steedScene(steedSpace(mode.feet, true))
		f.steedCast(f.castSteed("celestial", 2))
		id := f.steedID()
		f.exec(`UPDATE npcs SET hp=4 WHERE id=$1`, id)
		f.exec(`UPDATE player_characters SET hp=10 WHERE id=$1`, f.actor)
		f.spend(map[string]any{"slots_spent": []int{0}})
		// 2d8 showing 4 and 4 plus Charisma 3 heals 11.
		f.roll(f.request(f.cast(srd521.CureWoundsSpell, 1), f.actor), 4, 4)
		if got := f.steedHP(id); got != mode.want {
			t.Fatalf("%d feet: steed %d, want %d", mode.feet, got, mode.want)
		}
	}

	id := f.steedID()
	f.exec(`UPDATE player_characters SET hp=0,stats=stats||'{"srd521_conditions":{"unconscious":true,"prone":true},"srd521_death_saves":{"failures":2}}'::jsonb WHERE id=$1`, f.actor)
	result := f.act(srd521.DeathSave, "", uuid.Nil, 1)
	if f.number(`SELECT alive::int FROM npcs WHERE id=$1`, id) != 0 || f.number(`SELECT (location_id IS NULL)::int FROM npcs WHERE id=$1`, id) != 1 {
		t.Fatalf("steed survived its caster: %s", result.Narrative)
	}
}

// The one Bonus Action of the steed's type (#921), once per Long Rest.
func TestIntegrationFindSteedHealingTouchAndFeyStep(t *testing.T) {
	f := newSteedPaladin(t)
	f.exec(`UPDATE player_characters SET hp=10 WHERE id=$1`, f.actor)
	f.refused(steedBonusIntent(), "no steed")
	f.steedScene(steedSpace(5, true))
	f.steedCast(f.castSteed("celestial", 2))
	p := f.previewIntent(steedBonusIntent())
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != f.actor {
		t.Fatalf("healing touch: %+v", p)
	}
	request := f.request(p, f.actor)
	f.rollsBack(request, []int{5, 6}, actionStages...)
	request, result := f.races(request, 5, 6)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	// 2d8 showing 5 and 6 plus the slot level 2.
	if receipt.Total != 13 || f.hp() != 23 || receipt.SlotsBefore != receipt.SlotsAfter {
		t.Fatalf("receipt %+v hp %d", receipt, f.hp())
	}
	f.replays(request, result)
	f.refused(steedBonusIntent(), "since your last Long Rest")
	// Summoning it again does not give the use back; a Long Rest does.
	f.steedScene(steedSpace(5, true))
	f.steedCast(f.castSteed("celestial", 2))
	f.refused(steedBonusIntent(), "since your last Long Rest")
	f.restOnce(game.ActionIntent{Kind: srd521.LongRest})
	f.steedScene(steedSpace(5, true))
	f.steedCast(f.castSteed(srd521.CohortSteedFaithful+srd521.CohortSteedNew+"fey", 0))

	f.refused(steedBonusIntent(), "within 60 feet")
	step := func(feet int) {
		f.steedScene(map[string]any{"step": map[string]any{"distance_feet": feet, "caster_feet": 40, "unoccupied": true}})
	}
	step(61)
	f.refused(steedBonusIntent(), "within 60 feet")
	step(60)
	got := f.steedCast(f.previewIntent(steedBonusIntent()))
	id := f.steedID()
	if !strings.Contains(got.Results[0].Outcome, "Fey Step: teleports 60 feet") || f.number(`SELECT (properties->'srd521_target'->>'distance_feet')::int FROM npcs WHERE id=$1`, id) != 40 {
		t.Fatalf("fey step: %+v", got)
	}
	f.refused(steedBonusIntent(), "since your last Long Rest")
}

func TestIntegrationFindSteedFellGlare(t *testing.T) {
	f := newSteedPaladin(t)
	f.wolfFoe()
	f.steedScene(steedSpace(5, true))
	f.steedCast(f.castSteed("fiend", 2))
	f.refused(steedBonusIntent(), "only an encounter tracks")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(steedBonusIntent(), "within 60 feet")
	f.steedScene(map[string]any{"creatures": []any{steedSighted(f.target, 61)}})
	f.refused(steedBonusIntent(), "within 60 feet")
	f.steedScene(map[string]any{"creatures": []any{steedSighted(f.target, 60)}})
	// A creature whose save the GM has not ruled is not offered.
	f.refused(steedBonusIntent(), "save ruled")
	f.spellRuled(f.target)
	p := f.previewIntent(steedBonusIntent())
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != f.target {
		t.Fatalf("fell glare: %+v", p)
	}
	// A Wolf's Wisdom save of 1 fails against DC 14.
	got := f.steedCast(p, 1)
	frightened := func() bool {
		for _, a := range f.encounter().Actors {
			if a.ID == f.target {
				return a.Conditions.Has(srd521.ConditionFrightened)
			}
		}
		return false
	}
	if !strings.Contains(got.Results[0].Outcome, "Frightened until the end of your next turn") || !frightened() {
		t.Fatalf("glare: %+v", got)
	}
	// It lasts past this turn and ends when your next one does.
	// The steed goes up to the Wolf and misses. Frightened, the Wolf bites with
	// Disadvantage.
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 1, 1, 1)
	if !frightened() {
		t.Fatal("ended too soon")
	}
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 1, 1)
	if frightened() {
		t.Fatal("outlasted your next turn")
	}
}

// On its turn the steed attacks a foe within 5 feet of it (#919):
// Otherworldly Slam with your spell attack, 1d8 plus the slot level.
func TestIntegrationFindSteedSlam(t *testing.T) {
	f := newSteedPaladin(t)
	f.wolfFoe()
	f.steedScene(steedSpace(5, true))
	f.steedCast(f.castSteed("celestial", 2))
	id := f.steedID()
	f.wolfFacts(f.target, 40, 5, "enemy", id)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	// The steed hits on 15 + 6 and rolls 4; the Wolf then misses on a 1.
	result := f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 15, 4, 1)
	if got := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target); got != 34 {
		t.Fatalf("Wolf has %d Hit Points: %s", got, result.Narrative)
	}
}

// Fey Step takes the rider along (#921), and the rider stays mounted.
func TestIntegrationFindSteedFeyStepCarriesItsRider(t *testing.T) {
	f := newSteedPaladin(t)
	f.wolfFoe()
	f.exec(`UPDATE player_characters SET stats=stats||'{"srd521_size":"medium"}' WHERE id=$1`, f.actor)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.steedScene(steedSpace(5, true))
	f.steedCast(f.castSteed("fey", 2))
	id := f.steedID()
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterMount, EntryID: "ride"}), uuid.Nil))
	f.steedScene(map[string]any{"step": map[string]any{"distance_feet": 60, "caster_feet": 60, "unoccupied": true}})
	got := f.steedCast(f.previewIntent(steedBonusIntent()))
	e := f.encounter()
	space := e.SpaceOf(id)
	if !strings.Contains(got.Results[0].Outcome, "teleports 60 feet to an unoccupied space, carrying you") || !e.RidingHorse(f.actor) || space == nil || space.DistanceFeet == nil || *space.DistanceFeet != 0 {
		t.Fatalf("fey step: %+v mount %+v space %+v", got.Results, e.Mount, space)
	}
}

// Another caster's steed is not yours (#918, #869): you can't direct it, and
// your own cast leaves it alone. The spell on the class list alone casts
// nothing.
func TestIntegrationFindSteedIsBoundToItsCaster(t *testing.T) {
	unentitled := newResourceTable(t, "paladin", 5, 16)
	unentitled.steedScene(steedSpace(5, true))
	unentitled.refused(familiarIntent(srd521.FindSteedSpell+":fey", 2), "")

	f := newSteedPaladin(t)
	f.steedScene(steedSpace(5, true))
	f.steedCast(f.castSteed("celestial", 2))
	foreign, other := f.steedID(), uuid.New()
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{`+srd521.SummonKey+`,caster_id}',to_jsonb($2::text)) WHERE id=$1`, foreign, other.String())
	f.refused(steedBonusIntent(), "no steed")
	f.steedScene(steedSpace(5, true))
	f.steedCast(f.castSteed(srd521.CohortSteedNew+"fiend", 2))
	if f.steeds() != 2 || f.number(`SELECT alive::int FROM npcs WHERE id=$1`, foreign) != 1 || f.summonOf(foreign).CasterID != other.String() || f.number(`SELECT count(*) FROM npcs WHERE campaign_id=$1 AND properties->'`+srd521.SummonKey+`'->>'caster_id'=$2`, f.campaign, f.actor.String()) != 1 {
		t.Fatalf("foreign steed: %d %+v", f.steeds(), f.summonOf(foreign))
	}
}
