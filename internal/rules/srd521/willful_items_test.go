package srd521

import (
	"encoding/json"
	"strings"
	"testing"
)

// The Wind Fan, the Dragon Orb and the Manual of Golems do what their records say.
func TestWillfulItemsMatchTheCatalogue(t *testing.T) {
	records := catalogue(t)
	for id, item := range willfulItems {
		r := records[id]
		place := map[string]itemPlace{"hold": placeHeld, "wear": placeWorn, "none": placeTouched}[r.Equip.Mode]
		if item.open != (r.Attunement.Mode != "required") || item.place != place {
			t.Errorf("%s: %+v, printed %+v", id, item, r)
		}
		m, ok := ReadMagicItem([]byte(`{"srd521_item":"` + itemIdentityPrefix + id + `/variant/standard"}`))
		if gives := m.Gives(); !ok || !m.Playable() || strings.Contains(gives, "attuned to it, and you must") || strings.Contains(gives, "%!") {
			t.Errorf("%s gives %q", id, gives)
		}
	}
	read := func(id, key string, into any) {
		t.Helper()
		if err := json.Unmarshal(records[id].Details[key], into); err != nil {
			t.Fatal(id, err)
		}
	}
	var fan ItemWindFan
	read(WindFanID, "wind_fan", &fan)
	if s := willfulItems[WindFanID].spells[0]; s.id != fan.Spell || s.dc != fan.SaveDC || s.wears != fan.RepeatUse.FailurePercentCumulative {
		t.Errorf("%+v, printed %+v", s, fan)
	}
	var orb ItemDragonOrb
	read(DragonOrbID, "dragon_orb", &orb)
	item := willfulItems[DragonOrbID]
	if (item.recharge != recharge{max: orb.MaxCharges, die: orb.RegainDice.Sides, plus: orb.RegainBonus}) || OrbSaveDC != orb.SaveDC || orbSuggestsDC != orb.CharmedSpellSaveDC {
		t.Errorf("%+v, printed %+v", item, orb)
	}
	spells := map[string]itemSpell{}
	for _, s := range item.spells {
		spells[s.id] = s
	}
	for _, printed := range orb.Spells {
		if s := spells[printed.Spell]; !s.ruled || s.cost != printed.ChargeCost || s.at != printed.SpellLevel || s.dc != printed.SaveDC {
			t.Errorf("%+v, printed %+v", s, printed)
		}
	}
	if call := spells[orbCall]; len(spells) != len(orb.Spells)+2 || !call.ruled || call.hours*3600 != orb.CallCooldownSeconds {
		t.Errorf("%+v", spells)
	}
	var manual ItemManualOfGolems
	read(ManualOfGolemsID, "manual_of_golems", &manual)
	if manual.DecipherSlots != golemSlots || manual.DecipherSlotLevel != golemSlotLevel || manual.UnableDamage.Dice != golemHarmDice || manual.UnableDamage.Sides != 6 || len(golems) != len(manual.Golems) {
		t.Errorf("%+v", manual)
	}
	for i, row := range manual.Golems {
		g := golems[i]
		if g.kind+"-golem" != row.Golem || g.most != row.TableMax || g.days != row.Days || g.gp != row.CostGP {
			t.Errorf("%+v, printed %+v", g, row)
		}
	}
}

// Each use of a Wind Fan before the next dawn adds 20 percent to the chance that it tears.
func TestWindFanWears(t *testing.T) {
	spell, _ := CohortSpellByID(GustOfWindSpell)
	fan := ItemFacts{Instance: "fan", ID: WindFanID, Owned: true, Held: true}
	use := func(face int) *SpellItemUse {
		t.Helper()
		casting, reason := SpellItemCasting(fan, spell, 0)
		if reason != "" || casting.SaveDC != 13 || casting.Wears != 20*len(fan.Spent) {
			t.Fatal(reason, casting)
		}
		u, err := UseSpellItem(&CharacterSheet{}, fan, casting, &attackDice{values: []int{face - 1}})
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	first := use(1)
	if first.Failed || first.Percent != 0 || first.Line() != "" || len(first.Spent) != 1 {
		t.Fatalf("%+v %q", first, first.Line())
	}
	fan.Spent = first.Spent
	second := use(21)
	if second.Failed || second.Destroyed() || len(second.Spent) != 2 || !strings.Contains(second.Line(), "1d100 shows 21, over 20, so it works") {
		t.Fatalf("%+v %q", second, second.Line())
	}
	fan.Spent = second.Spent
	third := use(40)
	if !third.Torn() || !third.Destroyed() || !strings.Contains(third.Line(), "1d100 shows 40, and on 40 or less it fails: the Wind Fan tears into useless, nonmagical tatters") {
		t.Fatalf("%+v %q", third, third.Line())
	}
	if _, err := Recharge(&fan, []WandRechargeEvent{{ID: "dawn"}}, &attackDice{}); err != nil || len(fan.Spent) != 0 {
		t.Fatal(err, fan.Spent)
	}
}

// Only somebody who controls a Dragon Orb casts from it, and one it has Charmed keeps it.
func TestDragonOrbControl(t *testing.T) {
	charges := 7
	orb := ItemFacts{Instance: "orb", ID: DragonOrbID, Owned: true, Attuned: true, Charges: &charges}
	listed := func() (ids []string) {
		for _, s := range SpellItemSpells(orb) {
			ids = append(ids, s.ID)
		}
		return ids
	}
	if ids := listed(); len(ids) != 1 || ids[0] != orbGaze {
		t.Fatal(ids)
	}
	cure, _ := CohortSpellByID(CureWoundsSpell)
	if _, reason := SpellItemCasting(orb, cure, 0); !strings.Contains(reason, "Peer into the Dragon Orb first") {
		t.Fatal(reason)
	}
	orb.Control = OrbControlled
	if ids := listed(); len(ids) != 6 {
		t.Fatal(ids)
	}
	if casting, reason := SpellItemCasting(orb, cure, 0); reason != "" || casting.Level != 9 || casting.Charges != 4 {
		t.Fatal(reason, casting)
	}
	orb.Control = OrbCharms
	if ids := listed(); len(ids) != 0 {
		t.Fatal(ids)
	}
	record, ok := DecodeItemRecord("orb", []byte(`{"srd521_id":"dragon-orb","srd521_attuned":true,"srd521_control":"charms"}`), true, false)
	if reason := UnattuneReason(record); !ok || !strings.Contains(reason, "has you Charmed") {
		t.Fatal(ok, reason)
	}
	loose, _ := DecodeItemRecord("orb", []byte(`{"srd521_id":"dragon-orb","srd521_control":"charms"}`), true, false)
	m, _ := ReadMagicItem([]byte(`{"srd521_id":"dragon-orb","srd521_attuned":true,"srd521_control":"charms"}`))
	if loose.Control != "" || !strings.Contains(m.Gives(), "its user is Charmed by it") {
		t.Fatal(loose.Control, m.Gives())
	}
}

// A found manual makes one golem, for a caster with two level 5 slots.
func TestManualOfGolems(t *testing.T) {
	for face, want := range map[int]string{1: "Clay Golem", 5: "Clay Golem", 6: "Flesh Golem", 17: "Flesh Golem", 18: "Iron Golem", 19: "Stone Golem", 20: "Stone Golem"} {
		keys, err := RollContents(ManualOfGolemsID, &attackDice{values: []int{face - 1}})
		parts, _ := keys[ItemPartsKey].(map[string]int)
		if err != nil || len(parts) != 1 || parts[want] != 1 {
			t.Errorf("%d: %v %v", face, keys, err)
		}
	}
	if WorkDays("days-30") != 30 || WorkDays(CastingHour) != 0 {
		t.Error("the days of work")
	}
	for class, want := range map[string]map[int]bool{"wizard": {9: false, 10: true}, "warlock": {8: false, 9: true}, "fighter": {20: false}} {
		for level, reads := range want {
			if got := ReadsGolems(resourceBuild(t, class, level, 16).sheet()); got != reads {
				t.Errorf("%s %d reads it: %v", class, level, got)
			}
		}
	}
}
