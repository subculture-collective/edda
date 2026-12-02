package srd521

import (
	"slices"
	"strings"
	"testing"
)

// waveDice returns its faces in order (1-based), then repeats the last. A d20
// request and a d8 request both read the next value, capped at the die.
type waveDice struct {
	faces []int
	calls int
}

func (d *waveDice) Intn(n int) int {
	v := d.faces[min(d.calls, len(d.faces)-1)]
	d.calls++
	return min(v, n) - 1
}

func TestArcaneWaveSpellContracts(t *testing.T) {
	for id, want := range map[string]struct {
		level, rangeFeet int
		somatic          bool
		material         string
		costly           bool
	}{
		BlindnessDeafnessSpell: {2, 120, false, "", false},
		ChainLightningSpell:    {6, 150, true, "three silver pins", false},
		CharmMonsterSpell:      {4, 30, true, "", false},
		CharmPersonSpell:       {1, 30, true, "", false},
		ChillTouchSpell:        {0, 5, true, "", false},
		ChromaticOrbSpell:      {1, 90, true, "a diamond worth 50+ GP", true},
		CircleOfDeathSpell:     {6, 150, true, "powder of crushed black pearl worth 500+ GP", true},
		ColorSpraySpell:        {1, 0, true, "a pinch of colorful sand", false},
	} {
		s := circle(t, id)
		if s.Level != want.level || s.RangeFeet != want.rangeFeet || s.Somatic != want.somatic || s.MaterialText != want.material || s.Costly != want.costly || s.Casting != CastingAction || s.Concentration != 0 {
			t.Errorf("%s: %+v", id, s)
		}
		// None of them is consumed or needs Concentration, and the printed
		// Sorcerer and Wizard lists name them.
		if strings.Contains(s.MaterialText, "consumed") {
			t.Errorf("%s consumes its component", id)
		}
		for _, class := range []string{"sorcerer", "wizard"} {
			if listed, ok := classListSpell(class, id); !ok || listed.Level != want.level {
				t.Errorf("%s is not on the %s list at level %d: %+v", id, class, want.level, listed)
			}
		}
	}
	// A priced component is found among the caster's items and never used up.
	if c, ok := OwnedComponentOf(CircleOfDeathSpell); !ok || c.ItemID != "black-pearl-powder" || c.MinGP != 500 {
		t.Errorf("Circle of Death component: %+v", c)
	}
	if c, ok := OwnedComponentOf(ChromaticOrbSpell); !ok || c.ItemID != "diamond" || c.MinGP != 50 {
		t.Errorf("Chromatic Orb component: %+v", c)
	}
	if _, ok := OwnedComponentOf(ColorSpraySpell); ok {
		t.Error("Color Spray needs no priced component")
	}
}

func TestSorcererAndWizardPrepareAndCastTheWaveSpells(t *testing.T) {
	g := arcaneCaster(sorcerer(t, 11, 16), ChillTouchSpell, ChromaticOrbSpell, CharmPersonSpell, ColorSpraySpell, BlindnessDeafnessSpell, CharmMonsterSpell, ChainLightningSpell, CircleOfDeathSpell)
	sheet := g.sheet()
	for _, id := range []string{ChillTouchSpell, ChromaticOrbSpell, CharmPersonSpell, ColorSpraySpell, BlindnessDeafnessSpell, CharmMonsterSpell, ChainLightningSpell, CircleOfDeathSpell} {
		if s := spellNamed(sheet, id); s == nil || !s.Prepared || !s.Playable {
			t.Errorf("Sorcerer %s: %+v", id, s)
		}
	}
	if s := spellNamed(sheet, ChromaticOrbSpell); !s.ChoiceRequired || len(s.Choices) != 6 {
		t.Errorf("Chromatic Orb choices: %+v", s)
	}
	b := g.fresh()
	if r, err := BeginCohortCast(&b, sheet, ChainLightningSpell, 6, "cast", 0); err != nil || r.SlotLevel != 6 {
		t.Errorf("Chain Lightning: %+v %v", r, err)
	}
	b = g.fresh()
	if _, err := BeginCohortCast(&b, sheet, CircleOfDeathSpell, 5, "cast", 0); err == nil {
		t.Error("Circle of Death from a level 5 slot")
	}

	book := &WizardSpellbook{Cantrips: []string{ChillTouchSpell, FireBoltSpell, RayOfFrostSpell, AcidSplashSpell, ShockingGraspSpell}, Book: []string{CharmPersonSpell, ChromaticOrbSpell, ColorSpraySpell, BlindnessDeafnessSpell, ChainLightningSpell, CircleOfDeathSpell}, Prepared: []string{CharmPersonSpell, ChromaticOrbSpell, ColorSpraySpell, BlindnessDeafnessSpell, ChainLightningSpell, CircleOfDeathSpell}}
	w := arcaneWizard(t, 11, book)
	ws := w.sheet()
	for _, id := range []string{ChillTouchSpell, ChromaticOrbSpell, CharmPersonSpell, ColorSpraySpell, BlindnessDeafnessSpell, ChainLightningSpell, CircleOfDeathSpell} {
		if s := spellNamed(ws, id); s == nil || !s.Prepared {
			t.Errorf("Wizard %s: %+v", id, s)
		}
	}
	// A Wizard's Intelligence is the casting ability.
	if ws.Spellcasting.Ability != "intelligence" {
		t.Errorf("ability %q", ws.Spellcasting.Ability)
	}
}

func TestCircleOfDeathRollsTwoMoreDiceForEachSlotLevel(t *testing.T) {
	spell := circle(t, CircleOfDeathSpell)
	area, ok := AreaSpellByID(CircleOfDeathSpell)
	if !ok || area.Shape != "sphere" || area.SizeFeet != 60 || area.SizePerSlot != 0 || area.Ability != "constitution" || !area.HalfOnSave || area.FromCaster {
		t.Fatalf("area: %+v", area)
	}
	for slot, count := range map[int]int{6: 8, 7: 10, 8: 12, 9: 14} {
		rolls, err := RollAreaDamage(spell, 20, slot, &waveDice{faces: []int{4}})
		if err != nil || len(rolls) != 1 || len(rolls[0].Dice) != count || rolls[0].Type != "necrotic" || rolls[0].Total != 4*count {
			t.Errorf("slot %d: %+v %v", slot, rolls, err)
		}
	}
	if _, err := RollAreaDamage(spell, 20, 5, &waveDice{faces: []int{4}}); err == nil {
		t.Error("slot 5 rolled")
	}
	// Half on a success, rounded down.
	if area.SaveDamage(37, true) != 18 || area.SaveDamage(37, false) != 37 {
		t.Error("save damage")
	}
	// The size is 60 feet at every slot, within 150 feet.
	if area.SizeAt(6, 7) != 60 {
		t.Errorf("slot 7 size %d", area.SizeAt(6, 7))
	}
}

func TestColorSprayIsAConditionConeFromTheCaster(t *testing.T) {
	area, ok := AreaSpellByID(ColorSpraySpell)
	if !ok || area.Shape != "cone" || area.SizeFeet != 15 || !area.FromCaster || area.Ability != "constitution" || len(area.Damage) != 0 || area.Condition != ConditionBlinded || area.Source != ColorSpraySource {
		t.Fatalf("area: %+v", area)
	}
	if _, err := RollAreaDamage(circle(t, ColorSpraySpell), 5, 1, &waveDice{faces: []int{3}}); err == nil {
		t.Error("Color Spray rolled damage")
	}
}

func TestChillTouchIsAMeleeNecroticAttackCantrip(t *testing.T) {
	a, ok := AttackSpellByID(ChillTouchSpell)
	if !ok || a.Ranged || a.Type != "necrotic" || a.Sides != 10 {
		t.Fatalf("attack: %+v", a)
	}
	g := arcaneWizard(t, 5, &WizardSpellbook{Cantrips: []string{ChillTouchSpell, FireBoltSpell, RayOfFrostSpell, AcidSplashSpell}, Book: []string{CharmPersonSpell}, Prepared: []string{CharmPersonSpell}})
	sheet := g.sheet()
	// d20 12 + 3 + 3 = 18 hits Armor Class 15: 2d10 at level 5, one for each
	// tier; a miss rolls no damage.
	hit, err := ResolveSpellAttack(sheet, circle(t, ChillTouchSpell), 5, 15, IncomingAttack{}, &waveDice{faces: []int{12, 7}})
	if err != nil || hit.Outcome != "hit" || len(hit.DamageDice) != 2 || hit.Damage != 14 || hit.DamageType != "necrotic" {
		t.Fatalf("hit: %+v %v", hit, err)
	}
	for level, want := range map[int]int{1: 1, 5: 2, 11: 3, 17: 4} {
		r, err := ResolveSpellAttack(sheet, circle(t, ChillTouchSpell), level, 10, IncomingAttack{}, &waveDice{faces: []int{20, 5}})
		if err != nil || len(r.DamageDice) != want*2 {
			t.Errorf("level %d critical hit rolled %d dice, want %d", level, len(r.DamageDice), want*2)
		}
	}
	miss, err := ResolveSpellAttack(sheet, circle(t, ChillTouchSpell), 5, 30, IncomingAttack{}, &waveDice{faces: []int{2, 7}})
	if err != nil || miss.Outcome != "miss" || miss.Damage != 0 || len(miss.DamageDice) != 0 {
		t.Fatalf("miss: %+v %v", miss, err)
	}
}

func TestChromaticOrbDamageTypeAndDice(t *testing.T) {
	g := arcaneWizard(t, 5, &WizardSpellbook{Cantrips: []string{FireBoltSpell, RayOfFrostSpell, AcidSplashSpell, ShockingGraspSpell}, Book: []string{ChromaticOrbSpell}, Prepared: []string{ChromaticOrbSpell}})
	sheet := g.sheet()
	spell := circle(t, ChromaticOrbSpell)
	// A level 2 slot rolls 4d8 of the chosen type.
	hit, err := ResolveChoiceSpellAttack(sheet, spell, 5, 2, "fire", 15, IncomingAttack{}, &waveDice{faces: []int{12, 5, 5, 2, 7}})
	if err != nil || len(hit.DamageDice) != 4 || hit.Damage != 19 || hit.DamageType != "fire" {
		t.Fatalf("hit: %+v %v", hit, err)
	}
	for _, bad := range []string{"", "psychic", "force", "radiant", "necrotic"} {
		if _, err := ResolveChoiceSpellAttack(sheet, spell, 5, 1, bad, 15, IncomingAttack{}, &waveDice{faces: []int{12, 5}}); err == nil {
			t.Errorf("type %q rolled", bad)
		}
	}
	// A cantrip casting and a damage type for another spell are refused.
	if _, err := ResolveChoiceSpellAttack(sheet, spell, 5, 0, "fire", 15, IncomingAttack{}, &waveDice{faces: []int{12}}); err == nil {
		t.Error("cantrip casting")
	}
	if _, err := ResolveChoiceSpellAttack(sheet, circle(t, FireBoltSpell), 5, 0, "cold", 15, IncomingAttack{}, &waveDice{faces: []int{12}}); err == nil {
		t.Error("another spell took a damage type")
	}
	var types []string
	for _, c := range spell.Choices() {
		types = append(types, c.ID)
	}
	if !slices.Equal(types, []string{"acid", "cold", "fire", "lightning", "poison", "thunder"}) || !spell.ChoiceRequired() {
		t.Errorf("choices %v", types)
	}
}

func TestChromaticOrbLeapsOnTwoEqualDice(t *testing.T) {
	for dice, want := range map[string]bool{"3,3,5": true, "3,5,3": true, "1,2,3": false, "4,4,4": true, "7": false, "": false} {
		var rolls []int
		for _, f := range strings.Split(dice, ",") {
			if f != "" {
				rolls = append(rolls, int(f[0]-'0'))
			}
		}
		if got := ChromaticBounces(rolls); got != want {
			t.Errorf("%s: %v, want %v", dice, got, want)
		}
	}
	// One leap for a level 1 slot, one more for each level above it; each
	// creature is named once, so a cast names at most 1 + L creatures.
	for slot, want := range map[int]int{1: 1, 2: 2, 5: 5, 9: 9} {
		if ChromaticLeaps(slot) != want || ChromaticTargets(slot) != want+1 {
			t.Errorf("slot %d: %d leaps, %d targets", slot, ChromaticLeaps(slot), ChromaticTargets(slot))
		}
	}
}

func TestChainLightningTargetsAndDamage(t *testing.T) {
	for slot, want := range map[int]int{6: 4, 7: 5, 8: 6, 9: 7} {
		if got := ChainLightningTargets(slot); got != want {
			t.Errorf("slot %d: %d targets, want %d", slot, got, want)
		}
	}
	spell := circle(t, ChainLightningSpell)
	if spell.Level != 6 || spell.RangeFeet != ChainFirstRangeFeet || spell.MaxTargets != 4 {
		t.Fatalf("spell: %+v", spell)
	}
	// The damage is 10d8 Lightning at every slot: a higher slot adds a bolt.
	for slot := 6; slot <= 9; slot++ {
		roll, err := ChainDamage(spell, slot, &waveDice{faces: []int{5}})
		if err != nil || len(roll.Dice) != 10 || roll.Total != 50 || roll.Type != "lightning" {
			t.Errorf("slot %d: %+v %v", slot, roll, err)
		}
	}
	if _, err := ChainDamage(spell, 5, &waveDice{faces: []int{5}}); err == nil {
		t.Error("slot 5 rolled")
	}
	if _, err := ChainDamage(circle(t, FireballSpell), 6, &waveDice{faces: []int{5}}); err == nil {
		t.Error("another spell rolled")
	}
	// Half on a success, rounded down; Dexterity is the only save.
	if ChainSave(45, true) != 22 || ChainSave(45, false) != 45 {
		t.Error("chain save")
	}
	if _, isArea := AreaSpellByID(ChainLightningSpell); isArea {
		t.Error("Chain Lightning has no ruled area")
	}
}

func TestAfflictionSpells(t *testing.T) {
	for spell, want := range map[string]map[int]int{
		BlindnessDeafnessSpell: {2: 1, 3: 2, 9: 8},
		CharmPersonSpell:       {1: 1, 2: 2, 9: 9},
		CharmMonsterSpell:      {4: 1, 5: 2, 9: 6},
	} {
		for slot, targets := range want {
			if got := AfflictionTargets(spell, slot); got != targets {
				t.Errorf("%s slot %d: %d targets, want %d", spell, slot, got, targets)
			}
		}
	}
	for spell, want := range map[string]Affliction{
		BlindnessDeafnessSpell: {Source: BlindnessDeafnessSource, Ability: "constitution", Seconds: 60, Repeat: true},
		CharmPersonSpell:       {Source: CharmPersonSource, Ability: "wisdom", Seconds: 3600, DamageEnds: true, Humanoid: true, Creator: true},
		CharmMonsterSpell:      {Source: CharmMonsterSource, Ability: "wisdom", Seconds: 3600, DamageEnds: true, Creator: true},
	} {
		if got, ok := AfflictionByID(spell); !ok || got != want {
			t.Errorf("%s: %+v", spell, got)
		}
	}
	// Blindness/Deafness gives the one condition chosen and no other; a charm
	// is Charmed, tied to its caster.
	blind, ok := AfflictionInstance(BlindnessDeafnessSpell, ConditionBlinded, "cast-1", "caster")
	if !ok || blind.Condition != ConditionBlinded || blind.Source != BlindnessDeafnessSource || blind.Creator != "" || blind.Validate() != nil {
		t.Errorf("blinded: %+v %v", blind, ok)
	}
	deaf, ok := AfflictionInstance(BlindnessDeafnessSpell, ConditionDeafened, "cast-1", "caster")
	if !ok || deaf.Condition != ConditionDeafened || deaf.Validate() != nil {
		t.Errorf("deafened: %+v %v", deaf, ok)
	}
	for _, choice := range []string{"", "blinded,deafened", ConditionParalyzed} {
		if _, ok := AfflictionInstance(BlindnessDeafnessSpell, choice, "cast-1", "caster"); ok {
			t.Errorf("choice %q gave an instance", choice)
		}
	}
	for _, spell := range []string{CharmPersonSpell, CharmMonsterSpell} {
		charm, ok := AfflictionInstance(spell, "", "cast-1", "caster")
		if !ok || charm.Condition != ConditionCharmed || charm.Creator != "caster" || charm.Validate() != nil {
			t.Errorf("%s: %+v %v", spell, charm, ok)
		}
		if _, ok := AfflictionInstance(spell, "", "cast-1", ""); ok {
			t.Errorf("%s: a charm with no charmer", spell)
		}
	}
	if _, ok := AfflictionInstance(FireballSpell, "", "cast-1", "caster"); ok {
		t.Error("an instance from another spell")
	}
	if got := AfflictionLine(CharmPersonSpell, ""); !strings.Contains(got, "friendly acquaintance") || strings.Contains(got, "knows") {
		t.Errorf("charm line %q", got)
	}
}

func TestAreaSaveAdvantageKeepsTheHigherDie(t *testing.T) {
	// DC 15, modifier +1: a 3 and a 19 pass with Advantage and fail without.
	save := AreaSave{DC: 15, Modifier: 1}
	if ok, err := save.Resolve(&waveDice{faces: []int{3, 19}}); err != nil || ok {
		t.Errorf("without Advantage: %v %v", ok, err)
	}
	save.Advantage = true
	dice := &waveDice{faces: []int{3, 19}}
	if ok, err := save.Resolve(dice); err != nil || !ok || dice.calls != 2 {
		t.Errorf("with Advantage: %v %v after %d dice", ok, err, dice.calls)
	}
	dice = &waveDice{faces: []int{19, 3}}
	if ok, _ := save.Resolve(dice); !ok {
		t.Error("the order of the dice mattered")
	}
	if ok, _ := (AreaSave{DC: 15, Modifier: 1, Advantage: true, AutoFail: true}).Resolve(&waveDice{faces: []int{20}}); ok {
		t.Error("an automatic failure saved")
	}
}

func TestAcidArrowGrowsByOneD4ForEachSlotLevelAboveTwo(t *testing.T) {
	spell := circle(t, AcidArrowSpell)
	if spell.Level != 2 || spell.RangeFeet != 90 || !spell.Somatic || spell.MaterialText != "powdered rhubarb leaf" {
		t.Fatalf("spell: %+v", spell)
	}
	if _, onSorcerer := SorcererListSpell(AcidArrowSpell); onSorcerer {
		t.Error("Acid Arrow is on the Sorcerer list")
	}
	g := arcaneWizard(t, 5, &WizardSpellbook{Cantrips: []string{FireBoltSpell, RayOfFrostSpell, AcidSplashSpell, ShockingGraspSpell}, Book: []string{AcidArrowSpell}, Prepared: []string{AcidArrowSpell}})
	sheet := g.sheet()
	for slot, count := range map[int]int{2: 4, 3: 5, 5: 7, 9: 11} {
		hit, err := ResolveSlotSpellAttack(sheet, spell, 5, slot, 15, IncomingAttack{}, &waveDice{faces: []int{12, 3}})
		if err != nil || len(hit.DamageDice) != count || hit.Damage != 3*count || hit.DamageType != "acid" {
			t.Errorf("slot %d hit: %+v %v", slot, hit, err)
		}
		// A critical hit doubles the initial dice only.
		crit, err := ResolveSlotSpellAttack(sheet, spell, 5, slot, 15, IncomingAttack{}, &waveDice{faces: []int{20, 3}})
		if err != nil || len(crit.DamageDice) != 2*count {
			t.Errorf("slot %d crit: %+v %v", slot, crit, err)
		}
		// A miss splashes for half of one roll, rounded down.
		miss, err := ResolveSlotSpellAttack(sheet, spell, 5, slot, 30, IncomingAttack{}, &waveDice{faces: []int{2, 3}})
		if err != nil || miss.Outcome != "miss" || len(miss.DamageDice) != count || miss.Damage != 3*count/2 {
			t.Errorf("slot %d miss: %+v %v", slot, miss, err)
		}
	}
	if _, err := ResolveSlotSpellAttack(sheet, spell, 5, 1, 15, IncomingAttack{}, &waveDice{faces: []int{12}}); err == nil {
		t.Error("a level 1 slot cast it")
	}
	// The later damage is 2d4, and one more d4 for each slot level above 2; the
	// level 2 fixture's events carry no slot.
	for slot, count := range map[int]int{0: 2, 2: 2, 3: 3, 6: 6} {
		event := DelayedDamage{Spell: AcidArrowSpell, Phase: DelayedTargetTurnEnd, Status: DelayedDue, Slot: slot, DamageType: "acid"}
		resolved, err := ResolveDelayedAcid(event, &waveDice{faces: []int{4}})
		if err != nil || len(resolved.Dice) != count || resolved.Damage != 4*count || resolved.Status != DelayedResolved {
			t.Errorf("slot %d tick: %+v %v", slot, resolved, err)
		}
	}
}
