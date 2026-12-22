package srd521

import (
	"strings"
	"testing"
)

func investedFamiliar(t *testing.T, choice, command string) Summon {
	t.Helper()
	s, _, err := NewFamiliar(choice, "caster", "cast")
	if err != nil {
		t.Fatal(err)
	}
	s.Command = command
	return s
}

// The casting's choice carries the movement only for a Pact of the Chain
// casting, and the warlock list offers it only with Investment (#1546).
func TestInvestmentCastChoices(t *testing.T) {
	for _, choice := range []string{"chain-bat@fly", "chain-bat.fey@swim", "chain-sphinx-of-wonder@fly", "chain-venomous-snake"} {
		if !ChainCast(choice) {
			t.Errorf("%s refused", choice)
		}
	}
	for _, choice := range []string{"bat@fly", "ritual-bat@swim", "chain-bat@walk", "chain-bat@fly@swim", "chain-sphinx-of-wonder.fey", "sphinx-of-wonder"} {
		if _, _, _, ok := ParseFamiliarChoice(choice); ok {
			t.Errorf("%s accepted", choice)
		}
	}
	plain, invested := chainCastChoices(false), chainCastChoices(true)
	if strings.Contains(plain[0].ID, "@") || len(invested)-4 != 2*(len(plain)-4) || invested[0].ID != "chain-venomous-snake@fly" {
		t.Fatalf("choices %d %d %+v", len(plain), len(invested), invested[0])
	}
	snake := investedFamiliar(t, "chain-venomous-snake@fly", "")
	m, err := snake.Record()
	if err != nil || m.Speeds["fly"] != 40 || m.Speeds["swim"] != 30 {
		t.Fatalf("speeds %+v %v", m.Speeds, err)
	}
	swim := investedFamiliar(t, "chain-venomous-snake@swim", "")
	if m, err := swim.Record(); err != nil || m.Speeds["swim"] != 40 || m.Speeds["fly"] != 0 {
		t.Fatalf("swim %+v %v", m.Speeds, err)
	}
	// The shared record is not changed by one familiar's speeds.
	if c, err := SmallCreature(VenomousSnakeForm); err != nil || c.Record.Speeds["swim"] != 30 || c.Record.Speeds["fly"] != 0 {
		t.Fatalf("record %+v %v", c.Record.Speeds, err)
	}
}

// Rend deals its Slashing and its Radiant damage (#1687), and a command may
// change only Bludgeoning, Piercing or Slashing damage (#1548).
func TestFamiliarAttack(t *testing.T) {
	s := investedFamiliar(t, "chain-sphinx-of-wonder@fly", SummonCommandAttack)
	// d20 15, d4 4, 2d6 6 and 6.
	r, err := ResolveSummonAttack(s, 10, IncomingAttack{}, &faceDice{faces: []int{15, 4, 6, 6}})
	if err != nil || r.Damage != 7 || r.DamageType != "slashing" || len(r.FoeExtra) != 1 || r.FoeExtra[0].Damage != 12 || r.FoeExtra[0].DamageType != "radiant" {
		t.Fatalf("rend %+v %v", r, err)
	}
	s.Command = SummonCommandAttackNecrotic
	r, err = ResolveSummonAttack(s, 10, IncomingAttack{}, &faceDice{faces: []int{15, 4, 6, 6}})
	if err != nil || r.DamageType != "necrotic" || r.FoeExtra[0].DamageType != "radiant" {
		t.Fatalf("necrotic %+v %v", r, err)
	}
	for name, c := range map[string]struct {
		choice, command, want string
	}{
		"fire":      {"chain-giant-fire-beetle@fly", SummonCommandAttackRadiant, "only Bludgeoning"},
		"no attack": {"chain-seahorse@swim", SummonCommandAttack, "has no attack"},
		"dodge":     {"chain-bat@fly", SummonCommandDodge, "choose the familiar's attack"},
		"force":     {"chain-bat@fly", "attack-force", "choose the familiar's attack"},
		"ordinary":  {"chain-bat", SummonCommandAttack, "choose the familiar's attack"},
	} {
		if _, err := FamiliarAttack(investedFamiliar(t, c.choice, ""), c.command); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	plain := investedFamiliar(t, "chain-bat", "")
	if _, err := ResolveSummonAttack(plain, 10, IncomingAttack{}, &faceDice{faces: []int{15}}); err == nil {
		t.Fatal("an ordinary familiar attacked")
	}
	plain.Command = SummonCommandAttack
	if plain.Validate() == nil {
		t.Fatal("an ordinary familiar took a command")
	}
}
