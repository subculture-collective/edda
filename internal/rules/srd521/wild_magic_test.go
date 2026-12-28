package srd521

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// Each face of the tables gives exactly one effect, and each spell that can come out waits on
// the item to be aimed.
func TestWildTables(t *testing.T) {
	for id, table := range map[string][]wildRow{WandOfWonderID: wonderTable, HatOfManySpellsID: hatTable} {
		last := 0
		for _, row := range table {
			if row.most <= last {
				t.Fatalf("%s: row up to %d after %d", id, row.most, last)
			}
			last = row.most
			if row.die > 0 && row.rows[len(row.rows)-1].most != row.die {
				t.Fatalf("%s: the rows of 1d%d end at %d", id, row.die, row.rows[len(row.rows)-1].most)
			}
			for second := range max(1, row.die) {
				effect, err := RollWild(id, &seqDice{faces: []int{row.most, second + 1, 3}})
				if row.die == 0 {
					effect, err = RollWild(id, &seqDice{faces: []int{row.most, 3}})
				}
				if err != nil || effect.Face != row.most {
					t.Fatalf("%s, %d: %+v %v", id, row.most, effect, err)
				}
				empty := effect.Text == "" && effect.Spell == "" && effect.Condition == "" && !effect.Shrinks && effect.Harm.Count == 0 && len(effect.Yields) == 0 && effect.Rarity == ""
				if empty {
					t.Fatalf("%s, %d and %d: nothing happens", id, row.most, second+1)
				}
				if effect.Spell == "" {
					continue
				}
				facts := ItemFacts{ID: id, Owned: true, Held: true, Attuned: true, Pending: &PendingSpell{Spell: effect.Spell, Choice: effect.Choice, Count: effect.Count}}
				if waits := facts.pending(); waits == nil || effect.Choice != "" && (len(waits.choices) != 1 || waits.choices[0] != effect.Choice) {
					t.Fatalf("%s: %s %q can't be aimed", id, effect.Spell, effect.Choice)
				}
				if _, ok := CohortSpellByID(effect.Spell); !ok {
					t.Fatalf("%s: unknown spell %s", id, effect.Spell)
				}
			}
		}
		if last != 100 {
			t.Fatalf("%s ends at %d", id, last)
		}
	}
	gems, err := RollWild(WandOfWonderID, &seqDice{faces: []int{90, 4}})
	if err != nil || gems.Spell != WonderGems || gems.Count != 40 || gems.Rolled() != "1d100 shows 90" {
		t.Fatalf("gems: %+v %v", gems, err)
	}
	if GemHarm(40, 3) != 13 || GemHarm(10, 0) != 10 {
		t.Fatal("the gems' damage isn't divided equally")
	}
	if beast, _ := RollWild(WandOfWonderID, &seqDice{faces: []int{58, 3}}); !strings.Contains(beast.Text, "formed Rat appears") || beast.Rolled() != "1d100 shows 58, 1d4 shows 3" {
		t.Fatalf("a beast: %+v", beast)
	}
}

// The prizes of the hat are magic items of the rarity that its die shows, gone after an hour.
func TestWildPrizes(t *testing.T) {
	for _, rarity := range []string{"common", "uncommon", "rare"} {
		seen := map[string]bool{}
		for face := 1; face <= 60; face++ {
			prize, err := WildPrize(rarity, 1000, &constDice{face})
			if err != nil {
				t.Fatal(rarity, err)
			}
			if prize.Item.Listing.Rarity != rarity || prize.Properties[ItemFadesKey] != 4600 {
				t.Fatalf("%s: %+v", rarity, prize)
			}
			seen[prize.Item.Name] = true
		}
		if len(seen) < 3 {
			t.Fatalf("%s gives only %v", rarity, seen)
		}
	}
	if _, err := WildPrize("mythic", 0, &constDice{1}); err == nil {
		t.Fatal("a rarity that doesn't exist gives something")
	}
}

// What comes out of the items is what their catalogue records list.
func TestWildMagicMatchesTheCatalogue(t *testing.T) {
	items := catalogue(t)
	says := func(row wildRow) string {
		text := strings.ToLower(fmt.Sprintf("%s %s %s %s", row.Text, row.Spell, row.Choice, row.Condition))
		for _, y := range row.Yields {
			text += " " + y.Gear + " " + strings.ToLower(y.Prize)
			if y.Lit {
				text += " lit"
			}
		}
		return strings.NewReplacer("'", "", "’", "").Replace(text)
	}
	// matches wants each word of the printed result in the row, but for these.
	matches := func(t *testing.T, row wildRow, result string) {
		t.Helper()
		for word := range strings.SplitSeq(result, "-") {
			switch word {
			case "effect", "cast", "on", "yourself", "vial", "of", "flask", "with", "tied", "to", "one", "end", "bag", "worth", "alchemists", "black", "giant", "a":
			default:
				if !strings.Contains(says(row), word) {
					t.Errorf("%q doesn't say %q of %s", says(row), word, result)
				}
			}
		}
	}

	hat := items[HatOfManySpellsID]
	var printed struct {
		Hat struct {
			Unknown struct {
				Level int `json:"min_spell_level"`
				Cost  int `json:"material_cost_limit_gp"`
				DC    int `json:"check_dc_base"`
			} `json:"unknown_spell"`
			Table []struct {
				Max      int
				Sides    int `json:"sub_die_sides"`
				Outcomes []struct {
					Max    int
					Result string
				}
			} `json:"failure_table"`
		} `json:"hat_of_many_spells"`
		Wonder struct {
			Range   int `json:"point_range_feet"`
			DC      int `json:"spell_save_dc"`
			Effects []struct {
				To int `json:"roll_to"`
			}
			Spells   struct{ Rows []rolledResult } `json:"spell_table"`
			Creature struct {
				Table struct{ Rows []rolledResult }
			}
			Polymorph struct{ Rows []rolledResult } `json:"polymorph_table"`
		}
	}
	for _, id := range []string{HatOfManySpellsID, WandOfWonderID} {
		for key, raw := range items[id].Details {
			if err := json.Unmarshal([]byte(`{"`+key+`":`+string(raw)+`}`), &printed); err != nil {
				t.Fatal(key, err)
			}
		}
	}
	rule := printed.Hat.Unknown
	if hat.Attunement.Mode != "required" || hat.Equip.Mode != "hold" || rule.Level != 1 || rule.Cost != hatMostGP || rule.DC != 10 || len(printed.Hat.Table) != len(hatTable) {
		t.Fatalf("the hat: %+v", hat)
	}
	for i, row := range printed.Hat.Table {
		mine := hatTable[i]
		if mine.most != row.Max || mine.die != row.Sides && row.Max != 100 {
			t.Errorf("row %d: %d, 1d%d, not %d, 1d%d", i, mine.most, mine.die, row.Max, row.Sides)
		}
		if row.Max == 100 {
			continue
		}
		for j, outcome := range row.Outcomes {
			if mine.rows[j].most != outcome.Max {
				t.Errorf("row %d, %d: up to %d, not %d", i, j, mine.rows[j].most, outcome.Max)
			}
			matches(t, mine.rows[j], outcome.Result)
		}
	}

	wand := items[WandOfWonderID]
	if wand.Attunement.Mode != "required" || wand.Equip.Mode != "hold" || wand.Charges.Maximum != wandCharges.max || printed.Wonder.Range != wonderFeet || printed.Wonder.DC != wonderDC || len(printed.Wonder.Effects) != len(wonderTable) {
		t.Fatalf("the wand: %+v", wand)
	}
	for i, row := range printed.Wonder.Effects {
		if wonderTable[i].most != row.To {
			t.Errorf("row %d ends at %d, not %d", i, wonderTable[i].most, row.To)
		}
	}
	for i, rows := range map[int][]rolledResult{0: printed.Wonder.Spells.Rows, 8: printed.Wonder.Creature.Table.Rows, 16: printed.Wonder.Polymorph.Rows} {
		if len(rows) == 0 || len(rows) != len(wonderTable[i].rows) {
			t.Errorf("row %d has %d outcomes, not %d", i, len(wonderTable[i].rows), len(rows))
			continue
		}
		for j, row := range rows {
			if wonderTable[i].rows[j].most != row.To {
				t.Errorf("row %d, %d: up to %d, not %d", i, j, wonderTable[i].rows[j].most, row.To)
			}
			matches(t, wonderTable[i].rows[j], row.Result)
		}
	}
}

type rolledResult struct {
	To     int `json:"roll_to"`
	Result string
}

// A Wizard pulls a spell that they don't know, of a level they can cast, once between rests.
func TestHatOfManySpells(t *testing.T) {
	build, stats := speciesCharacter(t, "human", "", "wizard")
	hp := build.StartingHP()
	sheet, err := Project(stats, 1, hp, hp, 0)
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Build Build `json:"srd521"`
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		t.Fatal(err)
	}
	b := &envelope.Build
	hat := ItemRecord{ItemFacts: ItemFacts{Instance: "hat", ID: HatOfManySpellsID, Owned: true, Held: true, Attuned: true}, Name: "Hat of Many Spells"}
	reason := func(item ItemRecord, id string) string {
		t.Helper()
		spell, ok := CohortSpellByID(id)
		if !ok {
			t.Fatal("no spell", id)
		}
		return PullReason(b, sheet, item, spell)
	}
	book := b.Features.Spellbook.Book
	var unknown string
	for _, id := range []string{"sleep", "color-spray", "fog-cloud", "grease"} {
		if !containsID(book, id) {
			unknown = id
			break
		}
	}
	if got := reason(hat, unknown); got != "" {
		t.Fatalf("%s: %s", unknown, got)
	}
	for id, want := range map[string]string{
		book[0]:         "You know ",
		"fire-bolt":     "can't be pulled out",
		"shield":        "can't be pulled out",
		"cure-wounds":   "can't be pulled out",
		"wish":          "can't be pulled out",
		"clone":         "can't be pulled out",
		"scorching-ray": "you can't cast spells of that level yet",
	} {
		if got := reason(hat, id); !strings.Contains(got, want) {
			t.Errorf("%s: %q, not %q", id, got, want)
		}
	}
	used := hat
	used.Strained = true
	if got := reason(used, unknown); !strings.Contains(got, "since your last rest") {
		t.Errorf("pulled twice: %q", got)
	}
	spells := PullSpells(b, sheet, hat)
	for _, spell := range spells {
		if len(spell.SlotLevels) != 1 || spell.SlotLevels[0] != 1 || containsID(book, spell.ID) {
			t.Errorf("the hat offers %s", spell.ID)
		}
	}
	if len(spells) < 5 || len(PullSpells(b, sheet, used)) != 0 {
		t.Fatalf("the hat offers %d spells", len(spells))
	}
	hat.Attuned = false
	if len(PullSpells(b, sheet, hat)) != 0 {
		t.Error("the hat serves a Wizard who isn't attuned to it")
	}

	hat.Attuned = true
	spell, _ := CohortSpellByID(unknown)
	casting, why := SpellItemCasting(hat.ItemFacts, spell, 0)
	if casting == nil || casting.CheckDC != 11 || casting.PaidSlot != 1 || !casting.Pulled || casting.Own() {
		t.Fatalf("the hat's casting: %+v %s", casting, why)
	}
	note := casting.CastNote(hat.ItemFacts, spell)
	if !strings.Contains(note, "Try to pull "+spell.Label+" out of the Hat of Many Spells. It takes a level 1 spell slot and no component.") || !strings.Contains(note, "Make a DC 11 Intelligence (Arcana) check first. On a failure") {
		t.Errorf("the note: %s", note)
	}
	before := CastSlotsLeft(sheet, 1)
	r, err := FailedPull(b, sheet, unknown, &SpellItemUse{Item: "Hat of Many Spells", Failed: true, Wild: true}, 1, 60)
	if err != nil || r.SlotLevel != 1 || r.SlotsBefore != before || r.SlotsAfter != before-1 {
		t.Fatalf("a failure: %+v %v", r, err)
	}
	if after, err := Project(encoded(t, b), 1, hp, hp, 0); err == nil && CastSlotsLeft(after, 1) != before-1 {
		t.Errorf("the slot isn't spent: %d of %d", CastSlotsLeft(after, 1), before)
	}

	hat.Pending = &PendingSpell{Spell: FireballSpell, Until: 100}
	fireball, _ := CohortSpellByID(FireballSpell)
	casting, _ = SpellItemCasting(hat.ItemFacts, fireball, 0)
	if casting == nil || casting.Pending == nil || casting.Pulled || casting.CheckDC != 0 || casting.SaveDC != 0 {
		t.Fatalf("the waiting spell: %+v", casting)
	}
	if note := casting.CastNote(hat.ItemFacts, fireball); !strings.HasPrefix(note, "Aim Fireball, which has come out of the Hat of Many Spells. It takes no action, no spell slot and no component.") {
		t.Errorf("the waiting note: %s", note)
	}
}

// The wand casts with a save DC of its own, and a spell that has come out of it takes no
// charge.
func TestWandOfWonder(t *testing.T) {
	charges := 3
	wand := ItemFacts{Instance: "wand", ID: WandOfWonderID, Owned: true, Held: true, Attuned: true, Charges: &charges}
	power, _ := CohortSpellByID(WandOfWonderID)
	casting, why := SpellItemCasting(wand, power, 0)
	if casting == nil || casting.Charges != 1 {
		t.Fatalf("the wand: %+v %s", casting, why)
	}
	fireball, _ := CohortSpellByID(FireballSpell)
	if casting, _ := SpellItemCasting(wand, fireball, 0); casting != nil {
		t.Fatalf("a Fireball without a roll: %+v", casting)
	}
	wand.Pending = &PendingSpell{Spell: FireballSpell, Until: 10}
	casting, why = SpellItemCasting(wand, fireball, 0)
	if casting == nil || casting.Charges != 0 || casting.SaveDC != 15 {
		t.Fatalf("a Fireball that waits: %+v %s", casting, why)
	}
	if note := casting.CastNote(wand, fireball); !strings.Contains(note, "no component; save DC 15.") {
		t.Errorf("the note: %s", note)
	}
	use, err := UseSpellItem(nil, wand, casting, &zeroFaces{})
	if err != nil || use.Destroyed() || use.Before != 0 || use.After != 0 {
		t.Fatalf("aiming it: %+v %v", use, err)
	}
	wand.Pending.Last = true
	casting, _ = SpellItemCasting(wand, fireball, 0)
	if use, err = UseSpellItem(nil, wand, casting, &zeroFaces{}); err != nil || !use.Destroyed() {
		t.Fatalf("the last spell of a wand: %+v %v", use, err)
	}
	wand.Pending = &PendingSpell{Spell: WonderGems, Count: 30}
	gems, _ := CohortSpellByID(WonderGems)
	casting, why = SpellItemCasting(wand, gems, 0)
	if casting == nil {
		t.Fatal(why)
	}
	if note := casting.CastNote(wand, gems); !strings.Contains(note, "30 gems worth 1 GP each fly out. Together they deal 30 Bludgeoning damage") {
		t.Errorf("the gems: %s", note)
	}
}
