//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"github.com/jackc/pgx/v5"
)

// A Paladin's Aura of Protection helps the allies near it in a fight, for as long as the
// Paladin can act.
func TestIntegrationPaladinAuraReachesCompanions(t *testing.T) {
	s := newSceneTable(t, "paladin", 10, false, nil)
	s.meets("Bram", "Mara")
	s.befriends(map[string]string{"Mara": "commoner"})
	s.against(60, map[string]string{"Bram": "ghast"})
	s.sturdy("Bram", "Mara")
	place := func(feet int) {
		s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.Place(s.names["Mara"], feet); return nil })
		s.afflicts("Mara")
	}
	if aura := s.actor2(s.actor).Aura; aura == nil || aura.Feet != 30 || aura.Bonus != 2 {
		t.Fatalf("aura: %+v", aura)
	}
	place(30)
	has(t, s.round(8), "Bram attacks Mara: Claw: hit", "Mara succeeds a constitution saving throw (d20 8 = 10 against DC 10). Aura of Protection adds 2.")
	place(35)
	round := s.round(8)
	has(t, round, "Ghast Stench: Mara rolled 8 against Constitution save DC 10.", "Mara fails a constitution saving throw (d20 8 = 8 against DC 10).")
	if strings.Contains(round, "Aura of Protection") {
		t.Fatalf("the aura has no edge: %s", round)
	}
}
