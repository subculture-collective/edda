//go:build integration

package handlers_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const shadowSource = "srd-5.2.1:monsters/shadow"

// inTx runs one trusted adapter call in a transaction of its own.
func (e *circleEnv) inTx(call func(tx pgx.Tx) error) error {
	ctx := context.Background()
	tx, err := testPool.Begin(ctx)
	e.must(err)
	defer func() { _ = tx.Rollback(ctx) }()
	if err := call(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// curse places one curse from source on actor through the trusted adapter.
func (e *circleEnv) curse(actor uuid.UUID, source string) uuid.UUID {
	e.t.Helper()
	id := uuid.New()
	e.must(e.inTx(func(tx pgx.Tx) error {
		placed, err := engine.PlaceCurse(context.Background(), tx, e.campaign, actor, srd521.Curse{ID: id.String(), Source: source, StartedAt: 0})
		if err == nil && !placed {
			return errors.New("the curse was not placed")
		}
		return err
	}))
	return id
}

// weaken lowers one ability score of actor through the trusted adapter.
func (e *circleEnv) weaken(actor uuid.UUID, ability string, amount int) *srd521.AbilityReductionReceipt {
	e.t.Helper()
	var receipt *srd521.AbilityReductionReceipt
	e.must(e.inTx(func(tx pgx.Tx) (err error) {
		receipt, err = engine.ReduceAbilityScore(context.Background(), tx, e.campaign, actor, nil, srd521.AbilityReduction{ID: uuid.NewString(), Source: shadowSource, Ability: ability, Amount: amount})
		return err
	}))
	return receipt
}

func (e *circleEnv) curses(actor uuid.UUID) []string {
	e.t.Helper()
	stored, err := srd521.DecodeCurses([]byte(e.scalar(`SELECT stats::text FROM player_characters WHERE id=$1`, actor)))
	e.must(err)
	var names []string
	for _, c := range stored {
		names = append(names, c.Name())
	}
	return names
}

func (e *circleEnv) magicItem(owner uuid.UUID, slug string, attuned, cursed bool) uuid.UUID {
	e.t.Helper()
	properties := map[string]any{"srd521_id": slug, "note": "kept"}
	if attuned {
		properties[srd521.ItemAttunedKey] = true
	}
	if cursed {
		properties[srd521.ItemCursedKey] = true
	}
	var id uuid.UUID
	e.must(testPool.QueryRow(context.Background(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,properties,quantity,equipped) VALUES($1,$2,$3,'misc','uncommon',$4,1,true) RETURNING id`, e.campaign, owner, slug, e.encode(properties)).Scan(&id))
	return id
}

// flags reads an item's attuned and cursed flags and its quantity.
func (e *circleEnv) flags(item uuid.UUID) string {
	return e.scalar(`SELECT concat_ws(' ',COALESCE(properties->>'srd521_attuned','false'),COALESCE(properties->>'srd521_cursed','false'),quantity,properties->>'note') FROM items WHERE id=$1`, item)
}

func (e *circleEnv) vitals(id uuid.UUID) string {
	return e.scalar(`SELECT hp||'/'||max_hp FROM player_characters WHERE id=$1`, id)
}

func (e *circleEnv) offered(entry string, slot int) []uuid.UUID {
	e.t.Helper()
	var out []uuid.UUID
	for _, t := range e.prepare(e.spell(entry, slot)).Targets {
		out = append(out, t.ID)
	}
	return out
}

func sameIDs(got []uuid.UUID, want ...uuid.UUID) bool {
	return len(got) == len(want) && !slices.ContainsFunc(want, func(id uuid.UUID) bool { return !slices.Contains(got, id) })
}

// failsWhole confirms request with each write of stages failing in turn, and
// requires that nothing was saved.
func (e *circleEnv) failsWhole(request engine.PreparedAction, stages ...[2]string) {
	e.t.Helper()
	before := campaignSnapshot(e.t, e.campaign)
	for _, stage := range stages {
		restore := rejectWrite(e.t, stage[0], stage[1])
		_, err := e.engine().ConfirmAction(context.Background(), e.campaign, request)
		restore()
		if err == nil || !strings.Contains(err.Error(), "injected stage failure") || campaignSnapshot(e.t, e.campaign) != before {
			e.t.Fatalf("%v: %v", stage, err)
		}
	}
}

// confirmRaced confirms one request twice at once, then replays it.
func (e *circleEnv) confirmRaced(request engine.PreparedAction) srd521.CohortCastReceipt {
	e.t.Helper()
	raced := make([]error, 2)
	var wg sync.WaitGroup
	for i := range raced {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, raced[i] = e.engine().ConfirmAction(context.Background(), e.campaign, request)
		}()
	}
	wg.Wait()
	for _, err := range raced {
		if err != nil && !errors.Is(err, engine.ErrTurnInProgress) {
			e.t.Fatal(err)
		}
	}
	return receiptAs[srd521.CohortCastReceipt](e.t, e.confirmTwice(request))
}

// A curse record comes only from a source whose text places a curse, through
// the trusted adapter, on a living character of the campaign.
func TestIntegrationCurseAdapterSources(t *testing.T) {
	e := newCircleEnv(t, "Curse adapter")
	fist := srd521.Curse{ID: uuid.NewString(), Source: srd521.RottingFistSource}
	place := func(campaign uuid.UUID, c srd521.Curse) (placed bool, err error) {
		err = e.inTx(func(tx pgx.Tx) (err error) {
			placed, err = engine.PlaceCurse(context.Background(), tx, campaign, e.bram, c)
			return err
		})
		return placed, err
	}
	if placed, err := place(e.campaign, fist); err != nil || !placed {
		t.Fatalf("%v %v", placed, err)
	}
	// The same instance, and a second curse from the same effect, change nothing.
	again := fist
	again.ID = uuid.NewString()
	for _, c := range []srd521.Curse{fist, again} {
		if placed, err := place(e.campaign, c); err != nil || placed {
			t.Fatalf("%+v: %v %v", c, placed, err)
		}
	}
	for name, c := range map[string]srd521.Curse{
		"ordinary spell": {ID: uuid.NewString(), Source: srd521.SourceID(srd521.HoldPersonSpell)},
		"narration":      {ID: uuid.NewString(), Source: "the hag curses you"},
		"no UUID":        {ID: "curse", Source: srd521.CursedTouchSource},
	} {
		if placed, err := place(e.campaign, c); err == nil || placed {
			t.Fatalf("%s accepted", name)
		}
	}
	if _, err := place(uuid.New(), srd521.Curse{ID: uuid.NewString(), Source: srd521.CursedTouchSource}); !errors.Is(err, engine.ErrLifeEffectActor) {
		t.Fatalf("foreign campaign: %v", err)
	}
	if got := e.curses(e.bram); !slices.Equal(got, []string{"Rotting Fist"}) {
		t.Fatalf("curses: %v", got)
	}
	e.exec(`UPDATE player_characters SET hp=0,stats=jsonb_set(stats,'{srd521_death_saves}','{"successes":0,"failures":3,"dead":true}') WHERE id=$1`, e.bram)
	if placed, err := place(e.campaign, srd521.Curse{ID: uuid.NewString(), Source: srd521.CursedTouchSource}); err == nil || placed {
		t.Fatal("a dead character was cursed")
	}
}

// #625, #621: Greater Restoration ends exactly the chosen curse, or the chosen
// Attunement to a cursed item, which keeps its curse. Everything else stays.
func TestIntegrationGreaterRestorationCurse(t *testing.T) {
	e := newCircleEnv(t, "Restoration curse")
	e.entitle("greater-restoration")
	dust := e.diamondDust(100)
	e.unavailable("greater-restoration:curse", 5, "No eligible")
	fist := e.curse(e.bram, srd521.RottingFistSource)
	touch := e.curse(e.bram, srd521.CursedTouchSource)
	mine := e.curse(e.mira, srd521.CursedTouchSource)
	gauntlets := e.magicItem(e.bram, "gauntlets-of-ogre-power", true, true)
	cloak := e.magicItem(e.bram, "cloak-of-protection", true, false)
	ring := e.magicItem(e.bram, "ring-of-protection", false, true)
	strength := func() int { return e.sheetOf(e.bram).Abilities["strength"].Score }
	armor := func() int { return e.sheetOf(e.bram).Defenses["armor-class"].Value }
	if strength() != 19 {
		t.Fatalf("Gauntlets: Strength %d", strength())
	}
	worn := armor()

	// One target for each curse and each cursed Attunement; never the item that
	// is not cursed or not attuned, and never the character as a whole.
	before := campaignSnapshot(t, e.campaign)
	p := e.prepare(e.spell("greater-restoration:curse", 5))
	if !p.Available || !sameIDs(e.offered("greater-restoration:curse", 5), fist, touch, mine, gauntlets) || p.MaxTargets > 1 || e.dice.calls != 0 || campaignSnapshot(t, e.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	labels := e.encode(p.Targets)
	for _, want := range []string{"Bram (Rotting Fist curse)", "Bram (Cursed Touch curse)", "Mira (Cursed Touch curse)", "gauntlets-of-ogre-power (carried by Bram) (cursed item; ends the Attunement)"} {
		if !strings.Contains(labels, want) {
			t.Fatalf("missing %q in %s", want, labels)
		}
	}
	e.unavailable("greater-restoration:curse", 4, "level 5")
	e.exec(`UPDATE items SET properties=jsonb_set(properties,'{value_gp}','99') WHERE id=$1`, dust)
	e.unavailable("greater-restoration:curse", 5, "diamond dust")
	e.exec(`UPDATE items SET properties=jsonb_set(properties,'{value_gp}','100') WHERE id=$1`, dust)

	request := e.request(e.spell("greater-restoration:curse", 5), fist)
	for _, claimed := range []uuid.UUID{e.bram, cloak, ring, uuid.New()} {
		bad := request
		bad.ActionID, bad.TargetID = uuid.New(), claimed
		e.refused(bad)
	}
	e.failsWhole(request, [2]string{"items", "UPDATE"}, [2]string{"player_characters", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	stale := request
	stale.ActionID = uuid.New()
	ended := e.confirmRaced(request)
	if len(ended.Results) != 1 || !strings.Contains(ended.Results[0].Outcome, "freed from the Rotting Fist curse") || !slices.Equal(e.curses(e.bram), []string{"Cursed Touch"}) || !slices.Equal(e.curses(e.mira), []string{"Cursed Touch"}) || e.slotsLeft() != "[4, 3, 3, 3, 1, 1, 0, 0, 0]" || e.scalar(`SELECT quantity::text FROM items WHERE id=$1`, dust) != "0" {
		t.Fatalf("one curse: %+v %v slots %s", ended, e.curses(e.bram), e.slotsLeft())
	}
	if e.flags(gauntlets) != "true true 1 kept" {
		t.Fatalf("the item changed: %s", e.flags(gauntlets))
	}
	e.refused(stale)

	// The cursed Attunement ends with exactly that item's benefit. The item, its
	// curse and the other Attunement stay.
	e.exec(`UPDATE items SET quantity=1 WHERE id=$1`, dust)
	e.refill()
	freed := e.cast("greater-restoration:curse", 5, gauntlets)
	if !strings.Contains(freed.Results[0].Outcome, "no longer attuned") || e.flags(gauntlets) != "false true 1 kept" || e.flags(cloak) != "true false 1 kept" || e.flags(ring) != "false true 1 kept" || strength() != 16 || armor() != worn || !slices.Equal(e.curses(e.bram), []string{"Cursed Touch"}) {
		t.Fatalf("Attunement: %+v gauntlets %s Strength %d", freed, e.flags(gauntlets), strength())
	}
}

// #626, #621: Greater Restoration removes every reduction to the one chosen
// ability score and nothing else. The saved build never changes.
func TestIntegrationGreaterRestorationAbilityScore(t *testing.T) {
	e := newCircleEnv(t, "Restoration ability")
	e.entitle("greater-restoration")
	e.diamondDust(100)
	e.unavailable("greater-restoration:ability-score", 5, "No eligible")
	build := e.scalar(`SELECT stats->>'srd521' FROM player_characters WHERE id=$1`, e.bram)
	plain := e.sheetOf(e.bram)
	e.weaken(e.bram, "strength", 2)
	e.weaken(e.bram, "strength", 3)
	e.weaken(e.bram, "wisdom", 2)
	if r := e.weaken(e.bram, "constitution", 4); r.MaxHPAfter != 10 || e.vitals(e.bram) != "10/10" {
		t.Fatalf("Constitution: %+v %s", r, e.vitals(e.bram))
	}
	weak := e.sheetOf(e.bram)
	if weak.Abilities["strength"].Score != 11 || weak.Abilities["wisdom"].Score != 11 || weak.Abilities["constitution"].Score != 10 || weak.Skills["athletics"].Value != plain.Skills["athletics"].Value-3 || weak.MaxHP.Value != 10 {
		t.Fatalf("weakened: %+v", weak.Abilities)
	}
	// The level up waits: the new level's Hit Points read Constitution.
	e.exec(`UPDATE player_characters SET experience=300 WHERE id=$1`, e.bram)
	level := game.ActionIntent{ActorID: e.bram, Kind: srd521.AdvanceLevel, EntryID: "fixed"}
	if p := e.prepare(level); p.Available || !strings.Contains(p.Reason, "Constitution") {
		t.Fatalf("level up: %+v", p)
	}

	p := e.prepare(e.spell("greater-restoration:ability-score", 5))
	labels := e.encode(p.Targets)
	if !p.Available || len(p.Targets) != 3 || !strings.Contains(labels, "Bram (Strength lowered by 5)") || !strings.Contains(labels, "Bram (Wisdom lowered by 2)") || !strings.Contains(labels, "Bram (Constitution lowered by 4)") {
		t.Fatalf("preview: %+v", p)
	}
	named := func(ability string) uuid.UUID {
		t.Helper()
		for _, target := range e.prepare(e.spell("greater-restoration:ability-score", 5)).Targets {
			if strings.Contains(target.Label, ability) {
				return target.ID
			}
		}
		t.Fatalf("%s is not offered", ability)
		return uuid.Nil
	}
	request := e.request(e.spell("greater-restoration:ability-score", 5), named("Strength"))
	bad := request
	bad.ActionID, bad.TargetID = uuid.New(), e.bram
	e.refused(bad)
	e.failsWhole(request, [2]string{"player_characters", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	restored := e.confirmRaced(request)
	after := e.sheetOf(e.bram)
	if !strings.Contains(restored.Results[0].Outcome, "regains 5 Strength") || after.Abilities["strength"].Score != 16 || after.Skills["athletics"].Value != plain.Skills["athletics"].Value || after.Abilities["wisdom"].Score != 11 || after.Abilities["constitution"].Score != 10 || e.vitals(e.bram) != "10/10" {
		t.Fatalf("Strength: %+v %+v", restored, after.Abilities)
	}
	e.exec(`UPDATE items SET quantity=1 WHERE campaign_id=$1`, e.campaign)
	e.refill()
	// Constitution returns what it took from the maximum and heals nothing.
	e.cast("greater-restoration:ability-score", 5, named("Constitution"))
	if e.vitals(e.bram) != "10/12" || e.sheetOf(e.bram).Abilities["constitution"].Score != 14 || e.sheetOf(e.bram).Abilities["wisdom"].Score != 11 {
		t.Fatalf("Constitution: %s", e.vitals(e.bram))
	}
	if got := e.scalar(`SELECT stats->>'srd521' FROM player_characters WHERE id=$1`, e.bram); got != build {
		t.Fatalf("the build changed:\n%s\n%s", build, got)
	}
	if p := e.prepare(level); !p.Available {
		t.Fatalf("level up after Constitution: %+v", p)
	}
}

// #621: in an encounter Greater Restoration takes the caster's Action on the
// caster itself, and the actor's own copy of the maximum follows.
func TestIntegrationGreaterRestorationInAnEncounter(t *testing.T) {
	e := newCircleEnv(t, "Restoration encounter")
	e.entitle("greater-restoration")
	e.diamondDust(100)
	e.curse(e.bram, srd521.RottingFistSource)
	mine := e.curse(e.mira, srd521.RottingFistSource)
	var drain *srd521.HPMaxReductionReceipt
	id := uuid.New()
	e.must(e.inTx(func(tx pgx.Tx) (err error) {
		drain, err = engine.ReduceHitPointMaximum(context.Background(), tx, e.campaign, e.mira, nil, srd521.HPMaxReduction{ID: id.String(), Source: srd521.RottingFistSource, Amount: 10})
		return err
	}))
	if drain.MaxHPAfter != 70 {
		t.Fatalf("drain: %+v", drain)
	}
	startWaveEncounter(t, e, false)
	if got := e.offered("greater-restoration:curse", 5); !sameIDs(got, mine) {
		t.Fatalf("offered: %v", got)
	}
	e.cast("greater-restoration:hit-point-maximum", 5, id)
	if e.actorOf(e.mira).MaxHP != 80 || e.actorOf(e.mira).HP != 70 || e.vitals(e.mira) != "70/80" || e.encounter().Budget.Action {
		t.Fatalf("maximum: %+v %s", e.actorOf(e.mira), e.vitals(e.mira))
	}
	e.exec(`UPDATE items SET quantity=1 WHERE campaign_id=$1 AND properties->>'srd521_id'='diamond-dust'`, e.campaign)
	e.unavailable("greater-restoration:curse", 5, "one spell slot")
	e.endTurnWith(3)
	e.cast("greater-restoration:curse", 5, mine)
	if len(e.curses(e.mira)) != 0 || !slices.Equal(e.curses(e.bram), []string{"Rotting Fist"}) {
		t.Fatalf("curses: %v %v", e.curses(e.mira), e.curses(e.bram))
	}
}

// #937: Remove Curse ends every recorded curse on the creature touched, once.
// An ordinary spell or condition is not a curse, and a creature's own curses
// are never disclosed by the offer.
func TestIntegrationRemoveCurse(t *testing.T) {
	e := newCircleEnv(t, "Remove Curse")
	e.entitle("remove-curse", "geas", "hex")
	e.unavailable("remove-curse", 3, "No eligible")
	e.curse(e.bram, srd521.RottingFistSource)
	e.curse(e.bram, srd521.CursedTouchSource)
	poisoned := srd521.Conditions{Instances: []srd521.ConditionInstance{{ID: "p", Condition: srd521.ConditionPoisoned, Source: "srd-5.2.1:spells/fixture-poison"}}}
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(poisoned))
	e.weaken(e.bram, "strength", 2)
	e.unavailable("remove-curse", 2, "level 3")

	// Out of reach there is nothing to touch.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(e.targetRuling(6, "none", true)))
	e.unavailable("remove-curse", 3, "No eligible")
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(e.targetRuling(5, "none", true)))

	before := campaignSnapshot(t, e.campaign)
	if p := e.prepare(e.spell("remove-curse", 3)); !p.Available || !sameIDs(e.offered("remove-curse", 3), e.bram) || e.dice.calls != 0 || campaignSnapshot(t, e.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := e.request(e.spell("remove-curse", 3), e.bram)
	bad := request
	bad.ActionID, bad.TargetID = uuid.New(), e.mira
	e.refused(bad)
	e.failsWhole(request, [2]string{"player_characters", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	cast := e.confirmRaced(request)
	if !strings.Contains(cast.Results[0].Outcome, "every curse on it: Rotting Fist, Cursed Touch") || len(e.curses(e.bram)) != 0 || e.slotsLeft() != "[4, 3, 2, 3, 2, 1, 0, 0, 0]" {
		t.Fatalf("both curses: %+v %v %s", cast, e.curses(e.bram), e.slotsLeft())
	}
	// The poison and the weakness are no curse.
	left, err := srd521.DecodeConditions([]byte(e.scalar(`SELECT stats::text FROM player_characters WHERE id=$1`, e.bram)))
	e.must(err)
	if !left.Has(srd521.ConditionPoisoned) || e.sheetOf(e.bram).Abilities["strength"].Score != 14 {
		t.Fatalf("ordinary effects ended: %+v", left)
	}

	// A creature is offered the same way with or without a curse.
	e.refill()
	warden, plain, far := e.creature("Warden", 40, 5, "none"), e.creature("Guard", 40, 5, "none"), e.creature("Sentry", 40, 6, "none")
	e.geasRuling(warden, "Guard the bridge", true, false)
	e.cast("geas", 5, warden)
	e.cast("hex:strength", 1, warden)
	if e.geas(warden) == "" || e.concentrating() != "hex" {
		t.Fatalf("setup: %q %q", e.geas(warden), e.concentrating())
	}
	preview := e.prepare(e.spell("remove-curse", 3))
	if !sameIDs(e.offered("remove-curse", 3), warden, plain) || slices.Contains(e.offered("remove-curse", 3), far) || strings.Contains(e.encode(preview.Targets), "Geas") || strings.Contains(e.encode(preview.Targets), "Hex") {
		t.Fatalf("creatures: %+v", preview.Targets)
	}
	if none := e.cast("remove-curse", 3, plain); !strings.Contains(none.Results[0].Outcome, "no curse affects it") || e.geas(warden) == "" || e.concentrating() != "hex" {
		t.Fatalf("uncursed: %+v", none)
	}
	request = e.request(e.spell("remove-curse", 3), warden)
	e.failsWhole(request, [2]string{"npcs", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	freed := e.confirmRaced(request)
	if !strings.Contains(freed.Results[0].Outcome, "every curse on it: Geas, Hex") || e.geas(warden) != "" || e.concentrating() != "" || freed.After != nil {
		t.Fatalf("creature: %+v %q %q", freed, e.geas(warden), e.concentrating())
	}
	// A curse that ends between the preview and the confirmation is stale.
	e.refill()
	e.cast("hex:strength", 1, warden)
	request = e.request(e.spell("remove-curse", 3), plain)
	e.exec(`UPDATE player_characters SET stats=stats#-'{srd521,casting,concentration}' WHERE id=$1`, e.mira)
	e.refused(request)
}

// #937: in an encounter Remove Curse takes the Action, reaches a creature
// within 5 feet, and ends Bestow Curse with the Concentration that held it.
// Another spell on the same creature stays.
func TestIntegrationRemoveCurseEndsBestowCurse(t *testing.T) {
	e := newCircleEnv(t, "Remove Bestow Curse")
	e.entitle("remove-curse", srd521.BestowCurseSpell)
	rival := startWaveEncounter(t, e, false)
	e.cast("bestow-curse:attack", 3, rival)
	e.unavailable("remove-curse", 3, "one spell slot")
	e.endTurnWith(3)
	if e.encounter().Cursed(rival) == "" || e.concentrating() != srd521.BestowCurseSpell {
		t.Fatal("setup: not cursed")
	}
	freed := e.cast("remove-curse", 3, rival)
	if !strings.Contains(freed.Results[0].Outcome, "every curse on it: Bestow Curse") || e.encounter().Cursed(rival) != "" || e.concentrating() != "" || freed.After != nil || e.encounter().Budget.Action {
		t.Fatalf("freed: %+v %q", freed, e.encounter().Cursed(rival))
	}
}

// #938: touching a cursed magic item ends its owner's Attunement. The item
// keeps its curse, and no other item or owner is touched.
func TestIntegrationRemoveCurseCursedItem(t *testing.T) {
	e := newCircleEnv(t, "Remove Curse item")
	e.entitle("remove-curse")
	gauntlets := e.magicItem(e.bram, "gauntlets-of-ogre-power", true, true)
	mine := e.magicItem(e.mira, "cloak-of-protection", true, true)
	ring := e.magicItem(e.bram, "ring-of-protection", true, false)
	unknown := e.magicItem(e.bram, "cloak-of-protection", false, true)
	if got := e.offered("remove-curse", 3); !sameIDs(got, gauntlets, mine) {
		t.Fatalf("offered: %v", got)
	}
	request := e.request(e.spell("remove-curse", 3), gauntlets)
	for _, claimed := range []uuid.UUID{ring, unknown, e.bram} {
		bad := request
		bad.ActionID, bad.TargetID = uuid.New(), claimed
		e.refused(bad)
	}
	e.failsWhole(request, [2]string{"items", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	cast := e.confirmRaced(request)
	if !strings.Contains(cast.Results[0].Outcome, "the item keeps its curse") || e.flags(gauntlets) != "false true 1 kept" || e.flags(mine) != "true true 1 kept" || e.flags(ring) != "true false 1 kept" || e.sheetOf(e.bram).Abilities["strength"].Score != 16 {
		t.Fatalf("item: %+v %s %s %s", cast, e.flags(gauntlets), e.flags(mine), e.flags(ring))
	}
	if got := e.offered("remove-curse", 3); !sameIDs(got, mine) {
		t.Fatalf("offered again: %v", got)
	}
}
