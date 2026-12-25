//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// warlockOptions are the saved choices of a class feature Warlock.
type warlockOptions struct {
	level, charisma int
	invocations     []string
	arcanum         []string
	fiend           bool
}

// newWarlockEnv is one campaign with a Warlock casting
// with Charisma from its Pact Magic slots.
func newWarlockEnv(t *testing.T, name string, o warlockOptions, spells ...string) *circleEnv {
	t.Helper()
	ctx := context.Background()
	q := statedb.New(testPool)
	e := &circleEnv{t: t, dice: &cohortDice{face: 3}}
	c, err := q.CreateCampaign(ctx, statedb.CreateCampaignParams{Name: name, RulesVersion: "srd-5.2.1", Status: "active", CreatedBy: dbutil.ToPgtype(testUserID)})
	e.must(err)
	e.campaign = dbutil.FromPgtype(c.ID)
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, e.campaign) })
	e.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,location_type) VALUES($1,'Crossroads','room') RETURNING id`, e.campaign).Scan(&e.location))
	features := map[string]any{"profile": srd521.FeatureFixtureProfile, "isolated_entitlement": true, "armor_class": 13}
	if len(o.invocations) > 0 {
		features["invocations"] = o.invocations
	}
	if len(o.arcanum) > 0 {
		features["mystic_arcanum"] = o.arcanum
	}
	if o.fiend {
		features["subclass"] = srd521.FiendPatron
	}
	stats := e.encode(map[string]any{"srd521": map[string]any{
		"class": "warlock", "fighting_style": "", "skills": []string{"arcana", "deception"}, "armor": "none", "shield": false, "second_wind": 0, "hit_dice": o.level,
		"abilities": map[string]int{"strength": 10, "dexterity": 12, "constitution": 14, "intelligence": 10, "wisdom": 10, "charisma": o.charisma},
		"features":  features,
		"casting": map[string]any{"verbal": true, "somatic": true, "focus": true, "prepared": false, "shield_prepared": false, "slots": 0, "spell_cohort": map[string]any{
			"profile": srd521.WarlockCastProfile, "isolated_entitlement": true, "spells": spells, "slots": []int{0, 0, 0, 0, 0, 0, 0, 0, 0}}},
	}, "custom": map[string]int{"keep": 7}})
	fighter, err := os.ReadFile("../rules/srd521/testdata/fighter1.json")
	e.must(err)
	e.bram = e.character("Bram", fighter, 1, 12, 0)
	e.mira = e.character("Mira", []byte(stats), o.level, 10+(o.level-1)*7, classLevelXP[o.level])
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(e.targetRuling(5, "none", true)))
	return e
}

// warlockLedger is the Warlock's saved features object.
func (e *circleEnv) warlockLedger() srd521.FeatureFixture {
	e.t.Helper()
	var features srd521.FeatureFixture
	e.must(json.Unmarshal([]byte(e.scalar(`SELECT (stats->'srd521'->'features')::text FROM player_characters WHERE id=$1`, e.mira)), &features))
	return features
}

// confirmTwice confirms one request, then the same request again: the replay
// returns the saved result without rolling.
func (e *circleEnv) confirmTwice(r engine.PreparedAction) *engine.TurnResult {
	e.t.Helper()
	first := e.confirm(r)
	calls := e.dice.calls
	again := e.confirm(r)
	if again.TurnNumber != first.TurnNumber || again.Narrative != first.Narrative || e.dice.calls != calls {
		e.t.Fatalf("replay rolled or changed: %+v", again)
	}
	return first
}

// #1487, #1489: a Warlock 5 casts with Charisma from its two level 3 Pact
// Magic slots; a Short Rest restores them.
func TestIntegrationWarlockPactMagicCastsAndRecoversOnAShortRest(t *testing.T) {
	e := newWarlockEnv(t, "Pact Magic", warlockOptions{level: 5, charisma: 16}, "detect-magic", "chill-touch", "hold-person")
	sheet := e.sheetOf(e.mira)
	if sheet.Spellcasting == nil || sheet.Spellcasting.Ability != "charisma" || !srd521.HasFeature(sheet, srd521.FeaturePactMagic) {
		t.Fatalf("sheet: %+v", sheet.Spellcasting)
	}
	before := campaignSnapshot(t, e.campaign)
	p := e.prepare(e.spell("detect-magic", 3))
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-3", Amount: 1}) || campaignSnapshot(t, e.campaign) != before || e.dice.calls != 0 {
		t.Fatalf("preview: %+v", p)
	}
	e.unavailable("detect-magic", 1, "No level 1 spell slot remains")
	e.unavailable("detect-magic", 4, "No level 4 spell slot remains")
	e.unavailable("invisibility", 3, "not available")
	e.unavailable("cure-wounds", 3, "not available")

	cast := receiptAs[srd521.CohortCastReceipt](t, e.confirmTwice(e.request(e.spell("detect-magic", 3), e.mira)))
	if cast.SlotLevel != 3 || cast.SlotsBefore != 2 || cast.SlotsAfter != 1 || e.warlockLedger().PactSlotsSpent != 1 || !slices.Contains(cast.SourceIDs, "srd-5.2.1:content/warlock/pact-magic") {
		t.Fatalf("cast: %+v ledger %+v", cast, e.warlockLedger())
	}
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,pact_slots_spent}','2') WHERE id=$1`, e.mira)
	e.unavailable("detect-magic", 3, "No level 3 spell slot remains")

	// A Short Rest restores both slots.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,last_long_rest}','0') WHERE id=$1`, e.mira)
	rest := receiptAs[srd521.EffectReceipt](t, e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.ShortRest})))
	if !slices.ContainsFunc(rest.Recovered, func(c srd521.ResourceChange) bool { return c.ID == "spell-slot-3" && c.Before == 0 && c.After == 2 }) || e.warlockLedger().PactSlotsSpent != 0 {
		t.Fatalf("short rest: %+v", rest.Recovered)
	}
}

// #1502: Agonizing Blast adds the Charisma modifier to the chosen cantrip's
// damage roll. #1497: reducing an enemy to 0 Hit Points grants a Fiend Patron
// Warlock its Charisma modifier plus Warlock level in Temporary Hit Points.
func TestIntegrationAgonizingBlastAndDarkOnesBlessing(t *testing.T) {
	// Warlock 3, Charisma 14 (+2): spell attack +4; Blessing gives 5.
	e := newWarlockEnv(t, "Agonizing", warlockOptions{level: 3, charisma: 14, invocations: []string{"agonizing-blast:chill-touch"}, fiend: true}, "chill-touch")
	rival := startWaveEncounter(t, e, false)
	e.dice.face = 12
	// 1d10 showing 10, plus Charisma +2 once.
	hit := e.cast("chill-touch", 0, rival)
	if hit.Total != 12 || e.hp(rival) != "188" || !strings.Contains(hit.Results[0].Outcome, "Agonizing Blast adds your Charisma modifier, +2") || e.tempHP(e.mira) != "0" {
		t.Fatalf("hit: %+v hp %s", hit, e.hp(rival))
	}
	e.endTurnWith(3)
	// The next hit drops the rival to 0 Hit Points: Blessing grants 2 + 3.
	e.exec(`UPDATE npcs SET hp=5 WHERE id=$1`, rival)
	e.dice.face = 12
	result := e.confirm(e.request(e.spell("chill-touch", 0), rival))
	if e.hp(rival) != "0" || e.tempHP(e.mira) != "5" || !strings.Contains(result.Narrative, "Dark One's Blessing") {
		t.Fatalf("kill: hp %s temp %s %s", e.hp(rival), e.tempHP(e.mira), result.Narrative)
	}

	// Without the Fiend Patron a kill grants nothing.
	plain := newWarlockEnv(t, "No patron", warlockOptions{level: 3, charisma: 14}, "chill-touch")
	foe := startWaveEncounter(t, plain, false)
	plain.exec(`UPDATE npcs SET hp=1 WHERE id=$1`, foe)
	plain.dice.face = 12
	if r := plain.confirm(plain.request(plain.spell("chill-touch", 0), foe)); plain.hp(foe) != "0" || plain.tempHP(plain.mira) != "0" || strings.Contains(r.Narrative, "Blessing") {
		t.Fatalf("no patron: temp %s", plain.tempHP(plain.mira))
	}
}

// #1503: Armor of Shadows casts Mage Armor on the Warlock itself, at level 1,
// without a slot.
func TestIntegrationArmorOfShadowsCastsMageArmorOnYourself(t *testing.T) {
	e := newWarlockEnv(t, "Shadows", warlockOptions{level: 2, charisma: 16, invocations: []string{"armor-of-shadows"}}, "charm-person")
	e.unavailable("mage-armor", 1, "Armor of Shadows casts Mage Armor without a slot")
	p := e.prepare(e.spell("mage-armor:"+srd521.CohortShadows, 1))
	if !p.Available || slices.ContainsFunc(p.Costs, func(c game.ActionCost) bool { return strings.HasPrefix(c.ResourceID, "spell-slot") }) || len(p.Targets) != 1 || p.Targets[0].ID != e.mira {
		t.Fatalf("preview: %+v", p)
	}
	cast := receiptAs[srd521.CohortCastReceipt](t, e.confirmTwice(e.request(e.spell("mage-armor:"+srd521.CohortShadows, 1), e.mira)))
	if cast.SlotLevel != 1 || cast.SlotsAfter != cast.SlotsBefore || e.warlockLedger().PactSlotsSpent != 0 {
		t.Fatalf("cast: %+v", cast)
	}
	// Dexterity +1: the unarmored 11 becomes 14.
	if ac := e.sheetOf(e.mira).Defenses["armor-class"].Value; ac != 14 {
		t.Fatalf("Armor Class %d", ac)
	}
	// Another character is never a target.
	if _, err := e.engine().ConfirmAction(context.Background(), e.campaign, engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent, TargetID: e.bram}); err == nil {
		t.Fatal("Armor of Shadows on another character")
	}
}

// #1554, #1555: a Warlock 13 casts each Mystic Arcanum spell once without a
// slot; only a Long Rest restores it.
func TestIntegrationMysticArcanumCastsOncePerLongRest(t *testing.T) {
	e := newWarlockEnv(t, "Arcanum", warlockOptions{level: 13, charisma: 18, arcanum: []string{"circle-of-death", "finger-of-death"}}, "charm-person")
	e.unavailable("finger-of-death", 5, "needs a level 7 or higher slot")
	e.unavailable("finger-of-death", 7, "No level 7 spell slot remains")
	e.unavailable("finger-of-death:"+srd521.CohortArcanum, 8, "at level 7 only")
	rival := e.creature("Rival", 200, 30, "none")
	p := e.prepare(e.spell("finger-of-death:"+srd521.CohortArcanum, 7))
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "mystic-arcanum-7", Amount: 1}) || slices.ContainsFunc(p.Costs, func(c game.ActionCost) bool { return strings.HasPrefix(c.ResourceID, "spell-slot") }) {
		t.Fatalf("preview: %+v", p)
	}
	e.confirmTwice(e.request(e.spell("finger-of-death:"+srd521.CohortArcanum, 7), rival))
	if l := e.warlockLedger(); l.ArcanumSevenSpent != 1 || l.ArcanumSixSpent != 0 || l.PactSlotsSpent != 0 {
		t.Fatalf("ledger %+v", l)
	}
	e.unavailable("finger-of-death:"+srd521.CohortArcanum, 7, "since your last Long Rest")
	// A Short Rest doesn't restore it.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,last_long_rest}','0') WHERE id=$1`, e.mira)
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.ShortRest}))
	if e.warlockLedger().ArcanumSevenSpent != 1 {
		t.Fatal("a Short Rest restored Mystic Arcanum")
	}
}

// #1487: a Pact Magic cast and the Short Rest that restores its slot each
// commit once under injected failures, racing confirmations and replays.
func TestIntegrationPactMagicSlotRollsBackRacesAndReplays(t *testing.T) {
	f := newResourceTable(t, "warlock", 3, 16)
	casting := map[string]any{"verbal": true, "somatic": true, "focus": true, "prepared": false, "shield_prepared": false, "slots": 0, "spell_cohort": map[string]any{"profile": srd521.WarlockCastProfile, "isolated_entitlement": true, "spells": []string{"detect-magic"}, "slots": []int{0, 0, 0, 0, 0, 0, 0, 0, 0}}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, casting))
	if got := f.resources(f.sheet()); got["spell-slot-2"] != "2/2" {
		t.Fatalf("sheet: %v", got)
	}
	p := f.cast(srd521.DetectMagicID, 2)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-2", Amount: 1}) {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.actor)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	if r := receiptAs[srd521.CohortCastReceipt](t, result); r.SlotLevel != 2 || r.SlotsAfter != 1 || f.ledger().PactSlotsSpent != 1 {
		t.Fatalf("cast: %+v %+v", r, f.ledger())
	}
	f.replays(request, result)
	if short := f.restOnce(game.ActionIntent{Kind: srd521.ShortRest}); !slices.ContainsFunc(short.Recovered, func(c srd521.ResourceChange) bool { return c.ID == "spell-slot-2" && c.After == 2 }) || f.ledger().PactSlotsSpent != 0 {
		t.Fatalf("short rest: %+v %+v", short.Recovered, f.ledger())
	}
}

// #1499: Dark One's Own Luck adds 1d10 to a failed declared save once, spends
// one use, and commits once under failures, races and replays.
func TestIntegrationDarkOnesOwnLuckOnAFailedSave(t *testing.T) {
	f := newResourceTable(t, "warlock", 6, 16)
	f.spend(map[string]any{"subclass": srd521.FiendPatron})
	f.exec(`UPDATE player_characters SET hp=20 WHERE id=$1`, f.actor)
	if got := f.resources(f.sheet())[srd521.FeatureDarkOnesOwnLuck]; got != "3/3" {
		t.Fatalf("uses %q", got)
	}
	f.declare(`{"id":"s1","ability":"dexterity","dc":15,"dc_known":true,"on_success":"half","damage_type":"fire","dice_count":2,"die_sides":6}`)
	// Dexterity +2, no proficiency: d20 8 gives 10 and fails; the damage waits.
	waiting := receiptAs[srd521.SaveDamageReceipt](t, f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.SaveDamageResolve, EntryID: "s1"}), uuid.Nil), 6, 5, 8))
	if !slices.Equal(waiting.Waiting, []string{srd521.FailedSaveOwnLuck, srd521.FailedSaveAccept}) || f.hp() != 20 {
		t.Fatalf("waiting: %+v", waiting)
	}
	f.refused(game.ActionIntent{Kind: srd521.FailedSaveChoice, EntryID: srd521.FailedSaveInspiration}, "not available")
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(game.ActionIntent{Kind: srd521.FailedSaveChoice, EntryID: srd521.FailedSaveOwnLuck})
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: srd521.FeatureDarkOnesOwnLuck, Amount: 1}) || !strings.Contains(p.Options[0], "adds 1d10") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, []int{7}, actionStages...)
	request, result := f.races(request, 7)
	// d10 7: 17 succeeds, half of 11 is 5.
	r := receiptAs[srd521.SaveDamageReceipt](t, result)
	if r.Outcome != "success" || r.OwnLuck == nil || r.OwnLuck.Roll != 7 || r.Check.Total != 17 || r.Damage != 5 || f.hp() != 15 || f.failedSaveWaits() || f.ledger().OwnLuckSpent != 1 {
		t.Fatalf("receipt: %+v hp %d ledger %+v", r, f.hp(), f.ledger())
	}
	f.replays(request, result)
	if got := f.resources(f.sheet())[srd521.FeatureDarkOnesOwnLuck]; got != "2/3" {
		t.Fatalf("uses after %q", got)
	}
}

// #1593: a Warlock 17 makes four Eldritch Blast beams, each its own attack
// roll and 1d10 Force damage, at one creature or several; the entries must
// match the beams. Agonizing Blast adds Charisma to each beam.
func TestIntegrationEldritchBlastBeams(t *testing.T) {
	e := newWarlockEnv(t, "Eldritch Blast", warlockOptions{level: 17, charisma: 16}, "eldritch-blast")
	a := e.creature("Ghoul A", 200, 60, "none")
	b := e.creature("Ghoul B", 200, 90, "none")
	before := campaignSnapshot(t, e.campaign)
	p := e.prepare(e.spell("eldritch-blast", 0))
	if !p.Available || slices.ContainsFunc(p.Costs, func(c game.ActionCost) bool { return strings.HasPrefix(c.ResourceID, "spell-slot") }) || campaignSnapshot(t, e.campaign) != before || e.dice.calls != 0 {
		t.Fatalf("preview: %+v", p)
	}
	// d20 12 + 9 hits Armor Class 14; each d10 shows 10.
	e.dice.face = 12
	four := e.request(e.spell("eldritch-blast", 0), a)
	for _, targets := range [][]uuid.UUID{{a, b}, {a, b, a}, {a, b, a, b, a}} {
		bad := four
		bad.ActionID, bad.TargetIDs = uuid.New(), targets
		e.refused(bad)
	}
	calls := e.dice.calls
	hit := receiptAs[srd521.CohortCastReceipt](t, e.confirmTwice(four))
	if len(hit.Results) != 4 || len(hit.Dice) != 4 || hit.Total != 40 || e.hp(a) != "160" || e.dice.calls-calls != 8 || !strings.HasPrefix(hit.Results[3].Outcome, "beam 4: hit") || !strings.Contains(hit.Results[0].Outcome, "10 force damage") || e.warlockLedger().PactSlotsSpent != 0 {
		t.Fatalf("beams: %+v hp=%s rolls=%d", hit, e.hp(a), e.dice.calls-calls)
	}
	// Beams may be split between creatures.
	split := e.cast("eldritch-blast", 0, a, b, b, a)
	if e.hp(a) != "140" || e.hp(b) != "180" || len(split.Results) != 4 {
		t.Fatalf("split: %+v a=%s b=%s", split, e.hp(a), e.hp(b))
	}
	// A beam can strike an object, which has no Hit Points here.
	crate := e.object("Crate", 30, true, false)
	mixed := e.cast("eldritch-blast", 0, a, crate, crate, a)
	if e.hp(a) != "120" || !strings.Contains(mixed.Results[1].Outcome, ": takes 10 force damage") || !strings.HasPrefix(mixed.Results[2].Outcome, "beam 3: hit") {
		t.Fatalf("mixed: %+v a=%s", mixed, e.hp(a))
	}

	// Warlock 4 makes one beam; with Agonizing Blast it adds Charisma +3.
	low := newWarlockEnv(t, "One beam", warlockOptions{level: 4, charisma: 16, invocations: []string{"agonizing-blast:eldritch-blast"}}, "eldritch-blast")
	foe := low.creature("Ghoul", 200, 60, "none")
	low.dice.face = 12
	low.refused(low.request(low.spell("eldritch-blast", 0), foe, foe))
	one := low.cast("eldritch-blast", 0, foe)
	if len(one.Results) != 1 || one.Total != 13 || low.hp(foe) != "187" || !strings.Contains(one.Results[0].Outcome, "Agonizing Blast") {
		t.Fatalf("one beam: %+v hp=%s", one, low.hp(foe))
	}
}

// #1490: Magical Cunning's rite restores up to half the Pact Magic slots,
// rounded up, once until a Long Rest, and commits once under failures, races
// and replays. An encounter's 6-second turns can't hold the 1-minute rite.
func TestIntegrationMagicalCunningRestoresPactSlotsOnce(t *testing.T) {
	rite := game.ActionIntent{Kind: srd521.FeatureMagicalCunning}
	// Not at Warlock 1, and nothing to restore with every slot unspent.
	f := newResourceTable(t, "warlock", 1, 16)
	f.spend(map[string]any{"pact_slots_spent": 1})
	f.refused(rite, "Warlock of level 2 or more")
	f = newResourceTable(t, "warlock", 11, 16)
	f.refused(rite, "No Pact Magic slot is expended")
	f.spend(map[string]any{"pact_slots_spent": 3})
	for _, intent := range []game.ActionIntent{{Kind: srd521.FeatureMagicalCunning, SlotLevel: 5}, {Kind: srd521.FeatureMagicalCunning, EntryID: "x"}, {Kind: srd521.FeatureMagicalCunning, Ability: "charisma"}} {
		if p := f.previewIntent(intent); p.Available {
			t.Fatalf("%+v was offered", intent)
		}
	}
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(rite)
	if !p.Available || p.Costs[0] != (game.ActionCost{ResourceID: srd521.FeatureMagicalCunning, Amount: 1}) || !strings.Contains(strings.Join(p.Options, " "), "regain 2 expended level 5") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.MagicalCunningReceipt](t, result)
	if receipt.Regained != 2 || receipt.SlotsBefore != 0 || receipt.SlotsAfter != 2 || receipt.SlotLevel != 5 {
		t.Fatalf("receipt: %+v", receipt)
	}
	if got := f.ledger(); got.PactSlotsSpent != 1 || got.MagicalCunningSpent != 1 {
		t.Fatalf("saved: %+v", got)
	}
	f.replays(request, result)
	if got := f.ledger(); got.PactSlotsSpent != 1 {
		t.Fatalf("a replay restored again: %+v", got)
	}
	// A second rite waits for a Long Rest; a Short Rest restores the slots only.
	f.spend(map[string]any{"pact_slots_spent": 3, "magical_cunning_spent": 1})
	f.refused(rite, "finish a Long Rest")
	f.restOnce(game.ActionIntent{Kind: srd521.ShortRest})
	if got := f.ledger(); got.PactSlotsSpent != 0 || got.MagicalCunningSpent != 1 {
		t.Fatalf("after a Short Rest: %+v", got)
	}
	f.restOnce(game.ActionIntent{Kind: srd521.LongRest})
	if got := f.ledger(); got.MagicalCunningSpent != 0 {
		t.Fatalf("after a Long Rest: %+v", got)
	}
	// An active encounter refuses the 1-minute rite.
	f.spend(map[string]any{"pact_slots_spent": 1})
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(rite, "takes 1 minute")
}
