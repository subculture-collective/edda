package engine

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

type flatDice struct{}

func (flatDice) Intn(int) int { return 8 }

func TestFireShieldResistsTheOppositeTypeOnly(t *testing.T) {
	p := uuid.New()
	e, err := combat.NewEncounter(combat.EncounterActor{ID: p, Player: true, HP: 12, MaxHP: 12}, combat.EncounterActor{ID: uuid.New(), HP: 20, MaxHP: 20}, 0, flatDice{})
	if err != nil || len(encounterResistances(e, p)) != 0 {
		t.Fatalf("start: %v", err)
	}
	for choice, want := range map[string][2]int{srd521.FireShieldWarm: {5, 10}, srd521.FireShieldChill: {10, 5}} {
		e.AddSelfSpell(combat.TurnEffect{ID: "c", Kind: combat.TurnEffectFireShield, CasterID: p, TargetID: p, Choice: choice}, 100)
		sources := encounterResistances(e, p)
		for i, damageType := range []string{"cold", "fire"} {
			got, _, err := srd521.ApplyResistance(sources, srd521.DamagePart{Type: damageType, Amount: 10})
			if err != nil || got != want[i] {
				t.Errorf("%s shield, %s: %d %v", choice, damageType, got, err)
			}
		}
	}
	// Nothing resists once the shield ends.
	e.EndTurnEffect("c", p)
	if len(encounterResistances(e, p)) != 0 {
		t.Fatal("a shield without a spell")
	}
}
