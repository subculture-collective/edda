package srd521

import "testing"

// #1501: the Hurl Through Hell option is read from spell attack and Unarmed
// Strike entries, once, and only where an attack is rolled.
func TestHurlEntryOptions(t *testing.T) {
	if hurl, slot := HurlEntry("eldritch-blast+hurl-through-hell-slot"); !hurl || !slot {
		t.Fatal("slot option not read")
	}
	if hurl, _ := HurlEntry("eldritch-blast"); hurl {
		t.Fatal("plain entry hurls")
	}
	if spell, _, ok := ParseCohortEntry("eldritch-blast+hurl-through-hell"); !ok || spell.ID != "eldritch-blast" || len(MetamagicPicks("eldritch-blast+hurl-through-hell")) != 0 {
		t.Fatal("cast entry")
	}
	if _, _, ok := ParseCohortEntry("eldritch-blast+hurl-through-hell+hurl-through-hell-slot"); ok {
		t.Fatal("hurl twice")
	}
	if c, ok := ParseUnarmedEntry(UnarmedDamage + "+hurl-through-hell"); !ok || !c.Hurl || c.HurlSlot {
		t.Fatalf("unarmed: %+v", c)
	}
	for _, entry := range []string{UnarmedGrapple + "+hurl-through-hell", UnarmedDamage + "+hurl-through-hell+hurl-through-hell"} {
		if _, ok := ParseUnarmedEntry(entry); ok {
			t.Fatalf("accepted %s", entry)
		}
	}
	if _, o, ok := ParseWeaponEntry("item+true-strike-radiant+hurl-through-hell"); !ok || !o.Hurl {
		t.Fatal("True Strike is an attack roll")
	}
}
