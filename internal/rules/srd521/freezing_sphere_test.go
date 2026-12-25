package srd521

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestIceTrapsSwimmers(t *testing.T) {
	ice := Iced("cast", 17)
	if ice.Validate() != nil || ice.Condition != ConditionRestrained || TrappedDC(ice) != 17 || !strings.HasPrefix(ice.ID, EscapableInstancePrefix(IceSource)) {
		t.Fatalf("%+v", ice)
	}
	if held, err := (Conditions{}).WithInstance(ice); err != nil || !held.Has(ConditionRestrained) {
		t.Fatalf("%+v %v", held, err)
	}
	if TrappedDC(ConditionInstance{Source: RubbleSource}) != RubbleDC || TrappedDC(ConditionInstance{Source: EntangleSource, EscapeDC: 12}) != 0 {
		t.Fatal("only rubble and ice trap a creature")
	}
}

// Whoever has the globe can throw it, hand it on or set it down, within a minute.
func TestHeldGlobe(t *testing.T) {
	g := NewGlobe("cast", "me", "Nyx", "here", 7, 16, 100)
	uses := func(now int) string {
		var ids []string
		for _, c := range GlobeUses(g, "me", now) {
			if !c.Slotless || !GlobeUse(c.ID) {
				t.Fatalf("%+v", c)
			}
			ids = append(ids, c.ID)
		}
		return strings.Join(ids, " ")
	}
	if !g.valid() || !g.Live(159) || g.Live(160) || !g.Due(160) || g.Due(159) || uses(159) != "throw-globe give-globe drop-globe" || uses(160) != "" {
		t.Fatalf("%+v: %s", g, uses(159))
	}
	g.Order, g.OrderedIn = json.RawMessage(`{}`), "fight"
	if !g.valid() {
		t.Fatal("an order makes it invalid")
	}
	g.PassTo("ally", "Hound", "there")
	if !g.valid() || g.Order != nil || g.OrderedIn != "" || g.Location != "there" || uses(120) != "throw-globe take-globe" {
		t.Fatalf("%+v: %s", g, uses(120))
	}
	g.PassTo("", "", "there")
	if !g.valid() || uses(120) != "take-globe" {
		t.Fatalf("%+v: %s", g, uses(120))
	}
	for what, spoil := range map[string]func(*HeldGlobe){
		"no cast":     func(g *HeldGlobe) { g.CastID = "" },
		"slot 5":      func(g *HeldGlobe) { g.SlotLevel = 5 },
		"no DC":       func(g *HeldGlobe) { g.DC = 0 },
		"two minutes": func(g *HeldGlobe) { g.ExpiresAt = 220 },
		"no place":    func(g *HeldGlobe) { g.Location = "" },
		"no name":     func(g *HeldGlobe) { g.Holder = "ally" },
		"half order":  func(g *HeldGlobe) { g.OrderedIn = "fight" },
	} {
		bad := *g
		if spoil(&bad); bad.valid() {
			t.Errorf("%s is valid", what)
		}
	}
	var none *HeldGlobe
	if none.Live(0) || none.Due(0) || GlobeUses(none, "me", 0) != nil {
		t.Fatal("no globe is live")
	}
	if GlobeDice(6) != 10 || GlobeDice(9) != 13 {
		t.Fatal("dice")
	}
}

// Holding the globe back is an option of the cast. Its later uses are entries that the
// sheet lists only while a globe is live.
func TestHoldGlobeChoice(t *testing.T) {
	spell, ok := CohortSpellByID(FreezingSphereSpell)
	if !ok || !slices.ContainsFunc(spell.Choices(), func(c SpellChoice) bool { return c.ID == HoldGlobe }) {
		t.Fatalf("%+v", spell.Choices())
	}
	for _, id := range []string{HoldGlobe, ThrowGlobe, GiveGlobe, DropGlobe, TakeGlobe} {
		parsed, choice, ok := ParseCohortEntry(FreezingSphereSpell + ":" + id)
		if !ok || parsed.ID != FreezingSphereSpell || choice != id {
			t.Errorf("%s: %q %t", id, choice, ok)
		}
		if _, _, ok := ParseCohortEntry(ShatterSpell + ":" + id); ok {
			t.Errorf("Shatter has %s", id)
		}
		if listed := slices.ContainsFunc(spell.Choices(), func(c SpellChoice) bool { return c.ID == id }); listed != (id == HoldGlobe) {
			t.Errorf("%s listed: %t", id, listed)
		}
	}
	if ChoiceDealsDamage(FreezingSphereSpell, HoldGlobe) || !ChoiceDealsDamage(FreezingSphereSpell, "") {
		t.Fatal("a globe that is held back deals no damage yet")
	}
}
