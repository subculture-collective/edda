package engine

import (
	"context"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestSanctuaryGivesAlliesTheWardResistance(t *testing.T) {
	druid, ally := uuid.New(), uuid.New()
	encounter := &combat.Encounter{Status: "active", Round: 1, Actors: []combat.EncounterActor{{ID: druid, Player: true, HP: 20}, {ID: ally, Ally: true, HP: 20}}}
	encounter.Sanctuary = &combat.Sanctuary{CasterID: druid, Resistance: "cold", EndsRound: 11, Inside: []uuid.UUID{ally}}
	take := func(damageType string) int {
		t.Helper()
		damage, _, err := (&creatureDamageTarget{}).mitigate(context.Background(), nil, uuid.New(), ally, srd521.DamagePart{Type: damageType, Amount: 11}, encounter)
		if err != nil {
			t.Fatal(err)
		}
		return damage
	}
	if got := take("cold"); got != 5 {
		t.Fatalf("cold inside: %d", got)
	}
	if got := take("lightning"); got != 11 {
		t.Fatalf("lightning inside: %d", got)
	}
	encounter.Sanctuary.Inside = nil
	if got := take("cold"); got != 11 {
		t.Fatalf("cold outside: %d", got)
	}
}
