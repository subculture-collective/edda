package srd521

import "testing"

// Irresistible Dance's source contract (PDF p. 143, #1896): a level 6 Action,
// 30 feet, Verbal only, Concentration up to 1 minute, one creature that makes a
// Wisdom saving throw.
func TestIrresistibleDanceContract(t *testing.T) {
	spell := mustCohort(t, IrresistibleDanceSpell)
	if spell.Level != 6 || spell.Casting != CastingAction || spell.RangeFeet != 30 || spell.Concentration != 60 || spell.Somatic || spell.MaterialText != "" || spell.NoVerbal || spell.Ritual {
		t.Fatalf("record: %+v", spell)
	}
	if need := spell.ComponentNeed(); !need.Verbal || need.Somatic || need.Material != "" {
		t.Errorf("components: %+v", need)
	}
	if !IsCoverage6Spell(IrresistibleDanceSpell) || IsCoverage6Spell(BestowCurseSpell) || !IsFoeRollSpell(IrresistibleDanceSpell) || !IsCircleSpell(IrresistibleDanceSpell) {
		t.Error("the spell is not a sixth-wave foe-roll spell")
	}
	if FoeRollSave(IrresistibleDanceSpell) != "wisdom" || FoeRollTargets(IrresistibleDanceSpell, 6) != 1 || FoeRollTargets(IrresistibleDanceSpell, 9) != 1 {
		t.Errorf("save %s targets %d", FoeRollSave(IrresistibleDanceSpell), FoeRollTargets(IrresistibleDanceSpell, 9))
	}
	// Concentrating for a minute whatever the slot.
	for slot := 6; slot <= 9; slot++ {
		if spell.ConcentrationFor(slot) != 60 || !spell.Concentrates(slot) {
			t.Errorf("slot %d concentrates for %d", slot, spell.ConcentrationFor(slot))
		}
	}
	// The Bard and the Wizard print it; no other listed class does.
	_, bard := BardListSpell(IrresistibleDanceSpell)
	_, wizard := WizardListSpell(IrresistibleDanceSpell)
	_, sorcerer := SorcererListSpell(IrresistibleDanceSpell)
	_, cleric := ClericListSpell(IrresistibleDanceSpell)
	_, druid := DruidListSpell(IrresistibleDanceSpell)
	if !bard || !wizard || sorcerer || cleric || druid {
		t.Errorf("lists: bard %v wizard %v sorcerer %v cleric %v druid %v", bard, wizard, sorcerer, cleric, druid)
	}
	if c, ok := CohortSpellByID(IrresistibleDanceSpell); !ok || c.ID != IrresistibleDanceSpell {
		t.Error("the cohort does not cast it")
	}
}

// Conjure Minor Elementals' source contract (PDF p. 118, #1853): a level 4
// Action, Self, V and S, Concentration up to 10 minutes, an extra 2d8 damage of
// a chosen type, 1d8 more for each slot level above 4.
func TestConjureMinorElementalsContract(t *testing.T) {
	spell := mustCohort(t, ConjureMinorElementalsSpell)
	if spell.Level != 4 || spell.Casting != CastingAction || spell.RangeFeet != 0 || spell.Concentration != 600 || !spell.Somatic || spell.NoVerbal || spell.MaterialText != "" || spell.Ritual {
		t.Fatalf("record: %+v", spell)
	}
	if !IsCoverage6Spell(ConjureMinorElementalsSpell) || !IsCoverage6SelfSpell(ConjureMinorElementalsSpell) || IsCoverage6SelfSpell(IrresistibleDanceSpell) {
		t.Error("the spell is not a sixth-wave self spell")
	}
	for slot, want := range map[int]int{4: 2, 5: 3, 6: 4, 9: 7} {
		if got := MinorElementalsDice(slot); got != want {
			t.Errorf("slot %d rolls %dd8, want %d", slot, got, want)
		}
	}
	// The Druid and the Wizard print it; the Cleric and the Sorcerer do not.
	_, druid := DruidListSpell(ConjureMinorElementalsSpell)
	_, wizard := WizardListSpell(ConjureMinorElementalsSpell)
	_, sorcerer := SorcererListSpell(ConjureMinorElementalsSpell)
	_, cleric := ClericListSpell(ConjureMinorElementalsSpell)
	if !druid || !wizard || sorcerer || cleric {
		t.Errorf("lists: druid %v wizard %v sorcerer %v cleric %v", druid, wizard, sorcerer, cleric)
	}
}

// The saved Concentration carries the slot level; a forged or lapsed record is
// no spell (#1853).
func TestMinorElementalsSlotReadsTheSavedConcentration(t *testing.T) {
	live := func(choice string) *Concentration {
		return &Concentration{ID: "c", Spell: ConjureMinorElementalsSpell, StartedAt: 100, ExpiresAt: 700, Choice: choice}
	}
	for choice, want := range map[string]int{"4": 4, "5": 5, "9": 9, "5:cold": 5, "5:": 0, "5:poison": 0, "05:cold": 0, "": 0, "3": 0, "10": 0, "04": 0, "x": 0, "5.0": 0} {
		if got := MinorElementalsSlot(live(choice), 100); got != want {
			t.Errorf("choice %q: slot %d, want %d", choice, got, want)
		}
	}
	// 10 minutes, to the second.
	if MinorElementalsSlot(live("4"), 699) != 4 || MinorElementalsSlot(live("4"), 700) != 0 || MinorElementalsSlot(live("4"), 99) != 0 {
		t.Error("the minute window is wrong")
	}
	other := live("4")
	other.Spell = HexSpell
	if MinorElementalsSlot(other, 100) != 0 || MinorElementalsSlot(nil, 100) != 0 {
		t.Error("another concentration counted")
	}
	// A cast saves its duration, its slot and later the chosen damage type; a wrong
	// duration or slot is invalid.
	if !validCohortConcentration(live("4")) || !validCohortConcentration(live("9")) || !validCohortConcentration(live("5:cold")) {
		t.Error("a real cast was invalid")
	}
	short := live("4")
	short.ExpiresAt = 699
	withRecipient := live("4")
	withRecipient.RecipientIDs = []string{"a"}
	if validCohortConcentration(short) || validCohortConcentration(live("")) || validCohortConcentration(live("3")) || validCohortConcentration(withRecipient) {
		t.Error("a forged cast was valid")
	}
}

// The extra damage is Fire until the caster chooses another type, which costs nothing and
// can be done again; the slot level stays.
func TestStrikeWithAnElementalType(t *testing.T) {
	c := &Concentration{ID: "c", Spell: ConjureMinorElementalsSpell, StartedAt: 100, ExpiresAt: 700, Choice: "5"}
	if got := MinorElementalsType(c); got != "fire" {
		t.Errorf("before a choice: %s", got)
	}
	spell := mustCohort(t, ConjureMinorElementalsSpell)
	if len(spell.Choices()) != len(MinorElementalsTypes) || spell.ChoiceRequired() {
		t.Errorf("choices: %+v", spell.Choices())
	}
	for _, choice := range spell.Choices() {
		damageType, ok := ElementalStrike(choice.ID)
		if !ok || !FollowUp(choice.ID) || !choice.Slotless {
			t.Fatalf("choice %+v", choice)
		}
		next, err := chooseElemental(c, damageType, 200)
		if err != nil || MinorElementalsType(next) != damageType || MinorElementalsSlot(next, 200) != 5 || c == next {
			t.Errorf("%s: %+v %v", damageType, next, err)
		}
		c = next
	}
	if _, err := chooseElemental(c, "cold", 700); err == nil {
		t.Error("the spell was over")
	}
	for _, choice := range []string{"strike-with-poison", "strike-with-", "fire", ""} {
		if _, ok := ElementalStrike(choice); ok {
			t.Errorf("%q is a choice", choice)
		}
	}
}

// Each 2d8 die rolls apart from the weapon's, a Critical Hit doubles the dice,
// the damage joins no other part, and only a hit with a printed type adds it.
func TestApplyMinorElementals(t *testing.T) {
	for _, c := range []struct {
		outcome string
		slot    int
		dice    int
	}{{"hit", 4, 2}, {"hit", 6, 4}, {"critical-hit", 4, 4}, {"critical-hit", 5, 6}} {
		r := &AttackReceipt{Outcome: c.outcome, Damage: 7, DamageType: "slashing"}
		if err := ApplyMinorElementals(r, c.slot, "cold", &waveDice{faces: []int{7, 7, 7, 7, 7, 7, 7}}); err != nil {
			t.Fatalf("%+v: %v", c, err)
		}
		m := r.MinorElementals
		if m == nil || len(m.Dice) != c.dice || m.Damage != 7*c.dice || m.DamageType != "cold" || r.Damage != 7 || len(r.SourceIDs) != 1 || r.SourceIDs[0] != MinorElementalsSource {
			t.Errorf("%+v: %+v damage %d", c, m, r.Damage)
		}
	}
	for name, c := range map[string]struct {
		outcome, kind string
		slot          int
	}{
		"a miss":                 {"miss", "fire", 4},
		"a critical miss":        {"critical-miss", "fire", 4},
		"Force is not a choice":  {"hit", "force", 4},
		"Poison is not a choice": {"hit", "poison", 4},
		"no type":                {"hit", "", 4},
		"an upper-case type":     {"hit", "Fire", 4},
		"a slot below the spell": {"hit", "fire", 3},
		"a slot above the table": {"hit", "fire", 10},
	} {
		r := &AttackReceipt{Outcome: c.outcome, Damage: 7}
		if err := ApplyMinorElementals(r, c.slot, c.kind, &waveDice{faces: []int{1, 1, 1, 1}}); err == nil || r.MinorElementals != nil || r.Damage != 7 {
			t.Errorf("%s: %v %+v", name, err, r.MinorElementals)
		}
	}
	if err := ApplyMinorElementals(nil, 4, "fire", nil); err == nil {
		t.Error("no receipt")
	}
	// The four printed types, each parsed as a weapon option once.
	for _, kind := range MinorElementalsTypes {
		id, o, ok := ParseWeaponEntry("item+elemental-" + kind)
		if !ok || id != "item" || o.Elemental != kind {
			t.Errorf("%s: %q %+v %v", kind, id, o, ok)
		}
	}
	for _, entry := range []string{"item+elemental-force", "item+elemental-", "item+elemental-fire+elemental-cold", "item+elemental"} {
		if _, _, ok := ParseWeaponEntry(entry); ok {
			t.Errorf("%q parsed", entry)
		}
	}
}
