//go:build integration

package handlers_test

import (
	"errors"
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

// gazer is a Warlock 20 with Gaze of Two Minds and these spells, in a fight beside the
// guard Mara and against Bram, 60 feet away.
func gazer(t *testing.T, spells ...string) sceneTable {
	t.Helper()
	s := storyMagicTable(t, "warlock")
	s.exec(`UPDATE player_characters SET hp=max_hp,stats=jsonb_set(stats,'{srd521,features,invocations}',
 (SELECT jsonb_agg(CASE WHEN i=n THEN to_jsonb($2::text) ELSE v END ORDER BY i) FROM
  (SELECT v,i,COUNT(*) OVER () AS n FROM jsonb_array_elements(stats#>'{srd521,features,invocations}') WITH ORDINALITY AS x(v,i)) y))
 WHERE id=$1 AND NOT stats#>'{srd521,features,invocations}' ? $2`, s.actor, srd521.FeatureGazeTwoMinds)
	for _, id := range spells {
		s.hold(id)
	}
	s.meets("Bram", "Mara")
	s.befriends(map[string]string{"Mara": "guard"})
	s.against(60, map[string]string{"Bram": "guard"})
	s.sturdy("Bram", "Mara")
	return s
}

// moveTo puts a creature feet away from the character, beside the others named.
func (s sceneTable) moveTo(name string, feet int, beside ...string) {
	s.t.Helper()
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		e.Place(s.names[name], feet)
		space := e.SpaceOf(s.names[name])
		space.Near = nil
		for _, other := range beside {
			space.Near = append(space.Near, s.names[other])
		}
		return nil
	})
}

// behindWall gives a creature Total Cover from the character.
func (s sceneTable) behindWall(name string) {
	s.t.Helper()
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		no, space := false, *e.SpaceOf(s.names[name])
		space.LineOfSight, space.Cover = &no, "total"
		e.SetFoeSpace(s.names[name], space)
		return nil
	})
}

func gazeAt(entry string) game.ActionIntent {
	return game.ActionIntent{Kind: combat.EncounterGaze, EntryID: entry}
}

func (s sceneTable) castFrom(name, entry string, slot int) game.ActionIntent {
	intent := castIntent(entry, slot)
	intent.CastFrom = s.names[name]
	return intent
}

// A Warlock links to a companion beside it and keeps the link turn by turn (#1541).
func TestIntegrationGazeLink(t *testing.T) {
	s := gazer(t, "eldritch-blast")
	s.moveTo("Mara", 10)
	s.refused(gazeAt(combat.GazeLink), "none is within 5 feet")
	s.refused(gazeAt(combat.GazeKeep), "aren't linked")
	s.moveTo("Mara", 5)
	p := s.previewIntent(gazeAt(combat.GazeLink))
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != s.names["Mara"] || len(p.Costs) != 1 || p.Costs[0].ResourceID != "bonus-action" {
		t.Fatalf("preview: %+v", p)
	}
	request := s.request(p, s.names["Mara"])
	s.rollsBack(request, nil, actionStages[1:]...)
	wrong := request
	wrong.TargetID = s.names["Bram"]
	if _, err := s.engine().ConfirmAction(t.Context(), s.campaign, wrong); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("linking to an enemy: %v", err)
	}
	request, result := s.races(request)
	s.replays(request, result)
	has(t, result.Narrative, "you touch Mara and perceive through its senses until the end of your next turn")
	if e := s.encounter(); e.Budget.BonusAction || !e.Budget.Action || e.LinkedTo() == nil || e.LinkedTo().ID != s.names["Mara"] {
		t.Fatalf("after linking: %+v %+v", e.Budget, e.Gaze)
	}
	s.refused(gazeAt(combat.GazeKeep), "")

	// The link needs no touch to last, and ends when the Warlock lets a turn go by.
	s.round(2)
	s.moveTo("Mara", 40)
	kept := s.featureTable.act(combat.EncounterGaze, combat.GazeKeep, uuid.Nil)
	has(t, kept.Narrative, "you keep perceiving through Mara")
	s.round(2)
	if s.encounter().LinkedTo() == nil {
		t.Fatal("the link ended before the end of the next turn")
	}
	s.round(2)
	if e := s.encounter(); e.LinkedTo() != nil || e.Gaze != nil {
		t.Fatalf("the link outlived the turn: %+v", e.Gaze)
	}
	s.refused(s.castFrom("Mara", "eldritch-blast", 0), "aren't linked")
}

// links touches Mara and then sends her and Bram to where the test needs them.
func (s sceneTable) links() {
	s.t.Helper()
	s.moveTo("Mara", 5)
	s.featureTable.act(combat.EncounterGaze, combat.GazeLink, s.names["Mara"])
}

// A spell attack from a companion's space passes the cover that stands before the Warlock.
func TestIntegrationGazeCastsFromACompanion(t *testing.T) {
	s := gazer(t, "eldritch-blast", "chill-touch")
	if p := s.previewIntent(castIntent("eldritch-blast", 0)); len(p.Origins) != 0 {
		t.Fatalf("origins without a link: %+v", p.Origins)
	}
	s.links()
	s.moveTo("Mara", 65)
	s.moveTo("Bram", 70, "Mara")
	s.behindWall("Bram")
	s.refused(s.castFrom("Mara", "eldritch-blast", 0), "65 feet away. You can cast from its space only within 60 feet")
	s.moveTo("Mara", 60)
	s.moveTo("Bram", 65, "Mara")
	s.behindWall("Bram")

	own := s.previewIntent(castIntent("eldritch-blast", 0))
	if own.Available {
		t.Fatalf("a target behind Total Cover: %+v", own.Targets)
	}
	if o := own.Origins; len(o) != 2 || o[0].ID != uuid.Nil || o[1].ID != s.names["Mara"] || o[1].UnavailableReason != "" {
		t.Fatalf("origins: %+v", own.Origins)
	}
	p := s.previewIntent(s.castFrom("Mara", "chill-touch", 0))
	if !p.Available || len(p.Targets) == 0 || !slices.ContainsFunc(p.Targets, func(a game.ActionTarget) bool { return a.ID == s.names["Bram"] }) ||
		slices.ContainsFunc(p.Targets, func(a game.ActionTarget) bool { return a.ID == s.actor }) {
		t.Fatalf("Chill Touch from beside Bram: %q %+v", p.Reason, p.Targets)
	}
	has(t, strings.Join(p.Options, " "), "You cast it from Mara's space")
	request := s.request(p, s.names["Bram"])
	s.rollsBack(request, []int{15, 1, 1, 1, 1}, actionStages[1:]...)
	before := s.hp(s.names["Bram"])
	request, result := s.races(request, 15, 1, 1, 1, 1)
	s.replays(request, result)
	if s.hp(s.names["Bram"]) >= before {
		t.Fatalf("no damage: %s", result.Narrative)
	}
	e := s.encounter()
	if e.DistanceTo(s.names["Bram"]) != 65 || e.DistanceTo(s.names["Mara"]) != 60 || e.SpaceOf(s.names["Bram"]).Cover != "total" || e.Budget.Action {
		t.Fatalf("saved: %+v %+v", e.SpaceOf(s.names["Bram"]), e.Budget)
	}
}

// An area that starts at the companion leaves it out and can hold the Warlock.
func TestIntegrationGazeAreas(t *testing.T) {
	s := gazer(t, "burning-hands", "fireball")
	s.links()
	s.moveTo("Mara", 10)
	s.moveTo("Bram", 15, "Mara")
	burn := s.castFrom("Mara", "burning-hands", 5)
	p := s.shown(burn)
	if p.SceneForm == nil {
		t.Fatalf("no form: %+v", p)
	}
	var inside []string
	for _, o := range p.SceneForm.Fields[0].Options {
		inside = append(inside, o.Label)
	}
	me := s.actor2(s.actor).Name
	if !slices.ContainsFunc(inside, func(l string) bool { return strings.Contains(l, "Bram") }) ||
		slices.ContainsFunc(inside, func(l string) bool { return strings.Contains(l, "Mara") }) {
		t.Fatalf("who can stand in the cone: %v (you are %s)", inside, me)
	}
	s.must(s.answer(p.SceneForm, game.SceneAnswers{"inside": {"Bram", "me"}}))
	bram, mine := s.hp(s.names["Bram"]), s.number(`SELECT hp FROM player_characters WHERE id=$1`, s.actor)
	p = s.previewIntent(burn)
	if !p.Available {
		t.Fatalf("after the ruling: %s", p.Reason)
	}
	if own := s.previewIntent(castIntent("burning-hands", 5)); own.Available {
		t.Fatal("the ruling for Mara's space opened the spell from the Warlock's own")
	}
	// The Warlock's own failed save waits for its Dark One's Own Luck, and what was held
	// goes on from Mara's space.
	s.confirm(s.request(p, p.Targets[0].ID), 2)
	w, err := s.engine().WaitingChoice(t.Context(), s.campaign)
	s.must(err)
	last := slices.IndexFunc(w.Answers, func(a srd521.ClassAction) bool { return a.Label == "Accept the failure" })
	told := s.answers(w, []int{last + 1}).Narrative
	if s.hp(s.names["Bram"]) >= bram || s.number(`SELECT hp FROM player_characters WHERE id=$1`, s.actor) >= mine {
		t.Fatalf("not burned: %s", told)
	}
	if e := s.encounter(); e.DistanceTo(s.names["Bram"]) != 15 || e.DistanceTo(s.names["Mara"]) != 10 {
		t.Fatalf("distances: %d %d", e.DistanceTo(s.names["Bram"]), e.DistanceTo(s.names["Mara"]))
	}
}

// A cloud that the Warlock put near its companion stays where the GM ruled it.
func TestIntegrationGazeLastingArea(t *testing.T) {
	s := gazer(t, "stinking-cloud")
	s.links()
	s.moveTo("Mara", 60)
	s.moveTo("Bram", 120)
	cloud := s.castFrom("Mara", "stinking-cloud", 5)
	if p := s.previewIntent(castIntent("stinking-cloud", 5)); p.Available || p.SceneForm != nil && len(p.SceneForm.Fields[0].Options) == 0 {
		t.Fatalf("120 feet away: %+v", p)
	}
	s.must(s.answer(s.shown(cloud).SceneForm, game.SceneAnswers{"inside": {"Bram"}}))
	marked := `SELECT COUNT(*) FROM player_characters WHERE id=$1 AND stats::text LIKE '%:from:%'`
	if s.number(marked, s.actor) != 1 {
		t.Fatal("the ruling doesn't say where the spell is cast from")
	}
	p := s.previewIntent(cloud)
	if !p.Available {
		t.Fatalf("after the ruling: %s", p.Reason)
	}
	s.confirm(s.request(p, p.Targets[0].ID), 2)
	if s.number(marked, s.actor) != 0 {
		t.Fatal("the ruling is still measured from Mara's space")
	}
	if p := s.shown(game.ActionIntent{Kind: combat.EncounterEndTurn}); !p.Available || p.SceneForm != nil && p.SceneForm.Needed {
		t.Fatalf("the cloud asks again: %q %+v", p.Reason, p.SceneForm)
	}
	told := s.round(2)
	has(t, told, "Bram")
}

// What can't start in the companion's space says so.
func TestIntegrationGazeOwnSpaceOnly(t *testing.T) {
	s := gazer(t, "misty-step", "mirror-image", "hex")
	s.links()
	for _, entry := range []string{"misty-step", "mirror-image"} {
		spell, _ := srd521.CohortSpellByID(entry)
		p := s.previewIntent(s.castFrom("Mara", entry, 5))
		if p.Available || p.Reason == "" {
			t.Errorf("%s from Mara's space: %+v", spell.Label, p)
		}
	}
	if o := s.previewIntent(castIntent("mirror-image", 5)).Origins; len(o) != 0 {
		t.Errorf("Mirror Image offers %+v", o)
	}
	s.refused(game.ActionIntent{Kind: combat.EncounterDodge, CastFrom: s.names["Mara"]}, "isn't a spell")
}
