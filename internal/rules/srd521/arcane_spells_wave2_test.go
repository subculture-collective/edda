package srd521

import (
	"slices"
	"strings"
	"testing"
)

var arcaneWaveTwoSpells = map[string]struct {
	level, rangeFeet int
	concentration    int
	somatic          bool
	material         string
}{
	BlackTentaclesSpell:  {4, 90, 60, true, "a tentacle"},
	DisintegrateSpell:    {6, 60, 0, true, "a lodestone and a pinch of dust"},
	FingerOfDeathSpell:   {7, 60, 0, true, ""},
	FreezingSphereSpell:  {6, 300, 0, true, "a small crystal sphere"},
	HoldMonsterSpell:     {5, 90, 60, true, "a straight piece of iron"},
	MagicMissileSpell:    {1, 120, 0, true, ""},
	PowerWordStunSpell:   {8, 60, 0, false, ""},
	ScorchingRaySpell:    {2, 120, 0, true, ""},
	ShatterSpell:         {2, 60, 0, true, "a chip of mica"},
	SorcerousBurstSpell:  {0, 120, 0, true, ""},
	SunburstSpell:        {8, 150, 0, true, "fire and a piece of sunstone"},
	VitriolicSphereSpell: {4, 150, 0, true, "a drop of giant slug bile"},
}

func TestArcaneWaveTwoSpellContracts(t *testing.T) {
	for id, want := range arcaneWaveTwoSpells {
		s := circle(t, id)
		if s.Level != want.level || s.RangeFeet != want.rangeFeet || s.Concentration != want.concentration || s.Somatic != want.somatic || s.MaterialText != want.material || s.Casting != CastingAction || s.Costly {
			t.Errorf("%s: %+v", id, s)
		}
		if !IsCircleSpell(id) {
			t.Errorf("%s is not routed to the cohort cast", id)
		}
		if strings.Contains(s.MaterialText, "consumed") {
			t.Errorf("%s consumes its component", id)
		}
		// Sorcerous Burst is Sorcerer only and Black Tentacles Wizard only; the
		// others are on both printed lists.
		classes := []string{"sorcerer", "wizard"}
		switch id {
		case SorcerousBurstSpell:
			classes = classes[:1]
		case BlackTentaclesSpell:
			classes = classes[1:]
		}
		for _, class := range classes {
			if listed, ok := classListSpell(class, id); !ok || listed.Level != want.level {
				t.Errorf("%s is not on the %s list at level %d: %+v", id, class, want.level, listed)
			}
		}
	}
	if _, ok := classListSpell("wizard", SorcerousBurstSpell); ok {
		t.Error("Sorcerous Burst is on the Wizard list")
	}
	if _, ok := classListSpell("sorcerer", BlackTentaclesSpell); ok {
		t.Error("Black Tentacles is on the Sorcerer list")
	}
}

func TestSorcererPreparesAndCastsTheArcaneWaveTwoSpells(t *testing.T) {
	ids := []string{SorcerousBurstSpell, MagicMissileSpell, ScorchingRaySpell, ShatterSpell, VitriolicSphereSpell, HoldMonsterSpell, FreezingSphereSpell, DisintegrateSpell, FingerOfDeathSpell, PowerWordStunSpell, SunburstSpell}
	g := arcaneCaster(sorcerer(t, 20, 18), ids...)
	sheet := g.sheet()
	for _, id := range ids {
		if s := spellNamed(sheet, id); s == nil || !s.Prepared || !s.Playable {
			t.Errorf("Sorcerer %s: %+v", id, s)
		}
	}
	// Sorcerous Burst needs its damage type; the others need no choice.
	if s := spellNamed(sheet, SorcerousBurstSpell); !s.ChoiceRequired || len(s.Choices) != 7 {
		t.Errorf("Sorcerous Burst choices: %+v", s)
	}
	for _, id := range ids[1:] {
		if s := spellNamed(sheet, id); s.ChoiceRequired {
			t.Errorf("%s needs a choice", id)
		}
	}
	var types []string
	for _, c := range circle(t, SorcerousBurstSpell).Choices() {
		types = append(types, c.ID)
	}
	if !slices.Equal(types, []string{"acid", "cold", "fire", "lightning", "poison", "psychic", "thunder"}) {
		t.Errorf("Sorcerous Burst types %v", types)
	}
	if _, _, ok := ParseCohortEntry(SorcerousBurstSpell + ":force"); ok {
		t.Error("Force is not a Sorcerous Burst type")
	}
	if _, choice, ok := ParseCohortEntry(SorcerousBurstSpell + ":psychic"); !ok || choice != "psychic" {
		t.Error("Psychic is a Sorcerous Burst type")
	}
	b := g.fresh()
	if r, err := BeginCohortCast(&b, sheet, DisintegrateSpell, 6, "cast", 0); err != nil || r.SlotLevel != 6 {
		t.Errorf("Disintegrate: %+v %v", r, err)
	}
	b = g.fresh()
	if _, err := BeginCohortCast(&b, sheet, PowerWordStunSpell, 7, "cast", 0); err == nil {
		t.Error("Power Word Stun from a level 7 slot")
	}
	b = g.fresh()
	r, err := BeginCohortCast(&b, sheet, HoldMonsterSpell, 5, "cast", 0)
	if err != nil || b.Casting.Concentration == nil || b.Casting.Concentration.Spell != HoldMonsterSpell || b.Casting.Concentration.ExpiresAt-b.Casting.Concentration.StartedAt != 60 {
		t.Errorf("Hold Monster concentration: %+v %v %+v", r, err, b.Casting.Concentration)
	}
}

func TestSingleCreatureSaveSpells(t *testing.T) {
	for _, id := range []string{BlightSpell, DisintegrateSpell, FingerOfDeathSpell} {
		if !CreatureSave(id) {
			t.Errorf("%s is not a creature save", id)
		}
	}
	for _, id := range []string{FireballSpell, ChainLightningSpell, ShatterSpell} {
		if CreatureSave(id) {
			t.Errorf("%s is a creature save", id)
		}
	}
	// Disintegrate: 10d6 + 40 Force, +3d6 for each slot level above 6; nothing
	// on a success.
	dis := circle(t, DisintegrateSpell)
	area, _ := AreaSpellByID(DisintegrateSpell)
	for slot, count := range map[int]int{6: 10, 7: 13, 9: 19} {
		rolls, err := RollAreaDamage(dis, 20, slot, &waveDice{faces: []int{4}})
		if err != nil || len(rolls) != 1 || len(rolls[0].Dice) != count || rolls[0].Type != "force" || rolls[0].Total != 4*count+40 {
			t.Errorf("Disintegrate slot %d: %+v %v", slot, rolls, err)
		}
	}
	if area.Ability != "dexterity" || area.SaveDamage(80, true) != 0 || area.SaveDamage(80, false) != 80 {
		t.Errorf("Disintegrate save: %+v", area)
	}
	if _, err := RollAreaDamage(dis, 20, 5, &waveDice{faces: []int{4}}); err == nil {
		t.Error("slot 5 rolled")
	}
	// Finger of Death: 7d8 + 30 Necrotic at every slot, half on a success.
	finger := circle(t, FingerOfDeathSpell)
	area, _ = AreaSpellByID(FingerOfDeathSpell)
	for slot := 7; slot <= 9; slot++ {
		rolls, err := RollAreaDamage(finger, 20, slot, &waveDice{faces: []int{5}})
		if err != nil || len(rolls[0].Dice) != 7 || rolls[0].Total != 5*7+30 || rolls[0].Type != "necrotic" {
			t.Errorf("Finger of Death slot %d: %+v %v", slot, rolls, err)
		}
	}
	if area.Ability != "constitution" || area.SaveDamage(65, true) != 32 || area.SaveDamage(65, false) != 65 {
		t.Errorf("Finger of Death save: %+v", area)
	}
}

func TestArcaneWaveTwoAreaSpells(t *testing.T) {
	for id, want := range map[string]struct {
		radius  int
		ability string
		damage  DamageDice
		slots   map[int]int
	}{
		FreezingSphereSpell:  {60, "constitution", DamageDice{"cold", 10, 6}, map[int]int{6: 10, 7: 11, 9: 13}},
		ShatterSpell:         {10, "constitution", DamageDice{"thunder", 3, 8}, map[int]int{2: 3, 3: 4, 9: 10}},
		SunburstSpell:        {60, "constitution", DamageDice{"radiant", 12, 6}, map[int]int{8: 12, 9: 12}},
		VitriolicSphereSpell: {20, "dexterity", DamageDice{"acid", 10, 4}, map[int]int{4: 10, 5: 12, 9: 20}},
	} {
		area, ok := AreaSpellByID(id)
		if !ok || area.Shape != "sphere" || area.SizeFeet != want.radius || area.FromCaster || area.Ability != want.ability || !area.HalfOnSave || len(area.Damage) != 1 || area.Damage[0] != want.damage {
			t.Errorf("%s: %+v", id, area)
			continue
		}
		for slot, count := range want.slots {
			rolls, err := RollAreaDamage(circle(t, id), 20, slot, &waveDice{faces: []int{3}})
			if err != nil || len(rolls[0].Dice) != count || rolls[0].Total != 3*count {
				t.Errorf("%s slot %d: %+v %v", id, slot, rolls, err)
			}
		}
		// The size never grows with the slot.
		if area.SizeAt(circle(t, id).Level, 9) != want.radius {
			t.Errorf("%s grows with the slot", id)
		}
	}
	// Sunburst's Blinded follows the damage save and lasts a minute.
	sun, _ := AreaSpellByID(SunburstSpell)
	if sun.Condition != ConditionBlinded || sun.Source != SunburstSource || sun.ConditionSeconds != 60 {
		t.Errorf("Sunburst condition: %+v", sun)
	}
	if sun.SaveDamage(50, true) != 25 {
		t.Error("Sunburst half on a success")
	}
	// Vitriolic Sphere's later damage is 5d4 at every slot.
	vit, _ := AreaSpellByID(VitriolicSphereSpell)
	if vit.Later == nil || *vit.Later != (DamageDice{"acid", 5, 4}) {
		t.Errorf("Vitriolic later damage: %+v", vit.Later)
	}
	if _, ok := AreaSpellByID(ColorSpraySpell); !ok {
		t.Fatal("Color Spray missing")
	}
	spray, _ := AreaSpellByID(ColorSpraySpell)
	if spray.ConditionSeconds != 0 || spray.Later != nil {
		t.Errorf("Color Spray changed: %+v", spray)
	}
}

func TestVitriolicSphereLaterDamageIsFiveD4AtEverySlot(t *testing.T) {
	for _, slot := range []int{4, 5, 9} {
		event := DelayedDamage{CastID: "c", Spell: VitriolicSphereSpell, CasterID: "p", TargetID: "n", Target: "Ogre", Phase: DelayedTargetTurnEnd, Status: DelayedDue, DamageType: "acid", Slot: slot}
		got, err := ResolveDelayedAcid(event, &waveDice{faces: []int{2}})
		if err != nil || len(got.Dice) != 5 || got.Status != DelayedResolved || got.Damage != 10 {
			t.Fatalf("slot %d: %+v %v", slot, got, err)
		}
		if !strings.Contains(got.Reason, "Vitriolic Sphere deals 10 more Acid damage") {
			t.Errorf("reason %q", got.Reason)
		}
	}
	// Acid Arrow's later damage still grows with its slot.
	arrow := DelayedDamage{CastID: "c", Spell: AcidArrowSpell, Phase: DelayedTargetTurnEnd, Status: DelayedDue, DamageType: "acid", Slot: 4}
	if got, err := ResolveDelayedAcid(arrow, &waveDice{faces: []int{2}}); err != nil || len(got.Dice) != 4 || !strings.Contains(got.Reason, "Acid Arrow deals") {
		t.Errorf("Acid Arrow: %+v %v", got, err)
	}
}

func TestHoldMonsterTargetsAndSource(t *testing.T) {
	for slot, want := range map[int]int{5: 1, 6: 2, 9: 5} {
		if got := HoldTargets(HoldMonsterSpell, slot); got != want {
			t.Errorf("Hold Monster slot %d: %d targets, want %d", slot, got, want)
		}
	}
	for slot, want := range map[int]int{2: 1, 3: 2} {
		if got := HoldTargets(HoldPersonSpell, slot); got != want {
			t.Errorf("Hold Person slot %d: %d targets, want %d", slot, got, want)
		}
	}
	if !IsHoldSpell(HoldMonsterSpell) || !IsHoldSpell(HoldPersonSpell) || IsHoldSpell(SleepSpell) {
		t.Error("hold spells")
	}
	monster, _ := AfflictionByID(HoldMonsterSpell)
	person, _ := AfflictionByID(HoldPersonSpell)
	if monster.Source != HoldMonsterSource || person.Source != HoldPersonSource {
		t.Error("hold sources")
	}
}

func TestPowerWordStunStunsUpToOneHundredFiftyHitPoints(t *testing.T) {
	for hp, want := range map[int]bool{1: true, 150: true, 151: false, 400: false} {
		if PowerWordStunStuns(hp) != want {
			t.Errorf("%d HP: %v", hp, !want)
		}
	}
	a, ok := AfflictionByID(PowerWordStunSpell)
	if !ok || !a.NoSave || !a.Repeat || a.Ability != "constitution" || a.Source != PowerWordStunSource || a.Humanoid || a.DamageEnds {
		t.Fatalf("affliction: %+v", a)
	}
	if AfflictionTargets(PowerWordStunSpell, 8) != 1 || AfflictionTargets(PowerWordStunSpell, 9) != 1 {
		t.Error("Power Word Stun takes one creature")
	}
	i, ok := AfflictionInstance(PowerWordStunSpell, "", "cast", "caster")
	if !ok || i.Condition != ConditionStunned || i.Source != PowerWordStunSource || i.Creator != "" || i.Validate() != nil {
		t.Errorf("instance: %+v %v", i, ok)
	}
	if !strings.Contains(AfflictionLine(PowerWordStunSpell, ""), "saves again") {
		t.Error("line")
	}
}

func TestMagicMissileAndScorchingRayStrikes(t *testing.T) {
	for slot, want := range map[int]int{1: 3, 2: 4, 9: 11} {
		if got := StrikeCount(MagicMissileSpell, slot); got != want {
			t.Errorf("Magic Missile slot %d: %d darts, want %d", slot, got, want)
		}
	}
	for slot, want := range map[int]int{2: 3, 3: 4, 9: 10} {
		if got := StrikeCount(ScorchingRaySpell, slot); got != want {
			t.Errorf("Scorching Ray slot %d: %d rays, want %d", slot, got, want)
		}
	}
	if !IsStrikeSpell(MagicMissileSpell) || !IsStrikeSpell(ScorchingRaySpell) || IsStrikeSpell(ChromaticOrbSpell) || StrikeCount(FireballSpell, 3) != 0 {
		t.Error("strike spells")
	}
	// Each dart is 1d4 + 1: the faces are 1 to 4 and the damage is one more.
	faces, err := RollMissiles(4, &waveDice{faces: []int{1, 4, 2, 3}})
	if err != nil || !slices.Equal(faces, []int{1, 4, 2, 3}) {
		t.Errorf("darts: %v %v", faces, err)
	}
	if MissileDamage(1) != 2 || MissileDamage(4) != 5 {
		t.Error("a dart deals its face plus 1")
	}
	if _, err := RollMissiles(0, &waveDice{faces: []int{1}}); err == nil {
		t.Error("no darts rolled")
	}
}

func TestScorchingRayRaysAreFixed2d6AndHigherSlotsAddRays(t *testing.T) {
	g := arcaneCaster(sorcerer(t, 11, 18), ScorchingRaySpell)
	sheet := g.sheet()
	spell := circle(t, ScorchingRaySpell)
	// The same two dice at every slot; a Critical Hit doubles them.
	for _, slot := range []int{2, 3, 9} {
		hit, err := ResolveSlotSpellAttack(sheet, spell, 11, slot, 10, IncomingAttack{}, &waveDice{faces: []int{15, 4}})
		if err != nil || hit.Outcome != "hit" || len(hit.DamageDice) != 2 || hit.Damage != 8 || hit.DamageType != "fire" {
			t.Errorf("slot %d hit: %+v %v", slot, hit, err)
		}
	}
	crit, err := ResolveSlotSpellAttack(sheet, spell, 11, 3, 10, IncomingAttack{}, &waveDice{faces: []int{20, 4}})
	if err != nil || len(crit.DamageDice) != 4 {
		t.Errorf("critical hit: %+v %v", crit, err)
	}
	miss, err := ResolveSlotSpellAttack(sheet, spell, 11, 2, 40, IncomingAttack{}, &waveDice{faces: []int{2, 4}})
	if err != nil || miss.Outcome != "miss" || miss.Damage != 0 {
		t.Errorf("miss: %+v %v", miss, err)
	}
}

func TestSorcerousBurstExplodesOnEightsUpToTheCastingModifier(t *testing.T) {
	// Charisma 18 is +4: up to four extra dice.
	g := arcaneCaster(sorcerer(t, 5, 18), SorcerousBurstSpell)
	sheet := g.sheet()
	spell := circle(t, SorcerousBurstSpell)
	if a, ok := AttackSpellByID(SorcerousBurstSpell); !ok || a.Sides != 8 || !a.Ranged || a.Type != "" {
		t.Fatalf("attack: %+v", a)
	}
	// Level 5 rolls 2d8. d20 15 hits AC 10. Dice 8, 3 then the extras 8, 8, 8,
	// 2: the first 8 explodes into an 8, which explodes into an 8, which
	// explodes into an 8; the cap of four extra dice is reached by the fourth.
	hit, err := ResolveChoiceSpellAttack(sheet, spell, 5, 0, "psychic", 10, IncomingAttack{}, &waveDice{faces: []int{15, 8, 3, 8, 8, 8, 2}})
	if err != nil || hit.Outcome != "hit" || hit.DamageType != "psychic" {
		t.Fatalf("hit: %+v %v", hit, err)
	}
	if !slices.Equal(hit.DamageDice, []int{8, 3, 8, 8, 8, 2}) || hit.Damage != 37 {
		t.Errorf("dice %v total %d", hit.DamageDice, hit.Damage)
	}
	// A 3 never explodes, and a cast with no 8 rolls the plain dice.
	plain, err := ResolveChoiceSpellAttack(sheet, spell, 5, 0, "fire", 10, IncomingAttack{}, &waveDice{faces: []int{15, 3, 7}})
	if err != nil || !slices.Equal(plain.DamageDice, []int{3, 7}) || plain.Damage != 10 {
		t.Errorf("plain: %+v %v", plain, err)
	}
	// Force and Radiant are not offered, nor is a missing type.
	for _, bad := range []string{"", "force", "radiant", "necrotic"} {
		if _, err := ResolveChoiceSpellAttack(sheet, spell, 5, 0, bad, 10, IncomingAttack{}, &waveDice{faces: []int{15, 3, 7}}); err == nil {
			t.Errorf("type %q rolled", bad)
		}
	}
	// It scales with the total level, not the class level: 1, 2, 3 and 4 dice.
	for level, want := range map[int]int{1: 1, 5: 2, 11: 3, 17: 4} {
		r, err := ResolveChoiceSpellAttack(sheet, spell, level, 0, "acid", 10, IncomingAttack{}, &waveDice{faces: []int{15, 1}})
		if err != nil || len(r.DamageDice) != want {
			t.Errorf("level %d: %v dice, want %d (%v)", level, len(r.DamageDice), want, err)
		}
	}
	// A slot is refused: it is a cantrip.
	if _, err := ResolveChoiceSpellAttack(sheet, spell, 5, 1, "acid", 10, IncomingAttack{}, &waveDice{faces: []int{15, 1}}); err == nil {
		t.Error("cantrip cast with a slot")
	}
}

func TestExplodingBurstCapAndOrder(t *testing.T) {
	// Modifier 2: two extra dice at most, even when every extra shows an 8.
	got, total, err := ExplodingBurst([]int{8, 8}, 2, &waveDice{faces: []int{8}})
	if err != nil || !slices.Equal(got, []int{8, 8, 8, 8}) || total != 32 {
		t.Errorf("capped: %v %d %v", got, total, err)
	}
	// A modifier of 0 or less allows none.
	got, total, err = ExplodingBurst([]int{8}, 0, &waveDice{faces: []int{8}})
	if err != nil || !slices.Equal(got, []int{8}) || total != 8 {
		t.Errorf("no modifier: %v %d %v", got, total, err)
	}
	got, _, _ = ExplodingBurst([]int{8}, -1, &waveDice{faces: []int{8}})
	if len(got) != 1 {
		t.Errorf("negative modifier: %v", got)
	}
	// The caller's slice is untouched.
	rolled := []int{8, 1}
	if _, _, err := ExplodingBurst(rolled, 3, &waveDice{faces: []int{2}}); err != nil || !slices.Equal(rolled, []int{8, 1}) {
		t.Errorf("rolled changed: %v", rolled)
	}
}

func TestBlackTentaclesIsARestrainingZone(t *testing.T) {
	area, ok := AreaSpellByID(BlackTentaclesSpell)
	if !ok || area.Shape != "square" || area.SizeFeet != 20 || area.FromCaster || area.Ability != "strength" || area.HalfOnSave || !area.Lasting || area.Condition != ConditionRestrained || area.Source != BlackTentaclesSource || len(area.Damage) != 1 || area.Damage[0] != (DamageDice{"bludgeoning", 3, 6}) {
		t.Fatalf("area: %+v", area)
	}
	// 3d6 at every slot; nothing on a success.
	for _, slot := range []int{4, 5, 9} {
		rolls, err := RollAreaDamage(circle(t, BlackTentaclesSpell), 20, slot, &waveDice{faces: []int{4}})
		if err != nil || len(rolls[0].Dice) != 3 || rolls[0].Total != 12 || rolls[0].Type != "bludgeoning" {
			t.Errorf("slot %d: %+v %v", slot, rolls, err)
		}
	}
	if area.SaveDamage(12, true) != 0 || area.SaveDamage(12, false) != 12 {
		t.Error("save damage")
	}
	rule, ok := ZoneRuleFor(BlackTentaclesSpell)
	if !ok || !rule.Difficult || rule.Obscurement != "" || !rule.Forces(ZoneEnters) || !rule.Forces(ZoneTurnEnd) || rule.Forces(ZoneTurnStart) || !ZoneSpell(BlackTentaclesSpell) {
		t.Errorf("zone: %+v", rule)
	}
	// Its Restrained is escaped like a web's, by Strength (Athletics) against
	// the caster's save DC.
	if !EscapableSpellSource(BlackTentaclesSource) || EscapableInstancePrefix(BlackTentaclesSource) != "black-tentacles:" || EscapableInstancePrefix(WebSource) != "web:" || EscapableInstancePrefix(EntangleSource) != "entangle:" {
		t.Error("escape")
	}
}
