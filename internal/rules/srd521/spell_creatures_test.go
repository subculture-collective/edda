package srd521

import (
	"os"
	"slices"
	"testing"
	"testing/fstest"
)

func spellBlocks(t *testing.T) []SpellCreature {
	t.Helper()
	blocks, err := LoadSpellCreatures(os.DirFS("testdata"))
	if err != nil || len(blocks) != 4 {
		t.Fatal(len(blocks), err)
	}
	return blocks
}

func TestSpellCreatureBoundaries(t *testing.T) {
	pb, attack, dc, mod := 4, 7, 15, 0
	caster := CasterInputs{&pb, &attack, &dc, &mod}
	for i, c := range spellBlocks(t) {
		slug := []string{"animated-object", "otherworldly-steed", "giant-insect", "draconic-spirit"}[i]
		min := []int{5, 2, 4, 5}[i]
		if c.ID != prefix+"monsters/"+slug || c.Page != []int{109, 131, 136, 166}[i] || c.Spell.DurationSeconds != []int{60, 0, 600, 3600}[i] || *c.Spell.Concentration != (i != 1) || c.Available() || c.Spell.MechanicsAvailable() {
			t.Fatal(c.ID)
		}
		if _, err := (Summon{Kind: slug}).Record(); err == nil {
			t.Fatal("registered live summon", slug)
		}
		for _, level := range []int{min - 1, min, 9, 10} {
			err := c.CheckInputs(level, caster)
			if (err == nil) != (level >= min && level <= 9) {
				t.Fatal(slug, level, err)
			}
		}
		for j := 0; j < 4; j++ {
			missing := caster
			switch j {
			case 0:
				missing.Proficiency = nil
			case 1:
				missing.SpellAttack = nil
			case 2:
				missing.SpellSaveDC = nil
			case 3:
				missing.AbilityModifier = nil
			}
			optional := j == 2 && i == 0 || j == 3 && i != 0
			if (c.CheckInputs(min, missing) == nil) != optional {
				t.Fatal(slug, j)
			}
		}
		if !uniqueMonsterStrings(c.RequiredMechanics) {
			t.Fatal("duplicate dependency", slug)
		}
		for _, k := range c.RequiredMechanics {
			if !validMonsterKey(k) {
				t.Fatal(k)
			}
		}
		for _, keys := range [][]string{c.RequiredMechanics[1:], append(slices.Clone(c.RequiredMechanics), "effect/unresolved")} {
			bad := c
			bad.RequiredMechanics = keys
			if bad.Validate() == nil || bad.Available() {
				t.Fatal("changed dependencies accepted", slug)
			}
		}
	}
}

func TestSpellCreatureScaling(t *testing.T) {
	blocks := spellBlocks(t)
	a := blocks[0].Spell.SourceDetails.Objects
	for i, attack := range a.AnimatedObject.Slam.Damage {
		if a.AnimatedObject.HitPoints[i].Count != []int{10, 20, 40}[i] || attack.DiceCount+4*a.SlotDamage[i].DiceCount != []int{5, 6, 6}[i] || attack.DieSides != []int{4, 6, 12}[i] || attack.AddSpellcastingModifier != (i > 0) {
			t.Fatal(attack)
		}
	}
	bug := blocks[2].Spell.SourceDetails.Insect.GiantInsect
	dragon := blocks[3].Spell.SourceDetails.SummonDragon.StatBlock
	if bug.HitPointsBase != 30 || bug.HitPointsBase+(9-bug.HitPointsAboveLevel)*bug.HitPointsPerLevel != 80 || bug.ArmorClassBase+9 != 20 || !slices.Equal(bug.FlyForms, []string{"wasp"}) || bug.WebBolt.Form != "spider" || bug.VenomousSpew.Form != "centipede" {
		t.Fatal(bug)
	}
	if dragon.HitPointsBase != 50 || dragon.HitPointsBase+(9-dragon.HitPointsAboveLevel)*dragon.HitPointsPerLevel != 90 || dragon.ArmorClassBase+9 != 23 || dragon.MultiattackRend != bug.Multiattack || dragon.MultiattackAlso != "uses-breath-weapon" || dragon.BreathConeFeet != 30 {
		t.Fatal(dragon)
	}
}

func TestOtherworldlySteedSource(t *testing.T) {
	c := spellBlocks(t)[1]
	s := c.Steed
	if s.Name != "Otherworldly Steed" || s.Size != "large" || s.Alignment != "neutral" || s.CR != "none" || s.XP != 0 || s.Senses.PassivePerception != 11 || s.TelepathyFeet != 5280 || !s.TelepathyCasterOnly || s.WalkFeet != 60 || s.FlyFeet != 60 || s.FlyMinLevel != 4 || s.HitDieSides != 10 || s.LifeBond.RangeFeet != 5 || s.LifeBond.MinimumHealingSpellLevel != 1 {
		t.Fatal(s)
	}
	for k, want := range map[string]int{"strength": 18, "dexterity": 12, "constitution": 14, "intelligence": 6, "wisdom": 12, "charisma": 8} {
		a := s.Abilities[k]
		if a.Score != want || a.Modifier != want/2-5 || a.Save != a.Modifier {
			t.Fatal(k, a)
		}
	}
	for _, level := range []int{2, 3, 4, 9} {
		value := func(x SteedScaling) int { return x.Base + level*x.PerSpellLevel }
		if value(s.AC) != 10+level || value(s.HP) != 5+level*10 || value(s.HitDice) != level || value(s.Slam.Bonus) != level || value(s.BonusActions["celestial"].HealingBonus) != level {
			t.Fatal(level)
		}
	}
	for _, kind := range c.Spell.SourceDetails.Steed.CreatureTypeChoices {
		b := s.BonusActions[kind]
		if b.Recharge != "long-rest" || s.Slam.DamageByType[kind] != map[string]string{"celestial": "radiant", "fiend": "necrotic", "fey": "psychic"}[kind] {
			t.Fatal(kind)
		}
	}
	if s.Slam.ReachFeet != 5 || s.Slam.DiceCount != 1 || s.Slam.DieSides != 8 || s.BonusActions["fey"].RangeFeet != 60 || s.BonusActions["fiend"].Save != "wisdom" || s.BonusActions["celestial"].HealingDice != 2 || s.BonusActions["celestial"].HealingSides != 8 {
		t.Fatal(s)
	}
	delete(s.BonusActions, "fiend")
	if c.Validate() == nil || c.Available() {
		t.Fatal("missing bonus accepted")
	}
}

func TestSpellCreatureMalformedBatch(t *testing.T) {
	fs := fstest.MapFS{"spells_196.json": {Data: []byte(`{"schema_version":1,"records":[]}`)}}
	if blocks, err := LoadSpellCreatures(fs); err == nil || blocks != nil {
		t.Fatal("partial catalogue accepted")
	}
}

func TestSpellCreatureRejectsChangedSources(t *testing.T) {
	for _, c := range spellBlocks(t) {
		bad := c
		bad.Source.SHA256 = ""
		if bad.Validate() == nil {
			t.Fatal("missing source pin", c.ID)
		}
		bad = c
		bad.Page++
		if bad.Validate() == nil {
			t.Fatal("incorrect page", c.ID)
		}
		bad = c
		bad.Spell.RequiredMechanics = append(slices.Clone(c.Spell.RequiredMechanics), "effect.unknown")
		if bad.Validate() == nil || bad.Available() {
			t.Fatal("unknown spell effect", c.ID)
		}
	}
}
