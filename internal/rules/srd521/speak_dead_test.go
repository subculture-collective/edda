package srd521

import (
	"github.com/google/uuid"
	"testing"
)

func TestSpeakDeadLifetimeBoundary(t *testing.T) {
	yes, no := true, false
	q := DeadQuestion{ID: uuid.New(), Language: "Common", Question: "Did you see the gate?", Answer: "A blue door", Knowledge: "life", Understood: true}
	r := DeadRuling{CorpseID: uuid.New(), DiedAt: 1, Mouth: &yes, UndeadAtDeath: &no, Languages: []string{"Common"}, Questions: []DeadQuestion{q}}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	r.Questions[0].Knowledge = "future"
	if r.Validate() == nil {
		t.Fatal("future prediction")
	}
	r.Questions[0].Answer = ""
	if r.Validate() != nil || r.Questions[0].Outcome() != "The corpse does not know." {
		t.Fatal("unknown future")
	}
	r.Questions[0] = q
	r.Questions[0].Untruthful = true
	if r.Validate() == nil {
		t.Fatal("untruthful nonenemy")
	}
	r.Enemy = true
	if r.Validate() != nil {
		t.Fatal("enemy's cryptic answer")
	}
	r.Questions[0].Language = "Draconic"
	if r.Validate() == nil {
		t.Fatal("learned language after death")
	}
	w := DeadWindow{CorpseID: r.CorpseID, CastID: uuid.New(), DiedAt: 1, StartedAt: 2, ExpiresAt: 602, Asked: 4}
	if !w.Live(601) || w.Live(602) {
		t.Fatal("timing boundary")
	}
	w.Asked = 5
	if w.Live(601) || !w.Active(601) {
		t.Fatal("question cap")
	}
}
