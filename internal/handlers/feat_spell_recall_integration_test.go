//go:build integration

package handlers_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// newRecallEnv is a level 19 Cleric of the feat selection fixture: Magic
// Initiate (Cleric list, Wisdom), four Ability Score Improvements and the
// given Epic Boon at level 19, holding every slot its table gives.
func newRecallEnv(t *testing.T, boon string) *circleEnv {
	t.Helper()
	e := newInitiateEnv(t, func(build map[string]any) {
		build["hit_dice"] = 19
		fixture := build["feat_selection"].(map[string]any)
		fixture["species"] = ""
		fixture["feats"] = []map[string]any{
			{"grant": "background", "feat": "magic-initiate", "magic_initiate": map[string]any{"list": "cleric", "ability": "wisdom", "cantrips": []string{"sacred-flame", "guidance"}, "spell": "cure-wounds"}},
			{"grant": "level-4", "feat": "ability-score-improvement", "increases": map[string]int{"wisdom": 2}},
			{"grant": "level-8", "feat": "ability-score-improvement", "increases": map[string]int{"wisdom": 2}},
			{"grant": "level-12", "feat": "ability-score-improvement", "increases": map[string]int{"wisdom": 2}},
			{"grant": "level-16", "feat": "ability-score-improvement", "increases": map[string]int{"intelligence": 1, "charisma": 1}},
			{"grant": "level-19", "feat": boon, "increases": map[string]int{"wisdom": 1}},
		}
		build["casting"].(map[string]any)["spell_cohort"].(map[string]any)["slots"] = []int{4, 3, 3, 3, 3, 2, 1, 1, 1}
	})
	e.exec(`UPDATE player_characters SET level=19,hp=10,max_hp=136,experience=305000 WHERE id=$1`, e.mira)
	return e
}

func (e *circleEnv) slotLedger() string {
	e.t.Helper()
	return e.scalar(`SELECT stats#>>'{srd521,casting,spell_cohort,slots}' FROM player_characters WHERE id=$1`, e.mira)
}

// #399: each cast with a level 1 to 4 slot rolls a d4 at confirmation; the
// slot is kept only when it shows the slot's level. The die is saved in the
// receipt, so a retry never rolls again.
func TestIntegrationBoonOfSpellRecall(t *testing.T) {
	e := newRecallEnv(t, srd521.FeatBoonOfSpellRecall)
	sheet := e.sheetOf(e.mira)
	if !srd521.HasFeat(sheet, srd521.FeatBoonOfSpellRecall) || sheet.Abilities["wisdom"].Score != 21 || sheet.Spellcasting == nil {
		t.Fatalf("sheet: %+v", sheet.Abilities["wisdom"])
	}

	// The preview rolls nothing, writes nothing and says what confirming does.
	before := campaignSnapshot(t, e.campaign)
	p := e.prepare(e.spell("cure-wounds", 3))
	if !p.Available || e.dice.calls != 0 || campaignSnapshot(t, e.campaign) != before || !strings.Contains(strings.Join(p.Options, " "), "Boon of Spell Recall: confirming rolls a d4; if it shows 3") {
		t.Fatalf("preview: %+v", p)
	}
	if p := e.prepare(e.spell("cure-wounds", 5)); !p.Available || strings.Contains(strings.Join(p.Options, " "), "Spell Recall") {
		t.Fatalf("level 5 preview: %+v", p)
	}

	// A d4 of 3 on a level 3 slot keeps it; the dice are the d4 first, then
	// the spell's own.
	e.dice.queue = []int{3}
	calls := e.dice.calls
	request := e.request(e.spell("cure-wounds", 3), e.mira)
	kept := receiptAs[srd521.CohortCastReceipt](t, e.confirmTwice(request))
	if kept.Recall == nil || *kept.Recall != (srd521.SpellRecallRoll{Die: 3, SlotLevel: 3, Retained: true}) || kept.SlotsBefore != kept.SlotsAfter || e.slotLedger() != "[4, 3, 3, 3, 3, 2, 1, 1, 1]" || e.dice.calls != calls+1+len(kept.Dice) {
		t.Fatalf("kept: %+v slots %s calls %d", kept, e.slotLedger(), e.dice.calls-calls)
	}
	if !strings.Contains(kept.Reason, "the level 3 slot is not expended") {
		t.Fatalf("reason: %s", kept.Reason)
	}

	// A d4 of 2 spends it, once.
	e.dice.queue = []int{2}
	spent := receiptAs[srd521.CohortCastReceipt](t, e.confirmTwice(e.request(e.spell("cure-wounds", 3), e.mira)))
	if spent.Recall == nil || *spent.Recall != (srd521.SpellRecallRoll{Die: 2, SlotLevel: 3, Retained: false}) || spent.SlotsBefore-spent.SlotsAfter != 1 || e.slotLedger() != "[4, 3, 2, 3, 3, 2, 1, 1, 1]" {
		t.Fatalf("spent: %+v slots %s", spent, e.slotLedger())
	}
	// The sheet shows the slot the ledger holds.
	if got := e.sheetOf(e.mira); !strings.Contains(e.encode(got.Resources), `"spell-slot-3"`) {
		t.Fatalf("resources: %+v", got.Resources)
	}

	// Level 1 and level 4 slots take the same die; a d4 of 4 keeps level 4.
	e.dice.queue = []int{1}
	one := e.cast("cure-wounds", 1, e.mira)
	e.dice.queue = []int{4}
	four := e.cast("cure-wounds", 4, e.mira)
	if one.Recall == nil || !one.Recall.Retained || four.Recall == nil || !four.Recall.Retained || e.slotLedger() != "[4, 3, 2, 3, 3, 2, 1, 1, 1]" {
		t.Fatalf("level 1 and 4: %+v %+v slots %s", one.Recall, four.Recall, e.slotLedger())
	}

	// No refund roll for a slot of level 5 or higher, a cantrip or the free
	// casting of Magic Initiate.
	for _, tc := range []struct {
		entry string
		slot  int
		cost  string
	}{
		{"cure-wounds", 5, "[4, 3, 2, 3, 2, 2, 1, 1, 1]"},
		{"cure-wounds", 9, "[4, 3, 2, 3, 2, 2, 1, 1, 0]"},
		{"cure-wounds:initiate-cleric", 1, "[4, 3, 2, 3, 2, 2, 1, 1, 0]"},
	} {
		calls = e.dice.calls
		r := e.cast(tc.entry, tc.slot, e.mira)
		if r.Recall != nil || e.slotLedger() != tc.cost || e.dice.calls != calls+len(r.Dice) {
			t.Fatalf("%s at %d: %+v slots %s calls %d", tc.entry, tc.slot, r.Recall, e.slotLedger(), e.dice.calls-calls)
		}
	}
	rival := e.creature("Ogre", 100, 30, "none")
	if r := e.cast("sacred-flame", 0, rival); r.Recall != nil || r.SlotLevel != 0 || e.slotLedger() != "[4, 3, 2, 3, 2, 2, 1, 1, 0]" {
		t.Fatalf("cantrip: %+v", r)
	}
}

// Without the boon a cast spends its slot and rolls nothing extra.
func TestIntegrationSpellRecallNeedsTheBoon(t *testing.T) {
	e := newRecallEnv(t, "boon-of-truesight")
	if p := e.prepare(e.spell("cure-wounds", 3)); !p.Available || strings.Contains(strings.Join(p.Options, " "), "Spell Recall") {
		t.Fatalf("preview: %+v", p)
	}
	e.dice.queue = []int{3}
	calls := e.dice.calls
	r := e.cast("cure-wounds", 3, e.mira)
	if r.Recall != nil || r.SlotsBefore-r.SlotsAfter != 1 || e.slotLedger() != "[4, 3, 2, 3, 3, 2, 1, 1, 1]" || e.dice.calls != calls+len(r.Dice) {
		t.Fatalf("cast: %+v slots %s", r, e.slotLedger())
	}
}

// A failure at any write rolls the slot, the die and the receipt back
// together, and two racing confirmations commit once.
func TestIntegrationBoonOfSpellRecallRollsBackAndRaces(t *testing.T) {
	e := newRecallEnv(t, srd521.FeatBoonOfSpellRecall)
	e.dice.queue = []int{3}
	request := e.request(e.spell("cure-wounds", 3), e.mira)
	before := campaignSnapshot(t, e.campaign)
	for _, stage := range [][2]string{{"player_characters", "UPDATE"}, {"turn_attempts", "INSERT"}, {"session_logs", "INSERT"}} {
		e.dice.queue = []int{2}
		restore := rejectWrite(t, stage[0], stage[1])
		_, err := e.engine().ConfirmAction(context.Background(), e.campaign, request)
		restore()
		if err == nil || !strings.Contains(err.Error(), "injected stage failure") || campaignSnapshot(t, e.campaign) != before || e.slotLedger() != "[4, 3, 3, 3, 3, 2, 1, 1, 1]" {
			t.Fatalf("%v: %v slots %s", stage, err, e.slotLedger())
		}
	}

	// Two confirmations of the same preview with different action IDs: one
	// commits, the other is stale. The slot is spent once.
	e.dice.queue = nil
	e.dice.face = 2
	other := e.request(e.spell("cure-wounds", 3), e.mira)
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
	if (errs[0] == nil) == (errs[1] == nil) || e.slotLedger() != "[4, 3, 2, 3, 3, 2, 1, 1, 1]" {
		t.Fatalf("errors %v slots %s", errs, e.slotLedger())
	}
	// A conflicting retry (another action ID on the stale preview) is
	// refused with no change.
	saved := campaignSnapshot(t, e.campaign)
	again := request
	again.ActionID = uuid.New()
	if _, err := e.engine().ConfirmAction(context.Background(), e.campaign, again); err == nil || campaignSnapshot(t, e.campaign) != saved {
		t.Fatalf("a stale confirmation committed: %v", err)
	}
}

// #1193, #1198: a level 19 Sorcerer takes its four Ability Score Improvements
// one grant at a time, then an Epic Boon (Spell Recall, as it has the
// Spellcasting feature). Replay returns the saved receipt, a taken grant and a
// level the class has no grant at are refused, and nothing is chosen for it.
func TestIntegrationSorcererFeatGrantsAtClassLevels(t *testing.T) {
	// Level 19 Sorcerer, Constitution 15: 6 + 2 and eighteen levels of 4 + 2.
	c := newClassTable(t, "feat_selection.json", 19, 116, 305000, func(b map[string]any) {
		b["class"] = "sorcerer"
		fixture := b["feat_selection"].(map[string]any)
		fixture["background"], fixture["species"] = "", ""
	})
	if sheet := c.sheet(); len(sheet.FeatGrants) != 5 || sheet.FeatGrants[0].Grant != "level-4" || sheet.FeatGrants[4].Grant != "level-19" || sheet.FeatGrants[4].Feat != "" || sheet.FeatGrants[4].Unavailable == "" {
		t.Fatalf("grants: %+v", sheet.FeatGrants)
	}
	// No grant at level 5, none out of order, and no boon before its turn.
	for _, entry := range []string{"level-5/ability-score-improvement/charisma+2", "level-8/ability-score-improvement/charisma+2", "level-19/boon-of-spell-recall/charisma+1"} {
		if p := c.prepare(featIntent(entry)); p.Available {
			t.Fatalf("%s offered: %+v", entry, p)
		}
	}
	var first engine.PreparedAction
	for _, level := range []string{"level-4", "level-8", "level-12", "level-16"} {
		request := c.request(featIntent(level+"/ability-score-improvement/charisma+2"), uuid.Nil)
		if level == "level-4" {
			first = request
		}
		receipt := choiceReceipt(t, c.confirm(request))
		if receipt.Feat == nil || receipt.Feat.Grant != level || receipt.Feat.Feat != "ability-score-improvement" {
			t.Fatalf("%s: %+v", level, receipt)
		}
	}
	// The first grant is spent: its replay shows the saved receipt, a new
	// confirmation of it is refused.
	saved := campaignSnapshot(t, c.campaign)
	if replay := choiceReceipt(t, c.confirm(first)); replay.Feat.Grant != "level-4" || campaignSnapshot(t, c.campaign) != saved {
		t.Fatalf("replay: %+v", replay)
	}
	again := first
	again.ActionID = uuid.New()
	c.refused(again, engine.ErrActionRefresh)

	// The boon: the preview writes nothing, each write rolls back, the
	// confirmation commits and replays.
	boon := featIntent("level-19/boon-of-spell-recall/charisma+1")
	before := campaignSnapshot(t, c.campaign)
	request := c.request(boon, uuid.Nil)
	if campaignSnapshot(t, c.campaign) != before {
		t.Fatal("the preview wrote")
	}
	c.rollsBack(request, nil, [2]string{"player_characters", "UPDATE"}, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
	receipt := choiceReceipt(t, c.confirm(request))
	if receipt.Feat == nil || receipt.Feat.Feat != srd521.FeatBoonOfSpellRecall || receipt.Feat.ScoresAfter["charisma"] != 17 {
		t.Fatalf("boon: %+v", receipt.Feat)
	}
	sheet := c.sheet()
	if len(sheet.CreationChoices) != 0 || !srd521.HasFeat(sheet, srd521.FeatBoonOfSpellRecall) || sheet.Abilities["charisma"].Score != 17 {
		t.Fatalf("sheet: %+v", sheet.CreationChoices)
	}
}

// The boon needs the Spellcasting feature of the class itself.
func TestIntegrationSpellRecallRefusedWithoutSpellcasting(t *testing.T) {
	c := newClassTable(t, "feat_selection.json", 19, 156, 305000, func(b map[string]any) {
		fixture := b["feat_selection"].(map[string]any)
		fixture["background"], fixture["species"] = "acolyte", ""
		fixture["feats"] = []map[string]any{
			{"grant": "background", "feat": "magic-initiate", "magic_initiate": map[string]any{"list": "cleric", "ability": "wisdom", "cantrips": []string{"sacred-flame", "guidance"}, "spell": "cure-wounds"}},
			{"grant": "fighting-style", "feat": "defense"},
			{"grant": "level-4", "feat": "ability-score-improvement", "increases": map[string]int{"wisdom": 2}},
			{"grant": "level-6", "feat": "ability-score-improvement", "increases": map[string]int{"wisdom": 2}},
			{"grant": "level-8", "feat": "ability-score-improvement", "increases": map[string]int{"wisdom": 2}},
			{"grant": "level-12", "feat": "ability-score-improvement", "increases": map[string]int{"intelligence": 2}},
			{"grant": "level-14", "feat": "ability-score-improvement", "increases": map[string]int{"intelligence": 2}},
			{"grant": "level-16", "feat": "ability-score-improvement", "increases": map[string]int{"charisma": 2}},
		}
	})
	// A Fighter has no Spellcasting feature, and Magic Initiate gives none.
	for _, ability := range []string{"intelligence", "wisdom", "charisma"} {
		if p := c.prepare(featIntent("level-19/boon-of-spell-recall/" + ability + "+1")); p.Available {
			t.Fatalf("Spell Recall offered to a Fighter with Magic Initiate: %+v", p)
		}
	}
	if p := c.prepare(featIntent("level-19/boon-of-truesight/wisdom+1")); !p.Available {
		t.Fatalf("another boon: %+v", p)
	}
}
