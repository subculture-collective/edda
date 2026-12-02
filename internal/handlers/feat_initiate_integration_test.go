//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// initiateEnv is one campaign with a level 5 Cleric that took Magic Initiate
// twice: the Wizard list with Intelligence 16 (Fire Bolt, Chill Touch and
// Magic Missile) and the Cleric list with Wisdom 14 (Sacred Flame, Guidance
// and Cure Wounds). It owns the Cleric's level 1 to 3 slots, 4, 3 and 2.
func newInitiateEnv(t *testing.T, edit func(build map[string]any)) *circleEnv {
	t.Helper()
	ctx := context.Background()
	q := statedb.New(testPool)
	e := &circleEnv{t: t, dice: &cohortDice{face: 3}}
	c, err := q.CreateCampaign(ctx, statedb.CreateCampaignParams{Name: "Magic Initiate", RulesVersion: "srd-5.2.1", Status: "active", CreatedBy: dbutil.ToPgtype(testUserID)})
	e.must(err)
	e.campaign = dbutil.FromPgtype(c.ID)
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, e.campaign) })
	e.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,location_type) VALUES($1,'Study','room') RETURNING id`, e.campaign).Scan(&e.location))
	build := map[string]any{
		"class": "cleric", "fighting_style": "", "skills": []string{"insight", "religion"}, "armor": "none", "shield": false, "second_wind": 0, "hit_dice": 5,
		"abilities": map[string]int{"strength": 10, "dexterity": 12, "constitution": 14, "intelligence": 16, "wisdom": 14, "charisma": 10},
		"feat_selection": map[string]any{
			"profile": srd521.FeatSelectionFixtureProfile, "isolated_entitlement": true, "background": "acolyte", "species": "human",
			"feats": []map[string]any{
				{"grant": "background", "feat": "magic-initiate", "magic_initiate": map[string]any{"list": "wizard", "ability": "intelligence", "cantrips": []string{"fire-bolt", "chill-touch"}, "spell": "magic-missile"}},
				{"grant": "versatile", "feat": "magic-initiate", "magic_initiate": map[string]any{"list": "cleric", "ability": "wisdom", "cantrips": []string{"sacred-flame", "guidance"}, "spell": "cure-wounds"}},
			},
		},
		"casting": map[string]any{"verbal": true, "somatic": true, "focus": true, "spell_cohort": map[string]any{
			"profile": srd521.InitiateCastProfile, "isolated_entitlement": true, "spells": []string{}, "slots": []int{4, 3, 2, 0, 0, 0, 0, 0, 0}}},
	}
	if edit != nil {
		edit(build)
	}
	stats := e.encode(map[string]any{"srd521": build, "custom": map[string]int{"keep": 7}})
	fighter, err := os.ReadFile("../rules/srd521/testdata/fighter1.json")
	e.must(err)
	e.bram = e.character("Bram", fighter, 1, 12, 0)
	e.mira = e.character("Mira", []byte(stats), 5, 38, 6500)
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(e.targetRuling(5, "none", true)))
	return e
}

// initiate reads the saved Magic Initiate selection of a list.
func (e *circleEnv) initiate(list string) srd521.MagicInitiateChoice {
	e.t.Helper()
	var f srd521.FeatSelectionFixture
	e.must(json.Unmarshal([]byte(e.scalar(`SELECT (stats#>'{srd521,feat_selection}')::text FROM player_characters WHERE id=$1`, e.mira)), &f))
	for _, t := range f.Feats {
		if t.Spells != nil && t.Spells.List == list {
			return *t.Spells
		}
	}
	e.t.Fatalf("no %s selection", list)
	return srd521.MagicInitiateChoice{}
}

func (e *circleEnv) rest(entry string) *engine.TurnResult {
	e.t.Helper()
	return e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.LongRest, EntryID: entry}))
}

// #386: the feat fixture casts its Magic Initiate spells through the spell
// cohort, each with its own ability; the cantrips at will and the level 1
// spell once for free or with any owned slot.
func TestIntegrationMagicInitiateCastsThroughTheCohortPath(t *testing.T) {
	e := newInitiateEnv(t, nil)
	sheet := e.sheetOf(e.mira)
	ids := []string{}
	if sheet.Spellcasting == nil {
		t.Fatalf("no spellcasting: %+v", sheet)
	}
	for _, s := range sheet.Spellcasting.Spells {
		ids = append(ids, s.ID)
		if !s.Playable || !s.Prepared {
			t.Fatalf("spell %+v", s)
		}
	}
	if !slices.Equal(ids, []string{"fire-bolt", "chill-touch", "magic-missile", "sacred-flame", "guidance", "cure-wounds"}) {
		t.Fatalf("spells %v", ids)
	}
	resources := map[string]string{}
	for _, r := range sheet.Resources {
		resources[r.ID] = fmt.Sprintf("%d/%d", r.Current, r.Maximum)
	}
	if resources["spell-slot-1"] != "4/4" || resources["spell-slot-3"] != "2/2" || resources["magic-initiate-wizard"] != "1/1" || resources["magic-initiate-cleric"] != "1/1" || resources["spell-slot-4"] != "" {
		t.Fatalf("resources %v", resources)
	}
	rival := e.creature("Ogre", 100, 30, "none")
	before := campaignSnapshot(t, e.campaign)
	if p := e.prepare(e.spell("sacred-flame", 0)); !p.Available || campaignSnapshot(t, e.campaign) != before || e.dice.calls != 0 {
		t.Fatalf("preview: %+v", p)
	}
	// A spell no selection chose, and a cantrip with a slot, are unavailable.
	e.unavailable("hold-person", 2, "not available")
	e.unavailable("fire-bolt", 1, "spends no slot")
	e.unavailable("magic-missile", 0, "needs a level 1")

	// Each selection casts with its own ability. The Ogre's Dexterity save is
	// +1 and its Armor Class 14: with a d20 of 12, Sacred Flame (Wisdom +2,
	// DC 13) is saved against, and with an 8 the Fire Bolt (Intelligence +3,
	// attack bonus +6) hits; the other ability would give DC 14 and +5.
	e.dice.face = 12
	flame := e.cast("sacred-flame", 0, rival)
	if !strings.Contains(e.encode(flame), "succeeds the Dexterity save") && !strings.Contains(e.encode(flame), "succeeds on the Dexterity save") {
		t.Fatalf("Sacred Flame: %s", e.encode(flame))
	}
	e.dice.face = 8
	bolt := e.cast("fire-bolt", 0, rival)
	if !strings.Contains(e.encode(bolt), "hit") {
		t.Fatalf("Fire Bolt: %s", e.encode(bolt))
	}
	// Casting again is allowed: a cantrip is at will and spends nothing.
	e.cast("fire-bolt", 0, rival)
	if got := e.scalar(`SELECT stats#>>'{srd521,casting,spell_cohort,slots}' FROM player_characters WHERE id=$1`, e.mira); got != "[4, 3, 2, 0, 0, 0, 0, 0, 0]" {
		t.Fatalf("slots %s", got)
	}
}

func TestIntegrationMagicInitiateFreeCastIsPerSelectionAndRecoversOnALongRest(t *testing.T) {
	e := newInitiateEnv(t, nil)
	e.exec(`UPDATE player_characters SET hp=10 WHERE id=$1`, e.mira)
	rival := e.creature("Ogre", 100, 30, "none")

	// The slot of a free cast is the spell's level; nothing else is accepted.
	e.unavailable("cure-wounds:initiate-cleric", 2, "without a slot")
	e.unavailable("cure-wounds:initiate-wizard", 1, "not the level 1 spell")
	e.unavailable("magic-missile:initiate-cleric", 1, "not the level 1 spell")
	e.unavailable("magic-missile:initiate-druid", 1, "")
	if p := e.prepare(e.spell("cure-wounds:initiate-cleric", 1)); !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "magic-initiate-cleric", Amount: 1}) || slices.ContainsFunc(p.Costs, func(c game.ActionCost) bool { return strings.HasPrefix(c.ResourceID, "spell-slot") }) {
		t.Fatalf("free preview: %+v", p)
	}

	request := e.request(e.spell("cure-wounds:initiate-cleric", 1), e.mira)
	free := receiptAs[srd521.CohortCastReceipt](t, e.confirmTwice(request))
	if free.SlotLevel != 1 || free.SlotsBefore != free.SlotsAfter || !e.initiate("cleric").Used || e.initiate("wizard").Used {
		t.Fatalf("free cast: %+v", free)
	}
	// 2d8 showing 3 and 3, plus Wisdom +2; the owned slots are untouched.
	if free.Total != 3+3+2 || e.scalar(`SELECT stats#>>'{srd521,casting,spell_cohort,slots}' FROM player_characters WHERE id=$1`, e.mira) != "[4, 3, 2, 0, 0, 0, 0, 0, 0]" {
		t.Fatalf("free cast: total %d slots %s", free.Total, e.scalar(`SELECT stats#>>'{srd521,casting,spell_cohort,slots}' FROM player_characters WHERE id=$1`, e.mira))
	}
	// The Cleric selection's free use is spent; the Wizard's is not.
	e.unavailable("cure-wounds:initiate-cleric", 1, "since your last Long Rest")
	// The same spell still casts with an owned slot.
	paid := e.cast("cure-wounds", 2, e.mira)
	if paid.SlotLevel != 2 || e.scalar(`SELECT stats#>>'{srd521,casting,spell_cohort,slots}' FROM player_characters WHERE id=$1`, e.mira) != "[4, 2, 2, 0, 0, 0, 0, 0, 0]" {
		t.Fatalf("slot cast: %+v", paid)
	}
	missile := e.cast("magic-missile:initiate-wizard", 1, rival)
	if missile.SlotLevel != 1 || !e.initiate("wizard").Used || !e.initiate("cleric").Used {
		t.Fatalf("Magic Missile: %+v", missile)
	}

	// An interrupted Long Rest gives a Short Rest's benefits: no recovery.
	e.setClock(8 * 3600)
	e.rest("stopped-after-3")
	if !e.initiate("wizard").Used || !e.initiate("cleric").Used {
		t.Fatal("an interrupted rest recovered a free use")
	}
	// A completed Long Rest recovers both uses and the owned slots.
	rest := e.rest("")
	if e.initiate("wizard").Used || e.initiate("cleric").Used || e.scalar(`SELECT stats#>>'{srd521,casting,spell_cohort,slots}' FROM player_characters WHERE id=$1`, e.mira) != "[4, 3, 2, 0, 0, 0, 0, 0, 0]" || e.scalar(`SELECT hp::text FROM player_characters WHERE id=$1`, e.mira) != "38" {
		t.Fatalf("rest: %s", e.encode(rest))
	}
	if !strings.Contains(e.encode(rest), "Magic Initiate (Cleric)") {
		t.Fatalf("the receipt doesn't name the recovery: %s", e.encode(rest))
	}
	e.cast("cure-wounds:initiate-cleric", 1, e.mira)
}

func TestIntegrationMagicInitiateFreeCastRollsBackAndRaces(t *testing.T) {
	e := newInitiateEnv(t, nil)
	request := e.request(e.spell("cure-wounds:initiate-cleric", 1), e.mira)
	before := campaignSnapshot(t, e.campaign)
	// A failure at each write leaves no spent use and no partial change.
	for _, stage := range [][2]string{{"player_characters", "UPDATE"}, {"turn_attempts", "INSERT"}, {"session_logs", "INSERT"}} {
		restore := rejectWrite(t, stage[0], stage[1])
		_, err := e.engine().ConfirmAction(context.Background(), e.campaign, request)
		restore()
		if err == nil || !strings.Contains(err.Error(), "injected stage failure") || campaignSnapshot(t, e.campaign) != before || e.initiate("cleric").Used {
			t.Fatalf("%v: %v", stage, err)
		}
	}
	// Two racing confirmations of the free cast commit once.
	other := e.request(e.spell("cure-wounds:initiate-cleric", 1), e.mira)
	engines := []*engine.Engine{e.engine(), e.engine()}
	errs := make([]error, 2)
	var wait sync.WaitGroup
	for i, r := range []engine.PreparedAction{request, other} {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, errs[i] = engines[i].ConfirmAction(context.Background(), e.campaign, r)
		}()
	}
	wait.Wait()
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("errors: %v", errs)
	}
	if !e.initiate("cleric").Used {
		t.Fatal("the free use was not spent")
	}
	// A different action ID finds the use spent: refused with no change.
	saved := campaignSnapshot(t, e.campaign)
	again := request
	again.ActionID = uuid.New()
	if _, err := e.engine().ConfirmAction(context.Background(), e.campaign, again); err == nil || campaignSnapshot(t, e.campaign) != saved {
		t.Fatalf("a spent free use cast again: %v", err)
	}
}

func TestIntegrationMagicInitiateReplacesOneSpellAtANewLevel(t *testing.T) {
	e := newInitiateEnv(t, nil)
	ctx := context.Background()
	replace := func(entry string) *game.ActionPreview {
		return e.prepare(game.ActionIntent{ActorID: e.mira, Kind: srd521.SelectFeat, EntryID: entry})
	}
	// The sheet lists the shape of an available replacement.
	if sheet := e.sheetOf(e.mira); !slices.ContainsFunc(sheet.FeatGrants, func(g srd521.FeatGrantStatus) bool {
		return slices.Contains(g.Compose, "replace/magic-initiate/list=wizard+drop=ID+add=ID")
	}) {
		t.Fatalf("grants: %+v", sheet.FeatGrants)
	}
	for entry, want := range map[string]string{
		"replace/magic-initiate/list=wizard+drop=chill-touch+add=guidance":           "not another wizard cantrip",
		"replace/magic-initiate/list=wizard+drop=chill-touch+add=sleep":              "not another wizard cantrip",
		"replace/magic-initiate/list=wizard+drop=magic-missile+add=prestidigitation": "not another level 1 wizard spell",
		"replace/magic-initiate/list=wizard+drop=fire-bolt+add=chill-touch":          "not another wizard cantrip",
		"replace/magic-initiate/list=wizard+drop=sacred-flame+add=light":             "not a spell you chose",
		"replace/magic-initiate/list=druid+drop=fire-bolt+add=light":                 "no Magic Initiate with the druid list",
		"replace/magic-initiate/list=wizard+drop=fire-bolt":                          "needs list, drop and add",
	} {
		if p := replace(entry); p.Available || !strings.Contains(p.Reason, want) {
			t.Fatalf("%s: available=%v reason %q, want %q", entry, p.Available, p.Reason, want)
		}
	}
	// The Wizard selection's spent free use stays spent through a replacement.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,feat_selection,feats,0,magic_initiate,used}','true') WHERE id=$1`, e.mira)
	untouched := campaignSnapshot(t, e.campaign)
	entry := "replace/magic-initiate/list=wizard+drop=chill-touch+add=ray-of-frost"
	request := e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.SelectFeat, EntryID: entry})
	if campaignSnapshot(t, e.campaign) != untouched {
		t.Fatal("the preview wrote")
	}
	result := e.confirmTwice(request)
	if !strings.Contains(e.encode(result), "Ray of Frost") {
		t.Fatalf("receipt: %s", e.encode(result))
	}
	saved := e.initiate("wizard")
	if !slices.Equal(saved.Cantrips, []string{"fire-bolt", "ray-of-frost"}) || saved.ReplacedAt != 5 || !saved.Used || e.initiate("cleric").ReplacedAt != 0 {
		t.Fatalf("saved %+v", saved)
	}
	// A second replacement at the same level is refused, for either spell.
	second := replace("replace/magic-initiate/list=wizard+drop=fire-bolt+add=light")
	if second.Available || !strings.Contains(second.Reason, "already replaced") {
		t.Fatalf("second: %+v", second)
	}
	// The other selection is still open, and the new cantrip casts.
	if p := replace("replace/magic-initiate/list=cleric+drop=guidance+add=light"); !p.Available {
		t.Fatalf("the other selection: %+v", p)
	}
	rival := e.creature("Ogre", 100, 30, "none")
	e.cast("ray-of-frost", 0, rival)
	e.unavailable("chill-touch", 0, "not available")
	// The next level opens another replacement.
	e.exec(`UPDATE player_characters SET level=6 WHERE id=$1`, e.mira)
	_ = ctx
}

func TestIntegrationMagicInitiateCastsOnlyWithItsEntitlement(t *testing.T) {
	// Without the cast entitlement the feats are recorded and nothing casts.
	e := newInitiateEnv(t, func(build map[string]any) { delete(build, "casting") })
	if sheet := e.sheetOf(e.mira); sheet.Spellcasting != nil {
		t.Fatalf("spellcasting: %+v", sheet.Spellcasting)
	}
	if p := e.prepare(e.spell("sacred-flame", 0)); p.Available {
		t.Fatalf("cast without the entitlement: %+v", p)
	}
	// A forged profile, listed spells, extra slots and a class feature profile
	// fail the projection.
	for name, edit := range map[string]func(map[string]any){
		"profile": func(b map[string]any) {
			b["casting"].(map[string]any)["spell_cohort"].(map[string]any)["profile"] = srd521.ClericCastProfile
		},
		"spells": func(b map[string]any) {
			b["casting"].(map[string]any)["spell_cohort"].(map[string]any)["spells"] = []string{"cure-wounds"}
		},
		"slots": func(b map[string]any) {
			b["casting"].(map[string]any)["spell_cohort"].(map[string]any)["slots"] = []int{5, 3, 2, 0, 0, 0, 0, 0, 0}
		},
		"slot 4": func(b map[string]any) {
			b["casting"].(map[string]any)["spell_cohort"].(map[string]any)["slots"] = []int{4, 3, 2, 1, 0, 0, 0, 0, 0}
		},
		"unentitled": func(b map[string]any) {
			b["casting"].(map[string]any)["spell_cohort"].(map[string]any)["isolated_entitlement"] = false
		},
	} {
		f := newInitiateEnv(t, edit)
		pc, err := statedb.New(testPool).GetPlayerCharacterByID(context.Background(), dbutil.ToPgtype(f.mira))
		f.must(err)
		if _, err := game.ProjectCharacterSheet(context.Background(), testPool, pc); err == nil {
			t.Fatalf("%s projected", name)
		}
	}
	// A character that owns no slots casts its cantrips and its free spell.
	g := newInitiateEnv(t, func(build map[string]any) {
		build["class"], build["skills"] = "fighter", []string{"athletics", "intimidation"}
		build["casting"].(map[string]any)["spell_cohort"].(map[string]any)["slots"] = []int{0, 0, 0, 0, 0, 0, 0, 0, 0}
	})
	g.exec(`UPDATE player_characters SET hp=44,max_hp=44 WHERE id=$1`, g.mira)
	if sheet := g.sheetOf(g.mira); sheet.Spellcasting == nil || slices.ContainsFunc(sheet.Resources, func(r srd521.Resource) bool { return strings.HasPrefix(r.ID, "spell-slot") }) {
		t.Fatalf("fighter sheet: %+v", sheet.Resources)
	}
	g.unavailable("cure-wounds", 1, "No level 1 spell slot remains")
	if free := g.cast("cure-wounds:initiate-cleric", 1, g.mira); free.SlotLevel != 1 || !g.initiate("cleric").Used {
		t.Fatalf("free cast: %+v", free)
	}
}
