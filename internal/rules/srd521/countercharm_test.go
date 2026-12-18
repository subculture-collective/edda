package srd521

import (
	"encoding/json"
	"strings"
	"testing"
)

func countercharmBard(t *testing.T, level, xp int) *CharacterSheet {
	t.Helper()
	build := Build{Class: "bard", Armor: "none", HitDice: 1, Skills: []string{"performance"}, Expertise: []string{}, Abilities: map[string]int{"strength": 10, "dexterity": 14, "constitution": 14, "intelligence": 10, "wisdom": 12, "charisma": 16},
		Bard: &BardFixture{Profile: BardFixtureProfile, Entitled: true}}
	data, err := json.Marshal(map[string]any{"srd521": build})
	if err != nil {
		t.Fatal(err)
	}
	hp := 10 + (level-1)*7
	sheet, err := Project(data, level, hp, hp, xp)
	if err != nil {
		t.Fatal(err)
	}
	return sheet
}

func frightened() CountercharmTrigger {
	return CountercharmTrigger{Creature: "Ally", DistanceFeet: 30, Condition: ConditionFrightened, Failed: true, Modifier: 1, DC: 14, ReactionAvailable: true}
}

func TestCountercharmRerollsTheSaveWithAdvantage(t *testing.T) {
	bard := countercharmBard(t, 7, 23000)
	// Two fresh d20s, 2 and 18, keep the higher: 18 + 1 beats DC 14.
	r, err := ResolveCountercharm(bard, frightened(), &zeroFaces{2, 18})
	if err != nil || !r.Success || r.Die != 18 || r.Total != 19 || len(r.Dice) != 2 {
		t.Fatalf("receipt: %+v %v", r, err)
	}
	// Two low dice still fail, and the Bard may be its own subject.
	self := frightened()
	self.DistanceFeet, self.Condition = 0, "Charmed"
	if r, err := ResolveCountercharm(bard, self, &zeroFaces{2, 5}); err != nil || r.Success || r.Die != 5 || r.Condition != ConditionCharmed {
		t.Fatalf("self: %+v %v", r, err)
	}
	// The receipt never carries the DC.
	if raw, _ := json.Marshal(r); strings.Contains(string(raw), `"dc"`) {
		t.Fatalf("receipt leaks the DC: %s", raw)
	}
}

func TestCountercharmRefusesEveryOtherTrigger(t *testing.T) {
	bard := countercharmBard(t, 7, 23000)
	for name, edit := range map[string]func(*CountercharmTrigger){
		"31 feet":             func(c *CountercharmTrigger) { c.DistanceFeet = 31 },
		"a negative distance": func(c *CountercharmTrigger) { c.DistanceFeet = -1 },
		"another condition":   func(c *CountercharmTrigger) { c.Condition = ConditionPoisoned },
		"a successful save":   func(c *CountercharmTrigger) { c.Failed = false },
		"no Reaction":         func(c *CountercharmTrigger) { c.ReactionAvailable = false },
		"a repeated reroll":   func(c *CountercharmTrigger) { c.Rerolled = true },
		"an unnamed creature": func(c *CountercharmTrigger) { c.Creature = "" },
	} {
		trigger := frightened()
		edit(&trigger)
		faces := &zeroFaces{2, 18}
		if _, err := ResolveCountercharm(bard, trigger, faces); err == nil || len(*faces) != 2 {
			t.Errorf("%s: %v, %d dice left", name, err, len(*faces))
		}
	}
	// A Bard of level 5 has no Countercharm, and a sheet that is no Bard has none.
	if _, err := ResolveCountercharm(countercharmBard(t, 5, 6500), frightened(), &zeroFaces{2, 18}); err == nil {
		t.Error("a level 5 Bard used it")
	}
	if _, err := ResolveCountercharm(nil, frightened(), &zeroFaces{2, 18}); err == nil {
		t.Error("no sheet used it")
	}
	if capabilities := countercharmBard(t, 7, 23000).Capabilities; !capabilities[len(capabilities)-1].Playable {
		t.Error("the level-seven Bard lacks the Countercharm capability")
	}
}

func TestDecodePendingCountercharmFailsClosed(t *testing.T) {
	valid := []byte(`{"srd521_countercharm":{"id":"effect-1","encounter_id":"encounter-1","target_id":"00000000-0000-0000-0000-000000000001","condition":"frightened","ability":"wisdom","modifier":1,"dc":14,"die":2,"source":"srd-5.2.1:content/spells/fear","creator":"00000000-0000-0000-0000-000000000002"}}`)
	pending, err := DecodePendingCountercharm(valid)
	if err != nil || pending == nil || pending.DC != 14 {
		t.Fatalf("pending trigger: %#v %v", pending, err)
	}
	for _, raw := range [][]byte{
		[]byte(`{"srd521_countercharm":{"id":"effect-1","encounter_id":"encounter-1","target_id":"target","condition":"poisoned","ability":"wisdom","modifier":1,"dc":14,"die":2,"source":"srd-5.2.1:content/spells/fear","creator":"creator"}}`),
		[]byte(`{"srd521_countercharm":{"id":"effect-1","encounter_id":"encounter-1","target_id":"target","condition":"frightened","ability":"wisdom","modifier":1,"dc":14,"die":18,"source":"srd-5.2.1:content/spells/fear","creator":"creator"}}`),
		[]byte(`{"srd521_countercharm":{"id":"effect-1","encounter_id":"encounter-1","target_id":"target","condition":"frightened","ability":"wisdom","modifier":1,"dc":14,"die":2,"source":"srd-5.2.1:content/spells/fear","creator":"creator","client":"no"}}`),
	} {
		if pending, err := DecodePendingCountercharm(raw); err == nil || pending != nil {
			t.Errorf("accepted unsupported trigger: %#v %v", pending, err)
		}
	}
}
