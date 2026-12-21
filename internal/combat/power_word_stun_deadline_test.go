package combat

import (
	"encoding/json"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestPowerWordStunSaveOnlyAcrossLegacyRoundDeadline(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	id := uuid.NewString()
	own, ok := srd521.AfflictionInstance(srd521.PowerWordStunSpell, "", id, p.String())
	if !ok {
		t.Fatal("missing native Stunned instance")
	}
	a := Affliction{CastID: id, Spell: srd521.PowerWordStunSpell, Ability: "constitution", DC: 15}
	afflict(t, e, p, n, own, a, srd521.AfflictionSeconds(srd521.PowerWordStunSpell, 8)/6)
	if e.Afflictions[0].EndsRound != 0 {
		t.Fatalf("new record has fictional deadline: %+v", e.Afflictions[0])
	}
	// An exact historical record formerly saved the artificial 600-round deadline.
	legacy := e.Afflictions[0]
	legacy.EndsRound, legacy.EndsTurn = e.Round+600, e.Turn
	e.Afflictions[0] = legacy

	other := srd521.ConditionInstance{ID: "other-stun", Condition: srd521.ConditionStunned, Source: srd521.StunningStrikeSource}
	afflict(t, e, p, n, other, Affliction{CastID: "different-typed-source", Spell: srd521.PowerWordStunSpell, Ability: "constitution", DC: 15}, 600)
	invalidID := uuid.NewString()
	invalid, ok := srd521.AfflictionInstance(srd521.PowerWordStunSpell, "", invalidID, p.String())
	if !ok {
		t.Fatal("missing fixture instance")
	}
	afflict(t, e, p, n, invalid, Affliction{CastID: invalidID, Spell: srd521.PowerWordStunSpell, Ability: "wisdom", DC: 15}, 600)
	e.Round, e.Turn = legacy.EndsRound, legacy.EndsTurn

	raw, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	var restored Encounter
	if err = json.Unmarshal(raw, &restored); err != nil {
		t.Fatal(err)
	}
	due := restored.ExpireAfflictions()
	left := restored.AfflictionsOn(n)
	if len(due) != 2 || len(left) != 1 || left[0].CastID != id || !npcActor(&restored).HasFromSource(srd521.ConditionStunned, srd521.PowerWordStunSource) {
		t.Fatalf("legacy deadline or malformed source/ability handling: expired %+v; live %+v", due, left)
	}
	independent := srd521.ConditionInstance{ID: "independent-stun", Condition: srd521.ConditionStunned, Source: srd521.StunningStrikeSource}
	addInstance(t, npcActor(&restored), independent)
	// Native end-turn success will use this exact existing EndAffliction owner.
	if got := restored.EndAffliction(n, id); got == nil || len(restored.AfflictionsOn(n)) != 0 || npcActor(&restored).HasFromSource(srd521.ConditionStunned, srd521.PowerWordStunSource) ||
		!npcActor(&restored).HasFromSource(srd521.ConditionStunned, independent.Source) {
		t.Fatal("exact ending removed a different condition or failed to remove its own")
	}
}
