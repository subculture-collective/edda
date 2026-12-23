package srd521

import (
	"slices"
	"testing"
)

// The class-list spells' source records (SRD 5.2.1 PDF pp. 113-114, 116, 124,
// 142, 148, 164-166 and 172-173): level, casting time, duration, range and
// components, and the classes that print each spell.
func TestListSpellContracts(t *testing.T) {
	type record struct {
		level, seconds, feet int
		casting              string
		somatic              bool
		material             string
		lists                string
	}
	for id, want := range map[string]record{
		SpiritGuardiansSpell:   {3, 600, 0, CastingAction, true, "a prayer scroll", "Cleric"},
		CallLightningSpell:     {3, 600, 120, CastingAction, true, "", "Druid"},
		CloudkillSpell:         {5, 600, 120, CastingAction, true, "", "Sorcerer Wizard"},
		IncendiaryCloudSpell:   {8, 60, 150, CastingAction, true, "", "Druid Sorcerer Wizard"},
		WallOfFireSpell:        {4, 60, 120, CastingAction, true, "a piece of charcoal", "Druid Sorcerer Wizard"},
		BladeBarrierSpell:      {6, 600, 90, CastingAction, true, "", "Cleric"},
		WallOfThornsSpell:      {6, 600, 120, CastingAction, true, "a handful of thorns", "Druid"},
		DissonantWhispersSpell: {1, 0, 60, CastingAction, false, "", "Bard"},
		SuggestionSpell:        {2, 8 * 3600, 30, CastingAction, false, "a drop of honey", "Bard Sorcerer Warlock Wizard"},
		MassSuggestionSpell:    {6, 0, 60, CastingAction, false, "a snake's tongue", "Bard Sorcerer Wizard"},
		SpiritualWeaponSpell:   {2, 60, 60, CastingBonusAction, true, "", "Cleric"},
	} {
		s := mustCohort(t, id)
		if got := (record{s.Level, s.Concentration, s.RangeFeet, s.Casting, s.Somatic, s.MaterialText, want.lists}); got != want || s.Ritual {
			t.Errorf("%s: %+v, want %+v", id, got, want)
		}
		_, bard := BardListSpell(id)
		_, cleric := ClericListSpell(id)
		_, druid := DruidListSpell(id)
		_, sorcerer := SorcererListSpell(id)
		_, warlock := WarlockListSpell(id)
		_, wizard := WizardListSpell(id)
		lists := ""
		for _, l := range []struct {
			name string
			has  bool
		}{{"Bard", bard}, {"Cleric", cleric}, {"Druid", druid}, {"Sorcerer", sorcerer}, {"Warlock", warlock}, {"Wizard", wizard}} {
			if l.has {
				lists = lists + " " + l.name
			}
		}
		if lists != " "+want.lists {
			t.Errorf("%s is on the lists%s, want %s", id, lists, want.lists)
		}
	}
}

func TestListSpellDamage(t *testing.T) {
	for _, c := range []struct {
		spell       string
		slot        int
		dice, sides int
		kind, save  string
	}{
		{SpiritGuardiansSpell, 3, 3, 8, "radiant", "wisdom"},
		{SpiritGuardiansSpell, 5, 5, 8, "radiant", "wisdom"},
		{CallLightningSpell, 3, 3, 10, "lightning", "dexterity"},
		{CallLightningSpell, 4, 4, 10, "lightning", "dexterity"},
		{CloudkillSpell, 5, 5, 8, "poison", "constitution"},
		{CloudkillSpell, 6, 6, 8, "poison", "constitution"},
		// Incendiary Cloud and Blade Barrier gain nothing from a higher slot.
		{IncendiaryCloudSpell, 8, 10, 8, "fire", "dexterity"},
		{IncendiaryCloudSpell, 9, 10, 8, "fire", "dexterity"},
		{BladeBarrierSpell, 6, 6, 10, "force", "dexterity"},
		{BladeBarrierSpell, 9, 6, 10, "force", "dexterity"},
		{WallOfFireSpell, 4, 5, 8, "fire", "dexterity"},
		{WallOfFireSpell, 5, 6, 8, "fire", "dexterity"},
		{WallOfThornsSpell, 6, 7, 8, "piercing", "dexterity"},
		{WallOfThornsSpell, 7, 8, 8, "piercing", "dexterity"},
		{DissonantWhispersSpell, 1, 3, 6, "psychic", "wisdom"},
		{DissonantWhispersSpell, 3, 5, 6, "psychic", "wisdom"},
	} {
		area, _ := AreaSpellByID(c.spell)
		rolls, err := RollAreaDamage(mustCohort(t, c.spell), 17, c.slot, cohortFace(1))
		if err != nil || len(rolls) != 1 || len(rolls[0].Dice) != c.dice || rolls[0].Type != c.kind || area.Damage[0].Sides != c.sides {
			t.Errorf("%s slot %d: %+v %v, want %dd%d %s", c.spell, c.slot, rolls, err, c.dice, c.sides, c.kind)
		}
		if area.Ability != c.save || !area.HalfOnSave {
			t.Errorf("%s saves with %s, half %v", c.spell, area.Ability, area.HalfOnSave)
		}
	}
	if a, ok := AttackSpellByID(SpiritualWeaponSpell); !ok || a.Dice != 1 || a.Sides != 8 || a.Type != "force" || a.Ranged || a.Fixed || !a.AddModifier {
		t.Errorf("Spiritual Weapon: %+v", a)
	}
}

func TestListSpellZones(t *testing.T) {
	for id, want := range map[string]ZoneRule{
		SpiritGuardiansSpell: {Damage: true, Halves: true},
		CloudkillSpell:       {Obscurement: ObscurementHeavy, Damage: true, Drifts: true},
		IncendiaryCloudSpell: {Obscurement: ObscurementHeavy, Damage: true, Drifts: true},
		WallOfFireSpell:      {Damage: true, Sure: true},
		BladeBarrierSpell:    {Difficult: true, Damage: true},
		WallOfThornsSpell:    {Thick: true, Damage: true, LaterType: "slashing"},
	} {
		got, ok := ZoneRuleFor(id)
		// None of them strikes a creature that only starts its turn inside.
		if !ok || !slices.Equal(got.Triggers, []string{ZoneEnters, ZoneTurnEnd}) {
			t.Errorf("%s triggers: %v", id, got.Triggers)
		}
		if got.Obscurement != want.Obscurement || got.Difficult != want.Difficult || got.Damage != want.Damage || got.LaterType != want.LaterType || got.Sure != want.Sure || got.Halves != want.Halves || got.Thick != want.Thick || got.Drifts != want.Drifts {
			t.Errorf("%s: %+v, want %+v", id, got, want)
		}
	}
	// Each bolt of Call Lightning is over at once.
	if _, ok := ZoneRuleFor(CallLightningSpell); ok {
		t.Error("Call Lightning leaves a zone")
	}
}

func TestSuggestionRules(t *testing.T) {
	const day = 24 * 3600
	for slot, want := range map[int]int{6: day, 7: 10 * day, 8: 30 * day, 9: 366 * day} {
		if got := AfflictionSeconds(MassSuggestionSpell, slot); got != want {
			t.Errorf("Mass Suggestion slot %d lasts %d, want %d", slot, got, want)
		}
	}
	for _, slot := range []int{2, 9} {
		if AfflictionSeconds(SuggestionSpell, slot) != 8*3600 || AfflictionTargets(SuggestionSpell, slot) != 1 {
			t.Errorf("Suggestion slot %d", slot)
		}
	}
	if AfflictionTargets(MassSuggestionSpell, 6) != 12 || AfflictionTargets(MassSuggestionSpell, 9) != 12 {
		t.Error("Mass Suggestion takes twelve creatures with any slot")
	}
	for _, id := range []string{SuggestionSpell, MassSuggestionSpell} {
		a, ok := AfflictionByID(id)
		if !ok || a.Ability != "wisdom" || a.Humanoid || a.Repeat || !a.DamageEnds || !a.PlainSave || a.Concentration != (id == SuggestionSpell) || AfflictionCondition(id, SuggestLeave) != ConditionCharmed {
			t.Errorf("%s: %+v", id, a)
		}
		if !mustCohort(t, id).ChoiceRequired() {
			t.Errorf("%s needs no suggestion", id)
		}
		for _, choice := range []string{SuggestLeave, SuggestWait} {
			if _, got, ok := ParseCohortEntry(id + ":" + choice); !ok || got != choice || !Suggested(got) {
				t.Errorf("%s:%s refused", id, choice)
			}
		}
		// The caster can't word a suggestion of its own.
		if _, _, ok := ParseCohortEntry(id + ":fetch-the-key"); ok {
			t.Errorf("%s takes free text", id)
		}
	}
	if Suggested(CommandFlee) || Suggested("") {
		t.Error("a command isn't a suggestion")
	}
}

func TestSpiritGuardianDamageFollowsAlignment(t *testing.T) {
	for alignment, want := range map[string]string{"Lawful Good": "radiant", "Neutral": "radiant", "Chaotic Neutral": "radiant", "Neutral Evil": "necrotic", "chaotic evil": "necrotic"} {
		stats := []byte(`{"srd521_cleric_admission":{"origin":{"alignment":"` + alignment + `"}}}`)
		if got := SpiritGuardianDamage(stats); got != want {
			t.Errorf("%s deals %s, want %s", alignment, got, want)
		}
	}
	for _, stats := range []string{"", "{}", "not json"} {
		if got := SpiritGuardianDamage([]byte(stats)); got != "radiant" {
			t.Errorf("%q deals %s", stats, got)
		}
	}
}

// The slotless options say what they cost.
func TestListSpellRepeats(t *testing.T) {
	for id, want := range map[string]string{CallLightningSpell: CastingAction, SpiritualWeaponSpell: CastingBonusAction} {
		s := mustCohort(t, id)
		i := slices.IndexFunc(s.Choices(), func(c SpellChoice) bool { return c.ID == CohortRepeat })
		if i < 0 || !s.Choices()[i].Slotless || s.CastingFor(CohortRepeat) != want || !IsRepeatSpell(id) {
			t.Errorf("%s repeats with %s, want %s", id, s.CastingFor(CohortRepeat), want)
		}
	}
	for _, id := range []string{CloudkillSpell, IncendiaryCloudSpell} {
		if _, choice, ok := ParseCohortEntry(id + ":" + CohortDisperse); !ok || choice != CohortDisperse {
			t.Errorf("a wind can't disperse %s", id)
		}
	}
}
