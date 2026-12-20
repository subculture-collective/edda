package srd521

import (
	"slices"
	"strings"
	"testing"
)

// natural dice: each value is the face rolled (1-based).
func natural(values ...int) *zombieDice {
	d := &zombieDice{}
	for _, v := range values {
		d.values = append(d.values, v-1)
	}
	return d
}

func creature(t *testing.T, slug string) Creature {
	t.Helper()
	c, err := SmallCreature(slug)
	if err != nil {
		t.Fatalf("%s: %v", slug, err)
	}
	return c
}

// strike rolls one attack at Armor Class 10 and returns the receipt and any
// separate damage part.
func strike(t *testing.T, slug, action string, ctx CreatureAttackContext, rolls ...int) (*AttackReceipt, *ExtraDamage) {
	t.Helper()
	c := creature(t, slug)
	ctx.ArmorClass = 10
	r, extra, err := ResolveCreatureAttack(slug, c.Version, action, ctx, natural(rolls...))
	if err != nil {
		t.Fatalf("%s %s: %v", slug, action, err)
	}
	return r, extra
}

// Every pinned record loads against the catalogue, and a record that drifts
// from the printed block in any checked value is refused (#1648-#1677).
func TestSmallCreatureRecordsArePinned(t *testing.T) {
	slugs := SmallCreatureSlugs()
	if len(slugs) != 27 {
		t.Fatalf("%d records", len(slugs))
	}
	versions := map[string]bool{}
	for i, spec := range smallCreatureSpecs {
		c := creature(t, spec.slug)
		if c.Record.ID != spec.id() || !strings.HasPrefix(c.Version, "creature-"+spec.slug+"-v1:") || versions[c.Version] {
			t.Errorf("%s: %q", spec.slug, c.Version)
		}
		versions[c.Version] = true
		if spec.typ == "beast" && (c.Record.CR != spec.cr || c.Record.ProficiencyBonus != 2) {
			t.Errorf("%s has the wrong Challenge Rating or proficiency", spec.slug)
		}
		// A stale revision, an unknown action and a missing target fail closed.
		if _, _, err := ResolveCreatureAttack(spec.slug, "stale", "bite", CreatureAttackContext{ArmorClass: 10}, natural(10)); err == nil {
			t.Errorf("%s: stale revision accepted", spec.slug)
		}
		if _, _, err := ResolveCreatureAttack(spec.slug, c.Version, "nibble", CreatureAttackContext{ArmorClass: 10}, natural(10)); err == nil {
			t.Errorf("%s: unknown action accepted", spec.slug)
		}
		if _, _, err := ResolveCreatureAttack(spec.slug, c.Version, spec.firstAttack(), CreatureAttackContext{}, natural(10)); spec.firstAttack() != "" && err == nil {
			t.Errorf("%s: attacked no target", spec.slug)
		}
		// Each drift of the record is refused.
		drifts := map[string]func(m *Monster){
			"armor class": func(m *Monster) { m.AC++ },
			"hit points":  func(m *Monster) { m.HP.Average++ },
			"speed":       func(m *Monster) { m.Speeds["walk"]++ },
			"ability":     func(m *Monster) { a := m.Abilities["dex"]; a.Score++; m.Abilities["dex"] = a },
			"passive":     func(m *Monster) { m.Senses.PassivePerception++ },
			"type":        func(m *Monster) { m.Type = "celestial" },
			"resistance":  func(m *Monster) { m.Resistances = append(slices.Clone(m.Resistances), "lightning") },
			"mechanics":   func(m *Monster) { m.RequiredMechanics = append(slices.Clone(m.RequiredMechanics), "effect/unknown") },
		}
		if len(spec.attacks) > 0 {
			drifts["attack bonus"] = func(m *Monster) {
				a := slices.Clone(m.Actions)
				at := *a[len(a)-len(spec.other)-1].Attack
				at.Bonus++
				a[len(a)-len(spec.other)-1].Attack = &at
				m.Actions = a
			}
		}
		for name, drift := range drifts {
			m := clone(c.Record)
			drift(&m)
			if spec.matches(m) == nil {
				t.Errorf("%s: drifted %s accepted", spec.slug, name)
			}
		}
		if spec.matches(clone(c.Record)) != nil {
			t.Errorf("%s: the untouched record is refused (%d)", spec.slug, i)
		}
	}
	if _, err := SmallCreature("wolf"); err == nil {
		t.Error("an unlisted creature loaded")
	}
}

func (s creatureSpec) firstAttack() string {
	if len(s.attacks) == 0 {
		return ""
	}
	return s.attacks[0].id
}

// clone deep-copies the parts a drift edits.
func clone(m Monster) Monster {
	out := m
	out.Speeds = map[string]int{}
	for k, v := range m.Speeds {
		out.Speeds[k] = v
	}
	out.Abilities = map[string]MonsterAbility{}
	for k, v := range m.Abilities {
		out.Abilities[k] = v
	}
	out.Senses.Special = map[string]int{}
	for k, v := range m.Senses.Special {
		out.Senses.Special[k] = v
	}
	out.Senses.Notes = m.Senses.Notes
	return out
}

// Pack Tactics (Baboon #1648, Hyena #1659, Vulture #1670): Advantage with an
// ally within 5 feet of the target that isn't Incapacitated; never at 6 feet.
func TestPackTacticsCreatures(t *testing.T) {
	for slug, want := range map[string]struct {
		action string
		die    int // the damage die face
		damage int
	}{"baboon": {"bite", 4, 3}, "hyena": {"bite", 6, 6}, "vulture": {"beak", 4, 4}} {
		r, _ := strike(t, slug, want.action, CreatureAttackContext{Ally: &PackAlly{DistanceFeet: 5}}, 3, 15, want.die)
		if len(r.Advantage) != 1 || r.Advantage[0] != PackTacticsAdvantage || r.Die != 15 || r.Damage != want.damage || r.Outcome != "hit" {
			t.Errorf("%s adjacent ally: %+v", slug, r)
		}
		for name, ally := range map[string]*PackAlly{"six feet": {DistanceFeet: 6}, "incapacitated": {DistanceFeet: 5, Incapacitated: true}, "none": nil} {
			r, _ := strike(t, slug, want.action, CreatureAttackContext{Ally: ally}, 15, want.die)
			if len(r.Advantage) != 0 || len(r.D20s) != 0 {
				t.Errorf("%s %s: advantage %+v", slug, name, r)
			}
		}
	}
	// A creature without the trait ignores the ally.
	if r, _ := strike(t, "jackal", "bite", CreatureAttackContext{Ally: &PackAlly{DistanceFeet: 5}}, 15, 4); len(r.Advantage) != 0 || r.Damage != 3 {
		t.Errorf("jackal: %+v", r)
	}
}

// The attacks and their damage: fixed 1, dice and modifiers as printed, and
// the separate poison of the Scorpion (#1667), Spider (#1669) and Imp (#1673).
func TestSmallCreatureAttacks(t *testing.T) {
	for slug, want := range map[string]struct {
		action, dtype string
		rolls         []int
		damage        int
	}{
		"badger": {"bite", "piercing", []int{15}, 1}, "bat": {"bite", "piercing", []int{15}, 1}, "cat": {"scratch", "slashing", []int{15}, 1}, "crab": {"claw", "bludgeoning", []int{15}, 1},
		"deer": {"ram", "bludgeoning", []int{15, 2}, 2}, "eagle": {"talons", "slashing", []int{15, 4}, 6}, "frog": {"bite", "piercing", []int{15}, 1}, "giant-fire-beetle": {"bite", "fire", []int{15}, 1},
		"hawk": {"talons", "slashing", []int{15}, 1}, "jackal": {"bite", "piercing", []int{15, 4}, 3}, "lizard": {"bite", "piercing", []int{15}, 1}, "octopus": {"tentacles", "bludgeoning", []int{15}, 1},
		"owl": {"talons", "slashing", []int{15}, 1}, "piranha": {"bite", "piercing", []int{15}, 1}, "rat": {"bite", "piercing", []int{15}, 1}, "raven": {"beak", "piercing", []int{15}, 1},
		"weasel": {"bite", "piercing", []int{15}, 1}, "imp": {"sting", "piercing", []int{15, 6}, 9}, "pseudodragon": {"bite", "piercing", []int{15, 4}, 6},
	} {
		r, extra := strike(t, slug, want.action, CreatureAttackContext{}, want.rolls...)
		if r.Outcome != "hit" || r.DamageType != want.dtype || r.Damage != want.damage || (slug != "imp" && extra != nil) {
			t.Errorf("%s: %+v %+v", slug, r, extra)
		}
	}
	// Imp Sting: 6 + 3 Piercing plus 12 Poison on d6 = 6 twice is 21 in all.
	r, extra := strike(t, "imp", "sting", CreatureAttackContext{}, 15, 6, 6, 6)
	if r.Damage != 9 || extra == nil || extra.DamageType != "poison" || extra.Damage != 12 || r.Damage+extra.Damage != 21 {
		t.Errorf("imp sting: %+v %+v", r, extra)
	}
	// Scorpion: d6 = 6 is 1 Piercing plus 6 Poison; a Spider's d4 = 4 is 1 + 4.
	if r, extra := strike(t, "scorpion", "sting", CreatureAttackContext{}, 15, 6); r.Damage != 1 || extra == nil || extra.Damage != 6 {
		t.Errorf("scorpion: %+v %+v", r, extra)
	}
	if r, extra := strike(t, "spider", "bite", CreatureAttackContext{}, 15, 4); r.Damage != 1 || extra == nil || extra.Damage != 4 {
		t.Errorf("spider: %+v %+v", r, extra)
	}
	// A miss deals nothing and rolls no poison; a Critical Hit doubles the dice.
	if r, extra := strike(t, "scorpion", "sting", CreatureAttackContext{}, 2); r.Outcome != "miss" || extra != nil {
		t.Errorf("miss: %+v %+v", r, extra)
	}
	if r, extra := strike(t, "scorpion", "sting", CreatureAttackContext{}, 20, 3, 4); r.Outcome != "critical-hit" || extra == nil || !slices.Equal(extra.Dice, []int{3, 4}) {
		t.Errorf("critical: %+v %+v", r, extra)
	}
	// Goat (#1657): 1 Bludgeoning, or 1d4 after a straight 20-foot charge, never both.
	if r, _ := strike(t, "goat", "ram", CreatureAttackContext{ChargedFeet: 20}, 15, 4); r.Damage != 4 {
		t.Errorf("charged ram: %+v", r)
	}
	if r, _ := strike(t, "goat", "ram", CreatureAttackContext{ChargedFeet: 19}, 15); r.Damage != 1 || len(r.DamageDice) != 0 || r.Condition != "" {
		t.Errorf("19 feet: %+v", r)
	}
	// Piranha (#1664): Advantage only when the target lacks Hit Points.
	if r, _ := strike(t, "piranha", "bite", CreatureAttackContext{TargetHP: 9, TargetMaxHP: 10}, 3, 15); len(r.Advantage) != 1 || r.Die != 15 {
		t.Errorf("wounded: %+v", r)
	}
	if r, _ := strike(t, "piranha", "bite", CreatureAttackContext{TargetHP: 10, TargetMaxHP: 10}, 15); len(r.Advantage) != 0 {
		t.Errorf("unhurt: %+v", r)
	}
	c := creature(t, "piranha")
	if _, _, err := ResolveCreatureAttack("piranha", c.Version, "bite", CreatureAttackContext{ArmorClass: 10, TargetHP: 11, TargetMaxHP: 10}, natural(15)); err == nil {
		t.Error("more Hit Points than the maximum")
	}
	// Pseudodragon Multiattack (#1677): two Bites, d4 = 4 each is 12 in all.
	pd := creature(t, "pseudodragon")
	bites, err := ResolveCreatureMultiattack("pseudodragon", pd.Version, CreatureAttackContext{ArmorClass: 10}, natural(15, 4, 15, 4))
	if err != nil || len(bites) != 2 || bites[0].Damage+bites[1].Damage != 12 || bites[0].Weapon != "Bite" {
		t.Fatalf("multiattack: %+v %v", bites, err)
	}
	if _, err := ResolveCreatureMultiattack("rat", creature(t, "rat").Version, CreatureAttackContext{ArmorClass: 10}, natural(15)); err == nil {
		t.Error("a Rat has a Multiattack")
	}
	if _, _, err := ResolveCreatureAttack("pseudodragon", pd.Version, "sting", CreatureAttackContext{ArmorClass: 10}, natural(15)); err == nil {
		t.Error("the Sting runs here")
	}
}

// Defenses, senses and movement traits of the records.
func TestSmallCreatureTraits(t *testing.T) {
	badger, beetle, imp, pd := creature(t, "badger"), creature(t, "giant-fire-beetle"), creature(t, "imp"), creature(t, "pseudodragon")
	if badger.Damage("poison", 10) != 5 || badger.Damage("Fire", 10) != 10 || badger.Record.Speeds["burrow"] != 5 || badger.Damage("poison", 1) != 0 {
		t.Error("Badger Poison Resistance")
	}
	if beetle.Damage("fire", 10) != 5 || beetle.Damage("poison", 10) != 10 {
		t.Error("Beetle Fire Resistance")
	}
	if imp.Damage("fire", 10) != 0 || imp.Damage("poison", 10) != 0 || imp.Damage("cold", 10) != 5 || imp.Damage("lightning", 10) != 10 || !imp.ConditionImmune("Poisoned") || imp.ConditionImmune("charmed") {
		t.Error("Imp defenses")
	}
	if !imp.SaveAdvantageAgainstMagic(true) || imp.SaveAdvantageAgainstMagic(false) || !pd.SaveAdvantageAgainstMagic(true) || creature(t, "rat").SaveAdvantageAgainstMagic(true) {
		t.Error("Magic Resistance")
	}
	if pd.CanSpeak() || !imp.CanSpeak() || !pd.Perceives("blindsight", 10) || pd.Perceives("blindsight", 11) || !pd.Perceives("darkvision", 60) {
		t.Error("Pseudodragon senses and speech")
	}
	bat := creature(t, "bat")
	if !bat.Perceives("blindsight", 60) || bat.Perceives("blindsight", 61) || bat.Record.Speeds["fly"] != 30 || creature(t, "hawk").SenseRange("blindsight") != 0 {
		t.Error("Bat Blindsight")
	}
	if beetle.LightAt(10) != "bright" || beetle.LightAt(11) != "dim" || beetle.LightAt(20) != "dim" || beetle.LightAt(21) != "" || creature(t, "rat").LightAt(5) != "" {
		t.Error("Illumination")
	}
	if long, high := creature(t, "cat").JumpFeet(true); long != 15 || high != 5 {
		t.Errorf("Cat jump %d %d", long, high)
	}
	if long, high := creature(t, "frog").JumpFeet(false); long != 10 || high != 5 {
		t.Errorf("Frog standing jump %d %d", long, high)
	}
	if long, high := creature(t, "frog").JumpFeet(true); long != 10 || high != 5 {
		t.Errorf("Frog running jump %d %d", long, high)
	}
	crab, octopus, piranha, seahorse := creature(t, "crab"), creature(t, "octopus"), creature(t, "piranha"), creature(t, "seahorse")
	if !crab.BreathesAir() || !crab.BreathesWater() || octopus.BreathesAir() || !octopus.BreathesWater() || piranha.BreathesAir() || seahorse.BreathesAir() || !creature(t, "rat").BreathesAir() || creature(t, "rat").BreathesWater() {
		t.Error("breathing")
	}
	if !octopus.SqueezesThrough(1) || octopus.SqueezesThrough(0.5) || crab.SqueezesThrough(1) || len(octopus.Record.Reactions) != 1 || OctopusInkCloudRuns {
		t.Error("Compression")
	}
	deer, rat, owl := creature(t, "deer"), creature(t, "rat"), creature(t, "owl")
	if deer.ProvokesOpportunityAttack("walk") || rat.ProvokesOpportunityAttack("walk") || owl.ProvokesOpportunityAttack("fly") || !owl.ProvokesOpportunityAttack("walk") || !creature(t, "jackal").ProvokesOpportunityAttack("walk") {
		t.Error("Opportunity Attacks")
	}
	lizard, spider := creature(t, "lizard"), creature(t, "spider")
	if lizard.NeedsClimbCheck() || spider.NeedsClimbCheck() || lizard.Record.Speeds["climb"] != 20 || !creature(t, "rat").NeedsClimbCheck() || !spider.IgnoresWebRestrictions() || lizard.IgnoresWebRestrictions() {
		t.Error("climbing and webs")
	}
	raven := creature(t, "raven")
	if seen, err := raven.Mimic(true, 10); err != nil || !seen {
		t.Errorf("Mimicry: %v %v", seen, err)
	}
	if seen, err := raven.Mimic(true, 9); err != nil || seen {
		t.Errorf("Mimicry at 9: %v %v", seen, err)
	}
	if _, err := raven.Mimic(false, 20); err == nil {
		t.Error("an unheard sound was mimicked")
	}
	if feet, provokes, err := seahorse.BubbleDash(true); err != nil || feet != 20 || provokes {
		t.Errorf("Bubble Dash: %d %v %v", feet, provokes, err)
	}
	if _, _, err := seahorse.BubbleDash(false); err == nil {
		t.Error("Bubble Dash out of water")
	}
	if _, _, err := creature(t, "rat").BubbleDash(true); err == nil {
		t.Error("a Rat Bubble Dashes")
	}
}

// Imp Shape-Shift (#1675): only the Speed changes; the Imp keeps its Hit
// Points, attacks and equipment, and a beast's own statistics never apply.
func TestImpShapeShift(t *testing.T) {
	imp := creature(t, "imp")
	for form, want := range map[string]map[string]int{"rat": {"walk": 20}, "raven": {"walk": 20, "fly": 60}, "spider": {"walk": 20, "climb": 20}, "true": {"walk": 20, "fly": 40}} {
		s, err := imp.ShapeShift(form)
		if err != nil || s.Form != form || len(s.Speeds) != len(want) || s.EquipmentTransformed {
			t.Fatalf("%s: %+v %v", form, s, err)
		}
		for k, v := range want {
			if s.Speeds[k] != v {
				t.Errorf("%s %s: %d", form, k, s.Speeds[k])
			}
		}
	}
	s, _ := imp.ShapeShift("rat")
	s.Speeds["walk"] = 99
	if again, _ := imp.ShapeShift("rat"); again.Speeds["walk"] != 20 || imp.Record.HP.Average != 21 {
		t.Error("the form shares state with the record")
	}
	for _, form := range []string{"wolf", "", "Rat"} {
		if _, err := imp.ShapeShift(form); err == nil {
			t.Errorf("shifted into %q", form)
		}
	}
	if _, err := creature(t, "rat").ShapeShift("raven"); err == nil {
		t.Error("a Rat shape-shifts")
	}
}
