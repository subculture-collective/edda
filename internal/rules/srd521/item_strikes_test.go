package srd521

import (
	"cmp"
	"encoding/json"
	"strings"
	"testing"
)

// #2357: the items with strikes match their catalogue records, and each strike has rules for
// what it does.
func TestStrikeItemsMatchTheCatalogue(t *testing.T) {
	records := catalogue(t)
	for id, item := range strikeItems {
		r, ok := records[id]
		if !ok {
			t.Errorf("%s: no record", id)
			continue
		}
		place := map[string]itemPlace{"none": placeTouched, "carry": placeTouched, "hold": placeHeld, "wield": placeHeld, "wear": placeWorn, "wear-or-hold": placeWorn}[r.Equip.Mode]
		if item.open != (r.Attunement.Mode == "none") || item.place != place || item.unit == "" && item.max != r.Charges.Maximum {
			t.Errorf("%s: open %v, place %d and %d charges; printed %s, %s and %d", id, item.open, item.place, item.max, r.Attunement.Mode, r.Equip.Mode, r.Charges.Maximum)
		}
		base := ""
		if IsWeaponItem(id) {
			base = `,"srd521_base":"` + itemIdentityPrefix + namedWeapons[id].base + `/variant/standard"`
		}
		family, variant, _ := strings.Cut(id, "/")
		m, ok := ReadMagicItem([]byte(`{"srd521_item":"` + itemIdentityPrefix + family + `/variant/` + cmp.Or(variant, "standard") + `"` + base + `}`))
		if gives := m.Gives(); !ok || !m.Playable() || item.power == "" || !strings.Contains(gives, item.power) || strings.Contains(gives, "%!") {
			t.Errorf("%s gives %q", id, gives)
		}
	}
	// Every printed saving throw has the DC and the ability of its strike.
	for strike, printed := range map[string][3]string{
		gemBeam: {GemOfBrightnessID, "gem_of_brightness", "second_command_word"}, pipesFrighten: {pipesFrighten, "pipes_of_haunting", "save"},
		rodRules: {rodRules, "rulership", ""}, maceTerror: {maceTerror, "mace_of_terror", ""}, hornBlast: {hornBlast, "horn_of_blasting", ""},
		robeDazzles: {robeDazzles, "scintillating", "stun"}, starsShoot: {starsRing, "shooting_stars", "shooting_stars"},
		geyserStrikes: {"decanter-of-endless-water", "decanter", ""}, dustParches: {"dust-of-dryness", "dryness", ""}, sphereDevours: {"sphere-of-annihilation", "annihilation", "move"},
		beansBurst: {"bag-of-beans", "beans", ""}, talismanGood: {talismanGood, "talisman_good", "rebuke"}, talismanEvil: {talismanEvil, "talisman_evil", "ultimate_end"},
		beadBursts: {beadBursts, "force", ""}, dustChokes: {dustChokes, "sneezing", ""},
	} {
		text := records[printed[0]].Details[printed[1]]
		if printed[2] != "" {
			var parts map[string]json.RawMessage
			if err := json.Unmarshal(text, &parts); err != nil {
				t.Fatal(strike, err)
			}
			text = parts[printed[2]]
		}
		var save struct {
			Ability string `json:"save_ability"`
			DC      int    `json:"save_dc"`
			Short   string `json:"ability"`
			ShortDC int    `json:"dc"`
			Geyser  string `json:"geyser_save"`
			WaterDC int    `json:"geyser_save_dc"`
			Dump    string `json:"save"`
		}
		if err := json.Unmarshal(text, &save); err != nil {
			t.Fatal(strike, err)
		}
		ability, dc := save.Ability+save.Short+save.Geyser+save.Dump, save.DC+save.ShortDC+save.WaterDC
		own, saves := 0, ""
		for _, s := range spellItems[powerItem(strike)].spells {
			if s.id == strike {
				own = s.dc
			}
		}
		switch s := itemStrikes[strike]; {
		case s.area != nil:
			saves = s.area.Ability
		case s.hold != nil:
			saves = s.hold.Ability
		}
		if own != dc || saves != ability {
			t.Errorf("%s: DC %d %s, printed DC %d %q (%s)", strike, own, saves, dc, ability, text)
		}
	}
	for id, s := range itemStrikes {
		kinds := 0
		for _, has := range []bool{s.area != nil, s.attack != nil, s.hold != nil} {
			if has {
				kinds++
			}
		}
		if kinds != 1 || !IsItemPower(id) || !IsItemStrike(id) || powerItem(id) == "" || !strings.HasSuffix(s.rule, ".") {
			t.Errorf("%s: %+v", id, s)
		}
	}
}

// Whoever wears a Talisman of Pure Good and is attuned to it has +2 to spell attack rolls.
func TestTalismansHelpSpellAttacks(t *testing.T) {
	f := resourceBuild(t, "cleric", 17, 16)
	for attuned, want := range map[bool]int{true: 1, false: 0} {
		got := f.wornSheet(magicRecord(t, talismanGood, "standard", "", attuned)).spellAttack
		if len(got) != want || want == 1 && got[0].Value != 2 {
			t.Errorf("attuned %t: %+v", attuned, got)
		}
	}
	if CanAttuneTo(f.sheet(), talismanGood) != "" || CanAttuneTo(resourceBuild(t, "wizard", 17, 16).sheet(), talismanGood) != "Only a Cleric or Paladin can attune to the Talisman of Pure Good." {
		t.Error("a Talisman of Pure Good is for a Cleric or a Paladin")
	}
}
