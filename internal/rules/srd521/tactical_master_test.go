package srd521

import "testing"

func TestTacticalMasterPinnedPropertyOptions(t *testing.T) {
	records := catalogueRecords(t, "character-fighter.json")
	r, ok := records["srd-5.2.1:character/choice/fighter/tactical-master"]
	if !ok || r.Select != 1 || len(r.OptionKeys) != 3 {
		t.Fatalf("unexpected catalogue choice: %+v", r)
	}
	for _, key := range r.OptionKeys {
		const head = "srd-5.2.1:mechanic/weapon-mastery/"
		if len(key) <= len(head) || key[:len(head)] != head {
			t.Fatalf("unexpected source option: %s", key)
		}
		option := key[len(head):]
		if _, parsed, ok := ParseWeaponEntry("weapon+tactical-" + option); !ok || parsed.TacticalMaster != option {
			t.Fatalf("unsupported source option %s", option)
		}
	}
	for _, suffix := range []string{"tactical-nick", "tactical-slow+cleave-another", "tactical-sap+no-mastery", "tactical-push+nick", "tactical-slow+tactical-sap"} {
		if _, _, ok := ParseWeaponEntry("weapon+" + suffix); ok {
			t.Fatalf("forged option: %s", suffix)
		}
	}
}
