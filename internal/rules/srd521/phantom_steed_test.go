package srd521

import (
	"encoding/json"
	"testing"
)

func TestPhantomSteedIsAFastRidingHorse(t *testing.T) {
	s, m, err := NewPhantomSteed("caster", "cast", 3600)
	if err != nil {
		t.Fatal(err)
	}
	horse, _, err := FormRecord(RidingHorseForm)
	if err != nil {
		t.Fatal(err)
	}
	if m.Speeds["walk"] != 100 || horse.Speeds["walk"] != 60 || m.AC != horse.AC || m.HP != horse.HP || m.Sizes[0] != "large" {
		t.Fatalf("steed %+v, horse %+v", m, horse)
	}
	if !s.Phantom() || s.Steed() || s.Commanded() || s.Attacks() || s.SharesInitiative() || s.Fading || s.ControlledUntil != 3660 || s.MaxHP != horse.HP.Average {
		t.Fatalf("bond %+v", s)
	}
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if back, err := DecodeSummon(raw); err != nil || *back != s {
		t.Fatalf("read back %+v: %v", back, err)
	}
	for name, edit := range map[string]func(*Summon){
		"a command":       func(s *Summon) { s.Command = SummonCommandAttack },
		"a type":          func(s *Summon) { s.Type = "fey" },
		"no end":          func(s *Summon) { s.ControlledUntil = 0 },
		"no Hit Points":   func(s *Summon) { s.MaxHP = 0 },
		"another animal":  func(s *Summon) { s.Kind = "wolf" },
		"an old revision": func(s *Summon) { s.Version = "old" },
		"another spell":   func(s *Summon) { s.Source, s.Fading = AnimateDeadSpell, true },
	} {
		bad := s
		edit(&bad)
		if bad.Validate() == nil {
			t.Errorf("accepted %s", name)
		}
	}
	zombie := Summon{Profile: SummonProfile, Kind: SummonZombie, Source: AnimateDeadSpell, CasterID: "caster", CastID: "cast", ControlledUntil: 5}
	if _, version, err := ZombieRecord(); err != nil {
		t.Fatal(err)
	} else {
		zombie.Version = version
	}
	if err := zombie.Validate(); err != nil {
		t.Fatal(err)
	}
	if zombie.Fading = true; zombie.Validate() == nil {
		t.Error("a zombie fades")
	}
}
