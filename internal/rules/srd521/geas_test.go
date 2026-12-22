package srd521

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// #945: the slot sets how long a Geas lasts, and only a well-formed, unexpired
// one holds a creature.
func TestGeasDurationAndLife(t *testing.T) {
	for slot, days := range map[int]int{5: 30, 6: 30, 7: 365, 8: 365, 9: 0} {
		if seconds, ok := GeasDuration(slot); !ok || seconds != days*86400 {
			t.Fatalf("slot %d: %d %v", slot, seconds, ok)
		}
	}
	if _, ok := GeasDuration(4); ok {
		t.Fatal("a level 4 slot casts no Geas")
	}

	effect := GeasEffect{CastID: "cast", CasterID: "caster", Command: "Guard the bridge", SlotLevel: 8, StartedAt: 100, ExpiresAt: 100 + 365*86400}
	if !effect.Live(100) || !effect.Live(effect.ExpiresAt-1) || effect.Live(effect.ExpiresAt) || effect.Live(99) {
		t.Fatal("a slot 8 Geas holds for 365 days")
	}
	long := effect
	long.ExpiresAt += 86400 // 366 days
	if long.Live(100) {
		t.Fatal("no slot gives 366 days")
	}
	forever := effect
	forever.SlotLevel, forever.ExpiresAt = 9, 0
	if !forever.Live(100 + 1000*86400) {
		t.Fatal("a slot 9 Geas has no end of its own")
	}

	raw, err := json.Marshal(map[string]GeasEffect{GeasKey: effect})
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := LiveGeas(raw, 200); !ok || got != effect {
		t.Fatalf("read: %+v %v", got, ok)
	}
	if _, ok := LiveGeas([]byte(`{}`), 200); ok {
		t.Fatal("no Geas stored")
	}
	charm := effect.Charm()
	if charm.Condition != ConditionCharmed || charm.Creator != "caster" {
		t.Fatalf("charm: %+v", charm)
	}

	for name, command := range map[string]string{"empty": "", "padded": " go ", "lines": "go\nstay", "long": strings.Repeat("a", 201)} {
		if GeasCommandValid(command) {
			t.Fatalf("%s: valid", name)
		}
	}
	spell, ok := CohortSpellByID(GeasSpell)
	if !ok || spell.Casting != CastingMinute || spell.Concentration != 0 || spell.Somatic || spell.MaterialText != "" || spell.RangeFeet != 60 {
		t.Fatalf("spell: %+v", spell)
	}
}

// #946: a declared act deals 5d10 once a campaign day, and only under the
// caster's own live Geas of that cast.
func TestGeasViolationDamage(t *testing.T) {
	cast, target := uuid.New(), uuid.New()
	effect := GeasEffect{CastID: cast.String(), CasterID: "caster", Command: "Guard the bridge", SlotLevel: 5, StartedAt: 100, ExpiresAt: 100 + 30*86400}
	act := GeasViolation{EventID: uuid.New(), CastID: cast, TargetID: target, At: 200}
	if reason := GeasViolationReason(effect, act, "caster"); reason != "" {
		t.Fatalf("a direct act under a live Geas: %s", reason)
	}

	for name, change := range map[string]func(*GeasEffect, *GeasViolation){
		"no event":        func(_ *GeasEffect, v *GeasViolation) { v.EventID = uuid.Nil },
		"another cast":    func(_ *GeasEffect, v *GeasViolation) { v.CastID = uuid.New() },
		"another caster":  func(g *GeasEffect, _ *GeasViolation) { g.CasterID = "someone else" },
		"before the cast": func(_ *GeasEffect, v *GeasViolation) { v.At = 99 },
		"after the end":   func(g *GeasEffect, v *GeasViolation) { v.At = g.ExpiresAt },
	} {
		g, v := effect, act
		if change(&g, &v); GeasViolationReason(g, v, "caster") == "" {
			t.Errorf("%s: deals damage", name)
		}
	}

	punished := 300
	effect.PunishedAt = &punished
	if act.At = 86399; GeasViolationReason(effect, act, "caster") == "" {
		t.Error("a second act that day deals damage")
	}
	if act.At = 86400; GeasViolationReason(effect, act, "caster") != "" {
		t.Error("an act the next day deals none")
	}

	if rolls, total, err := RollGeasDamage(&constDice{face: 20}); err != nil || total != 50 || len(rolls) != 5 {
		t.Fatalf("damage: %v %d %v", rolls, total, err)
	}

	spell, _ := CohortSpellByID(GeasSpell)
	if !slices.ContainsFunc(spell.Choices(), func(c SpellChoice) bool { return c.ID == GeasDisobeyed }) || !FollowUp(GeasDisobeyed) || FollowUp("") {
		t.Error("the declared act is a follow-up without a slot")
	}
}
