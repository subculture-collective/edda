package srd521

import (
	"slices"
	"strings"
	"testing"
)

// Each spell is cast with the ability of the class that prepares it, and one
// that two classes prepare with the better.
func TestCastsBelongToAClass(t *testing.T) {
	record, _ := classed(t, ClassLevel{"wizard", 3}, ClassLevel{"cleric", 3})
	record.Abilities["intelligence"], record.Abilities["wisdom"] = 18, 14
	sheet := projected(t, record, 6)
	seen := map[string]int{}
	for _, spell := range sheet.Spellcasting.Spells {
		if spell.Class == "" || !spell.Prepared || spell.ChoiceRequired {
			continue
		}
		b, own := *record, *sheet
		BindClassCasting(&b, &own, spell.ID)
		if len(own.every()) != 2 || LevelIn(own.all(), "cleric") != 3 {
			t.Fatalf("a cast of %s forgets the other class", spell.ID)
		}
		if want := map[string]int{"wizard": 4, "cleric": 2}[spell.Class]; b.Class != spell.Class || own.Spellcasting.Modifier.Value != want || LevelIn(&own, spell.Class) != 3 {
			t.Errorf("%s of the %s is cast by the %s with %+d", spell.ID, spell.Class, b.Class, own.Spellcasting.Modifier.Value)
		}
		seen[spell.Class]++
	}
	if seen["wizard"] < 6 || seen["cleric"] < 6 {
		t.Errorf("checked %v", seen)
	}

	record, _ = classed(t, ClassLevel{"bard", 1}, ClassLevel{"cleric", 1})
	for _, class := range []string{"bard", "cleric"} {
		share := record.share(class)
		if !slices.Contains(share.Spells, "cure-wounds") {
			share.Spells[slices.IndexFunc(share.Spells, func(id string) bool { spell, _ := CohortSpellByID(id); return spell.Level == 1 })] = "cure-wounds"
		}
	}
	record.Casting.SpellCohort.Spells = slices.Compact(slices.Sorted(slices.Values(slices.Concat(record.share("bard").Spells, record.share("cleric").Spells))))
	for class, scores := range map[string][2]int{"bard": {16, 13}, "cleric": {13, 16}} {
		b := *record.copied()
		b.Abilities["charisma"], b.Abilities["wisdom"] = scores[0], scores[1]
		own := projected(t, &b, 2)
		BindClassCasting(&b, own, "cure-wounds")
		if b.Class != class || own.Spellcasting.Modifier.Value != 3 {
			t.Errorf("Charisma %d and Wisdom %d: cast by the %s with %+d", scores[0], scores[1], b.Class, own.Spellcasting.Modifier.Value)
		}
	}
}

// Pact Magic's slots go first, whichever class's spell they cast. A Short Rest
// gives them back alone, and a Long Rest the shared ones too.
func TestSlotsOfSeveralClasses(t *testing.T) {
	b, sheet := classed(t, ClassLevel{"wizard", 1}, ClassLevel{"warlock", 1})
	slots := func() [2]int { return [2]int{uses(sheet, "pact-slot-1")[0], uses(sheet, "spell-slot-1")[0]} }
	for i, want := range [][2]int{{0, 2}, {0, 1}, {0, 0}} {
		if id := SlotResource(sheet, 1); (id == "pact-slot-1") != (i == 0) {
			t.Fatalf("cast %d spends %s", i+1, id)
		}
		part, _ := b.Part("wizard", 2)
		spendSlot(part, sheet.As("wizard"), 1)
		whole, err := part.Whole()
		if err != nil {
			t.Fatal(err)
		}
		b = whole
		if sheet = projected(t, b, 2); slots() != want {
			t.Fatalf("cast %d leaves %v, want %v", i+1, slots(), want)
		}
	}
	for _, rest := range []struct {
		event string
		want  [2]int
	}{{RestCompleted, [2]int{1, 0}}, {LongRestCompleted, [2]int{1, 2}}} {
		RecoverClassResources(b, sheet, &RechargeEvent{Event: rest.event})
		if sheet = projected(t, b, 2); slots() != rest.want {
			t.Fatalf("after %s %v, want %v", rest.event, slots(), rest.want)
		}
	}
}

// Hit Dice are counted by their size.
func TestHitDiceOfSeveralClasses(t *testing.T) {
	b, sheet := classed(t, ClassLevel{"fighter", 3}, ClassLevel{"paladin", 2}, ClassLevel{"sorcerer", 1})
	if text := HitDiceText(b.HitDicePools()); text != "5 d10 and 1 d6" {
		t.Fatalf("Hit Dice %q", text)
	}
	if ten, six := uses(sheet, "hit-dice"), uses(sheet, "hit-dice-d6"); ten != [2]int{5, 5} || six != [2]int{1, 1} {
		t.Fatalf("Hit Dice %v and %v", ten, six)
	}
	for entry, want := range map[string]string{
		"hit-dice-5+hit-dice-d6-1": "", "hit-dice-d6-1": "", "hit-dice-6": "Only 5 d10 Hit Dice remain.",
		"hit-dice-d6-2": "Only 1 d6 Hit Dice remain.", "hit-dice-d8-1": "The character has no d8 Hit Dice of that kind.",
	} {
		if _, reason := RestDice(b, entry); reason != want {
			t.Errorf("%s: %q, want %q", entry, reason, want)
		}
	}
	for want := 5; want > 0; want-- {
		if sides := SpendLargestHitDie(b); sides != 10 {
			t.Fatalf("spends a d%d with %d d10 left", sides, want)
		}
	}
	if sides := SpendLargestHitDie(b); sides != 6 || b.HitDice != 0 || SpendLargestHitDie(b) != 0 {
		t.Fatalf("spends a d%d last, %d left", sides, b.HitDice)
	}
	b.restoreHitDice(sheet)
	if text := HitDiceText(b.HitDicePools()); b.HitDice != 6 || text != "5 d10 and 1 d6" {
		t.Fatalf("restored %d: %q", b.HitDice, text)
	}
}

// A Cleric's and a Paladin's Channel Divinity have their own uses.
func TestChannelDivinityOfTwoClasses(t *testing.T) {
	record, sheet := classed(t, ClassLevel{"cleric", 2}, ClassLevel{"paladin", 3})
	var pools []string
	for _, r := range sheet.Resources {
		if strings.HasSuffix(r.ID, FeatureChannelDivinity) {
			pools = append(pools, r.ID)
		}
	}
	if len(pools) != 2 {
		t.Fatalf("pools %v", pools)
	}
	for class, entry := range map[string]string{"cleric": ChannelDivineSpark, "paladin": ChannelDivineSense} {
		b, own := *record.copied(), *sheet
		BindChannel(&b, &own, entry)
		b.Features.ChannelDivinitySpent++
		whole, err := b.Whole()
		if err != nil {
			t.Fatal(err)
		}
		after := projected(t, whole, 5)
		for _, id := range pools {
			spent := 0
			if id == own.ResourceID(FeatureChannelDivinity) {
				spent = 1
			}
			if was, is := uses(sheet, id), uses(after, id); is != [2]int{was[0] - spent, was[1]} {
				t.Errorf("%s: %s %v after %v", class, id, is, was)
			}
		}
	}
}

// Second Wind, Bardic Inspiration and Wild Shape go by their own class's level,
// and a Wizard copies only spells that its Wizard levels let it prepare.
func TestFeaturesGoByTheirClassLevel(t *testing.T) {
	b, sheet := classed(t, ClassLevel{"fighter", 2}, ClassLevel{"bard", 5})
	receipt, err := UseSecondWind(b, sheet, &seqDice{faces: []int{4}})
	if err != nil || receipt.FighterLevel != 2 {
		t.Errorf("Second Wind heals %+v: %v", receipt, err)
	}
	if LevelIn(sheet, "bard") != 5 || CharacterLevel(sheet) != 7 || !slices.ContainsFunc(sheet.Resources, func(r Resource) bool { return r.Label == "Bardic Inspiration (d8)" }) {
		t.Errorf("Bard %d of %d", LevelIn(sheet, "bard"), CharacterLevel(sheet))
	}

	b, _ = classed(t, ClassLevel{"wizard", 2}, ClassLevel{"cleric", 4})
	found := OwnedBook{ID: SpellbookID, Owner: "someone", Readers: []string{"me"}, Spells: []string{"identify", "find-familiar", "misty-step", "fireball"}}
	b.Features.Spellbook.Book = slices.DeleteFunc(b.Features.Spellbook.Book, func(id string) bool { return id == "identify" || id == "find-familiar" })
	offer, err := OfferBook(b, 6, "book", "me", found)
	if err != nil || len(offer.Spells) != 2 {
		t.Errorf("offers %+v: %v", offer, err)
	}
	if _, err := PlanScrollCopy(b, 6, "misty-step"); err == nil || !strings.Contains(err.Error(), "level 2 Wizard") {
		t.Errorf("copies a level 2 spell: %v", err)
	}
}
