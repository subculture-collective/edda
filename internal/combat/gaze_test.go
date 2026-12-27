package combat

import (
	"encoding/json"
	"reflect"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// near puts a creature this far from the player, with these creatures beside it.
func near(e *Encounter, id uuid.UUID, feet int, beside ...uuid.UUID) {
	clear := true
	e.give(id, Space{DistanceFeet: &feet, LineOfSight: &clear, Cover: "none", Near: append([]uuid.UUID{}, beside...)})
}

// playersTurn passes turns until the player's comes.
func playersTurn(t *testing.T, e *Encounter) {
	t.Helper()
	for i := 0; i < len(e.Actors)+1; i++ {
		if e.Active().Player {
			return
		}
		e.Advance()
	}
	t.Fatal("the player's turn never came")
}

func TestGazeLink(t *testing.T) {
	e, hound, foes := closingFight(t, 30, 60)
	playersTurn(t, e)
	if e.LinkedTo() != nil || e.KeepReason() == "" {
		t.Fatal("linked without a touch")
	}
	near(e, hound, 10)
	if err := e.Link(hound); err == nil {
		t.Fatal("linked to a companion 10 feet away")
	}
	if err := e.Link(foes[0]); err == nil {
		t.Fatal("linked to an enemy")
	}
	near(e, hound, 5)
	if err := e.Link(hound); err != nil {
		t.Fatal(err)
	}
	if a := e.LinkedTo(); a == nil || a.ID != hound {
		t.Fatalf("linked to %+v", a)
	}
	if e.KeepReason() == "" {
		t.Error("the link needs keeping on the turn it began")
	}
	// It lasts through the next turn, and ends with it.
	e.Advance()
	playersTurn(t, e)
	if e.LinkedTo() == nil {
		t.Fatal("the link ended before the end of the next turn")
	}
	// Keeping it needs no touch.
	near(e, hound, 45)
	if err := e.Link(uuid.Nil); err != nil {
		t.Fatal(err)
	}
	e.Advance()
	playersTurn(t, e)
	if e.LinkedTo() == nil {
		t.Fatal("a kept link ended early")
	}
	e.Advance()
	if e.LinkedTo() != nil || e.Gaze != nil {
		t.Fatal("a link nobody kept goes on")
	}
	playersTurn(t, e)
	near(e, hound, 5)
	if err := e.Link(hound); err != nil {
		t.Fatal(err)
	}
	e.actor(hound).HP = 0
	if e.LinkedTo() != nil {
		t.Error("linked to a companion that fell")
	}
}

func TestGazeSenses(t *testing.T) {
	e, hound, foes := closingFight(t, 30, 60)
	playersTurn(t, e)
	near(e, hound, 5)
	near(e, foes[0], 40, hound)
	e.Light = &SceneLight{Levels: map[uuid.UUID]string{foes[0]: LightDark, foes[1]: LightDark}, Darkvision: map[uuid.UUID]int{hound: 30}}
	if !e.Unseen(foes[0]) || !e.Unseen(foes[1]) {
		t.Fatal("the player sees in Darkness")
	}
	others := func() [3]string {
		return [3]string{e.obscurementSeenBy(e.player().ID, foes[0]), e.obscurementSeenBy(foes[1], foes[0]), e.obscurementSeenBy(foes[1], hound)}
	}
	before := others()
	if err := e.Link(hound); err != nil {
		t.Fatal(err)
	}
	// The hound's Darkvision reaches the enemy beside it, not the one 55 feet from it.
	if e.Unseen(foes[0]) || !e.Unseen(foes[1]) {
		t.Errorf("unseen: %v, %v", e.Unseen(foes[0]), e.Unseen(foes[1]))
	}
	// Nobody else gains anything.
	if after := others(); after != before {
		t.Errorf("the link changed what others see: %v, now %v", before, after)
	}
	e.Light.Truesight = map[uuid.UUID]int{hound: 10}
	if !e.seesInvisible(e.player().ID, foes[0]) || e.seesInvisible(e.player().ID, foes[1]) {
		t.Error("the hound's Truesight isn't shared as far as it reaches")
	}
	e.Light.Truesight, e.Light.Blindsight = nil, map[uuid.UUID]int{hound: 10}
	if !e.blindsees(e.player().ID, foes[0]) || e.blindsees(e.player().ID, foes[1]) {
		t.Error("the hound's Blindsight isn't shared as far as it reaches")
	}
	with, err := e.actor(hound).WithInstance(srd521.ConditionInstance{ID: "dust", Condition: srd521.ConditionBlinded, Source: "srd-5.2.1:test"})
	if err != nil {
		t.Fatal(err)
	}
	e.actor(hound).Conditions = with
	if !e.Unseen(foes[0]) {
		t.Error("a Blinded hound shows the player an enemy in the dark")
	}
}

func TestCastingFromACompanionsSpace(t *testing.T) {
	e, hound, foes := closingFight(t, 30, 60)
	playersTurn(t, e)
	near(e, hound, 5)
	if err := e.LookFrom(hound); err == nil {
		t.Fatal("cast from a creature the player isn't linked to")
	}
	if err := e.Link(hound); err != nil {
		t.Fatal(err)
	}
	// The hound went to an enemy that has Total Cover from the player.
	near(e, hound, 60, foes[0])
	near(e, foes[0], 65, hound)
	near(e, foes[1], 20)
	hidden := *e.SpaceOf(foes[0])
	no := false
	hidden.LineOfSight, hidden.Cover = &no, "total"
	e.give(foes[0], hidden)
	home := map[uuid.UUID]Space{}
	for _, id := range append(foes, hound) {
		home[id] = *e.SpaceOf(id)
	}
	if err := e.LookFrom(hound); err != nil {
		t.Fatal(err)
	}
	if s := e.SpaceOf(foes[0]); *s.DistanceFeet != 5 || !*s.LineOfSight || s.Cover != "none" {
		t.Errorf("the enemy beside the hound: %+v", s)
	}
	if d := e.DistanceTo(foes[1]); d != 40 {
		t.Errorf("the other enemy is %d feet away, want 40", d)
	}
	if e.DistanceTo(hound) != 0 || e.HomeDistance(hound) != 60 || e.CastsFrom() != hound {
		t.Errorf("the hound: %d feet, %d from the player", e.DistanceTo(hound), e.HomeDistance(hound))
	}
	if err := e.LookBack(); err != nil {
		t.Fatal(err)
	}
	for id, was := range home {
		if now := *e.SpaceOf(id); !reflect.DeepEqual(now, was) {
			t.Errorf("a spell that moved nobody changed %+v to %+v", was, now)
		}
	}

	// A push goes on from where the enemy stood, and a pull too.
	if err := e.LookFrom(hound); err != nil {
		t.Fatal(err)
	}
	if err := e.FocusOn(foes[0]); err != nil {
		t.Fatal(err)
	}
	if moved := e.Shove(EncounterRetreat, 10); moved != 10 {
		t.Fatalf("pushed %d feet", moved)
	}
	e.Place(foes[1], 30)
	if err := e.LookBack(); err != nil {
		t.Fatal(err)
	}
	if d := e.DistanceTo(foes[0]); d != 75 {
		t.Errorf("the pushed enemy is %d feet away, want 75", d)
	}
	if d := e.DistanceTo(foes[1]); d != 30 {
		t.Errorf("an enemy drawn toward the hound is %d feet away, want 30", d)
	}
	if s := e.SpaceOf(foes[0]); *s.LineOfSight || s.Cover != "total" {
		t.Errorf("the pushed enemy left its cover: %+v", s)
	}

	near(e, hound, 65)
	if err := e.LookFrom(hound); err == nil {
		t.Error("cast from a space 65 feet away")
	}
	raw, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	var again Encounter
	if err := json.Unmarshal(raw, &again); err != nil || again.LinkedTo() == nil || again.LinkedTo().ID != hound {
		t.Errorf("the link isn't saved: %v", err)
	}
}
