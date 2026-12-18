package combat

import (
	"strconv"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestMinorElementalsGroundSegment(t *testing.T) {
	for _, tt := range []struct {
		name, kind                                string
		distance, want                            int
		ground, flying, ally, free, hail, expired bool
	}{
		{name: "inside", kind: EncounterApproach, distance: 15, ground: true, want: 10},
		{name: "outside", kind: EncounterApproach, distance: 20, ground: true, want: 5},
		{name: "partial", kind: EncounterApproach, distance: 18, ground: true, want: 7},
		{name: "partial retreat", kind: EncounterRetreat, distance: 13, ground: true, want: 7},
		{name: "unruled", kind: EncounterApproach, distance: 15, want: 5},
		{name: "flight", kind: EncounterApproach, distance: 15, ground: true, flying: true, want: 5},
		{name: "ally", kind: EncounterApproach, distance: 15, ground: true, ally: true, want: 5},
		{name: "Freedom of Movement", kind: EncounterApproach, distance: 15, ground: true, free: true, want: 5},
		{name: "overlap not additive", kind: EncounterApproach, distance: 15, ground: true, hail: true, want: 10},
		{name: "lateral path unknown", kind: EncounterMove, distance: 15, ground: true, want: 5},
		{name: "expiry", kind: EncounterApproach, distance: 15, ground: true, expired: true, want: 5},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pc, npc := uuid.New(), uuid.New()
			n := EncounterActor{ID: npc, HP: 30, MaxHP: 30, Speed: 40, FreeMovement: tt.free, Ally: tt.ally}
			if tt.flying {
				n.WalkBeforeFlight = 30
			}
			e, err := NewEncounter(EncounterActor{ID: pc, HP: 30, MaxHP: 30, Speed: 30, Player: true}, n, 0, fixedEncounterDice(9))
			if err != nil {
				t.Fatal(err)
			}
			if e.Active().ID == pc {
				e.Advance()
			}
			if e.Active().ID != npc {
				t.Fatal("expected foe to move")
			}
			sight := true
			e.Space = &Space{DistanceFeet: &tt.distance, LineOfSight: &sight, Cover: "none", GroundPath: &tt.ground}
			if tt.hail {
				e.Hail = &SpellHail{Members: []uuid.UUID{npc}}
			}
			c := &srd521.Concentration{ID: uuid.NewString(), Spell: srd521.ConjureMinorElementalsSpell, Choice: strconv.Itoa(4), StartedAt: 1, ExpiresAt: 601}
			e.SetMinorElementalsGround(c)
			now := 1
			if tt.expired {
				now = c.ExpiresAt
			}
			e.SetClock(now)
			got, err := e.moveCostFor(tt.kind)
			if err != nil || got != tt.want {
				t.Fatalf("cost=%d, want %d, err=%v", got, tt.want, err)
			}
			e.EndConcentrationEffects("")
			if !tt.hail {
				if got, _ := e.moveCostFor(tt.kind); got != 5 {
					t.Fatalf("ended ground cost=%d", got)
				}
			}
		})
	}
}
