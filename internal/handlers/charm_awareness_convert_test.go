package handlers

import (
	"encoding/json"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

func TestNPCProjectionOmitsPrivateCharmAwareness(t *testing.T) {
	row := statedb.Npc{Properties: []byte(`{"srd521_charm_aware":{"cast_id":"secret-cast","spell":"charm-person","caster_id":"secret-caster"},"rank":"captain"}`)}
	n := npcToResponse(row)
	if _, ok := n.Properties[srd521.CharmAwareKey]; ok {
		t.Fatal("target's private charm awareness is public")
	}
	if n.Properties["rank"] != "captain" {
		t.Fatal("unrelated narrative property disappeared")
	}
	raw, err := json.Marshal(n)
	if err != nil || strings.Contains(string(raw), "secret-") {
		t.Fatalf("private operands in NPC response: %s %v", raw, err)
	}
	if !strings.Contains(string(row.Properties), "secret-caster") {
		t.Fatal("projection mutated authority")
	}
}
