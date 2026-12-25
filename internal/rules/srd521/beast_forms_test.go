package srd521

import (
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestBeastFormsAreEveryBeastButTheSwarms(t *testing.T) {
	forms, err := BeastFormsUpTo("30")
	if err != nil {
		t.Fatal(err)
	}
	if len(forms) != 84 {
		t.Fatalf("%d forms", len(forms))
	}
	blocks, err := StatBlocks()
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range blocks {
		want := b.Monster.Type == "beast" && !strings.HasPrefix(b.Slug, "swarm-of-")
		if _, err := BeastFormRecord(b.Slug); (err == nil) != want {
			t.Errorf("%s: %v", b.Slug, err)
		}
	}
	if forms[0].Slug != "tyrannosaurus-rex" || forms[len(forms)-1].Monster.CR != "0" {
		t.Errorf("the order starts with %s and ends with CR %s", forms[0].Slug, forms[len(forms)-1].Monster.CR)
	}
	for limit, highest := range map[string]string{"0": "0", "1/8": "1/8", "1/4": "1/4", "1/2": "1/2", "1": "1", "3": "3"} {
		up, err := BeastFormsUpTo(limit)
		if err != nil || len(up) == 0 || up[0].Monster.CR != highest {
			t.Errorf("up to %s: %d forms, %v", limit, len(up), err)
		}
	}
	for _, limit := range []string{"", "-1", "2/8", "1/3", "one"} {
		if _, err := BeastFormsUpTo(limit); err == nil {
			t.Errorf("Challenge Rating %q is read", limit)
		}
	}
}

// Each form's Multiattack is what its stat block prints, and every attack it can
// make has a record.
func TestBeastFormActionsMatchTheStatBlocks(t *testing.T) {
	forms, err := BeastFormsUpTo("30")
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{"one": 1, "two": 2, "three": 3}
	part := regexp.MustCompile(`(one|two|three) ([A-Z][a-z]+) attacks?`)
	for _, f := range forms {
		printed := map[string]int{}
		for _, a := range f.Monster.Actions {
			if a.ID != formMultiattack {
				continue
			}
			for _, m := range part.FindAllStringSubmatch(a.Text, -1) {
				printed[strings.ToLower(m[2])] += counts[m[1]]
			}
			if strings.Contains(a.Text, "uses Constrict") {
				printed[FormConstrict]++
			}
			if len(printed) == 0 {
				t.Errorf("%s: %q isn't read", f.Slug, a.Text)
			}
		}
		made := map[string]int{}
		if len(f.routines) > 0 {
			for _, id := range f.routines[0] {
				made[id]++
			}
		}
		if len(f.routines) > 1 {
			t.Errorf("%s: %d ways to take the Multiattack", f.Slug, len(f.routines))
		}
		if len(made) != len(printed) {
			t.Errorf("%s: Multiattack %v, printed %v", f.Slug, made, printed)
		}
		for id, n := range printed {
			if made[id] != n {
				t.Errorf("%s: Multiattack %v, printed %v", f.Slug, made, printed)
			}
		}
		for _, a := range f.Actions() {
			for _, id := range a.Attacks {
				if _, err := f.Part(id); err != nil {
					t.Error(err)
				}
				if f.FormAttackText(id) == "" {
					t.Errorf("%s: %s has no text", f.Slug, id)
				}
			}
		}
	}
}

func TestBeastFormRiders(t *testing.T) {
	die := func(count, sides int) MonsterHP { return MonsterHP{Dice: count, Sides: sides} }
	same := func(a, b MonsterHP) bool { return a.Dice == b.Dice && a.Sides == b.Sides }
	for _, x := range []struct {
		form, attack string
		want         FormRider
	}{
		{"wolf", "bite", FormRider{Size: "medium", Prone: true, Pack: true}},
		{"dire-wolf", "bite", FormRider{Size: "large", Prone: true, Pack: true}},
		{"crocodile", "bite", FormRider{Size: "medium", Grapple: 12, Restrained: true}},
		{"giant-crocodile", "tail", FormRider{Size: "large", Prone: true}},
		{"tyrannosaurus-rex", "bite", FormRider{Size: "large", Grapple: 17, Restrained: true}},
		{"elk", "ram", FormRider{Size: "large", Prone: true, Charge: 20, Extra: die(1, 6)}},
		{"allosaurus", "claws", FormRider{Size: "large", Prone: true, Charge: 30, Follow: "bite"}},
		{"giant-centipede", "bite", FormRider{Conditions: []string{"poisoned"}, AtStart: true}},
		{"cat", "scratch", FormRider{}},
	} {
		f, err := BeastFormRecord(x.form)
		if err != nil {
			t.Fatal(err)
		}
		r := f.Rider(x.attack)
		if !same(r.Extra, x.want.Extra) || !same(r.Instead, x.want.Instead) {
			t.Errorf("%s %s: extra %+v, instead %+v", x.form, x.attack, r.Extra, r.Instead)
		}
		r.Extra, r.Instead, x.want.Extra, x.want.Instead = MonsterHP{}, MonsterHP{}, MonsterHP{}, MonsterHP{}
		if !reflect.DeepEqual(r, x.want) {
			t.Errorf("%s %s:\n got %+v\nwant %+v", x.form, x.attack, r, x.want)
		}
	}
	// Whatever an attack's text says about a condition or a run, the rider has.
	forms, err := BeastFormsUpTo("30")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range forms {
		for _, id := range f.attackIDs() {
			r, text := f.Rider(id), f.FormAttackText(id)
			for name, x := range map[string]struct{ has, printed bool }{
				"Prone":      {r.Prone, strings.Contains(text, "Prone condition")},
				"Grappled":   {r.Grapple > 0, strings.Contains(text, "Grappled condition")},
				"Restrained": {r.Restrained, strings.Contains(text, "Restrained condition")},
				"Poisoned":   {slices.Contains(r.Conditions, "poisoned"), strings.Contains(text, "Poisoned condition")},
				"a charge":   {r.Charge > 0, strings.Contains(text, "feet straight toward")},
				"a size":     {r.Size != "", strings.Contains(text, "or smaller")},
				"Hurt":       {r.Hurt, strings.Contains(text, "doesn't have all its Hit Points") || strings.Contains(text, "doesn’t have all its Hit Points")},
			} {
				if x.has != x.printed {
					t.Errorf("%s %s: %s is %v, printed %v: %s", f.Slug, id, name, x.has, x.printed, text)
				}
			}
			if r.Rest != "" {
				t.Errorf("%s %s: unread %q", f.Slug, id, r.Rest)
			}
		}
	}
}

// Every attack of every form resolves in the hands of a creature that was turned
// into it.
func TestEveryFormAttacks(t *testing.T) {
	forms, err := BeastFormsUpTo("30")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range forms {
		p := FoeStatBlock{Slug: f.Slug, Version: f.Revision, Kept: KeptStatistics{Type: "humanoid", HP: MonsterHP{Average: 11, Dice: 2, Sides: 8, Modifier: 2}}}
		m, err := p.Record()
		if err != nil || m.Type != "humanoid" || m.HP.Average != 11 || m.AC != f.Monster.AC {
			t.Errorf("%s: %s with %d Hit Points, %v", f.Slug, m.Type, m.HP.Average, err)
		}
		if reach, err := p.FoeReach(); err != nil || reach < 5 {
			t.Errorf("%s: reach %d, %v", f.Slug, reach, err)
		}
		for _, id := range p.Attacks() {
			if len(p.ActionSequence(id, false)) != p.AttackCount(id) {
				t.Errorf("%s: %s", f.Slug, id)
			}
			_, a, err := p.FoeAttack(id)
			if err != nil {
				t.Fatal(err)
			}
			r, err := ResolveFoeAttack(p, id, 5, max(a.Attack.Reach, a.Attack.Range), IncomingAttack{Struck: StruckCreature{Size: "medium", Run: 60}}, &waveDice{faces: []int{15, 2}})
			if err != nil || r.Outcome != "hit" || r.Damage < 1 {
				t.Errorf("%s: %s: %+v, %v", f.Slug, id, r, err)
			}
		}
	}
}

func TestFormHitNeedsItsRunAndItsSize(t *testing.T) {
	elk, err := BeastFormRecord("elk")
	if err != nil {
		t.Fatal(err)
	}
	p := FoeStatBlock{Slug: elk.Slug, Version: elk.Revision, Kept: KeptStatistics{Type: "humanoid", HP: elk.Monster.HP}}
	for _, x := range []struct {
		name  string
		s     StruckCreature
		dice  []int
		prone bool
	}{
		{"a run", StruckCreature{Size: "medium", Run: 20}, []int{15, 2, 4}, true},
		{"a short run", StruckCreature{Size: "medium", Run: 15}, []int{15, 2}, false},
		{"a Huge target", StruckCreature{Size: "huge", Run: 20}, []int{15, 2}, false},
		{"an unknown size", StruckCreature{Run: 20}, []int{15, 2}, false},
	} {
		d := &queueDice{values: x.dice}
		r, err := ResolveFoeAttack(p, "ram", 10, 5, IncomingAttack{Struck: x.s}, d)
		if err != nil || r.Outcome != "hit" {
			t.Fatalf("%s: %+v, %v", x.name, r, err)
		}
		if got := r.FormHit != nil && r.FormHit.Prone && r.FormHit.Charge; got != x.prone {
			t.Errorf("%s: %+v", x.name, r.FormHit)
		}
		if x.prone && r.Damage != r.DamageModifier+3+5 {
			t.Errorf("%s: %d damage", x.name, r.Damage)
		}
	}
	wolf, err := BeastFormRecord("wolf")
	if err != nil {
		t.Fatal(err)
	}
	p = FoeStatBlock{Slug: wolf.Slug, Version: wolf.Revision, Kept: KeptStatistics{Type: "humanoid", HP: wolf.Monster.HP}}
	r, err := ResolveFoeAttack(p, "bite", 10, 5, IncomingAttack{Struck: StruckCreature{Size: "medium", Beset: true}}, &queueDice{values: []int{1, 15, 2, 2}})
	if err != nil || r.Outcome != "hit" || !slices.Contains(r.Advantage, FormPackTactics) {
		t.Errorf("Pack Tactics: %+v, %v", r, err)
	}
}
