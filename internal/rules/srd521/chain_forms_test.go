package srd521

import (
	"slices"
	"strings"
	"testing"
)

func orderIDs(s Summon) []string {
	var out []string
	for _, o := range s.FamiliarOrders() {
		out = append(out, o.ID)
	}
	return out
}

// Each special form of Pact of the Chain fights with its own stat block and obeys orders to
// take the actions printed there (#1535). To help or to stay beside a
// foe is any familiar's (#1712).
func TestChainFormsAndTheirOrders(t *testing.T) {
	for form, want := range map[string]struct {
		hp     int
		orders []string
	}{
		FoeImp:            {21, []string{"invisibility", "shape-shift-rat", "shape-shift-raven", "shape-shift-spider", "shape-shift-true"}},
		FoePseudodragon:   {10, []string{"sting"}},
		FoeQuasit:         {25, []string{"scare", "invisibility", "shape-shift-bat", "shape-shift-centipede", "shape-shift-toad", "shape-shift-true"}},
		FoeSkeleton:       {13, nil},
		FoeSprite:         {10, []string{"heart-sight", "invisibility"}},
		SphinxForm:        {24, nil},
		VenomousSnakeForm: {5, nil},
	} {
		want.orders = append(want.orders, FamiliarHelp, FamiliarStay)
		s, m, err := NewFamiliar(ChainCastPrefix+form, "warlock", "cast")
		if err != nil || m.HP.Average != want.hp || !slices.Equal(orderIDs(s), want.orders) {
			t.Errorf("%s: %d Hit Points, orders %v, %v", form, m.HP.Average, orderIDs(s), err)
			continue
		}
		block := s.Roster()
		if roster := form != SphinxForm && form != VenomousSnakeForm; (block != nil) != roster || roster && block.Slug != form {
			t.Errorf("%s fights with %+v", form, block)
		}
		// An order needs no Investment, and only one of its own is an order.
		for _, order := range want.orders {
			s.Command = order
			if s.Order() == nil || s.Attacks() || s.Validate() != nil {
				t.Errorf("%s: order %s: %v", form, order, s.Validate())
			}
		}
		for _, no := range []string{"sting ", "shape-shift-wolf", "multiattack", SummonCommandAttack} {
			if s.Command = no; s.Order() != nil || s.Validate() == nil {
				t.Errorf("%s took the order %q", form, no)
			}
		}
	}
	// Only Pact of the Chain gives these forms, and a Slaad Tadpole is none of them.
	for _, choice := range []string{FoeImp, FoeSprite, ChainCastPrefix + "slaad-tadpole", ChainCastPrefix + FoeImp + ".fey"} {
		if _, _, err := NewFamiliar(choice, "warlock", "cast"); err == nil {
			t.Errorf("%s made a familiar", choice)
		}
	}
}

// An exchanged attack is any familiar's own first attack; the changed damage needs
// Investment (#1536, #1548). The Attack action makes a Pseudodragon's two Bites (#1547).
func TestFamiliarStrikesAndCounts(t *testing.T) {
	for choice, want := range map[string]struct {
		name    string
		count   int
		strikes int
	}{
		"chain-imp":                 {"Sting", 1, 1},
		"chain-pseudodragon":        {"Bite", 2, 1},
		"chain-pseudodragon@fly":    {"Bite", 2, 3},
		"chain-quasit@fly":          {"Rend", 1, 3},
		"chain-skeleton":            {"Shortsword", 1, 1},
		"chain-sprite@fly":          {"Needle Sword", 1, 3},
		"chain-sphinx-of-wonder":    {"Rend", 1, 1},
		"chain-bat":                 {"Bite", 1, 1},
		"chain-venomous-snake@swim": {"Bite", 1, 3},
	} {
		s := investedFamiliar(t, choice, "")
		a, err := FamiliarAttack(s, SummonCommandAttack, "")
		if err != nil || a.Name != want.name || a.Count != want.count || len(s.FamiliarStrikes()) != want.strikes {
			t.Errorf("%s: %+v, strikes %v, %v", choice, a, s.FamiliarStrikes(), err)
		}
	}
	// The one it shoots with is named.
	sprite := investedFamiliar(t, "chain-sprite", "")
	if a, err := FamiliarAttack(sprite, SummonCommandAttack, SpriteEnchantingBow); err != nil || a.Name != "Enchanting Bow" || a.Bonus != 6 {
		t.Errorf("bow: %+v %v", a, err)
	}
	if _, err := FamiliarAttack(sprite, SummonCommandAttack, "shortbow"); err == nil {
		t.Error("a Sprite shot a Shortbow")
	}
	if s := investedFamiliar(t, "chain-seahorse", ""); len(s.FamiliarStrikes()) != 0 {
		t.Errorf("a Seahorse strikes with %v", s.FamiliarStrikes())
	}
}

// Investment's save DC replaces the familiar's printed one, and nobody else's (#1549).
func TestFamiliarSaveDC(t *testing.T) {
	invested := investedFamiliar(t, "chain-pseudodragon@fly", "")
	plain := investedFamiliar(t, "chain-pseudodragon", "")
	raised := Summon{Source: AnimateDeadSpell, Kind: SummonSkeleton, Investment: InvestmentFly}
	if got := FamiliarSaveDC(invested, StingDC, 14); got != 14 {
		t.Errorf("invested: DC %d", got)
	}
	if got := FamiliarSaveDC(plain, StingDC, 14); got != StingDC {
		t.Errorf("without Investment: DC %d", got)
	}
	if got := FamiliarSaveDC(raised, StingDC, 14); got != StingDC {
		t.Errorf("no familiar: DC %d", got)
	}
}

// The chosen type takes the place of Bludgeoning, Piercing and Slashing damage only, and
// only on a commanded or exchanged attack.
func TestFamiliarTurnsDamage(t *testing.T) {
	imp := investedFamiliar(t, "chain-imp@fly", SummonCommandAttackRadiant)
	hit := &AttackReceipt{DamageType: "piercing", FoeExtra: []FoeDamage{{Damage: 7, DamageType: "poison"}}}
	imp.Turned(hit)
	if hit.DamageType != "radiant" || hit.FoeExtra[0].DamageType != "poison" || !slices.Contains(hit.SourceIDs, investmentSource) {
		t.Errorf("turned: %+v", hit)
	}
	for name, s := range map[string]Summon{
		"own damage":  investedFamiliar(t, "chain-imp@fly", SummonCommandAttack),
		"uninvested":  investedFamiliar(t, "chain-imp", SummonCommandAttackRadiant),
		"not ordered": investedFamiliar(t, "chain-imp@fly", ""),
	} {
		hit := &AttackReceipt{DamageType: "piercing"}
		if s.Turned(hit); hit.DamageType != "piercing" || len(hit.SourceIDs) != 0 {
			t.Errorf("%s: %+v", name, hit)
		}
	}
}

// A form of the Shape-Shift changes the Speed; Investment's stays.
func TestFamiliarFormPace(t *testing.T) {
	imp, invested := investedFamiliar(t, "chain-imp", ""), investedFamiliar(t, "chain-imp@fly", "")
	quasit := investedFamiliar(t, "chain-quasit@swim", "")
	for _, c := range []struct {
		s    Summon
		form string
		want int
	}{{imp, "", 40}, {imp, "rat", 20}, {imp, "raven", 60}, {imp, FoeTrueForm, 40}, {invested, "rat", 40}, {invested, "raven", 60}, {quasit, "bat", 40}, {quasit, "toad", 40}} {
		if got, err := c.s.FormPace(c.form); err != nil || got != c.want {
			t.Errorf("%s as %q: %d %v, want %d", c.s.Kind, c.form, got, err, c.want)
		}
	}
	if _, err := imp.FormPace("wolf"); err == nil {
		t.Error("an Imp became a wolf")
	}
	record, err := imp.Record()
	if err != nil {
		t.Fatal(err)
	}
	for form, flies := range map[string]bool{"": true, "raven": true, "rat": false, "spider": false} {
		if got := CanFly(record, &FoeStatBlock{Slug: FoeImp, Form: form}, &imp); got != flies {
			t.Errorf("an Imp as %q flies: %v", form, got)
		}
	}
	if !CanFly(record, &FoeStatBlock{Slug: FoeImp, Form: "rat"}, &invested) {
		t.Error("Investment's Fly Speed went with the form")
	}
	if form, err := (FoeStatBlock{Slug: FoeImp, Version: imp.Version}).InForm("rat"), error(nil); err != nil || form.Form != "rat" {
		t.Errorf("in form: %+v", form)
	}
}

// Reaction Resistance halves what the stat block doesn't already resist or ignore.
func TestFamiliarTakes(t *testing.T) {
	imp, skeleton := investedFamiliar(t, "chain-imp@fly", ""), investedFamiliar(t, "chain-skeleton@fly", "")
	for _, c := range []struct {
		s    Summon
		kind string
		want int
	}{{imp, "fire", 0}, {imp, "poison", 0}, {imp, "cold", 50}, {imp, "slashing", 100}, {skeleton, "bludgeoning", 200}, {skeleton, "poison", 0}, {skeleton, "piercing", 100}} {
		if got := c.s.FamiliarTakes(c.kind, 100); got != c.want {
			t.Errorf("%s takes %d of 100 %s damage, want %d", c.s.Kind, got, c.kind, c.want)
		}
	}
	if !strings.Contains(imp.FamiliarOrders()[0].What, "Invisibility") {
		t.Errorf("order: %+v", imp.FamiliarOrders()[0])
	}
}
