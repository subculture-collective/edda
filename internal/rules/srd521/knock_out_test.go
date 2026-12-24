package srd521

import (
	"encoding/json"
	"testing"
)

func TestKnockOutOptionParses(t *testing.T) {
	item, o, ok := ParseWeaponEntry("sword+knock-out+no-mastery")
	if !ok || item != "sword" || !o.KnockOut || !o.NoMastery {
		t.Fatalf("weapon entry: %q %+v %v", item, o, ok)
	}
	// It is not Cunning Strike's Knock Out, and both may be chosen.
	if _, o, ok = ParseWeaponEntry("sword+cunning-knock-out"); !ok || o.KnockOut {
		t.Fatalf("Cunning Strike's Knock Out parsed as the general rule: %+v %v", o, ok)
	}
	if _, o, ok = ParseWeaponEntry("sword+cunning-knock-out+knock-out"); !ok || !o.KnockOut || len(o.Cunning) != 1 {
		t.Fatalf("both knock-outs: %+v %v", o, ok)
	}
	if _, _, ok = ParseWeaponEntry("sword+true-strike-normal+knock-out"); !ok {
		t.Fatal("True Strike with a melee weapon refused the option")
	}
	for _, entry := range []string{"sword+knock-out+knock-out", "sword+knock-out-now", "sword+nonlethal"} {
		if _, _, ok := ParseWeaponEntry(entry); ok {
			t.Errorf("%s was accepted", entry)
		}
	}

	for _, entry := range []string{UnarmedDamage + "+knock-out", UnarmedDamage + "+" + UnarmedGrab + "+knock-out", UnarmedDamage + "+knock-out+" + UnarmedGrab} {
		if c, ok := ParseUnarmedEntry(entry); !ok || !c.KnockOut {
			t.Errorf("%s: %+v %v", entry, c, ok)
		}
	}
	// A Grapple or a Shove deals no damage, so it can't knock a creature out.
	for _, entry := range []string{UnarmedGrapple + "+knock-out", UnarmedShoveProne + "+knock-out", UnarmedDamage + "+knock-out+knock-out"} {
		if _, ok := ParseUnarmedEntry(entry); ok {
			t.Errorf("%s was accepted", entry)
		}
	}
}

// Only a melee spell attack takes the option, on the cast that makes it.
func TestKnockOutOnSpellEntries(t *testing.T) {
	for _, entry := range []string{"chill-touch+knock-out", "vampiric-touch:repeat+knock-out", "shocking-grasp+subtle-spell+knock-out"} {
		if _, _, ok := ParseCohortEntry(entry); !ok || !KnockOutEntry(entry) {
			t.Errorf("%s was refused", entry)
		}
	}
	if _, _, ok := ParseCohortEntry("chill-touch+knock-out+knock-out"); ok || KnockOutEntry("chill-touch") {
		t.Error("the option twice was accepted, or read where it isn't")
	}
	for _, c := range []struct{ spell, choice, want string }{
		{ChillTouchSpell, "", ""},
		{ShockingGraspSpell, "", ""},
		{VampiricTouchSpell, "", ""},
		{VampiricTouchSpell, CohortRepeat, ""},
		{ArcaneSwordSpell, "", ""},
		{ArcaneSwordSpell, ArcaneSwordRepeat, ""},
		{ArcaneHandSpell, HandFist, ""},
		{ArcaneHandSpell, HandAgain + HandFist, ""},
		{ArcaneHandSpell, HandGrasp, KnockOutNoAttackReason},
		{ArcaneHandSpell, HandCrush, KnockOutNoAttackReason},
		{FlameBladeSpell, CohortRepeat, ""},
		{FlameBladeSpell, "", KnockOutNoAttackReason},
		{FlameBladeSpell, "release", KnockOutNoAttackReason},
		{FireballSpell, "", KnockOutNoAttackReason},
		{FireBoltSpell, "", KnockOutMeleeReason},
		{ChromaticOrbSpell, "fire", KnockOutMeleeReason},
	} {
		if got := KnockOutSpellReason(c.spell, c.choice); got != c.want {
			t.Errorf("%s %q: %q", c.spell, c.choice, got)
		}
	}
}

func TestKnockOutRecord(t *testing.T) {
	record := NewKnockOut("action", 100)
	if record.Instance() != (ConditionInstance{ID: "knock-out:action", Condition: ConditionUnconscious, Source: KnockOutSource}) || record.Rest != KnockOutResting || !record.Live() {
		t.Fatalf("record: %+v", record)
	}
	encoded, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := DecodeKnockOut(encoded); err != nil || *got != record {
		t.Fatalf("decoded %+v: %v", got, err)
	}
	record.Ended = KnockOutEndedFirstAid
	if record.Live() {
		t.Fatal("an ended record is still live")
	}
	for _, raw := range []string{"", "null"} {
		if got, err := DecodeKnockOut([]byte(raw)); got != nil || err != nil || got.Live() {
			t.Fatalf("missing record: %+v %v", got, err)
		}
	}
	for _, raw := range []string{`{}`, `{"instance_id":"a","started_at":-1,"rest":"resting"}`, `{"instance_id":"a","started_at":1,"rest":"stable"}`, `{"instance_id":"a","started_at":1,"rest":"resting","wakes_in":4}`} {
		if _, err := DecodeKnockOut([]byte(raw)); err == nil {
			t.Errorf("%s was accepted", raw)
		}
	}
}

// Ending the knock-out leaves the creature Prone and every other source of
// Unconscious in place.
func TestWithoutKnockOutKeepsEverythingElse(t *testing.T) {
	cunning := ConditionInstance{ID: "cunning", Condition: ConditionUnconscious, Source: CunningKnockOutSource}
	c := Conditions{Prone: true, Instances: []ConditionInstance{NewKnockOut("action", 0).Instance(), cunning}}
	if err := c.Validate(); err != nil || !c.KnockedOut() {
		t.Fatalf("conditions: %v", err)
	}
	c = c.WithoutKnockOut()
	if c.KnockedOut() || !c.IsUnconscious() || !c.Prone || len(c.Instances) != 1 || c.Instances[0] != cunning {
		t.Fatalf("after: %+v", c)
	}
	if (Conditions{Prone: true, Instances: []ConditionInstance{cunning}}).KnockedOut() {
		t.Fatal("Cunning Strike's Knock Out counted as the general rule")
	}
}
