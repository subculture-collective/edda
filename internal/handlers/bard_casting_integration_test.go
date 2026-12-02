//go:build integration

package handlers_test

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// bardOptions are the saved choices of a class feature Bard in a newBardEnv.
type bardOptions struct {
	level, charisma int
	// subclass is the College of Lore or "".
	subclass string
	// discoveries are the Magical Discoveries spells.
	discoveries []string
}

// newBardEnv is one campaign with an isolated class feature Bard casting with
// Charisma and the full caster slots from its class feature ledger. Bram, a
// level 1 fighter, stands 5 feet away as a willing ally.
func newBardEnv(t *testing.T, name string, o bardOptions, spells ...string) *circleEnv {
	t.Helper()
	ctx := context.Background()
	q := statedb.New(testPool)
	e := &circleEnv{t: t, dice: &cohortDice{face: 3}}
	c, err := q.CreateCampaign(ctx, statedb.CreateCampaignParams{Name: name, RulesVersion: "srd-5.2.1", Status: "active", CreatedBy: dbutil.ToPgtype(testUserID)})
	e.must(err)
	e.campaign = dbutil.FromPgtype(c.ID)
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, e.campaign) })
	e.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,location_type) VALUES($1,'Tavern','room') RETURNING id`, e.campaign).Scan(&e.location))
	features := map[string]any{"profile": srd521.FeatureFixtureProfile, "isolated_entitlement": true, "armor_class": 14}
	if o.subclass != "" {
		features["subclass"] = o.subclass
	}
	if len(o.discoveries) > 0 {
		features["discoveries"] = o.discoveries
	}
	stats := e.encode(map[string]any{"srd521": map[string]any{
		"class": "bard", "fighting_style": "", "skills": []string{"performance", "persuasion", "deception"}, "armor": "none", "shield": false, "second_wind": 0, "hit_dice": o.level,
		"abilities": map[string]int{"strength": 10, "dexterity": 12, "constitution": 14, "intelligence": 10, "wisdom": 10, "charisma": o.charisma},
		"features":  features,
		"casting": map[string]any{"verbal": true, "somatic": true, "focus": true, "prepared": false, "shield_prepared": false, "slots": 0, "spell_cohort": map[string]any{
			"profile": srd521.BardCastProfile, "isolated_entitlement": true, "spells": spells, "slots": []int{0, 0, 0, 0, 0, 0, 0, 0, 0}}},
	}, "custom": map[string]int{"keep": 7}})
	fighter, err := os.ReadFile("../rules/srd521/testdata/fighter1.json")
	e.must(err)
	e.bram = e.character("Bram", fighter, 1, 12, 0)
	e.mira = e.character("Mira", []byte(stats), o.level, 10+(o.level-1)*7, classLevelXP[o.level])
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(e.targetRuling(5, "none", true)))
	return e
}

// #502: a Bard casts through the same preview and confirmation path with
// Charisma and the full caster slots, and only what it prepared.
func TestIntegrationBardCastsWithCharismaThroughTheCohortPath(t *testing.T) {
	// Level 5, Charisma 16 (+3): slots 4, 3 and 2.
	e := newBardEnv(t, "Bard casting", bardOptions{level: 5, charisma: 16}, "cure-wounds", "detect-magic", "aid")
	sheet := e.sheetOf(e.mira)
	if sheet.Spellcasting == nil || sheet.Spellcasting.Ability != "charisma" || len(sheet.Spellcasting.Spells) != 3 || sheet.Proficiency.Value != 3 || !srd521.HasFeature(sheet, srd521.FeatureBardSpellcasting) {
		t.Fatalf("sheet: %+v", sheet.Spellcasting)
	}
	e.exec(`UPDATE player_characters SET hp=10 WHERE id=$1`, e.mira)

	before := campaignSnapshot(t, e.campaign)
	p := e.prepare(e.spell("cure-wounds", 1))
	if !p.Available || campaignSnapshot(t, e.campaign) != before || e.dice.calls != 0 {
		t.Fatalf("preview: %+v", p)
	}
	e.unavailable("revivify", 3, "not available")
	e.unavailable("hold-person", 2, "not available")
	e.unavailable("cure-wounds:"+srd521.CohortSignature, 3, "no free casting")
	e.unavailable("cure-wounds:"+srd521.CohortIntervention, 1, "isolated Cleric")
	e.unavailable("cure-wounds", 4, "level 4")
	e.unavailable("aid", 1, "needs a level 2 or higher slot")

	// 2d8 showing 3 and 3, plus Charisma +3 (not Wisdom or Intelligence).
	heal := e.cast("cure-wounds", 1, e.mira)
	if heal.SlotLevel != 1 || heal.SlotsBefore != 9 || heal.SlotsAfter != 8 || heal.Total != 3+3+3 || e.slotsSpent() != "[1]" || e.scalar(`SELECT hp::text FROM player_characters WHERE id=$1`, e.mira) != "19" {
		t.Fatalf("Cure Wounds: %+v spent %s", heal, e.slotsSpent())
	}
	e.cast("aid", 3, e.mira)
	if e.slotsSpent() != "[1, 0, 1]" {
		t.Fatalf("upcast: %s", e.slotsSpent())
	}
	// Any prepared spell with the Ritual tag casts as a Ritual.
	ritual := e.cast("detect-magic:"+srd521.CohortRitual, 0, e.mira)
	if ritual.SlotLevel != 0 || ritual.TimeAfter != ritual.TimeBefore+606 || e.slotsSpent() != "[1, 0, 1]" {
		t.Fatalf("ritual: %+v", ritual)
	}
}

func TestIntegrationBardCannotCastWithoutTheEntitlement(t *testing.T) {
	e := newBardEnv(t, "Bard no entitlement", bardOptions{level: 5, charisma: 16}, "cure-wounds")
	e.exec(`UPDATE player_characters SET stats=stats #- '{srd521,casting}' WHERE id=$1`, e.mira)
	if sheet := e.sheetOf(e.mira); sheet.Spellcasting != nil {
		t.Fatalf("sheet: %+v", sheet.Spellcasting)
	}
	if p := e.prepare(e.spell("cure-wounds", 1)); p.Available {
		t.Fatalf("a Bard without the entitlement casts: %+v", p)
	}
	for _, profile := range []string{srd521.SpellCohortProfile, srd521.ClericCastProfile} {
		e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting}',$2::jsonb) WHERE id=$1`, e.mira, e.encode(map[string]any{"verbal": true, "somatic": true, "focus": true, "spell_cohort": map[string]any{"profile": profile, "isolated_entitlement": true, "spells": []string{"cure-wounds"}, "slots": []int{0, 0, 0, 0, 0, 0, 0, 0, 0}}}))
		pc, err := statedb.New(testPool).GetPlayerCharacterByID(context.Background(), dbutil.ToPgtype(e.mira))
		e.must(err)
		if _, err := game.ProjectCharacterSheet(context.Background(), testPool, pc); err == nil {
			t.Fatalf("the %s profile projected for the class feature Bard", profile)
		}
	}
}

// #523, #524: a Lore Bard casts its always-prepared Magical Discoveries spell
// and a Magical Secrets spell from another list through the same path.
func TestIntegrationBardCastsMagicalSecretsAndDiscoveries(t *testing.T) {
	e := newBardEnv(t, "Bard secrets", bardOptions{level: 10, charisma: 16, subclass: srd521.CollegeOfLore, discoveries: []string{"aid"}}, "cure-wounds", "fireball")
	sheet := e.sheetOf(e.mira)
	if s := spellByID(sheet, "aid"); s == nil || !s.Prepared || !s.Playable {
		t.Fatalf("Aid: %+v", s)
	}
	cast := e.cast("aid", 2, e.mira)
	if cast.SlotLevel != 2 || e.slotsSpent() != "[0, 1]" {
		t.Fatalf("Aid from Discoveries: %+v %s", cast, e.slotsSpent())
	}
	// A spell no feature gives the Bard is not available.
	e.unavailable("hold-person", 2, "not available")
}

func spellByID(sheet *srd521.CharacterSheet, id string) *srd521.Spell {
	if sheet.Spellcasting == nil {
		return nil
	}
	for i := range sheet.Spellcasting.Spells {
		if sheet.Spellcasting.Spells[i].ID == id {
			return &sheet.Spellcasting.Spells[i]
		}
	}
	return nil
}

// newBardCastTable is a class feature Bard of level with the cast entitlement for
// spells and these saved feature fields.
func newBardCastTable(t *testing.T, level int, features map[string]any, spells ...string) *featureTable {
	t.Helper()
	f := newResourceTable(t, "bard", level, 16)
	if features == nil {
		features = map[string]any{}
	}
	f.spend(features)
	casting := map[string]any{"verbal": true, "somatic": true, "focus": true, "prepared": false, "shield_prepared": false, "slots": 0, "spell_cohort": map[string]any{"profile": srd521.BardCastProfile, "isolated_entitlement": true, "spells": spells, "slots": []int{0, 0, 0, 0, 0, 0, 0, 0, 0}}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, casting))
	return f
}

func bardChoice(entry string) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.ChooseBard, EntryID: entry}
}

// #513: a Bard choice saves once under failures, races and replays; a cantrip
// and a prepared spell are each replaced once for each Bard level, and the
// whole list is never rewritten.
func TestIntegrationBardChoicesSaveOnceAndFollowTheTable(t *testing.T) {
	f := newBardCastTable(t, 4, nil, "mending", "prestidigitation", "cure-wounds", "detect-magic", "sleep")
	for _, refused := range []struct{ entry, want string }{
		{"learn-bard-spell/fireball", "not a Bard spell"},
		{"learn-bard-spell/hold-monster", "no spell slot of level 5"},
		{"learn-bard-spell/mending", "is a cantrip"},
		{"learn-bard-cantrip/prestidigitation", "already know"},
		{"swap-bard-cantrip/mending/mending", "different spell"},
		{"prepare-spells/cure-wounds", "A Bard choice is"},
	} {
		f.refused(bardChoice(refused.entry), refused.want)
	}

	// Replacing a spell: the preview writes nothing; each write rolls back;
	// racing confirmations commit once; a replay changes nothing.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(bardChoice("swap-bard-spell/sleep/heroism"))
	if !p.Available || campaignSnapshot(t, f.campaign) != before || !strings.Contains(strings.Join(p.Options, " "), "adds heroism and removes sleep") {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, choiceStages...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.CreationChoiceReceipt](t, result)
	if receipt.Bard == nil || len(receipt.Bard.Added) != 1 || receipt.Bard.Added[0] != "heroism" || receipt.Bard.Removed[0] != "sleep" || receipt.Kind != srd521.ChooseBard {
		t.Fatalf("receipt: %+v", receipt.Bard)
	}
	f.replays(request, result)
	saved := f.savedBuild()
	if got := saved.Casting.SpellCohort.Spells; !slices.Equal(got, []string{"mending", "prestidigitation", "cure-wounds", "detect-magic", "heroism"}) || saved.Features.BardSpellReplacedAt != 4 || saved.Features.BardCantripReplacedAt != 0 {
		t.Fatalf("saved %v %+v", got, saved.Features)
	}
	f.refused(bardChoice("swap-bard-spell/heroism/sleep"), "already replaced a prepared spell at Bard level 4")

	// The cantrip replacement is separate, and learning a spell under the
	// count needs no rest.
	f.roll(f.request(f.previewIntent(bardChoice("learn-bard-spell/hold-person")), uuid.Nil))
	saved = f.savedBuild()
	if got := saved.Casting.SpellCohort.Spells; !slices.Equal(got, []string{"mending", "prestidigitation", "cure-wounds", "detect-magic", "heroism", "hold-person"}) {
		t.Fatalf("learned: %v", got)
	}
	// A stale preview is refused after another choice changed the build.
	stale := f.request(f.previewIntent(bardChoice("learn-bard-spell/longstrider")), uuid.Nil)
	f.roll(f.request(f.previewIntent(bardChoice("learn-bard-spell/aid")), uuid.Nil))
	if _, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, stale); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("stale confirmation: %v", err)
	}
}

// #524: Magical Discoveries are chosen once the College of Lore Bard reaches
// level 6 and are saved apart from the prepared spells.
func TestIntegrationBardMagicalDiscoveriesChoice(t *testing.T) {
	f := newBardCastTable(t, 6, map[string]any{"subclass": srd521.CollegeOfLore}, "cure-wounds")
	f.refused(bardChoice("learn-discovery/heroism"), "not a Cleric, Druid or Wizard spell")
	f.roll(f.request(f.previewIntent(bardChoice("learn-discovery/aid")), uuid.Nil))
	saved := f.savedBuild()
	if !slices.Equal(saved.Features.Discoveries, []string{"aid"}) || !slices.Equal(saved.Casting.SpellCohort.Spells, []string{"cure-wounds"}) || saved.Features.Subclass != srd521.CollegeOfLore {
		t.Fatalf("saved %+v %v", saved.Features, saved.Casting.SpellCohort.Spells)
	}
	f.roll(f.request(f.previewIntent(bardChoice("swap-discovery/aid/lesser-restoration")), uuid.Nil))
	saved = f.savedBuild()
	if !slices.Equal(saved.Features.Discoveries, []string{"lesser-restoration"}) || saved.Features.BardDiscoveryReplacedAt != 6 {
		t.Fatalf("swapped %+v", saved.Features)
	}
	f.refused(bardChoice("swap-discovery/lesser-restoration/aid"), "already replaced")
}
