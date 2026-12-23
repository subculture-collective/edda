package srd521

import (
	"slices"
	"strings"
	"testing"
)

func chargedWand(id string, charges int) ItemFacts {
	w := ownedItem(id)
	w.Held, w.Attuned, w.Charges = true, true, intp(charges)
	return w
}

// #2357 I23: the wand table is the catalogue's own: charges, costs, save DCs,
// recharge, last charge and who may attune.
func TestChargedItemsMatchTheCatalogue(t *testing.T) {
	batch244, err := LoadItems244()
	if err != nil {
		t.Fatal(err)
	}
	batch245, err := LoadItems245()
	if err != nil {
		t.Fatal(err)
	}
	type source struct {
		max, dc, die, plus, lastDie, destroyedOn int
		caster                                   bool
		costs                                    map[string]int
		most                                     int
	}
	records := map[string]source{}
	for _, f := range batch244.Families {
		if d := f.Variants[0].Details.Binding; d != nil {
			costs := map[string]int{}
			for _, s := range d.Spells {
				costs[s.Spell] = s.ChargeCost
			}
			records[f.ID] = source{d.MaxCharges, d.SaveDC, d.Recharge.Dice.Sides, d.Recharge.Bonus, d.LastCharge.DieSides, d.LastCharge.DestroyedOn, false, costs, 0}
		}
	}
	single := func(spell string, cost int) map[string]int { return map[string]int{spell: cost} }
	for _, f := range batch245.Families {
		switch d := f.Variants[0].Details; {
		case d.Fear != nil:
			costs := map[string]int{}
			for _, s := range d.Fear.Spells {
				costs[s.Spell] = s.ChargeCost
			}
			records[f.ID] = source{d.Fear.MaxCharges, d.Fear.SaveDC, d.Fear.Recharge.Dice.Sides, d.Fear.Recharge.Bonus, d.Fear.LastCharge.DieSides, d.Fear.LastCharge.DestroyedOn, false, costs, 0}
		case d.Fireballs != nil:
			p := d.Fireballs
			records[f.ID] = source{p.MaxCharges, p.SaveDC, p.Recharge.Dice.Sides, p.Recharge.Bonus, p.LastCharge.DieSides, p.LastCharge.DestroyedOn, len(p.AttunementByAnyOf) > 0, single(p.Spell, p.BaseChargeCost), p.MaximumChargesPerCast}
		case d.LightningBolts != nil:
			p := d.LightningBolts
			records[f.ID] = source{p.MaxCharges, p.SaveDC, p.Recharge.Dice.Sides, p.Recharge.Bonus, p.LastCharge.DieSides, p.LastCharge.DestroyedOn, len(p.AttunementByAnyOf) > 0, single(p.Spell, p.BaseChargeCost), p.MaximumChargesPerCast}
		case d.Paralysis != nil:
			p := d.Paralysis
			records[f.ID] = source{p.MaxCharges, p.SaveDC, p.Recharge.Dice.Sides, p.Recharge.Bonus, p.LastCharge.DieSides, p.LastCharge.DestroyedOn, len(p.AttunementByAnyOf) > 0, single(WandOfParalysisID, p.ChargeCost), 0}
			power := itemPowers[WandOfParalysisID]
			if power.RangeFeet != p.RangeFeet || afflictions[WandOfParalysisID].Seconds != 60*p.DurationMinutes || afflictions[WandOfParalysisID].Ability != p.SaveAbility {
				t.Errorf("paralysis: %+v %+v", power, p)
			}
		case d.Web != nil:
			p := d.Web
			records[f.ID] = source{p.MaxCharges, p.SaveDC, p.Recharge.Dice.Sides, p.Recharge.Bonus, p.LastCharge.DieSides, p.LastCharge.DestroyedOn, len(p.AttunementByAnyOf) > 0, single(p.Spell, p.ChargeCost), 0}
		}
	}
	played := 0
	for id, want := range records {
		id = strings.TrimPrefix(id, itemIdentityPrefix)
		item, ok := chargedItems[id]
		if !ok {
			t.Errorf("%s: not in the table", id)
			continue
		}
		played++
		if item.max != want.max || item.die != want.die || item.plus != want.plus || lastChargeDie != want.lastDie || want.destroyedOn != 1 || item.caster != want.caster || len(item.spells) != len(want.costs) {
			t.Errorf("%s: %+v, printed %+v", id, item, want)
		}
		for _, s := range item.spells {
			if want.costs[s.id] != s.cost || s.dc != want.dc || s.most != want.most {
				t.Errorf("%s: %s %+v, printed %+v", id, s.id, s, want)
			}
			if _, ok := CohortSpellByID(s.id); !ok {
				t.Errorf("%s: Edda does not cast %s", id, s.id)
			}
		}
	}
	if played != len(chargedItems) {
		t.Errorf("%d of %d items compared", played, len(chargedItems))
	}
	if fear := chargedItems[WandOfFearID].spells[1]; fear.feet != 60 {
		t.Errorf("fear %+v", fear)
	}
}

// #2357 I23: the levels an item offers are the ones its charges pay for.
func TestChargedCasting(t *testing.T) {
	fireball, _ := CohortSpellByID(FireballSpell)
	command, _ := CohortSpellByID(CommandSpell)
	fear, _ := CohortSpellByID(FearSpell)
	web, _ := CohortSpellByID(WebSpell)
	for name, tc := range map[string]struct {
		item       ItemFacts
		spell      CohortSpell
		level      int
		cost, want int
		reason     string
	}{
		"at its lowest":              {chargedWand(WandOfFireballsID, 7), fireball, 0, 1, 3, ""},
		"named at its lowest":        {chargedWand(WandOfFireballsID, 7), fireball, 3, 1, 3, ""},
		"two levels higher":          {chargedWand(WandOfFireballsID, 3), fireball, 5, 3, 5, ""},
		"three levels higher":        {chargedWand(WandOfFireballsID, 7), fireball, 6, 0, 0, "The Wand of Fireballs does not cast Fireball at that level."},
		"below its level":            {chargedWand(WandOfFireballsID, 7), fireball, 2, 0, 0, "The Wand of Fireballs does not cast Fireball at that level."},
		"with too few charges":       {chargedWand(WandOfFireballsID, 2), fireball, 5, 0, 0, "The Wand of Fireballs has 2 charges left, and this takes 3."},
		"with none left":             {chargedWand(WandOfFireballsID, 0), fireball, 0, 0, 0, "The Wand of Fireballs has 0 charges left, and this takes 1."},
		"a spell it doesn't have":    {chargedWand(WandOfFireballsID, 7), fear, 0, 0, 0, "The Wand of Fireballs does not cast Fear."},
		"the first of two spells":    {chargedWand(WandOfFearID, 7), command, 0, 1, 1, ""},
		"the second of two spells":   {chargedWand(WandOfFearID, 7), fear, 3, 3, 3, ""},
		"a level it can't raise":     {chargedWand(WandOfFearID, 7), fear, 4, 0, 0, "The Wand of Fear does not cast Fear at that level."},
		"the web":                    {chargedWand(WandOfWebID, 1), web, 0, 1, 2, ""},
		"more charges than it holds": {chargedWand(WandOfWebID, 8), web, 0, 0, 0, "The charges of the Wand of Web are not known."},
	} {
		casting, reason := ChargedCasting(tc.item, tc.spell, tc.level)
		if reason != tc.reason || (casting == nil) != (tc.reason != "") {
			t.Errorf("%s: %+v %q", name, casting, reason)
			continue
		}
		if casting != nil && (casting.Charges != tc.cost || casting.Level != tc.want || casting.Source != prefix+"magic-items/"+tc.item.ID) {
			t.Errorf("%s: %+v", name, casting)
		}
	}
	for name, tc := range map[string]struct {
		change func(*ItemFacts)
		reason string
	}{
		"someone else's": {func(i *ItemFacts) { i.Owned = false }, "Edda casts no spell from that item."},
		"not attuned":    {func(i *ItemFacts) { i.Attuned = false }, "You must be attuned to the Wand of Web."},
		"in the pack":    {func(i *ItemFacts) { i.Held = false }, "You must hold the Wand of Web."},
		"unknown":        {func(i *ItemFacts) { i.Charges = nil }, "The charges of the Wand of Web are not known."},
		"another item":   {func(i *ItemFacts) { i.ID = MissileWandID }, "Edda casts no spell from that item."},
	} {
		item := chargedWand(WandOfWebID, 7)
		tc.change(&item)
		if casting, reason := ChargedCasting(item, web, 0); casting != nil || reason != tc.reason {
			t.Errorf("%s: %+v %q", name, casting, reason)
		}
		if spells := ChargedSpells(item); spells != nil {
			t.Errorf("%s: offers %+v", name, spells)
		}
	}
}

// #2357 I23: the sheet lists what the charges left can cast.
func TestChargedSpells(t *testing.T) {
	list := func(item ItemFacts) string {
		var out []string
		for _, s := range ChargedSpells(item) {
			levels := make([]string, len(s.SlotLevels))
			for i, l := range s.SlotLevels {
				levels[i] = string(rune('0' + l))
			}
			out = append(out, s.ID+":"+strings.Join(levels, ","))
		}
		return strings.Join(out, " ")
	}
	for _, tc := range []struct {
		item ItemFacts
		want string
	}{
		{chargedWand(WandOfFireballsID, 7), "fireball:3,4,5"},
		{chargedWand(WandOfFireballsID, 2), "fireball:3,4"},
		{chargedWand(WandOfFireballsID, 0), ""},
		{chargedWand(WandOfBindingID, 7), "hold-monster:5 hold-person:2"},
		{chargedWand(WandOfBindingID, 4), "hold-person:2"},
		{chargedWand(WandOfFearID, 2), "command:1"},
		{chargedWand(WandOfParalysisID, 1), "wand-of-paralysis:"},
	} {
		if got := list(tc.item); got != tc.want {
			t.Errorf("%s with %d: %q, want %q", tc.item.ID, *tc.item.Charges, got, tc.want)
		}
	}
	var choices []string
	for _, c := range ChargedSpells(chargedWand(WandOfFearID, 7))[0].Choices {
		choices = append(choices, c.ID)
	}
	slices.Sort(choices)
	want := []string{CommandFlee, CommandGrovel}
	slices.Sort(want)
	if !slices.Equal(choices, want) {
		t.Errorf("the Wand of Fear commands %v", choices)
	}
	if !ChargedSpells(chargedWand(WandOfParalysisID, 1))[0].GrantedAction {
		t.Error("the ray is listed as a spell")
	}
}

// #2357 I23: an item's spell needs no component, and only its own options.
func TestChargedSupplied(t *testing.T) {
	fear, _ := CohortSpellByID(FearSpell)
	casting, _ := ChargedCasting(chargedWand(WandOfFearID, 7), fear, 0)
	spell := casting.Supplied(fear)
	area, ok := spell.Area()
	if !spell.NoVerbal || spell.Somatic || spell.MaterialText != "" || spell.Costly || !ok || area.SizeFeet != 60 {
		t.Errorf("%+v %+v", spell, area)
	}
	if own, _ := fear.Area(); own.SizeFeet != 30 {
		t.Errorf("the caster's own Fear reaches %d feet", own.SizeFeet)
	}
	command, _ := CohortSpellByID(CommandSpell)
	casting, _ = ChargedCasting(chargedWand(WandOfFearID, 7), command, 0)
	if reason := casting.accessReason(command, CommandFlee, 1); reason != "" {
		t.Error(reason)
	}
	for _, c := range command.Choices() {
		if c.ID != CommandFlee && c.ID != CommandGrovel && casting.accessReason(command, c.ID, 1) == "" {
			t.Errorf("the Wand of Fear commands %s", c.ID)
		}
	}
	// A scroll still needs its Verbal and Somatic components.
	if spell := (&ItemCasting{Label: SpellScrollItem, Spell: FearSpell, Level: 3}).Supplied(fear); spell.NoVerbal || !spell.Somatic {
		t.Errorf("%+v", spell)
	}
}

// #2357 I23: charges are spent with the last charge's d20, and Use Magic
// Device can keep them.
func TestSpendItemCharges(t *testing.T) {
	fireball, _ := CohortSpellByID(FireballSpell)
	plain, thief := rogueBuild(t, 13).sheet(), thiefBuild(t, 13).sheet()
	for name, tc := range map[string]struct {
		sheet       *CharacterSheet
		charges     int
		level       int
		dice        zeroFaces
		after, roll int
		destroyed   bool
		line        string
	}{
		"some of them":       {plain, 7, 5, nil, 4, 0, false, " The Wand of Fireballs spends 3 charges and has 4 left."},
		"the last, kept":     {plain, 1, 3, zeroFaces{2}, 0, 2, false, " The Wand of Fireballs spends 1 charge and has 0 left. It spent its last charge: 1d20 shows 2, so it survives."},
		"the last, lost":     {plain, 3, 5, zeroFaces{1}, 0, 1, true, " The Wand of Fireballs spends 3 charges and has 0 left. It spent its last charge: 1d20 shows 1, and the Wand of Fireballs crumbles into ashes."},
		"a Thief keeps them": {thief, 1, 3, zeroFaces{6}, 1, 0, false, " Use Magic Device: a 6 on the d6 spends no charge from the Wand of Fireballs; it has 1 left."},
		"a Thief spends":     {thief, 2, 3, zeroFaces{5}, 1, 0, false, " The Wand of Fireballs spends 1 charge and has 1 left."},
	} {
		item := chargedWand(WandOfFireballsID, tc.charges)
		casting, reason := ChargedCasting(item, fireball, tc.level)
		if casting == nil {
			t.Fatalf("%s: %s", name, reason)
		}
		use, err := SpendItemCharges(tc.sheet, item, casting, &tc.dice)
		if err != nil || use.Before != tc.charges || use.After != tc.after || use.LastRoll != tc.roll || use.Destroyed() != tc.destroyed || use.Line() != tc.line || len(tc.dice) != 0 {
			t.Errorf("%s: %v %+v %q", name, err, use, use.Line())
		}
		if *item.Charges != tc.charges {
			t.Errorf("%s: changed the caller's item", name)
		}
	}
	casting, _ := ChargedCasting(chargedWand(WandOfFireballsID, 7), fireball, 5)
	for name, item := range map[string]ItemFacts{"too few charges": chargedWand(WandOfFireballsID, 2), "another item": ownedItem("tinderbox")} {
		if use, err := SpendItemCharges(plain, item, casting, &zeroFaces{}); err == nil {
			t.Errorf("%s: %+v", name, use)
		}
	}
}

// #2357 I23: every dawn the item hasn't had gives 1d6 + 1 charges, once.
func TestRechargeItems(t *testing.T) {
	dawn := func(id string) WandRechargeEvent { return WandRechargeEvent{ID: id, Kind: RechargeDawn} }
	for _, id := range RechargingItems() {
		item := chargedWand(id, 1)
		dice := zeroFaces{3, 6}
		got, err := Recharge(&item, []WandRechargeEvent{dawn("d1"), dawn("d2"), dawn("d3"), dawn("d1")}, &dice)
		if err != nil || len(got) != 3 || got[0].After != 5 || got[1].After != 7 || got[2].Die != 0 || got[2].After != 7 || *item.Charges != 7 || len(dice) != 0 {
			t.Errorf("%s: %v %+v", id, err, got)
		}
		if again, err := Recharge(&item, []WandRechargeEvent{dawn("d2")}, &zeroFaces{}); err != nil || len(again) != 0 {
			t.Errorf("%s again: %v %+v", id, err, again)
		}
		if want := MissileWandSource; id == MissileWandID && got[0].SourceIDs[0] != want {
			t.Errorf("source %v", got[0].SourceIDs)
		}
	}
	other := ownedItem("tinderbox")
	if got, err := Recharge(&other, []WandRechargeEvent{dawn("d1")}, &zeroFaces{}); err != nil || got != nil {
		t.Errorf("%v %+v", err, got)
	}
}

// #2357 I23: "Requires Attunement by a Spellcaster" is anyone who can cast a
// spell of their own.
func TestChargedItemAttunement(t *testing.T) {
	fighter, caster := resourceBuild(t, "fighter", 5, 10).sheet(), completeProgressionWizard(t, 5).sheet()
	if caster.Spellcasting == nil || len(caster.Spellcasting.Spells) == 0 {
		t.Fatalf("no spells: %+v", caster.Spellcasting)
	}
	for id, item := range chargedItems {
		req := AttuneRequest{ItemFacts: ownedItem(id), FocusedShortRest: true}
		if reason := AttuneReason(caster, nil, req); reason != "" {
			t.Errorf("a Wizard and the %s: %s", id, reason)
		}
		reason, want := AttuneReason(fighter, nil, req), ""
		if item.caster {
			want = "Only a spellcaster can attune to the " + itemLabel(id) + "."
		}
		if reason != want {
			t.Errorf("a Fighter and the %s: %q", id, reason)
		}
	}
	// A live spell an item cast doesn't make its user a spellcaster.
	fighter.Spellcasting = &Spellcasting{Spells: []Spell{{ID: WebSpell, GrantedAction: true}}}
	if CanAttuneTo(fighter, WandOfWebID) == "" {
		t.Error("a follow-up of an item's spell counts as a spell of one's own")
	}
}

// #2357 I23: only whoever is attuned knows the charges; Identify tells anyone.
func TestKnownCharges(t *testing.T) {
	record := func(attuned bool, extra map[string]any) []byte {
		if extra == nil {
			extra = map[string]any{}
		}
		if attuned {
			extra["srd521_attuned"] = true
		}
		return magicProperties(t, WandOfFearID, "", "", extra)
	}
	if charges, most := KnownCharges(record(true, map[string]any{"srd521_charges": 4})); charges == nil || *charges != 4 || most != 7 {
		t.Errorf("attuned: %v of %d", charges, most)
	}
	// A wand nobody has used is full.
	if charges, most := KnownCharges(record(true, nil)); charges == nil || *charges != 7 || most != 7 {
		t.Errorf("new: %v of %d", charges, most)
	}
	if charges, most := KnownCharges(record(false, map[string]any{"srd521_charges": 4})); charges != nil || most != 0 {
		t.Errorf("not attuned: %v of %d", charges, most)
	}
	got, ok := IdentifyMagicItem(record(false, map[string]any{"srd521_charges": 4}))
	if !ok || got.Charges == nil || *got.Charges != 4 || got.AttunementRequired == nil || !*got.AttunementRequired {
		t.Errorf("identified: %+v", got)
	}
	if len(got.Properties) != 1 || got.Properties[0] != "While you hold it, casts Command (Flee or Grovel only) for 1 charge or Fear in a 60-foot Cone for 3 charges (save DC 15), with no spell slot or component; it holds 7 charges and regains 1d6 + 1 each dawn, and spending the last one risks destroying it; you must be attuned to it." {
		t.Errorf("identified: %q", got.Properties)
	}
}

// #2357 I23: the Wand of Paralysis's ray is a power, not a spell.
func TestItemPower(t *testing.T) {
	if !IsItemPower(WandOfParalysisID) || IsItemPower(WebSpell) || SourceID(WandOfParalysisID) != prefix+"magic-items/"+WandOfParalysisID || !MagicalSource(SourceID(WandOfParalysisID)) {
		t.Errorf("source %q", SourceID(WandOfParalysisID))
	}
	if AfflictionCondition(WandOfParalysisID, "") != ConditionParalyzed || AfflictionLine(WandOfParalysisID, "") == "" {
		t.Error("the ray paralyzes nobody")
	}
	ray, _ := CohortSpellByID(WandOfParalysisID)
	casting, reason := ChargedCasting(chargedWand(WandOfParalysisID, 1), ray, 0)
	if reason != "" || casting.SaveDC != 15 {
		t.Fatalf("%+v %q", casting, reason)
	}
	want := "Use the Wand of Paralysis's Paralyzing Ray, which casts no spell. It takes 1 charge of the 1 left, no spell slot and no component; save DC 15. That is the last of them: 1d20 is rolled, and on a 1 the Wand of Paralysis crumbles into ashes."
	if got := casting.ChargeNote(chargedWand(WandOfParalysisID, 1), ray); got != want {
		t.Errorf("%q", got)
	}
}
