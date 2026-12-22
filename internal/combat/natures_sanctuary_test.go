package combat

import (
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestSanctuaryLastsOneMinuteAndHoldsOnlyTheDruidsSide(t *testing.T) {
	druid, ally, foe := uuid.New(), uuid.New(), uuid.New()
	e := &Encounter{Status: "active", Round: 1, Actors: []EncounterActor{{ID: druid, Player: true, HP: 20}, {ID: ally, Ally: true, HP: 5}, {ID: foe, HP: 5}}}
	if got := e.SanctuaryMembers(druid, []uuid.UUID{foe, ally, druid, uuid.New()}); !slices.Equal(got, []uuid.UUID{druid, ally}) {
		t.Fatalf("members %v", got)
	}
	e.Sanctuary = &Sanctuary{CasterID: druid, Resistance: "fire", EndsRound: 11, Inside: []uuid.UUID{druid, ally}}
	if !e.InSanctuary(druid) || !e.InSanctuary(ally) || e.InSanctuary(foe) || e.SanctuaryResistance(ally) != "fire" || e.SanctuaryResistance(druid) != "" || e.SanctuaryResistance(foe) != "" {
		t.Fatal("wrong members")
	}
	// The minute ends at the start of the Druid's turn ten rounds later.
	e.Round, e.Turn = 10, 2
	if !e.InSanctuary(ally) {
		t.Fatal("ended early")
	}
	e.Round, e.Turn = 11, 0
	if e.InSanctuary(ally) || e.LiveSanctuary() != nil {
		t.Fatal("outlived its minute")
	}
	// It ends when the Druid is Incapacitated or at 0 Hit Points.
	e.Round = 2
	e.Actors[0].Conditions = srd521.Conditions{Incapacitated: true}
	if e.InSanctuary(ally) {
		t.Fatal("outlived the Druid's Incapacitation")
	}
	e.Actors[0].Conditions, e.Actors[0].HP = srd521.Conditions{}, 0
	if e.InSanctuary(ally) {
		t.Fatal("outlived the Druid")
	}
	var none *Encounter
	if none.InSanctuary(ally) || none.SanctuaryResistance(ally) != "" {
		t.Fatal("no encounter has no Cube")
	}
}
