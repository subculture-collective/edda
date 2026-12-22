//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

func TestIntegrationFighterAdvancement(t *testing.T) {
	ctx := context.Background()
	q := statedb.New(testPool)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, choice := range []string{"fixed", "roll"} {
		t.Run(choice, func(t *testing.T) {
			creation, err := srd521.SupportedBuildForConcept("Human Fighter", "Soldier")
			must(err)
			stats, err := creation.Stats()
			must(err)
			c, err := q.CreateCampaign(ctx, statedb.CreateCampaignParams{Name: "Advancement", RulesVersion: "srd-5.2.1", Status: "active", CreatedBy: dbutil.ToPgtype(testUserID)})
			must(err)
			t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, c.ID) })
			pc, err := q.CreatePlayerCharacter(ctx, statedb.CreatePlayerCharacterParams{CampaignID: c.ID, UserID: dbutil.ToPgtype(testUserID), Name: "Mira", Stats: stats, Hp: 9, MaxHp: 12, Level: 1, Status: "active", Abilities: []byte(`[]`)})
			must(err)
			campaign, actor := dbutil.FromPgtype(c.ID), dbutil.FromPgtype(pc.ID)
			prepare := func() *game.ActionPreview {
				t.Helper()
				c, p, err := game.ReadActionSnapshot(ctx, testPool, campaign, actor, testUserID, false)
				must(err)
				a, err := game.PrepareStoredAction(ctx, testPool, c, p, game.ActionIntent{ActorID: actor, Kind: srd521.AdvanceLevel, EntryID: choice}, false)
				must(err)
				return a.Preview
			}
			if prepare().Available {
				t.Fatal("advanced without earned XP")
			}
			_, err = testPool.Exec(ctx, `UPDATE player_characters SET experience=300,stats=stats||'{"custom":"keep"}'::jsonb WHERE id=$1`, pc.ID)
			must(err)
			preview := prepare()
			if !preview.Available {
				t.Fatalf("preview=%+v", preview)
			}
			dice := &lifecycleIntegrationDice{values: []int{4}}
			newEngine := func() *engine.Engine {
				e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(dice))
				must(err)
				return e
			}
			request := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: preview.ExpectedRevision, Intent: preview.Intent}
			// A failed history write must roll the complete transition back.
			_, err = testPool.Exec(ctx, `ALTER TABLE session_logs ADD CONSTRAINT advancement_failure CHECK(player_input NOT LIKE 'Confirm Fighter level 2%')`)
			must(err)
			t.Cleanup(func() {
				_, _ = testPool.Exec(ctx, `ALTER TABLE session_logs DROP CONSTRAINT IF EXISTS advancement_failure`)
			})
			if _, err := newEngine().ConfirmAction(ctx, campaign, request); err == nil {
				t.Fatal("expected history failure")
			}
			failed, err := q.GetPlayerCharacterByID(ctx, pc.ID)
			must(err)
			if failed.Level != 1 || failed.MaxHp != 12 {
				t.Fatal("partial advancement")
			}
			_, err = testPool.Exec(ctx, `ALTER TABLE session_logs DROP CONSTRAINT advancement_failure`)
			must(err)
			failedCalls := dice.calls
			dice.values = []int{4}
			first, err := newEngine().ConfirmAction(ctx, campaign, request)
			must(err)
			again, err := newEngine().ConfirmAction(ctx, campaign, request)
			must(err)
			a, err := json.Marshal(first)
			must(err)
			b, err := json.Marshal(again)
			must(err)
			var decodedA, decodedB any
			must(json.Unmarshal(a, &decodedA))
			must(json.Unmarshal(b, &decodedB))
			if !reflect.DeepEqual(decodedA, decodedB) {
				t.Fatal("receipt replay changed")
			}
			reloaded, err := q.GetPlayerCharacterByID(ctx, pc.ID)
			must(err)
			expected, calls := 20, 0
			if choice == "roll" {
				expected, calls = 19, 1
			}
			if reloaded.Level != 2 || int(reloaded.MaxHp) != expected || reloaded.Hp != 9 || dice.calls-failedCalls != calls {
				t.Fatalf("pc=%+v rolls=%d", reloaded, dice.calls)
			}
			var saved map[string]any
			must(json.Unmarshal(reloaded.Stats, &saved))
			if saved["custom"] != "keep" {
				t.Fatal("unrelated stats changed")
			}
			if _, err := srd521.Project(reloaded.Stats, 2, 9, expected, 300); err != nil {
				t.Fatal(err)
			}
			stale := request
			stale.ActionID = uuid.New()
			if _, err := newEngine().ConfirmAction(ctx, campaign, stale); !errors.Is(err, engine.ErrActionRefresh) {
				t.Fatalf("repeat=%v", err)
			}
			if prepare().Available {
				t.Fatal("level 2 advanced again")
			}
		})
	}
}

// The isolated level 4 Barbarian takes the same transaction to level 5.
func TestIntegrationBarbarianAdvancement(t *testing.T) {
	for _, tc := range []struct {
		choice string
		dice   []int
		maxHP  int
	}{{"fixed", nil, 50}, {"roll", []int{4}, 48}} {
		t.Run(tc.choice, func(t *testing.T) {
			c := newClassTable(t, "barbarian5_fast_movement.json", 4, 41, 6499, nil)
			intent := game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: tc.choice}
			if c.prepare(intent).Available {
				t.Fatal("advanced without earned XP")
			}
			c.exec(`UPDATE player_characters SET experience=6500,hp=30 WHERE id=$1`, c.actor)
			preview := c.prepare(intent)
			if !preview.Available || len(preview.Options) != 2 {
				t.Fatalf("preview=%+v", preview)
			}
			request := c.request(intent, uuid.Nil)
			c.rollsBack(request, tc.dice, actionStages...)
			result := c.confirm(request, tc.dice...)
			replay := c.confirm(request)
			if !reflect.DeepEqual(result.Narrative, replay.Narrative) || !strings.Contains(result.Narrative, "Barbarian level 5 saved") {
				t.Fatalf("replay %q %q", result.Narrative, replay.Narrative)
			}
			pc, err := c.queries.GetPlayerCharacterByID(context.Background(), dbutil.ToPgtype(c.actor))
			c.must(err)
			sheet := c.sheet()
			if pc.Level != 5 || int(pc.MaxHp) != tc.maxHP || pc.Hp != 30 || sheet.Proficiency.Value != 3 || sheet.WalkingSpeed() != 40 || sheet.MaxHP.Value != tc.maxHP {
				t.Fatalf("pc=%+v sheet=%+v", pc, sheet)
			}
			var saved map[string]any
			c.must(json.Unmarshal(pc.Stats, &saved))
			if saved["custom"] == nil {
				t.Fatal("unrelated stats changed")
			}
			stale := request
			stale.ActionID = uuid.New()
			c.refused(stale, engine.ErrActionRefresh)
			if c.prepare(intent).Available {
				t.Fatal("level 5 advanced again")
			}
		})
	}
}

func TestIntegrationBarbarianAdvancementConcurrentConfirmationsCommitOnce(t *testing.T) {
	c := newClassTable(t, "barbarian5_fast_movement.json", 4, 41, 6500, nil)
	first := c.request(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: "roll"}, uuid.Nil)
	second := first
	second.ActionID = uuid.New()
	engines := []*engine.Engine{c.engine(), c.engine()}
	c.dice.values = []int{4, 4}
	errs := make([]error, 2)
	var wait sync.WaitGroup
	for i, request := range []engine.PreparedAction{first, second} {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, errs[i] = engines[i].ConfirmAction(context.Background(), c.campaign, request)
		}()
	}
	wait.Wait()
	pc, err := c.queries.GetPlayerCharacterByID(context.Background(), dbutil.ToPgtype(c.actor))
	c.must(err)
	if (errs[0] == nil) == (errs[1] == nil) || c.dice.calls != 1 || pc.Level != 5 || pc.MaxHp != 48 {
		t.Fatalf("errors=%v dice=%d pc=%+v", errs, c.dice.calls, pc)
	}
}

// An isolated Fighter, Bard, Cleric, Druid or Monk fixture takes the same
// transaction one level up, with its own Hit Die.
func TestIntegrationClassFixtureAdvancement(t *testing.T) {
	for _, tc := range []struct {
		class, choice string
		level         int
		faces         []int
		gain          int
	}{
		{"cleric", "fixed", 4, nil, 7},
		{"druid", "roll", 1, []int{8}, 10},
		{"bard", "roll", 9, []int{1}, 3},
		{"fighter", "fixed", 4, nil, 8},
		{"monk", "roll", 4, []int{3}, 5},
		{"rogue", "fixed", 3, nil, 7},
		{"rogue", "roll", 1, []int{6}, 8},
	} {
		t.Run(tc.class, func(t *testing.T) {
			class := tc.class
			if class == "monk" {
				class = "cleric"
			}
			f := newResourceTable(t, class, tc.level, 10)
			if tc.class == "monk" {
				f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats #- '{srd521,features}','{srd521,class}','"monk"'),'{srd521,monk}','{"profile":"monk-features-isolated-v1","isolated_entitlement":true}') WHERE id=$1`, f.actor)
			}
			maxHP := f.number(`SELECT max_hp FROM player_characters WHERE id=$1`, f.actor)
			f.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, f.actor)
			intent := game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: tc.choice}
			if p := f.previewIntent(intent); p.Available {
				t.Fatal("advanced without earned XP")
			}
			f.exec(`UPDATE player_characters SET experience=$2 WHERE id=$1`, f.actor, classLevelXP[tc.level+1])
			before := campaignSnapshot(t, f.campaign)
			p := f.previewIntent(intent)
			if !p.Available || len(p.Options) != 2 || campaignSnapshot(t, f.campaign) != before || !strings.Contains(p.Options[0], "Features and resources follow the new level") {
				t.Fatalf("preview=%+v", p)
			}
			request := f.request(p, uuid.Nil)
			f.rollsBack(request, tc.faces, actionStages...)
			request, result := f.races(request, tc.faces...)
			f.replays(request, result)
			receipt := receiptAs[srd521.AdvancementReceipt](t, result)
			label := strings.ToUpper(tc.class[:1]) + tc.class[1:]
			if receipt.Class != tc.class || receipt.HPGain != tc.gain || receipt.LevelAfter != tc.level+1 || !strings.Contains(result.Narrative, fmt.Sprintf("%s level %d saved", label, tc.level+1)) {
				t.Fatalf("receipt=%+v narrative=%q", receipt, result.Narrative)
			}
			sheet := f.sheet()
			if f.hp() != 1 || sheet.MaxHP.Value != maxHP+tc.gain || f.number(`SELECT level FROM player_characters WHERE id=$1`, f.actor) != tc.level+1 || sheet.Resources[0].Maximum != tc.level+1 || f.number(`SELECT (stats->'custom'->>'keep')::int FROM player_characters WHERE id=$1`, f.actor) != 7 {
				t.Fatalf("sheet=%+v", sheet)
			}
			if p := f.previewIntent(intent); p.Available {
				t.Fatal("advanced twice")
			}
		})
	}
}

// An isolated multiclass fixture enters its named class through the same
// transaction: preview is inert and names an ineligible entry's reason, and
// confirmation saves the later class's level 1 once.
func TestIntegrationMulticlassEntry(t *testing.T) {
	for _, tc := range []struct {
		first, enter, choice string
		level, hp            int
		faces                []int
		gain                 int
		grant                string
	}{
		{"fighter", "monk", "fixed", 4, 36, nil, 7, "none"},
		{"barbarian", "fighter", "roll", 4, 41, []int{10}, 12, "martial-weapons"},
		{"druid", "fighter", "fixed", 3, 24, nil, 8, "martial-weapons"},
		{"cleric", "druid", "fixed", 3, 24, nil, 7, "light-armor, shields"},
		{"fighter", "bard", "roll", 2, 20, []int{3}, 5, "perception skill, lute"},
		{"fighter", "sorcerer", "fixed", 4, 36, nil, 6, "none"},
		{"fighter", "wizard", "fixed", 4, 36, nil, 6, "none"},
		{"fighter", "rogue", "fixed", 4, 36, nil, 7, "perception skill, thieves-tools, light-armor"},
		{"fighter", "warlock", "fixed", 4, 36, nil, 7, "light-armor"},
		{"fighter", "paladin", "fixed", 4, 36, nil, 8, "martial-weapons, light-armor, medium-armor, shields"},
	} {
		t.Run(tc.first+"-"+tc.enter, func(t *testing.T) {
			f := newResourceTable(t, "fighter", 1, 13)
			enter := map[string]any{"class": tc.enter}
			if tc.enter == "fighter" {
				enter["fighter_choices"] = srd521.FighterChoices{Style: "archery", Masteries: []string{"Greatsword", "Flail", "Javelin"}}
			}
			if tc.enter == "bard" {
				enter["skill"], enter["instrument"] = "perception", "lute"
				enter["bard_cantrips"] = []string{srd521.TrueStrikeSpell, srd521.ViciousMockerySpell}
				enter["bard_spells"] = []string{srd521.CharmPersonSpell, srd521.ComprehendLanguagesSpell, srd521.CureWoundsSpell, srd521.HealingWordSpell}
			}
			if tc.enter == "sorcerer" {
				choices := sorcererMulticlassChoices(1)
				enter["sorcerer_cantrips"], enter["sorcerer_spells"] = choices.SorcererCantrips, choices.SorcererSpells
			}
			if tc.enter == "wizard" {
				enter["wizard_spellbook"] = wizardMulticlassChoices(1).WizardSpellbook
			}
			if tc.enter == "rogue" {
				enter["skill"] = "perception"
			}
			if tc.enter == "druid" {
				enter["primal_order"] = srd521.PrimalOrderWarden
				enter["druid_spells"] = []string{"druidcraft", "guidance", "cure-wounds", "entangle", "faerie-fire", "goodberry"}
			}
			stats, err := json.Marshal(map[string]any{"srd521": map[string]any{
				"class": tc.first, "fighting_style": "", "skills": []string{"athletics", "insight"}, "armor": "none", "shield": false, "second_wind": 0, "hit_dice": tc.level,
				"abilities":  map[string]int{"strength": 16, "dexterity": 14, "constitution": 14, "intelligence": 10, "wisdom": 13, "charisma": 12},
				"multiclass": map[string]any{"profile": srd521.MulticlassProfile, "isolated_entitlement": true, "classes": []map[string]any{{"class": tc.first, "level": tc.level}}, "enter": enter},
			}, "custom": map[string]int{"keep": 7}})
			f.must(err)
			f.exec(`UPDATE player_characters SET stats=$2::jsonb,hp=1,max_hp=$3,level=$4,experience=$5 WHERE id=$1`, f.actor, string(stats), tc.hp, tc.level, classLevelXP[tc.level+1])
			intent := game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: tc.choice}
			if tc.enter == "bard" || tc.enter == "sorcerer" || tc.enter == "wizard" || tc.enter == "warlock" || tc.enter == "paladin" {
				// Charisma 12 or Intelligence 10 misses the entered class's prerequisite.
				ability := map[string]string{"bard": "charisma", "sorcerer": "charisma", "wizard": "intelligence", "warlock": "charisma", "paladin": "charisma"}[tc.enter]
				before := campaignSnapshot(t, f.campaign)
				if p := f.previewIntent(intent); p.Available || !strings.Contains(p.Reason, strings.ToUpper(ability[:1])+ability[1:]+" 13") || campaignSnapshot(t, f.campaign) != before {
					t.Fatalf("ineligible preview=%+v", p)
				}
				f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities,`+ability+`}','13') WHERE id=$1`, f.actor)
			}
			before := campaignSnapshot(t, f.campaign)
			p := f.previewIntent(intent)
			if !p.Available || len(p.Options) != 2 || campaignSnapshot(t, f.campaign) != before || !strings.Contains(p.Options[0], "isolated multiclass fixture") || !strings.Contains(p.Options[0], tc.grant) {
				t.Fatalf("preview=%+v", p)
			}
			request := f.request(p, uuid.Nil)
			f.rollsBack(request, tc.faces, actionStages...)
			request, result := f.races(request, tc.faces...)
			f.replays(request, result)
			receipt := receiptAs[srd521.AdvancementReceipt](t, result)
			label := fmt.Sprintf("%s%s level 1 (character level %d)", strings.ToUpper(tc.enter[:1]), tc.enter[1:], tc.level+1)
			if receipt.Entered != tc.enter || receipt.HPGain != tc.gain || receipt.LevelAfter != tc.level+1 || !strings.Contains(result.Narrative, label+" saved") {
				t.Fatalf("receipt=%+v narrative=%q", receipt, result.Narrative)
			}
			sheet := f.sheet()
			if tc.enter == "fighter" {
				if !strings.Contains(receipt.FighterChoices, "Archery") || !strings.Contains(result.Narrative, receipt.FighterChoices) {
					t.Fatal("Fighter entry lost the chosen style and masteries on reload")
				}
				if !srd521.HasFeat(sheet, "archery") || srd521.HasFeat(sheet, "defense") {
					t.Fatal("Fighter entry must activate only the chosen style")
				}
				var stats []byte
				f.must(testPool.QueryRow(t.Context(), `SELECT stats FROM player_characters WHERE id=$1`, f.actor).Scan(&stats))
				if mastery, err := srd521.WeaponMastery(sheet, stats, "greatsword"); err != nil || mastery != srd521.MasteryGraze {
					t.Fatalf("Fighter mastery=%q err=%v", mastery, err)
				}
			}
			if tc.enter == "bard" {
				if !strings.Contains(receipt.BardChoices, "Vicious Mockery") || !strings.Contains(receipt.BardChoices, "Healing Word") || !strings.Contains(result.Narrative, receipt.BardChoices) {
					t.Fatal("Bard entry lost the selected cantrips or spells on reload")
				}
				for _, id := range []string{srd521.TrueStrikeSpell, srd521.ViciousMockerySpell, srd521.CharmPersonSpell, srd521.ComprehendLanguagesSpell, srd521.CureWoundsSpell, srd521.HealingWordSpell} {
					found := false
					for _, c := range sheet.Capabilities {
						if c.ID == "prepared-spell-bard-"+id {
							found = true
							if c.Playable {
								t.Fatalf("Bard entry spell %s became playable", id)
							}
						}
					}
					if !found {
						t.Fatalf("Bard entry spell %s missing after reload", id)
					}
				}
			}
			if f.hp() != 1 || sheet.MaxHP.Value != tc.hp+tc.gain || sheet.Proficiency.Value != srd521.ProficiencyBonus(tc.level+1) || !srd521.IsMulticlassFixture(sheet) || f.number(`SELECT level FROM player_characters WHERE id=$1`, f.actor) != tc.level+1 || f.number(`SELECT (stats->'custom'->>'keep')::int FROM player_characters WHERE id=$1`, f.actor) != 7 {
				t.Fatalf("sheet=%+v", sheet)
			}
			if p := f.previewIntent(intent); p.Available {
				t.Fatal("entered twice")
			}
		})
	}
}

// #1150, #1151 and #1152 (#2158): the multiclass fixture raises a class it already
// has through the same transaction. Fighter 4 / Rogue 1 to Rogue 2 needs total
// level 6's 14,000 XP and Fighter 4 / Rogue 2 to Rogue 3 total level 7's
// 23,000; each gains the Rogue's d8 and Proficiency Bonus +3.
func TestIntegrationMulticlassRaise(t *testing.T) {
	// Use Fighter 1 for the last three legal raises so the total stays at most 20.
	for rogue := 1; rogue < 19; rogue++ {
		t.Run(fmt.Sprintf("rogue-%d", rogue), func(t *testing.T) {
			fighter := 4
			if rogue >= 16 {
				fighter = 1
			}
			choice, faces, gain := "fixed", []int(nil), 7
			if rogue == 2 {
				choice, faces, gain = "roll", []int{8}, 10
			}
			f := newResourceTable(t, "fighter", 1, 13)
			level, hp := fighter+rogue, 12+(fighter-1)*8+rogue*7
			stats, err := json.Marshal(map[string]any{"srd521": map[string]any{
				"class": "fighter", "fighting_style": "", "skills": []string{"athletics", "insight"}, "armor": "none", "shield": false, "second_wind": 0, "hit_dice": level,
				"abilities":  map[string]int{"strength": 16, "dexterity": 14, "constitution": 14, "intelligence": 10, "wisdom": 13, "charisma": 12},
				"multiclass": map[string]any{"profile": srd521.MulticlassProfile, "isolated_entitlement": true, "classes": []map[string]any{{"class": "fighter", "level": fighter}, {"class": "rogue", "level": rogue}}, "enter": map[string]any{"class": "rogue"}},
			}, "custom": map[string]int{"keep": 7}})
			f.must(err)
			f.exec(`UPDATE player_characters SET stats=$2::jsonb,hp=1,max_hp=$3,level=$4,experience=$5 WHERE id=$1`, f.actor, string(stats), hp, level, classLevelXP[level+1]-1)
			intent := game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: choice}
			if p := f.previewIntent(intent); p.Available {
				t.Fatal("raised below the total level's XP")
			}
			f.exec(`UPDATE player_characters SET experience=$2 WHERE id=$1`, f.actor, classLevelXP[level+1])
			before := campaignSnapshot(t, f.campaign)
			p := f.previewIntent(intent)
			if !p.Available || len(p.Options) != 2 || campaignSnapshot(t, f.campaign) != before || !strings.Contains(p.Options[0], fmt.Sprintf("Raise Rogue from class level %d to %d", rogue, rogue+1)) {
				t.Fatalf("preview=%+v", p)
			}
			request := f.request(p, uuid.Nil)
			f.rollsBack(request, faces, actionStages...)
			request, result := f.races(request, faces...)
			f.replays(request, result)
			receipt := receiptAs[srd521.AdvancementReceipt](t, result)
			label := fmt.Sprintf("Rogue level %d (character level %d)", rogue+1, level+1)
			if receipt.Raised != "rogue" || receipt.HPGain != gain || receipt.LevelAfter != level+1 || !strings.Contains(result.Narrative, label+" saved") || !strings.Contains(result.Narrative, "d8") {
				t.Fatalf("receipt=%+v narrative=%q", receipt, result.Narrative)
			}
			sheet := f.sheet()
			if f.hp() != 1 || sheet.MaxHP.Value != hp+gain || sheet.Proficiency.Value != 2+level/4 || f.number(`SELECT level FROM player_characters WHERE id=$1`, f.actor) != level+1 || f.number(`SELECT (stats->'custom'->>'keep')::int FROM player_characters WHERE id=$1`, f.actor) != 7 {
				t.Fatalf("sheet=%+v", sheet)
			}
			if p := f.previewIntent(intent); p.Available {
				t.Fatal("raised twice")
			}
		})
	}
}

// #1095 qualifies isolated rows. Each fixture can advance once, so exercise
// each adjacent transition independently, including the final level cap.
func TestIntegrationRogueLevelRows(t *testing.T) {
	for level := 1; level <= 20; level++ {
		t.Run(fmt.Sprint(level), func(t *testing.T) {
			f := newResourceTable(t, "rogue", level, 10)
			sheet := f.sheet()
			if srd521.RogueLevel(sheet) != level || sheet.MaxHP.Value != 10+7*(level-1) || sheet.Proficiency.Value != 2+(level-1)/4 || sheet.Progression.LevelXP != classLevelXP[level] {
				t.Fatalf("wrong saved Rogue row %d: %+v", level, sheet.Progression)
			}
			intent := game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: "fixed"}
			if level == 20 {
				if f.previewIntent(intent).Available {
					t.Fatal("offered level 21")
				}
				return
			}
			f.exec("UPDATE player_characters SET experience=$2 WHERE id=$1", f.actor, classLevelXP[level+1]-1)
			if f.previewIntent(intent).Available {
				t.Fatal("offered advancement one XP early")
			}
			f.exec("UPDATE player_characters SET experience=$2 WHERE id=$1", f.actor, classLevelXP[level+1])
			before := campaignSnapshot(t, f.campaign)
			p := f.previewIntent(intent)
			terminal, err := f.featureEngine().PreviewAdvancement(t.Context(), f.campaign, "fixed")
			f.must(err)
			if !p.Available || !reflect.DeepEqual(p, terminal) || campaignSnapshot(t, f.campaign) != before {
				t.Fatalf("inconsistent Rogue preview: web=%+v terminal=%+v", p, terminal)
			}
			request := f.request(p, uuid.Nil)
			f.rollsBack(request, nil, actionStages...)
			request, result := f.races(request)
			f.replays(request, result)
			r := receiptAs[srd521.AdvancementReceipt](t, result)
			after := f.sheet()
			if r.Class != "rogue" || r.LevelAfter != level+1 || r.HPGain != 7 || srd521.RogueLevel(after) != level+1 || after.Proficiency.Value != 2+level/4 || after.MaxHP.Value != sheet.MaxHP.Value+7 || f.hp() != sheet.MaxHP.Value || f.previewIntent(intent).Available {
				t.Fatalf("saved advancement: %+v", r)
			}
		})
	}
}
