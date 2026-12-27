//go:build integration

package handlers_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func sleight(entry string) game.ActionIntent {
	return game.ActionIntent{Kind: combat.EncounterSleight, EntryID: entry}
}

// rules answers the scene form of a task.
func (f *featureTable) rules(task string, answers game.SceneAnswers) error {
	f.t.Helper()
	s := sceneTable{ruledTable: ruledTable{f}, names: map[string]uuid.UUID{"foe": f.target}}
	form := s.form(game.SceneSubject{Spell: game.SceneSleight, Choice: task})
	if form == nil {
		f.t.Fatalf("%s: no form", task)
	}
	return s.answer(form, answers)
}

func fastHands(task string) string { return task + ":" + srd521.FastHandsEntry }

func strongbox(dc string) game.SceneAnswers {
	a := game.SceneAnswers{"what": {"the strongbox"}, "possible": {"yes"}}
	if dc != "" {
		a["dc"] = []string{dc}
	}
	return a
}

// A lock in a fight (#1126, #1138): the storyteller says what it is and how hard, 14 fails and
// 15 opens it, anyone uses the Utilize action and a Thief the Bonus Action.
func TestIntegrationPickALockInAFight(t *testing.T) {
	f := jumper(t, true)
	f.refused(sleight(srd521.PickLock), "In a fight only.")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(sleight(srd521.PickLock), "needs Thieves' Tools that you carry")
	f.item("Thieves' Tools", `{"srd521_id":"thieves-tools"}`, false)
	f.refused(sleight("knock"), "Choose to pick a lock")

	p := f.offered(sleight(srd521.PickLock))
	if p.Available || p.SceneForm == nil || !p.SceneForm.Needed || !strings.Contains(p.Reason, "storyteller has to say first") {
		t.Fatalf("%+v", p)
	}
	if err := f.rules(srd521.PickLock, strongbox("")); err == nil {
		t.Fatal("a lock without a DC")
	}
	f.must(f.rules(srd521.PickLock, game.SceneAnswers{"what": {"the strongbox"}, "possible": {"no"}, "why": {"The key broke off in it."}}))
	f.refused(sleight(srd521.PickLock), "You can't do that now: The key broke off in it.")
	f.must(f.rules(srd521.PickLock, strongbox("15")))

	// Dexterity +3 and the tools' +2. The player reads no DC.
	before := campaignSnapshot(t, f.campaign)
	p = f.offered(sleight(srd521.PickLock))
	if !p.Available || p.SceneForm == nil || p.SceneForm.Needed || p.Modifier == nil || p.Modifier.Value != 5 || p.Costs[0].ResourceID != "utilize-action" || p.TargetChoice != "" || before != campaignSnapshot(t, f.campaign) {
		t.Fatalf("%+v", p)
	}
	has(t, strings.Join(p.Options, " "), "Pick a lock: the strongbox.", "only the storyteller knows")
	for _, field := range p.SceneForm.Fields {
		if field.ID == "dc" && len(field.Value) > 0 {
			t.Fatalf("the form shows the DC: %+v", field)
		}
	}

	request := f.request(p, uuid.Nil)
	f.rollsBack(request, []int{9}, actionStages[1:]...)
	request, result := f.races(request, 9)
	f.replays(request, result)
	has(t, result.Narrative, "Pick a lock: Dexterity (Sleight of Hand) total 14; the lock stays shut (the strongbox).")
	r := receiptAs[engine.SleightReceipt](t, result)
	if r.Check.Outcome != "failure" || r.Check.DC != nil || r.FastHands || r.What != "the strongbox" {
		t.Fatalf("%+v", r)
	}
	f.refused(sleight(srd521.PickLock), "")

	// Another try at the same lock keeps its DC, now with Fast Hands.
	p = f.offered(sleight(fastHands(srd521.PickLock)))
	if !p.Available || p.Costs[0].ResourceID != "bonus-action" {
		t.Fatalf("%+v", p)
	}
	request = f.request(p, uuid.Nil)
	f.rollsBack(request, []int{10}, actionStages...)
	request, result = f.races(request, 10)
	f.replays(request, result)
	has(t, result.Narrative, "Fast Hands, Pick a lock: Dexterity (Sleight of Hand) total 15; the lock opens (the strongbox).")
	if budget := f.encounter().Budget; budget.Action || budget.BonusAction {
		t.Fatalf("budget %+v", budget)
	}
	// What is done with is asked about anew.
	if p = f.offered(sleight(srd521.PickLock)); p.Available || p.SceneForm == nil || !p.SceneForm.Needed || len(p.SceneForm.Fields[0].Value) != 0 {
		t.Fatalf("%+v", p)
	}
}

// A pocket needs no tools, and a foe that has moved is asked about again.
func TestIntegrationPickAPocketInAFight(t *testing.T) {
	f := jumper(t, false)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(sleight(fastHands(srd521.PickPocket)), "Fast Hands needs a Thief")
	pocket := game.SceneAnswers{"from": {"foe"}, "what": {"a silver key"}, "possible": {"yes"}, "dc": {"13"}}
	f.must(f.rules(srd521.PickPocket, pocket))
	p := f.offered(sleight(srd521.PickPocket))
	name := f.foe().Name
	if !p.Available || p.Modifier.Value != 3 {
		t.Fatalf("%+v", p)
	}
	has(t, strings.Join(p.Options, " "), "Pick a pocket: a silver key, from "+name+".")

	closer := func(feet int) {
		f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
			e.Space.DistanceFeet = &feet
			return nil
		})
	}
	closer(10)
	if p = f.offered(sleight(srd521.PickPocket)); p.Available || p.SceneForm != nil || p.Reason != "No enemy is within 5 feet of you." {
		t.Fatalf("a pocket at 10 feet: %+v", p)
	}
	closer(0)
	f.refused(sleight(srd521.PickPocket), "storyteller has to say first")
	delete(pocket, "dc")
	f.must(f.rules(srd521.PickPocket, pocket))
	taken := f.act(combat.EncounterSleight, srd521.PickPocket, uuid.Nil, 10)
	has(t, taken.Narrative, "total 13; you take this from "+name+": a silver key.")
}

// A failed check waits for a feature that acts on it, and Guidance adds its die.
func TestIntegrationSleightWaitsForAFeature(t *testing.T) {
	for _, c := range []struct {
		choice string
		faces  []int
		want   string
		stages [][2]string
	}{{srd521.RollInspiration, []int{4}, "the trap is disarmed", actionStages}, {srd521.RollAccept, nil, "the trap stays armed", actionStages[1:]}} {
		f := jumper(t, true)
		f.holdDie()
		f.item("Thieves' Tools", `{"srd521_id":"thieves-tools"}`, false)
		f.act(combat.EncounterStart, "", f.target, 18, 1)
		f.must(f.rules(srd521.DisarmTrap, game.SceneAnswers{"what": {"the dart trap"}, "possible": {"yes"}, "dc": {"15"}}))
		tried := f.act(combat.EncounterSleight, fastHands(srd521.DisarmTrap), uuid.Nil, 8)
		has(t, tried.Narrative, "your Dexterity (Sleight of Hand) check (total 13) fails")
		f.refused(sleight(srd521.DisarmTrap), combat.RollWaitingReason)
		if p := f.offered(sleight(srd521.DisarmTrap)); p.SceneForm != nil {
			t.Fatal("the storyteller can change the answer while the failed check waits")
		}
		f.waits("Your Sleight of Hand check failed (total 13).", "Add your Bardic Inspiration die", "Accept the failure")
		request := f.request(f.previewIntent(rollChoice(c.choice)), uuid.Nil)
		f.rollsBack(request, c.faces, c.stages...)
		request, result := f.races(request, c.faces...)
		f.replays(request, result)
		has(t, result.Narrative, "Fast Hands, Disarm a trap", c.want+" (the dart trap)")
		if f.playerActor().Roll != nil {
			t.Fatal("the choice still waits")
		}
		if raw, _ := json.Marshal(result); strings.Contains(string(raw), game.SleightKey) {
			t.Fatal("the result names the private answer")
		}
	}
}

// The Thief's sheet lists the Fast Hands uses; another Rogue's has none.
func TestIntegrationFastHandsOnTheSheet(t *testing.T) {
	for thief, want := range map[bool]int{true: 3, false: 0} {
		f := jumper(t, thief)
		listed := slices.DeleteFunc(slices.Clone(f.sheet().ClassActions), func(a srd521.ClassAction) bool { return a.Kind != combat.EncounterSleight })
		if len(listed) != want {
			t.Errorf("thief %v: %+v", thief, listed)
		}
	}
}
