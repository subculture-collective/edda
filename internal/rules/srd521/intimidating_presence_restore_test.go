package srd521

import (
	"strings"
	"testing"
)

func berserker18(t *testing.T) *featureBuild {
	t.Helper()
	g := newFeatureBuild(t, "barbarian18")
	g.build.Features.Subclass = Berserker
	return g
}

// #466: a Berserker of level 14 or more that has spent its Intimidating
// Presence use regains it by expending one Rage use, with no action; a Long
// Rest restores it too. A full use, no Rage use left and any other entry are
// refused with nothing spent.
func TestIntimidatingPresenceRestoresForOneRageUse(t *testing.T) {
	g := berserker18(t)
	g.build.Features.IntimidatingPresenceSpent = 1
	sheet := g.sheet()
	if cur, max := PresenceUses(sheet); cur != 0 || max != 1 {
		t.Fatalf("uses %d/%d", cur, max)
	}
	rage, _ := RageUses(sheet)

	// The preview side prices it: nothing changes until the restore runs.
	if reason := PresenceReason(sheet, PresenceRestoreEntry); reason != "" {
		t.Fatalf("restore refused: %s", reason)
	}
	b := g.fresh()
	r, err := RestorePresence(&b, sheet)
	if err != nil || r.Mode != "restore" || r.UsesBefore != 0 || r.UsesAfter != 1 || r.RageBefore != rage || r.RageAfter != rage-1 || len(r.Results) != 0 {
		t.Fatalf("restore: %+v %v", r, err)
	}
	if b.Features.IntimidatingPresenceSpent != 0 || b.Features.RageSpent != g.build.Features.RageSpent+1 || g.build.Features.IntimidatingPresenceSpent != 1 {
		t.Fatalf("restore changed presence %d rage %d (source build presence %d)", b.Features.IntimidatingPresenceSpent, b.Features.RageSpent, g.build.Features.IntimidatingPresenceSpent)
	}
	// The restore is not a use: a second one, now at full capacity, spends no Rage.
	again := b.Features.RageSpent
	restored := g.sheetFor(t, &b)
	if _, err := RestorePresence(&b, restored); err == nil || !strings.Contains(err.Error(), "already") || b.Features.RageSpent != again {
		t.Errorf("a restore at full capacity: %v (Rage spent %d, was %d)", err, b.Features.RageSpent, again)
	}
	// Using the restored use is its own step, and takes the use again.
	if err := SpendPresence(&b, restored); err != nil || b.Features.IntimidatingPresenceSpent != 1 {
		t.Errorf("spend after restore: %v", err)
	}

	// No Rage use left: refused, nothing spent.
	spent := g.fresh()
	spent.Features.RageSpent = 6
	empty := g.sheetFor(t, &spent)
	if reason := PresenceReason(empty, PresenceRestoreEntry); !strings.Contains(reason, "none is left") {
		t.Errorf("no Rage: %q", reason)
	}
	if _, err := RestorePresence(&spent, empty); err == nil || spent.Features.RageSpent != 6 || spent.Features.IntimidatingPresenceSpent != 1 {
		t.Errorf("a restore with no Rage use: %v", err)
	}

	// An unsupported entry, the use entry with the use spent, and a Barbarian
	// that has no feature.
	for entry, want := range map[string]string{"restore-all": "Choose Intimidating Presence", "x": "Choose Intimidating Presence", "": "No Intimidating Presence use remains"} {
		if reason := PresenceReason(sheet, entry); !strings.Contains(reason, want) {
			t.Errorf("entry %q: %q", entry, reason)
		}
	}
	plain := newFeatureBuild(t, "barbarian18")
	ps := plain.sheet()
	if reason := PresenceReason(ps, PresenceRestoreEntry); !strings.Contains(reason, "Berserker of Barbarian level 14") {
		t.Errorf("a plain Barbarian: %q", reason)
	}
	low := newFeatureBuild(t, "barbarian7")
	low.build.Features.Subclass = Berserker
	if reason := PresenceReason(low.sheet(), PresenceRestoreEntry); !strings.Contains(reason, "level 14") {
		t.Errorf("a level 7 Berserker: %q", reason)
	}
	if _, err := RestorePresence(nil, sheet); err == nil {
		t.Error("a restore with no build")
	}
}

// The use comes back on a Long Rest that completes, once; a Short Rest, a
// refused event and a replayed Long Rest restore nothing more.
func TestIntimidatingPresenceUseResetsOnALongRest(t *testing.T) {
	g := berserker18(t)
	g.build.Features.IntimidatingPresenceSpent = 1
	sheet := g.sheet()
	b := g.fresh()
	if changes := RecoverClassResources(&b, sheet, &RechargeEvent{Event: RestCompleted}); b.Features.IntimidatingPresenceSpent != 1 || hasChange(changes, ResourceIntimidatingPresence) {
		t.Errorf("Short Rest: %d %+v", b.Features.IntimidatingPresenceSpent, changes)
	}
	for _, event := range []string{"", "rest-interrupted"} {
		RecoverClassResources(&b, sheet, &RechargeEvent{Event: event})
		if b.Features.IntimidatingPresenceSpent != 1 {
			t.Errorf("event %q restored the use", event)
		}
	}
	changes := RecoverClassResources(&b, sheet, &RechargeEvent{Event: LongRestCompleted})
	if b.Features.IntimidatingPresenceSpent != 0 || !hasChange(changes, ResourceIntimidatingPresence) {
		t.Fatalf("Long Rest: %d %+v", b.Features.IntimidatingPresenceSpent, changes)
	}
	if changes := RecoverClassResources(&b, sheet, &RechargeEvent{Event: LongRestCompleted}); hasChange(changes, ResourceIntimidatingPresence) {
		t.Errorf("a replayed Long Rest: %+v", changes)
	}
	// A Barbarian below level 14 or of another subclass has no such resource.
	plain := newFeatureBuild(t, "barbarian18")
	if _, ok := resourceMap(plain.sheet())[ResourceIntimidatingPresence]; ok {
		t.Error("a plain Barbarian has the resource")
	}
}

func hasChange(changes []ResourceChange, id string) bool {
	for _, c := range changes {
		if c.ID == id {
			return true
		}
	}
	return false
}

// sheetFor projects the fixture's sheet for another copy of its build.
func (f *featureBuild) sheetFor(t *testing.T, b *Build) *CharacterSheet {
	t.Helper()
	saved := f.build
	f.build = *b
	defer func() { f.build = saved }()
	return f.sheet()
}
