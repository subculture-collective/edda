package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestPowerWordStunDropsOnlyOrphanAfterExactConditionEnding(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	add := func() (string, srd521.ConditionInstance) {
		t.Helper()
		id := uuid.NewString()
		i, ok := srd521.AfflictionInstance(srd521.PowerWordStunSpell, "", id, p.String())
		if !ok {
			t.Fatal("missing source instance")
		}
		afflict(t, e, p, n, i, Affliction{CastID: id, Spell: srd521.PowerWordStunSpell, Ability: "constitution", DC: 15}, 0)
		return id, i
	}
	goneID, gone := add()
	stillID, still := add()
	actor := npcActor(e)
	others := []srd521.ConditionInstance{
		{ID: "different-stun", Condition: srd521.ConditionStunned, Source: srd521.StunningStrikeSource},
		{ID: "different-stun-2", Condition: srd521.ConditionStunned, Source: srd521.StunningStrikeSource},
	}
	for _, i := range others {
		addInstance(t, actor, i)
	}

	// Run the existing exact native condition ending kernel. Its result owns
	// the condition update, not the encounter's separate repeat-save record.
	ended, err := srd521.ResolveInstanceExpiry(actor.Conditions, gone.ID, gone.Source)
	if err != nil {
		t.Fatal(err)
	}
	actor.Conditions = ended.After
	// Even the same ID under another trusted source is not the removed record.
	sameIDDifferentSource := srd521.ConditionInstance{ID: gone.ID, Condition: srd521.ConditionStunned, Source: srd521.StunningStrikeSource}
	addInstance(t, actor, sameIDDifferentSource)
	if got := e.AfflictionsOn(n); len(got) != 1 || got[0].CastID != stillID {
		t.Errorf("missing instance still prompts a Constitution save: %+v", got)
	}
	// An orphan is not a timed expiration and must not be returned as one.
	if due := e.ExpireAfflictions(); len(due) != 0 {
		t.Fatalf("phantom timeout: %+v", due)
	}
	if got := e.Afflictions; len(got) != 1 || got[0].CastID != stillID || got[0].CastID == goneID {
		t.Fatalf("orphan not pruned or other real record lost: %+v", got)
	}
	want := append(others, still, sameIDDifferentSource)
	for _, i := range want {
		found := false
		for _, left := range actor.Instances {
			if left == i {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("lost independent Stunned instance: %+v", i)
		}
	}
}

func TestPowerWordHealConditionKernelLeavesNoPhantomPowerWordStunSave(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	id := uuid.NewString()
	instance, ok := srd521.AfflictionInstance(srd521.PowerWordStunSpell, "", id, p.String())
	if !ok {
		t.Fatal("missing source instance")
	}
	afflict(t, e, p, n, instance, Affliction{CastID: id, Spell: srd521.PowerWordStunSpell, Ability: "constitution", DC: 15}, 0)
	actor := npcActor(e)

	// This uses the actual source-specific condition-removal effect contract;
	// it does not assert production admission for this spell/actor pairing.
	result, err := srd521.ResolveConditionEnd(actor.Conditions, srd521.ConditionEndEvent{
		Source:     srd521.PowerWordHealSource,
		Conditions: srd521.PowerWordHealConditions,
	})
	if err != nil || len(result.Ended) != 1 {
		t.Fatalf("native condition end: %+v %v", result, err)
	}
	actor.Conditions = result.After
	if got := e.AfflictionsOn(n); len(got) != 0 {
		t.Errorf("condition removed; phantom saves remain: %+v", got)
	}
	if due := e.ExpireAfflictions(); len(due) != 0 || len(e.Afflictions) != 0 {
		t.Fatalf("orphan did not silently disappear: %+v %+v", due, e.Afflictions)
	}
}
