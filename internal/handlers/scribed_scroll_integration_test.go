//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// levelFiveScribe is what a level 5 Cleric with Wisdom 16 saves on a scroll.
func levelFiveScribe(spell string) string {
	return fmt.Sprintf(`{"spell":%q,"class":"cleric","character_level":5,"save_dc":14,"attack_bonus":6}`, spell)
}

// scroll gives owner a Spell Scroll: a scribed one with the scribe's saved
// values, a found one without.
func (e *circleEnv) scroll(owner uuid.UUID, spell string, level int, scribe string) uuid.UUID {
	e.t.Helper()
	properties := fmt.Sprintf(`{"srd521_id":"spell-scroll","srd521_scroll":{"spell":%q,"level":%d}}`, spell, level)
	if scribe != "" {
		properties = strings.TrimSuffix(properties, "}") + `,"srd521_scroll_scribe":` + scribe + "}"
	}
	var id uuid.UUID
	e.must(testPool.QueryRow(context.Background(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties)VALUES($1,$2,'Spell Scroll','consumable','common',false,$3::jsonb)RETURNING id`, e.campaign, owner, properties).Scan(&id))
	return id
}

func (e *circleEnv) read(scroll uuid.UUID) game.ActionIntent {
	return game.ActionIntent{ActorID: e.mira, Kind: srd521.ItemUse, EntryID: scroll.String()}
}

func (e *circleEnv) unreadable(intent game.ActionIntent, reason string) *game.ActionPreview {
	e.t.Helper()
	p := e.prepare(intent)
	if p.Available || !strings.Contains(p.Reason, reason) {
		e.t.Fatalf("%s: want unavailable %q, got %+v", intent.EntryID, reason, p)
	}
	return p
}

func (e *circleEnv) quantityOf(item uuid.UUID) string {
	return e.scalar(`SELECT quantity::text FROM items WHERE id=$1`, item)
}

// #2118: a scribed Sacred Flame scroll works with its scribe's save DC and
// level, a found one with the printed DC and the reader's level, and neither
// with the reader's own save DC.
func TestIntegrationScribedSacredFlameScroll(t *testing.T) {
	// The reader is level 1 with Wisdom 14: its own save DC is 12.
	e := newClericEnv(t, "Scribed scroll", clericOptions{level: 1, wisdom: 14}, "cure-wounds")
	ghoul := e.creature("Ghoul", 100, 60, "three-quarters")
	far := e.creature("Far ghoul", 100, 65, "none")
	scribed := e.scroll(e.mira, srd521.SacredFlameSpell, 0, levelFiveScribe(srd521.SacredFlameSpell))

	before := campaignSnapshot(t, e.campaign)
	p := e.prepare(e.read(scribed))
	options := strings.Join(p.Options, " ")
	if !p.Available || p.MaxTargets > 1 || len(p.Targets) != 1 || p.Targets[0].ID != ghoul || e.dice.calls != 0 || campaignSnapshot(t, e.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	for _, want := range []string{"save DC 14, attack bonus +6, saved from its level 5 scribe", "caster level 5", "against DC 14", "2d8 Radiant"} {
		if !strings.Contains(options, want) {
			t.Fatalf("preview lacks %q: %s", want, options)
		}
	}
	if !slices.Contains(p.SourceIDs, srd521.ScrollScribingSourceID) {
		t.Fatalf("sources: %v", p.SourceIDs)
	}
	ctx := engine.WithActor(context.Background(), e.mira)
	tui, err := e.engine().PreviewSpellCohort(ctx, e.campaign, "scroll:"+scribed.String(), 0)
	e.must(err)
	// The terminal casts the scroll's spell, because the reader is a caster.
	if cast := (game.ActionIntent{ActorID: e.mira, Kind: srd521.SpellCast, EntryID: srd521.SacredFlameSpell, ItemID: scribed}); !tui.Available || tui.Intent != cast || !strings.Contains(strings.Join(tui.Options, " "), "save DC 14, attack bonus +6, saved from its level 5 scribe") {
		t.Fatalf("terminal preview: %+v", tui)
	}
	for _, entry := range []string{"scroll:", "scroll:x", "scroll:" + scribed.String() + ":fast-hands"} {
		if p, err := e.engine().PreviewSpellCohort(ctx, e.campaign, entry, 0); err == nil && p.Available {
			t.Fatalf("%q was previewed", entry)
		}
	}
	if _, err := e.engine().PreviewSpellCohort(ctx, e.campaign, "scroll:"+scribed.String(), 1); err == nil {
		t.Fatal("a scroll took a slot")
	}

	request := e.request(e.read(scribed), ghoul)
	refused := func(r engine.PreparedAction, want error) {
		t.Helper()
		before, calls := campaignSnapshot(t, e.campaign), e.dice.calls
		if _, err := e.engine().ConfirmAction(context.Background(), e.campaign, r); !errors.Is(err, want) || campaignSnapshot(t, e.campaign) != before || e.dice.calls != calls {
			t.Fatalf("want %v, got %v", want, err)
		}
	}
	for _, target := range []uuid.UUID{uuid.Nil, far, e.mira, scribed} {
		bad := request
		bad.TargetID = target
		refused(bad, engine.ErrActionRefresh)
	}
	// Other saved values, even plausible ones, need a new preview.
	set := func(values string) {
		e.exec(`UPDATE items SET properties=jsonb_set(properties,'{srd521_scroll_scribe}',$2::jsonb) WHERE id=$1`, scribed, values)
	}
	set(`{"spell":"sacred-flame","class":"cleric","character_level":17,"save_dc":19,"attack_bonus":11}`)
	refused(request, engine.ErrActionRefresh)
	// Values that fit no scribe make the scroll unreadable, never a found one.
	set(`{"spell":"sacred-flame","class":"cleric","character_level":5,"save_dc":30,"attack_bonus":6}`)
	refused(request, engine.ErrActionRefresh)
	e.unreadable(e.read(scribed), "spell and level are not known")
	set(levelFiveScribe(srd521.SacredFlameSpell))

	for _, stage := range [][2]string{{"items", "UPDATE"}, {"npcs", "UPDATE"}, {"turn_attempts", "INSERT"}, {"session_logs", "INSERT"}, {"campaigns", "UPDATE"}} {
		before := campaignSnapshot(t, e.campaign)
		e.dice.queue = []int{12, 3, 4}
		drop := rejectWrite(t, stage[0], stage[1])
		_, err := e.engine().ConfirmAction(context.Background(), e.campaign, request)
		drop()
		if err == nil || !strings.Contains(err.Error(), "injected stage failure") || campaignSnapshot(t, e.campaign) != before {
			t.Fatalf("%v: %v", stage, err)
		}
	}
	// 12 + 1 meets the found scroll's DC 13 and the reader's 12, but not 14.
	e.dice.queue = []int{12, 3, 4}
	calls := e.dice.calls
	results, errs := make([]*engine.TurnResult, 2), make([]error, 2)
	var wg sync.WaitGroup
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = e.engine().ConfirmAction(context.Background(), e.campaign, request)
		}()
	}
	wg.Wait()
	if errs[0] != nil && errs[1] != nil {
		t.Fatalf("race: %v", errs)
	}
	if e.dice.calls != calls+3 || e.hp(ghoul) != "93" || e.quantityOf(scribed) != "0" {
		t.Fatalf("%d dice, %s HP, %s scrolls", e.dice.calls-calls, e.hp(ghoul), e.quantityOf(scribed))
	}
	done := campaignSnapshot(t, e.campaign)
	r := receiptAs[srd521.ItemReceipt](t, e.confirm(request))
	if campaignSnapshot(t, e.campaign) != done || e.dice.calls != calls+3 {
		t.Fatal("the replay wrote or rolled")
	}
	if r.Scroll == nil || !r.Scroll.Cast || !r.Scroll.Consumed || !r.Scroll.Scribed || r.Scroll.SaveDC != 14 || r.Scroll.AttackBonus != 6 || r.Scroll.Check != nil || r.Scroll.SlotSpent != 0 ||
		r.Flame == nil || r.Flame.Saved || r.Flame.CasterLevel != 5 || !slices.Equal(r.Flame.Dice, []int{3, 4}) || r.Flame.Damage != 7 || r.Flame.TargetID != ghoul.String() {
		t.Fatalf("receipt: %+v %+v", r.Scroll, r.Flame)
	}
	conflicting := request
	conflicting.Intent.EntryID += ":ritual"
	refused(conflicting, engine.ErrActionIDConflict)
	e.unreadable(e.read(scribed), "not one of your items")

	// A found scroll: DC 13 and one die at the reader's level.
	found := e.scroll(e.mira, srd521.SacredFlameSpell, 0, "")
	p = e.prepare(e.read(found))
	if options := strings.Join(p.Options, " "); !p.Available || strings.Contains(options, "scribe") || !strings.Contains(options, "against DC 13") || !strings.Contains(options, "1d8 Radiant") || slices.Contains(p.SourceIDs, srd521.ScrollScribingSourceID) {
		t.Fatalf("found preview: %+v", p)
	}
	e.dice.queue = []int{11, 5}
	r = receiptAs[srd521.ItemReceipt](t, e.confirm(e.request(e.read(found), ghoul)))
	if r.Scroll.Scribed || r.Scroll.SaveDC != 13 || r.Scroll.AttackBonus != 5 || r.Flame.CasterLevel != 1 || !slices.Equal(r.Flame.Dice, []int{5}) || e.hp(ghoul) != "88" {
		t.Fatalf("found receipt: %+v %+v", r.Scroll, r.Flame)
	}
	// The same 12 saves against DC 13: the scroll is used up for no damage.
	found = e.scroll(e.mira, srd521.SacredFlameSpell, 0, "")
	e.dice.queue = []int{12}
	r = receiptAs[srd521.ItemReceipt](t, e.confirm(e.request(e.read(found), ghoul)))
	if !r.Flame.Saved || len(r.Flame.Dice) != 0 || e.hp(ghoul) != "88" || e.quantityOf(found) != "0" {
		t.Fatalf("saved receipt: %+v", r.Flame)
	}

	// Another character's scroll, and a reader whose class lacks the spell.
	foreign := e.scroll(e.bram, srd521.SacredFlameSpell, 0, levelFiveScribe(srd521.SacredFlameSpell))
	e.unreadable(e.read(foreign), "not one of your items")
	fighter := e.read(foreign)
	fighter.ActorID = e.bram
	e.unreadable(fighter, "class's spell list")

	// Sanctuary has no effect owner: its scroll shows the saved values and stays.
	sanctuary := e.scroll(e.mira, srd521.SanctuarySpell, 1, levelFiveScribe(srd521.SanctuarySpell))
	held := campaignSnapshot(t, e.campaign)
	p = e.unreadable(e.read(sanctuary), "does not play")
	if !strings.Contains(strings.Join(p.Options, " "), "Spell Scroll of Sanctuary (level 1): save DC 14, attack bonus +6, saved from its level 5 scribe.") {
		t.Fatalf("Sanctuary: %+v", p)
	}
	forged := engine.PreparedAction{ActionID: uuid.New(), Intent: p.Intent, ExpectedRevision: "flame-scroll-v1:x", TargetID: ghoul}
	refused(forged, engine.ErrActionRefresh)
	if campaignSnapshot(t, e.campaign) != held || e.quantityOf(sanctuary) != "1" {
		t.Fatal("a refused reading changed the scroll")
	}
}

// #2118: in an encounter the scroll takes the Magic action, reaches only seen
// foes in range and changes the foe's Hit Points in the fight.
func TestIntegrationScribedScrollInAnEncounter(t *testing.T) {
	e := newClericEnv(t, "Scribed scroll fight", clericOptions{level: 1, wisdom: 14}, "cure-wounds")
	scribed := e.scroll(e.mira, srd521.SacredFlameSpell, 0, levelFiveScribe(srd521.SacredFlameSpell))
	spare := e.scroll(e.mira, srd521.SacredFlameSpell, 0, levelFiveScribe(srd521.SacredFlameSpell))
	bystander := e.creature("Bystander", 50, 10, "none")
	rival := startWaveEncounter(t, e, false)
	p := e.prepare(e.read(scribed))
	if !p.Available || slices.ContainsFunc(p.Targets, func(a game.ActionTarget) bool { return a.ID == bystander }) || len(p.Targets) != 1 || p.Targets[0].ID != rival {
		t.Fatalf("preview: %+v", p)
	}
	hp := e.encounter().FocusFoe().HP
	e.dice.queue = []int{12, 8, 8}
	result := e.confirm(e.request(e.read(scribed), rival))
	r := receiptAs[srd521.ItemReceipt](t, result)
	enc := e.encounter()
	if r.Flame == nil || r.Flame.Damage != 16 || enc.FocusFoe().HP != hp-16 || e.hp(rival) != fmt.Sprint(hp-16) || enc.Budget.Action || !enc.Budget.BonusAction {
		t.Fatalf("receipt: %+v budget %+v", r.Flame, enc.Budget)
	}
	e.unreadable(e.read(spare), "ction")
	// A blinded reader sees no creature to choose.
	e.endTurnWith(1)
	blind := func(instances ...srd521.ConditionInstance) {
		e.mutateEncounter(func(enc *combat.Encounter) {
			for i := range enc.Actors {
				if enc.Actors[i].ID == e.mira {
					enc.Actors[i].Instances = instances
				}
			}
		})
	}
	blind(srd521.ConditionInstance{ID: "sand", Condition: srd521.ConditionBlinded, Source: "srd-5.2.1:content/spells/color-spray"})
	e.unreadable(e.read(spare), "creature you can see within 60 feet")
	blind()
	// Killing the foe through the scroll ends the fight like any other damage.
	e.exec(`UPDATE npcs SET hp=1 WHERE id=$1`, rival)
	e.mutateEncounter(func(enc *combat.Encounter) { enc.SetHP(rival, 1) })
	e.dice.queue = []int{1, 8, 8}
	e.confirm(e.request(e.read(spare), rival))
	if e.hp(rival) != "0" || e.quantityOf(spare) != "0" {
		t.Fatalf("%s HP, %s scrolls", e.hp(rival), e.quantityOf(spare))
	}
	if enc := e.encounter(); enc != nil && enc.Status == "active" {
		t.Fatalf("the fight goes on: %+v", enc.Status)
	}
}

// #2118: over HTTP the client names only the scroll and the target. It can't
// supply values, and the public history keeps the scroll's record private.
func TestIntegrationScribedScrollHTTP(t *testing.T) {
	e := newClericEnv(t, "Scribed scroll HTTP", clericOptions{level: 1, wisdom: 14}, "cure-wounds")
	ghoul := e.creature("Ghoul", 100, 30, "none")
	scribed := e.scroll(e.mira, srd521.SacredFlameSpell, 0, levelFiveScribe(srd521.SacredFlameSpell))
	// This table's dice are zero-based: 11 is a 12.
	c := &classTable{t: t, campaign: e.campaign, actor: e.mira, location: e.location, queries: statedb.New(testPool), dice: &lifecycleIntegrationDice{values: []int{11, 2, 3}}}
	call := campaignActionHTTP(t, c)
	path := "/character/action-preview?actor_id=" + e.mira.String() + "&kind=item-use&entry_id=" + scribed.String()
	var p game.ActionPreview
	e.must(json.Unmarshal([]byte(call("GET", path, "", 200)), &p))
	if !p.Available {
		t.Fatalf("preview: %+v", p)
	}
	body := e.encode(engine.PreparedAction{ActionID: uuid.New(), Intent: p.Intent, ExpectedRevision: p.ExpectedRevision, TargetID: ghoul})
	before := campaignSnapshot(t, e.campaign)
	call("POST", "/action/confirm", strings.TrimSuffix(body, "}")+`,"srd521_scroll_scribe":{"save_dc":30}}`, 400)
	call("POST", "/action/confirm", strings.Replace(body, `"entry_id":`, `"save_dc":30,"entry_id":`, 1), 400)
	if campaignSnapshot(t, e.campaign) != before {
		t.Fatal("a client's values wrote")
	}
	first := call("POST", "/action/confirm", body, 200)
	if !jsonEqual(t, []byte(first), []byte(call("POST", "/action/confirm", body, 200))) || e.hp(ghoul) != "93" || !strings.Contains(first, "reads the Spell Scroll and casts Sacred Flame (save DC 14)") {
		t.Fatalf("confirm: %s HP, %s", e.hp(ghoul), first)
	}
	for _, public := range []string{first, call("GET", "/history", "", 200)} {
		for _, private := range []string{"srd521_scroll_scribe", "srd521_spell_target", "dexterity_save_modifier", "max_hp", "hp_before", `"hp":`} {
			if strings.Contains(public, private) {
				t.Fatalf("disclosed %s: %s", private, public)
			}
		}
	}
}
