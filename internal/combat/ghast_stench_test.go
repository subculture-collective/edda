package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestGhastStenchMovementInvalidatesOnlyUnmeasuredPairs(t *testing.T) {
	e, player, foes := newPack(t)
	e.Foe = &srd521.FoeStatBlock{Slug: srd521.FoeGhast}
	if err := e.FocusOn(foes[1]); err != nil {
		t.Fatal(err)
	}
	if err := e.Spend(foes[1], EncounterApproach); err != nil {
		t.Fatal(err)
	}
	if space := e.SpaceOf(foes[1]); !space.StenchNearStale || space.StenchDistanceStale || *space.DistanceFeet != 15 {
		t.Fatalf("NPC move: %+v", space)
	}
	if near, err := e.Within5(foes[0], foes[1]); err != nil || !near {
		t.Fatal("Stench invalidation changed generic Near")
	}
	e.Advance()
	if e.Active().ID != player {
		t.Fatal("expected player")
	}
	if err := e.FocusOn(foes[0]); err != nil {
		t.Fatal(err)
	}
	if err := e.Spend(player, EncounterRetreat); err != nil {
		t.Fatal(err)
	}
	if e.SpaceOf(foes[0]).StenchDistanceStale || !e.SpaceOf(foes[1]).StenchDistanceStale {
		t.Fatal("player move should know only the new focus distance")
	}
	fresh := foeSpace(6, foes[0])
	fresh.Revision = "new GM fact"
	e.SetFoeSpace(foes[1], *fresh)
	if e.SpaceOf(foes[1]).StenchDistanceStale || e.SpaceOf(foes[1]).StenchNearStale {
		t.Fatal("a fresh explicit position did not clear the Stench constraint")
	}
}
