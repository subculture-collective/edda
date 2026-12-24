package srd521

import (
	"strconv"
	"strings"
	"testing"
)

func TestNightmareMessageAndDamage(t *testing.T) {
	for message, want := range map[string]bool{"": false, "  ": false, "Leave": true, strings.Repeat("no ", 10): true, strings.Repeat("no ", 11): false} {
		if NightmareSays(message) != want {
			t.Fatalf("%q: want %t", message, want)
		}
	}
	for name, want := range map[string]int{"plain": 12, "resists": 6, "immune": 0} {
		block := Monster{ID: "bandit", Name: "Bandit"}
		switch name {
		case "resists":
			block.Resistances = []string{"psychic"}
		case "immune":
			block.Immunities = []string{"psychic"}
		}
		if _, damage, err := RollNightmare(block, &faceDice{faces: []int{3, 4, 5}}); err != nil || damage != want {
			t.Fatalf("%s: %d damage, %v", name, damage, err)
		}
	}
}

// The storyteller hears of a nightmare until a day after the creature woke.
func TestDecodeNightmare(t *testing.T) {
	raw := func(woke string) []byte {
		return []byte(`{"srd521_nightmare":{"cast_id":"a","caster_id":"b","message":"Leave","damage":9,"wakes":100` + woke + `}}`)
	}
	if n, ok := DecodeNightmare(raw(""), 1000); !ok || n.Woke != nil || n.Damage != 9 {
		t.Fatalf("asleep: %+v, %t", n, ok)
	}
	for now, want := range map[int]bool{100: true, 100 + nightmareTold - 1: true, 100 + nightmareTold: false} {
		if _, ok := DecodeNightmare(raw(`,"woke":100`), now); ok != want {
			t.Fatalf("told at %s: %t", strconv.Itoa(now), ok)
		}
	}
	if _, ok := DecodeNightmare([]byte(`{}`), 0); ok {
		t.Fatal("a creature without one")
	}
}
