//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
	"github.com/google/uuid"
)

// chargedWand gives the caster a wand it holds and is attuned to.
func (f *featureTable) chargedWand(id string, charges int) uuid.UUID {
	f.t.Helper()
	return f.item(srd521.ItemLabel(id), fmt.Sprintf(`{"srd521_id":%q,"srd521_attuned":true,"srd521_charges":%d}`, id, charges), true)
}

func chargeIntent(entry string, item uuid.UUID, level int) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.SpellCast, EntryID: entry, ItemID: item, SlotLevel: level}
}

// charges are what the item has left, or -1 for one that is gone.
func (f *featureTable) charges(item uuid.UUID) int {
	f.t.Helper()
	return f.number(`SELECT COALESCE((SELECT (properties->>'srd521_charges')::int FROM items WHERE id=$1),-1)`, item)
}

// #2357 I23: the Wand of Fireballs casts at a higher level for more charges, with
// its own save DC and no spell slot. The cast commits once under failure, a race
// and a replay.
func TestIntegrationWandOfFireballs(t *testing.T) {
	s := newSceneTable(t, "wizard", 6, true, map[string]int{"Bones": 20, "Rattle": 25})
	bones, rattle := s.names["Bones"], s.names["Rattle"]
	s.fight(bones)
	wand := s.chargedWand(srd521.WandOfFireballsID, 7)
	slots := s.resources()
	intent := chargeIntent("fireball", wand, 5)
	form := s.form(game.SceneFormSubject(s.previewIntent(intent).Intent))
	if form == nil || form.Item != uuid.Nil {
		t.Fatalf("the wand's Fireball is the spell's own area: %+v", form)
	}
	s.must(s.answer(form, game.SceneAnswers{"inside": {"Bones", "Rattle"}}))
	before := campaignSnapshot(t, s.campaign)
	p := s.previewIntent(intent)
	options := strings.Join(p.Options, " ")
	if !p.Available || campaignSnapshot(t, s.campaign) != before || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "item-charge:" + wand.String(), Amount: 3}) || slices.ContainsFunc(p.Costs, func(c game.ActionCost) bool { return strings.HasPrefix(c.ResourceID, "spell-slot") }) || !strings.Contains(options, "takes 3 charges of the 7 left") || !strings.Contains(options, "save DC 15") {
		t.Fatalf("preview: %+v", p)
	}
	request := s.request(p, s.actor)
	// 10d6 of 1 each and an Evoker's +3. Bones's 11 and +3 miss DC 15, Rattle's 12
	// makes it.
	faces := []int{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 11, 12}
	s.rollsBack(request, faces, append(slices.Clone(itemStages), [2]string{"npcs", "UPDATE"})...)
	request, result := s.races(request, faces...)
	s.replays(request, result)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	if r.SlotLevel != 5 || r.SlotsAfter != r.SlotsBefore || r.Charges == nil || r.Charges.Before != 7 || r.Charges.After != 4 || !strings.Contains(r.Reason, "spends 3 charges and has 4 left") || !slices.Contains(r.SourceIDs, srd521.SpellsFromItemsSource) {
		t.Fatalf("receipt: %+v %+v", r, r.Charges)
	}
	hp := func(id uuid.UUID) int { return s.number(`SELECT hp FROM npcs WHERE id=$1`, id) }
	if hp(bones) != 0 || hp(rattle) != 13-6 || s.charges(wand) != 4 || s.resources() != slots {
		t.Fatalf("Bones %d, Rattle %d, %d charges, resources %s", hp(bones), hp(rattle), s.charges(wand), s.resources())
	}
	s.refused(chargeIntent("fireball+overchannel", wand, 3), "spell slot")
	s.refused(chargeIntent("fireball", wand, 6), "at that level")
	s.refused(chargeIntent("lightning-bolt", wand, 3), "does not cast Lightning Bolt")
	s.refused(chargeIntent("fireball:"+srd521.CohortSignature, wand, 3), "from an item")
	s.refused(chargeIntent("fireball+distant-spell", wand, 3), "Metamagic")
}

// #2357 I23: the Wand of Lightning Bolts plays the same way, along a line.
func TestIntegrationWandOfLightningBolts(t *testing.T) {
	s := newSceneTable(t, "wizard", 6, true, map[string]int{"Bones": 20, "Rattle": 25})
	bones, rattle := s.names["Bones"], s.names["Rattle"]
	s.fight(bones)
	wand := s.chargedWand(srd521.WandOfLightningBoltsID, 3)
	slots := s.resources()
	intent := chargeIntent("lightning-bolt", wand, 4)
	s.must(s.answer(s.form(game.SceneFormSubject(s.previewIntent(intent).Intent)), game.SceneAnswers{"inside": {"Bones", "Rattle"}}))
	// 9d6 of 1 each and an Evoker's +3. Bones misses DC 15, and Rattle makes it.
	s.roll(s.request(s.previewIntent(intent), s.actor), 1, 1, 1, 1, 1, 1, 1, 1, 1, 11, 12)
	hp := func(id uuid.UUID) int { return s.number(`SELECT hp FROM npcs WHERE id=$1`, id) }
	if hp(bones) != 13-12 || hp(rattle) != 13-6 || s.charges(wand) != 1 || s.resources() != slots {
		t.Fatalf("Bones %d, Rattle %d, %d charges, resources %s", hp(bones), hp(rattle), s.charges(wand), s.resources())
	}
}

// #2357 I23: the last charge rolls 1d20. On a 1 the wand is destroyed, and the
// Web it cast keeps the wand's save DC.
func TestIntegrationWandLastCharge(t *testing.T) {
	for _, last := range []struct{ face, left int }{{1, -1}, {2, 0}} {
		t.Run(fmt.Sprint(last.face), func(t *testing.T) {
			s := newSceneTable(t, "wizard", 6, true, map[string]int{"Bones": 20})
			s.fight(s.names["Bones"])
			wand := s.chargedWand(srd521.WandOfWebID, 1)
			intent := chargeIntent("web", wand, 0)
			s.must(s.answer(s.form(game.SceneFormSubject(s.previewIntent(intent).Intent)), game.SceneAnswers{"inside": {"Bones"}, "anchor": {srd521.WebAnchored}}))
			p := s.previewIntent(intent)
			if !p.Available || p.Intent.SlotLevel != 2 || !strings.Contains(strings.Join(p.Options, " "), "on a 1 the Wand of Web crumbles into ashes") {
				t.Fatalf("preview: %+v", p)
			}
			request := s.request(p, s.actor)
			stage := [2]string{"items", "UPDATE"}
			if last.left < 0 {
				stage[1] = "DELETE"
			}
			s.rollsBack(request, []int{last.face}, stage, [2]string{"player_characters", "UPDATE"}, [2]string{"session_logs", "INSERT"})
			request, result := s.races(request, last.face)
			s.replays(request, result)
			r := receiptAs[srd521.CohortCastReceipt](t, result)
			if r.Charges == nil || r.Charges.LastRoll != last.face || r.Charges.Destroyed() != (last.left < 0) || s.charges(wand) != last.left {
				t.Fatalf("receipt: %+v, %d charges", r.Charges, s.charges(wand))
			}
			web := s.concentrationOf()
			if web == nil || web.Spell != srd521.WebSpell || web.ItemDC != 13 {
				t.Fatalf("concentration: %+v", web)
			}
			want := "has 0 charges left"
			if last.left < 0 {
				want = "not one of your items"
			}
			s.passTurn(3)
			s.refused(intent, want)
		})
	}
}

// #2357 I23: the Wand of Binding's save DC of 17 stays with the spell, and what
// is left pays only for the cheaper one.
func TestIntegrationWandOfBinding(t *testing.T) {
	f := newWizardCastTable(t)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	wand := f.chargedWand(srd521.WandOfBindingID, 7)
	// The foe's 15 and +1 beat the Wizard's DC 12, not the wand's 17.
	f.roll(f.request(f.previewIntent(chargeIntent("hold-monster", wand, 5)), f.target), 15)
	if held := f.concentrationOf(); held == nil || held.ItemDC != 17 || !f.foe().Has(srd521.ConditionParalyzed) || f.charges(wand) != 2 {
		t.Fatalf("held %+v, %d charges", held, f.charges(wand))
	}
	turn := func(face int) {
		f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), face)
	}
	if turn(15); !f.foe().Has(srd521.ConditionParalyzed) {
		t.Fatal("16 ended a spell of save DC 17")
	}
	f.refused(chargeIntent("hold-monster", wand, 5), "has 2 charges left, and this takes 5")
	f.refused(chargeIntent("hold-person", wand, 3), "at that level")
	if p := f.previewIntent(chargeIntent("hold-person", wand, 2)); strings.Contains(p.Reason, "Wand") {
		t.Errorf("Hold Person for 2 charges: %s", p.Reason)
	}
}

// #2357 I23: the Wand of Fear commands only two things and makes the Cone 60
// feet long. A ruling for it is not one for the caster's own Fear.
func TestIntegrationWandOfFear(t *testing.T) {
	s := newSceneTable(t, "wizard", 6, true, map[string]int{"Bones": 50})
	bones := s.names["Bones"]
	s.fight(bones)
	wand := s.chargedWand(srd521.WandOfFearID, 7)
	s.hold("fear")
	intent := chargeIntent("fear", wand, 0)
	form := s.form(game.SceneFormSubject(s.previewIntent(intent).Intent))
	if form == nil || form.Item != wand || !strings.Contains(fmt.Sprint(form), "60-foot") {
		t.Fatalf("form: %+v", form)
	}
	s.must(s.answer(form, game.SceneAnswers{"inside": {"Bones"}}))
	if own := s.form(game.SceneFormSubject(s.previewIntent(castIntent("fear", 3)).Intent)); own == nil || !own.Needed || own.Item != uuid.Nil || !strings.Contains(fmt.Sprint(own), "30-foot") {
		t.Fatalf("the caster's own Fear: %+v", own)
	}
	p := s.previewIntent(intent)
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "in a 60-foot Cone") {
		t.Fatalf("preview: %+v", p)
	}
	// Bones's 14 and -1 miss DC 15.
	s.roll(s.request(p, s.actor), 14)
	actors := s.encounter().Actors
	if a := actors[slices.IndexFunc(actors, func(a combat.EncounterActor) bool { return a.ID == bones })]; !a.Has(srd521.ConditionFrightened) || s.charges(wand) != 4 || s.concentrationOf().ItemDC != 15 {
		t.Fatalf("Bones %+v, %d charges, %+v", a, s.charges(wand), s.concentrationOf())
	}
	s.refused(chargeIntent("command:"+srd521.CommandHalt, wand, 1), "does not give Command that option")
	s.refused(chargeIntent("fear", wand, 4), "at that level")
}

// #2357 I23: the Wand of Fear's Command is on no Wizard's list, and the wand
// casts it all the same.
func TestIntegrationWandOfFearCommands(t *testing.T) {
	f := newWizardCastTable(t)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	wand := f.chargedWand(srd521.WandOfFearID, 7)
	// The foe's 13 and +1 beat the Wizard's DC 12, not the wand's 15.
	r := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(chargeIntent("command:"+srd521.CommandGrovel, wand, 0)), f.target), 13))
	if f.charges(wand) != 6 || r.SlotLevel != 1 || r.SlotsBefore != r.SlotsAfter || len(r.Results) != 1 || !strings.Contains(r.Results[0].Outcome, "fails") {
		t.Fatalf("receipt %+v, %d charges", r, f.charges(wand))
	}
}

// #2357 I23: the Wand of Polymorph casts with a save DC of its own and spends no slot.
func TestIntegrationWandOfPolymorph(t *testing.T) {
	s := shapeTable(t, "wight", 30)
	wand := s.chargedWand(srd521.WandOfPolymorphID, 7)
	turns := func(face int) string {
		t.Helper()
		return outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(s.previewIntent(chargeIntent(polymorph+":ape", wand, 0)), s.names["Foe"]), face)))
	}
	// The wight's 16 beats the wand's DC 15, not the Wizard's 17.
	has(t, turns(15), "succeeds on its Wisdom save and keeps its shape")
	s.misses()
	has(t, turns(2), "becomes an Ape and has 19 Temporary Hit Points")
	if c := s.concentrationOf(); s.charges(wand) != 5 || s.slotsSpent(4) != 0 || c == nil || c.Spell != polymorph || s.shape("Foe") != "ape" {
		t.Fatalf("a %q under %+v, %d charges", s.shape("Foe"), c, s.charges(wand))
	}
}

// #2357 I23: the Wand of Paralysis's ray casts no spell: no concentration, no
// slot, a Constitution save at the end of each of the target's turns.
func TestIntegrationWandOfParalysis(t *testing.T) {
	f := newWizardCastTable(t)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	wand := f.chargedWand(srd521.WandOfParalysisID, 2)
	slots := f.resources(f.sheet())
	intent := chargeIntent(srd521.WandOfParalysisID, wand, 0)
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(intent)
	if !p.Available || campaignSnapshot(t, f.campaign) != before || !strings.Contains(strings.Join(p.Options, " "), "which casts no spell") {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	f.rollsBack(request, []int{2}, itemStages...)
	request, result := f.races(request, 2)
	f.replays(request, result)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	if !f.foe().Has(srd521.ConditionParalyzed) || f.concentrationOf() != nil || r.SlotsBefore != r.SlotsAfter || !reflect.DeepEqual(f.resources(f.sheet()), slots) || f.charges(wand) != 1 || !strings.Contains(r.Reason, "a power of the Wand of Paralysis") {
		t.Fatalf("receipt: %+v, foe %+v, concentration %+v", r, f.foe(), f.concentrationOf())
	}
	if slices.ContainsFunc(f.sheet().Spellcasting.Spells, func(s srd521.Spell) bool { return s.ID == srd521.WandOfParalysisID }) {
		t.Error("the sheet lists the ray as a spell")
	}
	turn := func(face int) {
		f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), face)
	}
	if turn(2); !f.foe().Has(srd521.ConditionParalyzed) {
		t.Fatal("a failed save ended the ray")
	}
	if turn(20); f.foe().Has(srd521.ConditionParalyzed) {
		t.Fatal("a successful save did not end the ray")
	}
}

// #2357 I23: the wand is held, then attuned to in a Short Rest, and only then
// tells its charges and casts. The browser, the terminal and the item list agree.
func TestIntegrationWandClients(t *testing.T) {
	s := newSceneTable(t, "wizard", 6, false, map[string]int{"Bones": 20})
	wand := s.magic("Wand of Fireballs", "misc", "rare", boughtMagic(srd521.WandOfFireballsID, "standard", ""))
	c := &classTable{t: t, campaign: s.campaign, actor: s.actor, queries: statedb.New(testPool), dice: &lifecycleIntegrationDice{}}
	call := campaignActionHTTP(t, c)
	listed := func() (shown api.ItemResponse) {
		t.Helper()
		var items []api.ItemResponse
		s.must(json.Unmarshal([]byte(call("GET", "/character/inventory", "", 200)), &items))
		shown = items[slices.IndexFunc(items, func(i api.ItemResponse) bool { return i.ID == wand.String() })]
		return shown
	}
	hidden := func(stage string) {
		t.Helper()
		if i := listed(); len(i.Spells) != 0 || i.MagicItem == nil || i.MagicItem.Charges != nil || i.MagicItem.MaxCharges != 0 || strings.Contains(fmt.Sprint(i.Properties), "charge") {
			t.Fatalf("%s: %+v %+v", stage, i, i.MagicItem)
		}
	}
	hidden("in the pack")
	s.refused(chargeIntent("fireball", wand, 3), "attuned")
	s.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, s.actor)
	s.roll(s.request(s.previewIntent(s.wear(wand)), uuid.Nil))
	hidden("in the hand")
	s.refused(chargeIntent("fireball", wand, 3), "attuned")
	s.roll(s.request(s.previewIntent(game.ActionIntent{Kind: srd521.ItemAttune, EntryID: wand.String()}), uuid.Nil))
	i := listed()
	if i.MagicItem.Charges == nil || *i.MagicItem.Charges != 7 || i.MagicItem.MaxCharges != 7 || len(i.Spells) != 1 || i.Spells[0].ID != "fireball" || !slices.Equal(i.Spells[0].SlotLevels, []int{3, 4, 5}) {
		t.Fatalf("attuned: %+v %+v", i, i.MagicItem)
	}
	records, err := game.LoadPlayerRecords(t.Context(), statedb.New(testPool), testPool, s.campaign)
	s.must(err)
	if n := slices.IndexFunc(records.Inventory, func(i domain.Item) bool { return i.ID == wand }); !reflect.DeepEqual(records.Inventory[n].Casts, []domain.ItemCastOption{{ID: "fireball", Label: "Fireball", Level: 3, Levels: []int{3, 4, 5}}}) {
		t.Errorf("terminal inventory: %+v", records.Inventory[n].Casts)
	}
	s.must(s.answer(s.form(game.SceneFormSubject(s.previewIntent(chargeIntent("fireball", wand, 4)).Intent)), game.SceneAnswers{"inside": {"Bones"}}))
	var p game.ActionPreview
	s.must(json.Unmarshal([]byte(call("GET", "/character/action-preview?kind=spell-cast&entry_id=fireball&slot_level=4&actor_id="+s.actor.String()+"&item_id="+wand.String(), "", 200)), &p))
	ctx := engine.WithActor(context.Background(), s.actor)
	terminal, err := s.featureEngine().PreviewSpellCohort(ctx, s.campaign, "item:"+wand.String()+":fireball", 4)
	if err != nil || !p.Available || p.Intent.SlotLevel != 4 || terminal.ExpectedRevision != p.ExpectedRevision || !reflect.DeepEqual(terminal.Intent, p.Intent) {
		t.Fatalf("browser %+v, terminal %+v, %v", p, terminal, err)
	}
	for _, bad := range []string{"item:" + wand.String(), "item:" + wand.String() + ":web", "item:" + uuid.NewString() + ":fireball", "item:nothing:fireball"} {
		if refused, err := s.featureEngine().PreviewSpellCohort(ctx, s.campaign, bad, 0); err == nil && refused.Available {
			t.Errorf("%s: %+v", bad, refused)
		}
	}
	body := string(s.encode(engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent, TargetID: s.actor}))
	c.dice.values = make([]int, 10)
	if first := call("POST", "/action/confirm", body, 200); !strings.Contains(first, "spends 2 charges and has 5 left") {
		t.Fatalf("confirm: %s", first)
	}
	if got := listed(); *got.MagicItem.Charges != 5 {
		t.Errorf("after the cast: %+v", got.MagicItem)
	}
	// Two wands in one stack share no charges.
	s.exec(`UPDATE items SET quantity=2 WHERE id=$1`, wand)
	s.refused(chargeIntent("fireball", wand, 3), "stack")
}

// #2357 I23: a Thief's Use Magic Device can keep the charges, and casts with the
// character's own ability.
func TestIntegrationWandAndUseMagicDevice(t *testing.T) {
	f := newThiefTable(t, 13, true)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,casting}','{"verbal":true,"somatic":true,"focus":true,"spell_cohort":{"profile":"magic-initiate-cast-isolated-v1","isolated_entitlement":true,"spells":[]}}'),'{srd521,features,feats}','[{"grant":"level-4","feat":"magic-initiate","magic_initiate":{"list":"cleric","ability":"wisdom","cantrips":["sacred-flame","guidance"],"spell":"cure-wounds"}}]') WHERE id=$1`, f.actor)
	f.openFoe()
	f.spellRuled(f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	wand := f.chargedWand(srd521.WandOfParalysisID, 1)
	r := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(chargeIntent(srd521.WandOfParalysisID, wand, 0)), f.target), 6, 2))
	if r.Charges == nil || !r.Charges.Charge.Conserved || f.charges(wand) != 1 || !f.foe().Has(srd521.ConditionParalyzed) || !strings.Contains(r.Reason, "Use Magic Device: a 6 on the d6 spends no charge") {
		t.Fatalf("receipt: %+v %+v", r, r.Charges)
	}
}

// #2357 I23: each wand rolls its own 1d6 + 1 at dawn, whoever is attuned to it.
func TestIntegrationWandsRegainChargesAtDawn(t *testing.T) {
	f := newWizardCastTable(t)
	f.exec(`UPDATE campaign_time SET day=1,hour=23,minute=0,second=0 WHERE campaign_id=$1`, f.campaign)
	fear, web := f.chargedWand(srd521.WandOfFearID, 0), f.item("Wand of Web", `{"srd521_id":"wand-of-web","srd521_charges":6}`, false)
	full, new := f.chargedWand(srd521.WandOfBindingID, 7), f.item("Wand of Paralysis", `{"srd521_id":"wand-of-paralysis"}`, false)
	request := f.request(f.previewIntent(game.ActionIntent{Kind: srd521.LongRest}), uuid.Nil)
	order := f.number(`SELECT (SELECT count(*) FROM items WHERE id<$1 AND id=$2)`, fear, web)
	faces := []int{2, 6}
	if order == 1 {
		faces = []int{6, 2}
	}
	f.rollsBack(request, faces, [2]string{"items", "UPDATE"}, [2]string{"campaign_time", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	request, result := f.races(request, faces...)
	f.replays(request, result)
	if a, b, c := f.charges(fear), f.charges(web), f.charges(full); a != 3 || b != 7 || c != 7 {
		t.Fatalf("after dawn: fear %d, web %d, binding %d", a, b, c)
	}
	// A wand nobody has used says nothing, and is full.
	if got := f.itemProperty(new, srd521.ItemChargesKey); got != "" && got != "7" {
		t.Errorf("the unused wand has %q charges", got)
	}
}

// #2357 I23, I24: only a spellcaster attunes to four of the wands, and the Wand of
// Secrets needs no attunement.
func TestIntegrationWandNeedsASpellcaster(t *testing.T) {
	f := newResourceTable(t, "fighter", 5, 10)
	for _, id := range srd521.SpellItems() {
		if !strings.HasPrefix(id, "wand-") {
			continue
		}
		wand := f.item(srd521.ItemLabel(id), fmt.Sprintf(`{"srd521_id":%q}`, id), false)
		p := f.previewIntent(game.ActionIntent{Kind: srd521.ItemAttune, EntryID: wand.String()})
		anyone, refused := id == srd521.WandOfBindingID || id == srd521.WandOfFearID || id == srd521.WandOfEnemyDetectionID || id == srd521.WandOfWonderID, "Only a spellcaster"
		if id == srd521.WandOfSecretsID || id == srd521.WandOfMagicDetectionID {
			refused = "needs no attunement"
		}
		if p.Available != anyone || !anyone && !strings.Contains(p.Reason, refused) {
			t.Errorf("%s: %v %q", id, p.Available, p.Reason)
		}
	}
}

// #2357 I23: a Fighter with no spells casts from the wands anyone can attune to,
// as the source says: with a spellcasting modifier of +0. Nothing is left of it
// once the spell ends.
func TestIntegrationWandsForAFighter(t *testing.T) {
	f := newResourceTable(t, "fighter", 5, 10)
	f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
	f.openFoe()
	f.spellRuled(f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	wand := f.chargedWand(srd521.WandOfBindingID, 7)
	records, err := game.LoadPlayerRecords(t.Context(), statedb.New(testPool), testPool, f.campaign)
	f.must(err)
	if n := slices.IndexFunc(records.Inventory, func(i domain.Item) bool { return i.ID == wand }); len(records.Inventory[n].Casts) != 2 {
		t.Errorf("the inventory offers %+v", records.Inventory[n].Casts)
	}
	if f.sheet().Spellcasting != nil {
		t.Fatal("the Fighter has spells of its own")
	}
	request := f.request(f.previewIntent(chargeIntent("hold-monster", wand, 0)), f.target)
	f.rollsBack(request, []int{15}, append(slices.Clone(itemStages), [2]string{"player_characters", "UPDATE"})...)
	request, result := f.races(request, 15)
	f.replays(request, result)
	s := f.sheet()
	if held := f.concentrationOf(); held == nil || held.ItemDC != 17 || !f.foe().Has(srd521.ConditionParalyzed) || f.charges(wand) != 2 || s.Spellcasting == nil || s.Spellcasting.Ability != "" || slices.ContainsFunc(s.Resources, func(r srd521.Resource) bool { return strings.HasPrefix(r.ID, "spell-slot") }) {
		t.Fatalf("held %+v, %d charges, spellcasting %+v", held, f.charges(wand), s.Spellcasting)
	}
	f.act(srd521.EndConcentration, "", uuid.Nil)
	if f.foe().Has(srd521.ConditionParalyzed) || f.sheet().Spellcasting != nil {
		t.Fatalf("after it ends: foe %+v, spellcasting %+v", f.foe(), f.sheet().Spellcasting)
	}
	// Attunement by a spellcaster still needs a spell of its own.
	web := f.item("Wand of Web", `{"srd521_id":"wand-of-web"}`, false)
	f.refused(game.ActionIntent{Kind: srd521.ItemAttune, EntryID: web.String()}, "Only a spellcaster")
}

// The storyteller gives a wand by its name and hears who can't use it.
func TestIntegrationStoryGivesWands(t *testing.T) {
	f := newPurseFixture(t)
	f.exec(`UPDATE player_characters SET level=level WHERE campaign_id=$1`, f.campaign)
	turn := f.say("What hangs on the wall?", tells("A black wand.", gives("Wand of Web", 1)))
	wand := f.has("Wand of Web")
	if len(wand) != 1 || !strings.Contains(wand[0].properties, "wand-of-web") {
		t.Fatalf("wand: %+v", wand)
	}
	data := resultOf(t, turn, domain.GiveItemTool)
	if !strings.Contains(fmt.Sprint(data["gives"]), "casts Web") || !strings.Contains(fmt.Sprint(data["note"]), "only a spellcaster can") {
		t.Errorf("the storyteller hears %v", data)
	}
}
