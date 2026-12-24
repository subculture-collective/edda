package srd521

import (
	"slices"
	"strings"
	"testing"
)

func TestLiftChoices(t *testing.T) {
	for _, tc := range []struct {
		choice                      string
		does                        string
		later, fights, tells, lifts bool
	}{
		{GripLift, GripLift, false, true, false, true},
		{GripPush, GripPush, false, true, false, false},
		{"again-" + GripPull, GripPull, true, true, false, false},
		{"again-" + GripWrest, GripWrest, true, true, false, false},
		{"again-" + GripStory, GripStory, true, false, true, false},
		{FloatSelf, FloatSelf, false, false, false, true},
		{FloatCreature, FloatCreature, false, true, false, true},
		{FloatStory, FloatStory, false, false, true, false},
		{FloatRise, FloatRise, true, false, false, true},
		{FloatShift, FloatShift, true, true, false, true},
		{"again-" + FloatStory, FloatStory, true, false, true, false},
	} {
		does, later, ok := LiftChoice(tc.choice)
		if !ok || does != tc.does || later != tc.later || LiftFights(tc.choice) != tc.fights || LiftTells(tc.choice) != tc.tells || LiftRaises(tc.choice) != tc.lifts || StoryUse(tc.choice) != tc.later {
			t.Errorf("%s: %s, later %t, fights %t, tells %t, raises %t", tc.choice, does, later, LiftFights(tc.choice), LiftTells(tc.choice), LiftRaises(tc.choice))
		}
	}
	for _, no := range []string{"", "again-" + FloatSelf, "again-" + FloatCreature, "again-" + FloatRise, "grip", StoryEnd} {
		if _, _, ok := LiftChoice(no); ok || LiftFights(no) || LiftTells(no) || LiftRaises(no) {
			t.Errorf("%q is no use of a lift spell", no)
		}
	}
	// Every way to cast one is a choice of the spell, and every later use has its action.
	for _, spell := range liftSpells {
		var ids []string
		for _, c := range append(spell.Choices(), spell.Uses(false)...) {
			if _, later, ok := LiftChoice(c.ID); !ok || later != c.Slotless || later && !strings.Contains(c.Label, "action)") && c.ID != FloatRise {
				t.Errorf("%s offers %+v", spell.ID, c)
			}
			if slices.Contains(ids, c.ID) {
				t.Errorf("%s offers %s twice", spell.ID, c.ID)
			}
			ids = append(ids, c.ID)
			if spell.CheckFor(c.ID, spell.Level) == "" || LiftTells(c.ID) != spell.StoryAsks(c.ID) {
				t.Errorf("%s %s asks %t with check %q", spell.ID, c.ID, spell.StoryAsks(c.ID), spell.CheckFor(c.ID, spell.Level))
			}
		}
	}
}

func TestTelekinesisReach(t *testing.T) {
	for _, tc := range []struct{ height, caster, headroom, want int }{
		{0, 0, 500, 30}, {0, 0, 15, 15}, {30, 0, 500, 60}, {45, 0, 500, 60}, {60, 0, 500, 60}, {45, 20, 500, 75}, {20, 0, 10, 20},
	} {
		if got := TelekinesisLift(tc.height, tc.caster, tc.headroom); got != tc.want {
			t.Errorf("from %d feet, with the caster at %d under %d, it hangs %d feet up, want %d", tc.height, tc.caster, tc.headroom, got, tc.want)
		}
	}
	for ground, want := range map[int]int{5: 30, 30: 30, 35: 25, 60: 0, 75: 0} {
		if got := TelekinesisPush(ground); got != want {
			t.Errorf("a creature %d feet away moves %d feet, want %d", ground, got, want)
		}
	}
	for size, big := range map[string]bool{"tiny": false, "large": false, "huge": false, "gargantuan": true} {
		if TelekinesisTooBig(size) != big {
			t.Errorf("%s is too big: %t", size, !big)
		}
	}
	if LiftSave(TelekinesisSpell) != "strength" || LiftSave(LevitateSpell) != "constitution" {
		t.Error("a lift spell has another saving throw")
	}
}

func TestTelekinesisHoldIsACondition(t *testing.T) {
	c, err := Conditions{}.WithInstance(TelekinesisHold("cast", "creature"))
	if err != nil || !c.Has(ConditionRestrained) || !c.Effects().SpeedZero {
		t.Fatalf("%+v, %v", c, err)
	}
}

// The storyteller rules with the printed range, so a Sorcerer pays for no longer one.
func TestDistantSpellIsRefusedForStorySpells(t *testing.T) {
	g, sheet := metamagicSorcerer(t, false, "distant-spell", "subtle-spell", "quickened-spell", "empowered-spell")
	for _, id := range []string{TelekinesisSpell, LevitateSpell} {
		cast := MetamagicCast{Spell: circle(t, id)}
		if _, err := PlanMetamagic(&g.build, sheet, []string{"distant-spell"}, cast); err == nil || !strings.HasSuffix(err.Error(), "Distant Spell is not played on "+cast.Spell.Label+" yet.") {
			t.Errorf("%s with Distant Spell: %v", id, err)
		}
		if _, err := PlanMetamagic(&g.build, sheet, []string{"subtle-spell"}, cast); err != nil {
			t.Errorf("%s with Subtle Spell: %v", id, err)
		}
	}
}
