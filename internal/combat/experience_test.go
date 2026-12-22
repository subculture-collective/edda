package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestDefeatedExperience(t *testing.T) {
	_, bandit, err := srd521.BanditRecord()
	if err != nil {
		t.Fatal(err)
	}
	_, wolf, err := srd521.BeastRecord("wolf-v1")
	if err != nil {
		t.Fatal(err)
	}
	_, mummy, err := srd521.FoeRecord(srd521.FoeMummy)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]uuid.UUID, 6)
	for i := range ids {
		ids[i] = uuid.New()
	}
	e := &Encounter{Status: "completed", Focus: ids[1], Bandit: &srd521.BanditProfile{Version: bandit, ActionID: "scimitar"}, Actors: []EncounterActor{
		{ID: ids[0], Player: true, HP: 5},
		{ID: ids[1]},
		{ID: ids[2], Foe: &FoeFacts{Beast: &srd521.BeastProfile{Version: wolf, ActionID: "bite", TargetSize: "medium"}}},
		{ID: ids[3], Foe: &FoeFacts{Foe: &srd521.FoeStatBlock{Slug: srd521.FoeMummy, Version: mummy, Size: "medium"}}},
		// No pinned stat block, and a fallen ally: worth nothing.
		{ID: ids[4], Foe: &FoeFacts{}},
		{ID: ids[5], Ally: true, Foe: &FoeFacts{Bandit: &srd521.BanditProfile{Version: bandit, ActionID: "scimitar"}}},
	}}
	foes, err := e.DefeatedExperience()
	if err != nil || len(foes) != 3 || foes[0] != (FoeExperience{ids[1], 25}) || foes[1] != (FoeExperience{ids[2], 50}) || foes[2] != (FoeExperience{ids[3], 700}) {
		t.Fatalf("foes=%+v err=%v", foes, err)
	}
	// The player died with one foe standing.
	e.Actors[3].HP = 1
	if foes, err := e.DefeatedExperience(); err != nil || foes != nil {
		t.Fatalf("standing foe: %+v %v", foes, err)
	}
	e.Actors[3].HP, e.Status = 0, "active"
	if foes, err := e.DefeatedExperience(); err != nil || foes != nil {
		t.Fatalf("active encounter: %+v %v", foes, err)
	}
	e.Status, e.Bandit.Version = "completed", "stale"
	if _, err := e.DefeatedExperience(); err == nil {
		t.Fatal("stale stat block accepted")
	}
}
