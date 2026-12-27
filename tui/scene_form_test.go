package tui

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

type sceneTUIFixture struct {
	rulingMock
	form  *game.SceneForm
	asked []game.SceneSubject
	saved []game.SceneRulingRequest
	told  []game.SceneAskRequest
	fail  error
}

func (f *sceneTUIFixture) RulingScene(ctx context.Context, campaign, owner, actor uuid.UUID) (*game.RulingScene, error) {
	s, err := f.rulingMock.RulingScene(ctx, campaign, owner, actor)
	if err == nil {
		s.LiveAreas = []game.SceneForm{{SceneSubject: game.SceneSubject{Spell: "guardian-of-faith", Choice: "live"}, Title: "Who is near your Guardian of Faith now"}, *f.form}
	}
	return s, err
}

func (f *sceneTUIFixture) SceneForm(_ context.Context, _, _ uuid.UUID, s game.SceneSubject) (*game.SceneForm, error) {
	f.asked = append(f.asked, s)
	if s.Spell != "web" {
		return nil, nil
	}
	return f.form, nil
}

func (f *sceneTUIFixture) DeclareScene(_ context.Context, _, _ uuid.UUID, r game.SceneRulingRequest) error {
	f.saved = append(f.saved, r)
	return f.fail
}

func (f *sceneTUIFixture) AskScene(_ context.Context, _, _ uuid.UUID, r game.SceneAskRequest) error {
	f.told = append(f.told, r)
	return f.fail
}

func (f *sceneTUIFixture) PreviewSpellCohort(context.Context, uuid.UUID, string, int) (*game.ActionPreview, error) {
	return &game.ActionPreview{Reason: "Nobody said who stands in the area.", SceneForm: f.form}, nil
}

func (f *sceneTUIFixture) ConfirmAction(context.Context, uuid.UUID, engine.PreparedAction) (*engine.TurnResult, error) {
	return nil, engine.ErrActionRefresh
}

func TestTUIOwnerAnswersTheSceneOfASpell(t *testing.T) {
	here := []game.SceneOption{{ID: "bones", Label: "Bones", Detail: "20 feet from you"}, {ID: "rattle", Label: "Rattle"}}
	f := &sceneTUIFixture{rulingMock: rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}, form: &game.SceneForm{
		SceneSubject: game.SceneSubject{Spell: "web", SlotLevel: 2}, Title: "Who is in the area of Web", Help: "Say who stands in it.", Revision: "r1", Needed: true,
		Fields: []game.SceneField{
			{ID: "inside", Label: "Creatures in the area", Kind: game.SceneMany, Options: here, Value: []string{"rattle"}},
			{ID: "half", Label: "Behind Half Cover", Kind: game.SceneMany, Within: "inside", Options: here},
			{ID: "anchor", Label: "What holds the webs", Kind: game.SceneOne, Options: []game.SceneOption{{ID: "walls", Label: "Two walls"}, {ID: "nothing", Label: "Nothing"}}},
			{ID: "feet", Label: "Distance", Kind: game.SceneNumber, Max: 60, Optional: true},
			{ID: "note", Label: "Note", Kind: game.SceneText, Max: 40, Optional: true},
			{ID: "kind", Label: "What Bones is", Kind: game.SceneText, Max: 40, When: &game.SceneWhen{Field: "inside", Option: "bones"}},
		},
	}}
	f.form.Actor, f.form.Location = f.actor, f.from
	u := newExplorationTUI(t, &f.explorationMock)
	u.a.engine = f
	u.a.campaign.CreatedBy = db.ToPgUUID(f.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"

	// The view wraps long lines.
	shows := func(want string) {
		t.Helper()
		seen := strings.Join(strings.Fields(strings.ReplaceAll(u.a.narrativeView().View(), "│", " ")), " ")
		if !strings.Contains(seen, want) {
			t.Fatalf("missing %q:\n%s", want, seen)
		}
	}

	// Someone who doesn't own the campaign gets no hint.
	u.send("/spell web slot=2")
	if strings.Contains(u.a.narrativeView().View(), "/gm scene") {
		t.Fatal("a player was asked to rule")
	}
	u.a.enableRulings(f.owner)
	u.send("/gm")
	shows("Who is near your Guardian of Faith now: /gm scene guardian-of-faith:live.")
	shows("Who is in the area of Web: /gm scene web slot=2.")
	u.send("/gm answer 1=1")
	shows("Load the questions first with /gm scene.")
	u.send("/gm scene fly slot=0")
	u.send("/gm scene fly")
	shows("That asks nothing about the scene here.")
	u.send("/spell web slot=2")
	shows("As the campaign owner you can answer what this needs to know about the scene: /gm scene.")
	u.send("/gm scene")
	shows("1. Creatures in the area (any of): 1 Bones (20 feet from you), 2 Rattle. Now: Rattle.")
	shows("2. Behind Half Cover (any of), among those chosen for 1: 1 Bones (20 feet from you), 2 Rattle.")
	shows("4. Distance (0 to 60).")
	shows("6. What Bones is (up to 40 characters), if you choose 1 for 1.")
	if want := []game.SceneSubject{{Spell: "fly"}, {Spell: "web", SlotLevel: 2}}; !reflect.DeepEqual(f.asked, want) {
		t.Fatalf("asked %+v", f.asked)
	}
	// An item that changes the size of the area is named with the spell.
	item := uuid.New()
	u.send("/gm scene fly item=nothing")
	u.send("/gm scene fly slot=3 item=" + item.String())
	if last := f.asked[len(f.asked)-1]; len(f.asked) != 3 || last != (game.SceneSubject{Spell: "fly", SlotLevel: 3, Item: item}) {
		t.Fatalf("asked %+v", f.asked)
	}
	if got := sceneCommand(f.asked[2]); got != "/gm scene fly slot=3 item="+item.String() {
		t.Fatalf("command %q", got)
	}
	// So is the companion whose space the spell is cast from.
	u.send("/gm scene fly from=nobody")
	u.send("/gm scene fly slot=3 item=" + item.String() + " from=" + item.String())
	if last := f.asked[len(f.asked)-1]; len(f.asked) != 4 || last != (game.SceneSubject{Spell: "fly", SlotLevel: 3, Item: item, From: item}) {
		t.Fatalf("asked %+v", f.asked)
	}
	if got := sceneCommand(f.asked[3]); got != "/gm scene fly slot=3 item="+item.String()+" from="+item.String() {
		t.Fatalf("command %q", got)
	}
	u.send("/gm scene web slot=2")

	for bad, why := range map[string]string{
		"/gm answer":              "Those answers don't fit",
		"/gm answer 1=3; 3=1":     "Those answers don't fit",
		"/gm answer 7=1":          "Those answers don't fit",
		"/gm answer 1=1; 3=1":     "What Bones is: write 1 to 40 characters on one line.",
		"/gm answer 3=1; 3=2":     "Those answers don't fit",
		"/gm answer 1=2":          "What holds the webs: choose one.",
		"/gm answer 3=1; 4=61":    "Distance: give a whole number from 0 to 60.",
		"/gm answer 3=1,2":        "What holds the webs: choose one.",
		"/gm answer 3=1; 4=2; no": "Those answers don't fit",
	} {
		u.send(bad)
		shows(why)
		u.send("/confirm-gm")
	}
	u.send("/gm answer 1=1; 2=1,2; 3=1; 5=Sticky; and old; 6=Skeleton")
	shows("Creatures in the area: Bones")
	shows("Note: Sticky; and old What Bones is: Skeleton")
	if len(f.saved) != 0 {
		t.Fatalf("saved without confirmation: %+v", f.saved)
	}
	u.send("/confirm-gm")
	shows("GM ruling recorded.")
	// Half Cover holds only for a creature that is inside.
	want := game.SceneRulingRequest{SceneSubject: f.form.SceneSubject, Actor: f.actor, Location: f.from, Revision: "r1",
		Values: game.SceneAnswers{"inside": {"bones"}, "half": {"bones"}, "anchor": {"walls"}, "feet": nil, "note": {"Sticky; and old"}, "kind": {"Skeleton"}}}
	if len(f.saved) != 1 || !reflect.DeepEqual(f.saved[0], want) {
		t.Fatalf("saved %+v", f.saved)
	}

	// "None" can be an answer in words. Elsewhere it leaves a question blank.
	u.send("/gm scene web slot=2")
	u.send("/gm answer 1=none; 3=1; 5=None")
	shows("Creatures in the area: none")
	shows("Note: None")
	u.send("/cancel-gm")

	// What isn't answered keeps its present value, and a refusal says why.
	f.fail = engine.RulingRefusal{Reason: "The scene changed. Refresh and rule again.", Conflict: true}
	u.send("/gm scene web slot=2")
	u.send("/gm answer 3=2; 6=Skeleton")
	u.send("/confirm-gm")
	shows("Ruling refused, and nothing was recorded. The scene changed.")
	if got := f.saved[1].Values["inside"]; !reflect.DeepEqual(got, []string{"rattle"}) {
		t.Fatalf("kept %v", got)
	}
	if got := f.saved[1].Values["kind"]; got != nil {
		t.Fatalf("answered a question that wasn't asked: %v", got)
	}
}

func TestTUIStorytellerAnswersTheScene(t *testing.T) {
	f := &sceneTUIFixture{rulingMock: rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}, form: &game.SceneForm{
		SceneSubject: game.SceneSubject{Spell: "web", SlotLevel: 2}, Title: "Who is in the area of Web", Revision: "r1", Needed: true,
		Fields: []game.SceneField{{ID: "inside", Label: "Creatures in the area", Kind: game.SceneMany}},
	}}
	f.form.Actor, f.form.Location = f.actor, f.from
	u := newExplorationTUI(t, &f.explorationMock)
	u.a.engine = f
	u.a.campaign.CreatedBy = db.ToPgUUID(f.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(f.owner)
	shows := func(want string) {
		t.Helper()
		seen := strings.Join(strings.Fields(strings.ReplaceAll(u.a.narrativeView().View(), "│", " ")), " ")
		if !strings.Contains(seen, want) {
			t.Fatalf("missing %q:\n%s", want, seen)
		}
	}
	asked := func(n int, want game.SceneAskRequest) {
		t.Helper()
		want.SceneRulingRequest = game.SceneRulingRequest{SceneSubject: f.form.SceneSubject, Actor: f.actor, Location: f.from, Revision: "r1", Values: want.Values}
		if len(f.told) != n || !reflect.DeepEqual(f.told[n-1], want) {
			t.Fatalf("asked %+v", f.told)
		}
	}

	u.send("/gm ask")
	shows("Load the questions first with /gm scene.")
	// A preview is enough to ask about.
	u.send("/spell web slot=2")
	shows("Or have the storyteller answer: /gm ask, then what you are trying to do if you like.")
	f.fail = engine.ErrSceneUnanswered
	u.send("/gm ask")
	shows("The storyteller gave no usable answer.")
	asked(1, game.SceneAskRequest{})
	f.fail = nil
	u.send("/gm ask Catch both; mind the altar")
	shows("The storyteller answered. Preview the action again.")
	asked(2, game.SceneAskRequest{Note: "Catch both; mind the altar"})
	u.send("/gm ask again")
	if len(f.told) != 2 {
		t.Fatal("asked about a form that was answered")
	}

	// The player's own part goes along by number.
	f.form.Fields = []game.SceneField{
		{ID: "corpse", Player: true, Label: "The corpse", Kind: game.SceneOne, Options: []game.SceneOption{{ID: "guard", Label: "Guard"}}},
		{ID: "question", Player: true, Label: "Question 1", Kind: game.SceneText, Max: 80},
		{ID: "answer", Label: "Answer 1", Kind: game.SceneText, Max: 80, Optional: true},
	}
	u.send("/gm scene web slot=2")
	shows("2. Question 1 (yours) (up to 80 characters).")
	shows("Or answer only the questions marked yours, and the storyteller answers the rest: /gm ask NUMBER=ANSWER; NUMBER=ANSWER.")
	u.send("/gm ask Who did it?")
	shows("Those answers don't fit the questions.")
	u.send("/gm ask 1=1; 2=Who did it?")
	asked(3, game.SceneAskRequest{SceneRulingRequest: game.SceneRulingRequest{Values: game.SceneAnswers{"corpse": {"guard"}, "question": {"Who did it?"}, "answer": nil}}})

	// A form can ask only the player.
	f.form.Fields = f.form.Fields[:2]
	u.send("/gm scene web slot=2")
	shows("The questions are yours alone: /gm answer NUMBER=ANSWER; NUMBER=ANSWER.")
}

func (f *sceneTUIFixture) PreviewPack(context.Context, uuid.UUID, uuid.UUID) (*game.ActionPreview, error) {
	return nil, engine.ErrActionRefresh
}

func (f *sceneTUIFixture) PreviewHeldSummons(_ context.Context, _, gem uuid.UUID) (*game.ActionPreview, error) {
	return &game.ActionPreview{Reason: "The Iron Chain isn't among your things.", SceneForm: f.form, Intent: game.ActionIntent{Kind: srd521.ItemUse, EntryID: gem.String() + game.InstantSummonsCrushSuffix}}, nil
}

// A crushed sapphire asks who has the object, and the terminal says how to answer.
func TestTUIAsksWhoHasAMarkedObject(t *testing.T) {
	gem := uuid.New()
	f := &sceneTUIFixture{rulingMock: rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}, form: &game.SceneForm{
		SceneSubject: game.SceneSubject{Spell: srd521.InstantSummonsSpell, Choice: srd521.SummonsCrush, Item: gem}, Title: "Who has the Iron Chain", Needed: true,
		Fields: []game.SceneField{{ID: "held", Label: "Does another creature hold it?", Kind: game.SceneOne, Options: []game.SceneOption{{ID: "yes", Label: "Yes"}, {ID: "no", Label: "No"}}}},
	}}
	u := newExplorationTUI(t, &f.explorationMock)
	u.a.engine = f
	u.a.campaign.CreatedBy = db.ToPgUUID(f.owner)
	u.a.campaign.Status, u.a.campaign.RulesVersion = "active", "srd-5.2.1"
	u.a.enableRulings(f.owner)
	u.send("/crush-summons " + gem.String())
	seen := strings.Join(strings.Fields(strings.ReplaceAll(u.a.narrativeView().View(), "│", " ")), " ")
	for _, want := range []string{"The Iron Chain isn't among your things.", "you can answer what this needs to know about the scene: /gm scene."} {
		if !strings.Contains(seen, want) {
			t.Fatalf("missing %q:\n%s", want, seen)
		}
	}
	if g := u.a.records.gm; g.asked != f.form.SceneSubject || u.a.records.pack != nil {
		t.Fatalf("%+v", g.asked)
	}
}
