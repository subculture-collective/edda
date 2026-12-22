//go:build integration

package handlers_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func (f *featureTable) fateSpent() bool {
	return f.number(`SELECT CASE WHEN COALESCE((stats#>>'{srd521,feat_selection,fate_spent}')::boolean,false) THEN 1 ELSE 0 END FROM player_characters WHERE id=$1`, f.actor) == 1
}

// #397: Improve Fate on a Wolf's hit. A level 19 Fighter (AC 11) with Boon of
// Fate; the Wolf bites at +4 from 5 feet.
func TestIntegrationBoonOfFateOnAFoesHit(t *testing.T) {
	f := newBoonEncounter(t, srd521.FeatBoonOfFate, "strength", nil)
	fate := game.ActionIntent{Kind: combat.EncounterFate, EntryID: srd521.FatePenalty}
	f.refused(fate, "No supported encounter")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	if sheet := f.sheet(); f.resources(sheet)[srd521.FateResource] != "1/1" || sheet.Abilities["strength"].Score != 21 {
		t.Fatalf("sheet: %v", f.resources(sheet))
	}
	f.refused(fate, "No eligible reaction is pending")

	// A miss is not answered.
	hp := f.hp()
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if f.encounter().Reaction.Pending != nil || f.hp() != hp {
		t.Fatalf("a miss opened a window: %+v", f.encounter().Reaction)
	}

	// d20 10 + 4 = 14 hits AC 11; the damage waits, nothing is spent, and only
	// the answer is taken.
	result := f.act(combat.EncounterEndTurn, "", uuid.Nil, 10, 3)
	e := f.encounter()
	if !e.FatePending() || e.Reaction.Pending.Fate.ArmorClass != 11 || e.Reaction.Pending.Fate.Attack.Total != 14 || f.hp() != hp || !e.Reaction.Available || f.fateSpent() || !strings.Contains(result.Narrative, "Use Improve Fate or decline it") {
		t.Fatalf("window: %+v hp %d %s", e.Reaction, f.hp(), result.Narrative)
	}
	f.refused(game.ActionIntent{Kind: combat.EncounterEndTurn}, "Choose Improve Fate or decline it")
	f.refused(game.ActionIntent{Kind: combat.EncounterReact, EntryID: uuid.NewString()}, "")
	for _, intent := range []game.ActionIntent{{Kind: combat.EncounterFate}, {Kind: combat.EncounterFate, EntryID: srd521.FateBonus}, {Kind: combat.EncounterFate, EntryID: srd521.FatePenalty, Ability: "wisdom"}} {
		f.refused(intent, "unavailable")
	}

	// The preview rolls and writes nothing, and costs the use, not the Reaction.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(fate)
	if !p.Available || !slices.Equal(p.Costs, []game.ActionCost{{ResourceID: srd521.FateResource, Amount: 1}}) || !strings.Contains(strings.Join(p.Options, " "), "subtracts the total from the attack roll; below 11 it misses") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)

	// A creature beyond 60 feet can't be answered: a changed distance refuses
	// the preview and the prepared request without a change.
	f.trusted(func(_ pgx.Tx, enc *combat.Encounter) error {
		far := 61
		enc.Space.DistanceFeet = &far
		return nil
	})
	f.refused(fate, "unavailable")
	stale := campaignSnapshot(t, f.campaign)
	if _, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, request); !errors.Is(err, engine.ErrActionRefresh) || campaignSnapshot(t, f.campaign) != stale {
		t.Fatalf("61 feet: %v", err)
	}
	f.trusted(func(_ pgx.Tx, enc *combat.Encounter) error {
		near := 5
		enc.Space.DistanceFeet = &near
		return nil
	})
	request = f.request(f.previewIntent(fate), uuid.Nil)

	// 2d4 (3, 2): 14 - 5 = 9 misses. Rollback at every write, two racing
	// confirmations, replay without a reroll.
	f.rollsBack(request, []int{3, 2}, actionStages...)
	request, result = f.races(request, 3, 2)
	r := receiptAs[srd521.FateReceipt](t, result)
	e = f.encounter()
	if r.Amount != 5 || r.Before != 14 || r.After != 9 || r.OutcomeAfter != "miss" || r.UsesAfter != 0 || f.hp() != hp || !f.fateSpent() || e.Reaction.Pending != nil || !e.Reaction.Available || !e.Active().Player || !strings.Contains(result.Narrative, "The hit becomes a miss") {
		t.Fatalf("receipt %+v hp %d %+v %s", r, f.hp(), e.Reaction, result.Narrative)
	}
	f.replays(request, result)
	if f.resources(f.sheet())[srd521.FateResource] != "0/1" {
		t.Fatal("the sheet still shows the use")
	}

	// The use is spent: the next hit lands at once.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 10, 3)
	if f.encounter().Reaction.Pending != nil || f.hp() >= hp {
		t.Fatalf("second use offered: %+v hp %d", f.encounter().Reaction, f.hp())
	}
}

// #397: rolling Initiative regains a spent use, and declining keeps it.
func TestIntegrationBoonOfFateDeclineAndInitiative(t *testing.T) {
	f := newBoonEncounter(t, srd521.FeatBoonOfFate, "strength", func(b map[string]any) {
		b["feat_selection"].(map[string]any)["fate_spent"] = true
	})
	if f.resources(f.sheet())[srd521.FateResource] != "0/1" {
		t.Fatal("spent use not shown")
	}
	// Rolling Initiative gives it back.
	p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart})
	if !strings.Contains(strings.Join(p.Options, " "), "Improve Fate: rolling Initiative regains its spent use.") {
		t.Fatalf("start preview: %+v", p)
	}
	result := f.roll(f.request(p, f.target), 18, 1)
	if f.fateSpent() || !strings.Contains(result.Narrative, "Improve Fate: its use is regained as you roll Initiative.") {
		t.Fatalf("initiative: %s", result.Narrative)
	}
	hp := f.hp()
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 10, 3)
	result = f.act(combat.EncounterDecline, "", uuid.Nil)
	if f.fateSpent() || f.hp() >= hp || !strings.Contains(result.Narrative, "Improve Fate declined") {
		t.Fatalf("decline: hp %d %s", f.hp(), result.Narrative)
	}
}

// #397: on a failed declared save Improve Fate adds 2d4; a completed Short Rest
// gives the use back.
func TestIntegrationBoonOfFateOnAFailedSave(t *testing.T) {
	f := newBoonEncounter(t, srd521.FeatBoonOfFate, "strength", nil)
	f.exec(`UPDATE player_characters SET hp=100 WHERE id=$1`, f.actor)
	f.declare(`{"id":"s1","ability":"constitution","dc":19,"dc_known":true,"on_success":"half","damage_type":"fire","dice_count":2,"die_sides":6}`)
	p := f.previewIntent(game.ActionIntent{Kind: srd521.SaveDamageResolve, EntryID: "s1"})
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "until you choose Improve Fate") {
		t.Fatalf("save preview: %+v", p)
	}
	// 2d6 (6, 5); d20 6 + 8 = 14 fails DC 19 and waits.
	waiting := receiptAs[srd521.SaveDamageReceipt](t, f.roll(f.request(p, uuid.Nil), 6, 5, 6))
	if waiting.Outcome != "failure" || !slices.Equal(waiting.Waiting, []string{srd521.FailedSaveFate, srd521.FailedSaveAccept}) || f.hp() != 100 || !f.failedSaveWaits() {
		t.Fatalf("waiting: %+v", waiting)
	}
	choice := game.ActionIntent{Kind: srd521.FailedSaveChoice, EntryID: srd521.FailedSaveFate}
	before := campaignSnapshot(t, f.campaign)
	p = f.previewIntent(choice)
	if !p.Available || !slices.Equal(p.Costs, []game.ActionCost{{ResourceID: srd521.FateResource, Amount: 1}}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, []int{4, 1}, actionStages...)
	request, result := f.races(request, 4, 1)
	r := receiptAs[srd521.SaveDamageReceipt](t, result)
	// 14 + 5 = 19 succeeds: half of 11 is 5.
	if r.Outcome != "success" || r.Fate == nil || r.Fate.After != 19 || f.hp() != 95 || !f.fateSpent() || f.failedSaveWaits() {
		t.Fatalf("receipt: %+v hp %d", r, f.hp())
	}
	f.replays(request, result)

	// Spent: the next failure has no Improve Fate, so its damage applies at once.
	f.declare(`{"id":"s2","ability":"constitution","dc":19,"dc_known":true,"on_success":"half","damage_type":"fire","dice_count":2,"die_sides":6}`)
	f.act(srd521.SaveDamageResolve, "s2", uuid.Nil, 6, 5, 6)
	if f.failedSaveWaits() || f.hp() != 84 {
		t.Fatalf("second failure: hp %d", f.hp())
	}
	// A completed Short Rest gives it back.
	request = f.request(f.previewIntent(game.ActionIntent{Kind: srd521.ShortRest}), uuid.Nil)
	f.rollsBack(request, nil, actionStages...)
	request, result = f.races(request)
	f.replays(request, result)
	rest := receiptAs[srd521.EffectReceipt](t, result)
	if f.fateSpent() || !slices.Contains(rest.Recovered, srd521.ResourceChange{ID: srd521.FateResource, Label: "Improve Fate", Before: 0, After: 1}) {
		t.Fatalf("rest: %+v", rest)
	}
}

// The class rows that give a feat through the shared selection: Barbarian
// #445/#460, Bard #520/#527, Cleric #568/#576, Fighter #740/#746, Monk
// #799/#815, Paladin #867/#876, Rogue #1110/#1124, Warlock #1492/#1495 and
// Wizard #1782. Each level 19 fixture (Constitution 15) confirms its first
// Ability Score Improvement grant and then an Epic Boon, with the preview
// writing nothing, rollback at every write and replay; a taken grant, a grant
// the class lacks and Spell Recall without Spellcasting are refused.
func TestIntegrationClassFeatGrantsAndEpicBoon(t *testing.T) {
	stages := [][2]string{{"player_characters", "UPDATE"}, {"turn_attempts", "INSERT"}, {"session_logs", "INSERT"}}
	for _, tc := range []struct {
		class        string
		maxHP        int
		improvements []string
		spellcasting bool
	}{
		{"barbarian", 176, []string{"level-4", "level-8", "level-12", "level-16"}, false},
		{"bard", 136, []string{"level-4", "level-8", "level-12", "level-16"}, true},
		{"cleric", 136, []string{"level-4", "level-8", "level-12", "level-16"}, true},
		{"fighter", 156, []string{"level-4", "level-6", "level-8", "level-12", "level-14", "level-16"}, false},
		{"monk", 136, []string{"level-4", "level-8", "level-12", "level-16"}, false},
		{"paladin", 156, []string{"level-4", "level-8", "level-12", "level-16"}, true},
		{"rogue", 136, []string{"level-4", "level-8", "level-10", "level-12", "level-16"}, false},
		{"warlock", 136, []string{"level-4", "level-8", "level-12", "level-16"}, false},
		{"wizard", 116, []string{"level-4", "level-8", "level-12", "level-16"}, true},
	} {
		t.Run(tc.class, func(t *testing.T) {
			c := newClassTable(t, "feat_selection.json", 19, tc.maxHP, 305000, func(b map[string]any) {
				b["class"] = tc.class
				fixture := b["feat_selection"].(map[string]any)
				fixture["background"], fixture["species"] = "", ""
				if tc.class == "fighter" || tc.class == "paladin" {
					fixture["feats"] = []map[string]any{{"grant": "fighting-style", "feat": "defense"}}
				}
			})
			for _, entry := range []string{"level-5/ability-score-improvement/charisma+2", tc.improvements[1] + "/ability-score-improvement/charisma+2", "level-19/boon-of-fate/charisma+1"} {
				if p := c.prepare(featIntent(entry)); p.Available {
					t.Fatalf("%s offered: %+v", entry, p)
				}
			}
			before := campaignSnapshot(t, c.campaign)
			first := c.request(featIntent(tc.improvements[0]+"/ability-score-improvement/charisma+2"), uuid.Nil)
			if campaignSnapshot(t, c.campaign) != before {
				t.Fatal("the preview wrote")
			}
			c.rollsBack(first, nil, stages...)
			if receipt := choiceReceipt(t, c.confirm(first)); receipt.Feat == nil || receipt.Feat.Grant != tc.improvements[0] || receipt.Feat.ScoresAfter["charisma"] != 10 {
				t.Fatalf("first grant: %+v", receipt.Feat)
			}
			saved := campaignSnapshot(t, c.campaign)
			if replay := choiceReceipt(t, c.confirm(first)); replay.Feat.Grant != tc.improvements[0] || campaignSnapshot(t, c.campaign) != saved {
				t.Fatalf("replay: %+v", replay)
			}
			again := first
			again.ActionID = uuid.New()
			c.refused(again, engine.ErrActionRefresh)
			for _, grant := range tc.improvements[1:] {
				c.confirm(c.request(featIntent(grant+"/ability-score-improvement/intelligence+1,wisdom+1"), uuid.Nil))
			}
			if p := c.prepare(featIntent("level-19/boon-of-spell-recall/charisma+1")); p.Available != tc.spellcasting {
				t.Fatalf("Spell Recall: %+v", p)
			}
			request := c.request(featIntent("level-19/boon-of-fate/charisma+1"), uuid.Nil)
			c.rollsBack(request, nil, stages...)
			if receipt := choiceReceipt(t, c.confirm(request)); receipt.Feat == nil || receipt.Feat.Feat != srd521.FeatBoonOfFate || receipt.Feat.ScoresAfter["charisma"] != 11 {
				t.Fatalf("boon: %+v", receipt.Feat)
			}
			sheet := c.sheet()
			if current, _ := srd521.FateUses(sheet); len(sheet.CreationChoices) != 0 || current != 1 || sheet.Abilities["charisma"].Score != 11 {
				t.Fatalf("sheet: %+v", sheet.CreationChoices)
			}
		})
	}
}

// A class record that took Boon of Fate regains and spends the same use.
func TestIntegrationBoonOfFateOnAClassRecord(t *testing.T) {
	f := newResourceTable(t, "fighter", 19, 11)
	f.spend(map[string]any{"fate_spent": true, "feats": []map[string]any{{"grant": "level-19", "feat": srd521.FeatBoonOfFate, "increases": map[string]int{"charisma": 1}}}})
	f.monkWolfFoe(5)
	uses := func(want string) {
		t.Helper()
		if got := f.resources(f.sheet())[srd521.FateResource]; got != want {
			t.Fatalf("Improve Fate %s, want %s", got, want)
		}
	}
	uses("0/1")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	uses("1/1")
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 3)
	f.act(combat.EncounterFate, srd521.FatePenalty, uuid.Nil, 4, 4)
	uses("0/1")
}
