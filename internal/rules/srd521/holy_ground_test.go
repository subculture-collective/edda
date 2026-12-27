package srd521

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestHolyGroundProblems(t *testing.T) {
	undead := []string{"undead"}
	for name, tc := range map[string]struct {
		id, choice string
		ground     HolyGround
		want       string
	}{
		"forbiddance":                       {ForbiddanceSpell, "radiant", HolyGround{Kinds: undead, Feet: 100}, ""},
		"forbiddance names nobody":          {ForbiddanceSpell, "radiant", HolyGround{Feet: 100}, "at least one type"},
		"forbiddance reaches too far":       {ForbiddanceSpell, "radiant", HolyGround{Kinds: undead, Feet: 105}, "from 5 to 100 feet"},
		"humanoids aren't among its types":  {ForbiddanceSpell, "radiant", HolyGround{Kinds: []string{"humanoid"}, Feet: 50}, "no type of creature"},
		"hallow can keep nobody out":        {HallowSpell, HallowSilence, HolyGround{Feet: 60}, ""},
		"hallow reaches too far":            {HallowSpell, HallowSilence, HolyGround{Kinds: undead, Feet: 65}, "from 5 to 60 feet"},
		"hallow in odd feet":                {HallowSpell, HallowSilence, HolyGround{Kinds: undead, Feet: 7}, "steps of 5 feet"},
		"fear works on types":               {HallowSpell, HallowFear, HolyGround{Kinds: undead, Feet: 60}, "that the extra effect works on"},
		"fear works on any type":            {HallowSpell, HallowFear, HolyGround{Feet: 60, Who: []string{"humanoid", "beast"}}, ""},
		"darkness works on everybody":       {HallowSpell, HallowDarkness, HolyGround{Feet: 60, Who: undead}, "doesn't need that"},
		"resistance needs a type of damage": {HallowSpell, HallowResistance, HolyGround{Feet: 60, Who: undead}, "Choose a damage type"},
		"resistance":                        {HallowSpell, HallowResistance, HolyGround{Feet: 60, Who: undead, Type: "fire"}, ""},
		"fear has no type of damage":        {HallowSpell, HallowFear, HolyGround{Feet: 60, Who: undead, Type: "fire"}, "doesn't need that"},
	} {
		t.Run(name, func(t *testing.T) {
			got := tc.ground.Problem(tc.id, tc.choice)
			if (tc.want == "") != (got == "") || !strings.Contains(got, tc.want) {
				t.Fatalf("problem=%q", got)
			}
		})
	}
}

func TestForbiddanceDamage(t *testing.T) {
	spell := wardSpell(t, ForbiddanceSpell)
	strike, ok := spell.Strike("necrotic", 6, HeldSpell{}, "")
	if d := ForbiddanceDamage("necrotic"); !ok || strike.Ability != "" || len(strike.Damage) != 1 || strike.Damage[0] != d || d != (DamageDice{"necrotic", 5, 10}) {
		t.Fatalf("strike=%+v", strike)
	}
	if got := spell.Sets("necrotic"); len(got) != 1 || got[0] != "" {
		t.Fatalf("sets=%q", got)
	}
	if got := wardSpell(t, HallowSpell).Sets(HallowFear); len(got) != 0 {
		t.Fatalf("the storyteller sets off a Hallow: %q", got)
	}
}

func TestForbiddanceLastsAfterThirtyDays(t *testing.T) {
	d := WardDays{Spell: ForbiddanceSpell}
	for day := range ForbiddanceDays {
		if d.Permanent() {
			t.Fatalf("it lasts after %d days", day)
		}
		d = d.Renewed(day * storyDay)
	}
	if !d.Permanent() || d.Days != ForbiddanceDays {
		t.Fatalf("days=%+v", d)
	}
	if other := (WardDays{Spell: GuardsWardsSpell, Days: ForbiddanceDays}); other.Permanent() {
		t.Fatal("the other wards need a year")
	}
}

func TestHallowSaysItsExtraEffect(t *testing.T) {
	for _, choice := range groundChoices(HallowSpell) {
		text := groundEffect(HallowSpell, choice.ID, 5)
		if strings.Contains(text, "%") || strings.Contains(text, "one more effect") {
			t.Errorf("%s: %s", choice.ID, text)
		}
	}
	if text := groundEffect(HallowSpell, HallowDarkness, 7); !strings.Contains(text, "below level 7") {
		t.Errorf("darkness at level 7: %s", text)
	}
	i := GroundInstance(uuid.NewString())
	if i.Condition != ConditionFrightened || !IsGroundInstance(i.ID) || IsWardInstance(i.ID) {
		t.Errorf("instance=%+v", i)
	}
	if _, _, err := ResolveInstanceApply(Conditions{}, i, nil); err != nil {
		t.Error(err)
	}
}
