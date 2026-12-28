package srd521

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// The robes, the necklace and the rod do what their catalogue records say.
func TestRegaliaMatchTheCatalogue(t *testing.T) {
	records := catalogue(t)
	read := func(id, key string, into any) {
		t.Helper()
		if err := json.Unmarshal(records[id].Details[key], into); err != nil {
			t.Fatal(id, err)
		}
	}
	for id, item := range regalia {
		r := records[id]
		place := map[string]itemPlace{"hold": placeHeld, "wear": placeWorn}[r.Equip.Mode]
		if item.open || r.Attunement.Mode != "required" || item.place != place {
			t.Errorf("%s: %+v, printed %+v", id, item, r)
		}
		m, ok := ReadMagicItem([]byte(`{"srd521_item":"` + itemIdentityPrefix + id + `/variant/standard"}`))
		if gives := m.Gives(); !ok || !m.Playable() || !strings.Contains(gives, "attuned") || strings.Contains(gives, "%!") {
			t.Errorf("%s gives %q", id, gives)
		}
	}

	var stars struct {
		Saves    int `json:"saving_throw_bonus"`
		Missiles struct {
			Stars   int                 `json:"large_stars"`
			Spell   string              `json:"spell"`
			Level   int                 `json:"spell_level"`
			Returns struct{ Sides int } `json:"stars_return"`
			When    string              `json:"return_when"`
		}
	}
	read(RobeOfStarsID, "stars", &stars)
	robe := regalia[RobeOfStarsID]
	if (robe.recharge != recharge{max: stars.Missiles.Stars, die: stars.Missiles.Returns.Sides, dusk: stars.Missiles.When == "daily-at-dusk"}) || robe.held.saves != stars.Saves || robe.spells[0].id != stars.Missiles.Spell || robe.spells[0].at != stars.Missiles.Level {
		t.Errorf("the Robe of Stars: %+v, printed %+v", robe, stars)
	}
	if text := robe.recharge.text(); text != "regains 1d6 each dusk" {
		t.Error(text)
	}

	var archmagi struct {
		Classes []string `json:"attunement_by_any_of"`
		Armor   struct {
			Base int `json:"base_armor_class"`
		}
		War struct{ Bonus int } `json:"war_mage"`
	}
	read(RobeOfTheArchmagiID, "archmagi", &archmagi)
	if e := wornEffects[RobeOfTheArchmagiID]; !e.attune || !e.spellSaves || e.base != archmagi.Armor.Base || e.spellDC != archmagi.War.Bonus || e.spellAttack != archmagi.War.Bonus || !slices.Equal(e.classes, archmagi.Classes) {
		t.Errorf("the Robe of the Archmagi: %+v, printed %+v", e, archmagi)
	}

	var beads struct {
		Classes []string                         `json:"attunement_by_any_of"`
		Found   struct{ Dice, Sides, Bonus int } `json:"magic_beads"`
		Action  string                           `json:"cast_action"`
		Table   []struct {
			Max   int
			Spell string
			Bead  string
			Level int `json:"spell_level"`
		} `json:"beads_table"`
	}
	read(NecklaceOfPrayerBeadsID, "necklace_of_prayer_beads", &beads)
	necklace := regalia[NecklaceOfPrayerBeadsID]
	if !slices.Equal(necklace.classes, beads.Classes) || (beadsFound != foundDice{beads.Found.Dice, beads.Found.Sides, beads.Found.Bonus}) || beads.Action != "bonus" || len(beads.Table) != len(prayerBeads) {
		t.Errorf("the necklace: %+v, printed %+v", necklace, beads)
	}
	for i, row := range beads.Table {
		bead, spell := prayerBeads[i], necklace.spells[i]
		if bead.most != row.Max || spell.id != row.Spell || spell.at != row.Level || !strings.EqualFold(strings.ReplaceAll(row.Bead, "-", " "), bead.name) || !spell.daily || spell.part != bead.name || spell.time != CastingBonusAction {
			t.Errorf("%s: %+v, printed %+v", bead.name, spell, row)
		}
		if _, ok := ItemSpell(spell.id, spell.level()); !ok {
			t.Errorf("Edda doesn't cast %s", spell.id)
		}
	}

	var rod struct {
		Spells []string
		Aura   struct {
			Bright  int `json:"bright_light_radius_feet"`
			Dim     int `json:"dim_light_additional_feet"`
			Armor   int `json:"armor_class_bonus"`
			Saves   int `json:"saving_throw_bonus"`
			Minutes int `json:"duration_minutes"`
		} `json:"protective_aura"`
	}
	read(RodOfAlertnessID, "alertness", &rod)
	power, _ := WornPowerOf(RodOfAlertnessID)
	if rod.Aura.Bright != GlowFeet || rod.Aura.Dim != GlowFeet || rod.Aura.Armor != power.Guards || rod.Aura.Saves != power.Guards || rod.Aura.Minutes*60 != power.Seconds {
		t.Errorf("the rod's aura: %+v, printed %+v", power, rod.Aura)
	}
	for i, s := range regalia[RodOfAlertnessID].spells {
		if s.id != rod.Spells[i] || s.cost != 0 || s.daily {
			t.Errorf("the rod casts %+v, printed %s", s, rod.Spells[i])
		}
	}
}

// Each face of the d20 is one bead, and only the beads that are found cast.
func TestPrayerBeads(t *testing.T) {
	found, err := RollContents(NecklaceOfPrayerBeadsID, &seqDice{faces: []int{4, 1, 6, 7, 13, 17, 20}})
	if err != nil {
		t.Fatal(err)
	}
	beads := found[ItemPartsKey].(map[string]int)
	want := map[string]int{"Bead of Blessing": 2, "Bead of Curing": 1, "Bead of Favor": 1, "Bead of Smiting": 1, "Bead of Summons": 0, "Bead of Wind Walking": 1}
	for name, n := range want {
		if beads[name] != n {
			t.Errorf("%s: %d, want %d of %v", name, beads[name], n, beads)
		}
	}
	item := ItemFacts{Instance: "beads", ID: NecklaceOfPrayerBeadsID, Owned: true, Worn: true, Attuned: true, Parts: beads}
	bless, _ := ItemSpell(BlessSpell, 0)
	cast := func(spell string) (*ItemCasting, string) {
		t.Helper()
		record, ok := itemSpellRecord(spell)
		if !ok {
			t.Fatal(spell)
		}
		return SpellItemCasting(item, record, 0)
	}
	casting, reason := cast(BlessSpell)
	if reason != "" || casting.Time != CastingBonusAction || bless.ID != BlessSpell {
		t.Fatalf("%+v %q", casting, reason)
	}
	for _, times := range []int{1, 2} {
		item.Spent = append(item.Spent, BlessSpell)
		if _, reason := cast(BlessSpell); (reason != "") != (times == 2) {
			t.Errorf("after %d casts of Bless: %q", times, reason)
		}
	}
	if _, reason := cast(GuardianOfFaithSpell); !strings.Contains(reason, "no Bead of Summons left") {
		t.Error(reason)
	}
	if curing, reason := cast(CureWoundsSpell); reason != "" || curing.Level != 2 {
		t.Errorf("%+v %q", curing, reason)
	}
	events := []WandRechargeEvent{{ID: "dawn:1", Kind: RechargeDawn}}
	if _, err := Recharge(&item, events, &zeroFaces{}); err != nil || len(item.Spent) != 0 {
		t.Errorf("at dawn: %+v, %v", item, err)
	}
}

// The Robe of the Archmagi gives a base Armor Class only to whoever wears no armor, beside a
// Shield and never lower than another base, and raises the spell save DC and attack.
func TestRobeOfTheArchmagi(t *testing.T) {
	build, stats := speciesCharacter(t, "human", "", "wizard")
	hp := build.StartingHP()
	wearing := func(attuned bool) *CharacterSheet {
		t.Helper()
		worn, err := WithWorn(stats, uuid.NewString(), magicRecord(t, RobeOfTheArchmagiID, "standard", "", attuned), true)
		if err != nil {
			t.Fatal(err)
		}
		sheet, err := Project(worn, 1, hp, hp, 0)
		if err != nil {
			t.Fatal(err)
		}
		return sheet
	}
	own, err := Project(stats, 1, hp, hp, 0)
	if err != nil {
		t.Fatal(err)
	}
	on := wearing(true)
	base := func(s *CharacterSheet) int { return s.Defenses["armor-class"].Value }
	if base(on)-base(own) != 5 {
		t.Errorf("AC %d to %d: %+v", base(own), base(on), on.Defenses["armor-class"])
	}
	if got, was := SpellSaveDC(on), SpellSaveDC(own); got != was+2 {
		t.Errorf("DC %d to %d", was, got)
	}
	if len(on.spellAttack) != 1 || on.spellAttack[0].Value != 2 || on.SpellSaveItem().Label == "" {
		t.Errorf("%+v", on.spellAttack)
	}
	before := base(on)
	applyMageArmor(on)
	if base(on) != before {
		t.Errorf("Mage Armor over the robe: %+v", on.Defenses["armor-class"])
	}
	applyMageArmor(own)
	raiseArmorBase(own, Term{Label: "robe", Value: 15})
	if base(own) != base(on) {
		t.Errorf("the robe over Mage Armor: %+v", own.Defenses["armor-class"])
	}
	if off := wearing(false); base(off) != base(on)-5 || SpellSaveDC(off) != SpellSaveDC(on)-2 {
		t.Error("it works without the attunement")
	}
	if reason := CanAttuneTo(on, RobeOfTheArchmagiID); reason != "" {
		t.Error(reason)
	}
	if reason := CanAttuneTo(resourceBuild(t, "cleric", 5, 10).sheet(), RobeOfTheArchmagiID); reason != "Only a Sorcerer, Warlock or Wizard can attune to the Robe of the Archmagi." {
		t.Error(reason)
	}
}

// A planted Rod of Alertness guards the character who no longer holds it, once a day.
func TestPlantedRod(t *testing.T) {
	f := resourceBuild(t, "fighter", 5, 10)
	const now = 1000
	rod := magicRecord(t, RodOfAlertnessID, "standard", "", true)
	held := f.wornSheet(rod)
	if _, ok := held.ItemAdvantage(AdvantageInitiative); !ok {
		t.Error("no Advantage on Initiative")
	}
	power, _ := WornPowerOf(RodOfAlertnessID)
	item, _ := DecodeItemRecord("item-0", rod, true, true)
	if reason := WornPowerReason(held, f.wearingStats(rod), item, now); reason != "" {
		t.Fatal(reason)
	}
	effect := power.Start(uuid.NewString(), item, now, false)
	effect.Choice = uuid.NewString()
	var stats map[string]any
	_ = json.Unmarshal(f.stats(nil), &stats)
	stats[PotionsKey] = []PotionEffect{effect}
	raw, _ := json.Marshal(stats)
	planted, err := Project(raw, f.level, f.hp, f.hp, f.xp)
	if err != nil {
		t.Fatal(err)
	}
	own := f.sheet()
	if planted.Defenses["armor-class"].Value != own.Defenses["armor-class"].Value+1 || planted.Saves["wisdom"].Value != own.Saves["wisdom"].Value+1 {
		t.Errorf("AC %+v, saves %+v", planted.Defenses["armor-class"], planted.Saves["wisdom"])
	}
	if _, ok := planted.ItemAdvantage("perception"); ok {
		t.Error("the planted rod still gives what a held one does")
	}
	if !Glows(raw, now) || Glows(raw, now+600) || len(EndedWornPowers(raw, now, true)) != 0 {
		t.Error("the light")
	}
	if lights := HeldLights(raw, now); len(lights) != 1 || lights[0].Bright != 60 || lights[0].Dim != 60 {
		t.Errorf("%+v", lights)
	}
	item.Held = false
	if reason := WornPowerReason(planted, raw, item, now); reason != "" {
		t.Errorf("it can't be pulled out: %q", reason)
	}
	if reason := WornPowerReason(own, f.stats(nil), item, now); !strings.Contains(reason, "Hold the Rod of Alertness first") {
		t.Error(reason)
	}
	item.Held, item.Spent = true, []string{RodOfAlertnessID}
	if reason := WornPowerReason(own, f.stats(nil), item, now); !strings.Contains(reason, "until the next dawn") {
		t.Error(reason)
	}
	if !slices.Contains(ClockItems(), RodOfAlertnessID) || !slices.Contains(ClockItems(), RobeOfStarsID) || !AtDusk(RobeOfStarsID) || AtDusk(RodOfAlertnessID) {
		t.Error("the clock")
	}
}
