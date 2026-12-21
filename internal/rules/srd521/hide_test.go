package srd521

import "testing"

func TestHideScene(t *testing.T) {
	yes, no := true, false
	for name, tc := range map[string]struct {
		scene HideScene
		want  bool
	}{
		"Heavily Obscured and out of sight": {HideScene{Obscurement: ObscurementHeavy, Cover: "none", LineOfSight: &yes}, true},
		"Three-Quarters Cover, no sight":    {HideScene{Cover: "three-quarters", LineOfSight: &no}, true},
		"Total Cover":                       {HideScene{Cover: "total", LineOfSight: &yes}, true},
		"Three-Quarters Cover, blind enemy": {HideScene{Cover: "three-quarters", LineOfSight: &yes, EnemyBlinded: true}, true},
		"Half Cover alone":                  {HideScene{Cover: "half", LineOfSight: &no}, false},
		"Lightly Obscured, no cover":        {HideScene{Obscurement: ObscurementLight, Cover: "none", LineOfSight: &no}, false},
		"Three-Quarters Cover, seen":        {HideScene{Cover: "three-quarters", LineOfSight: &yes}, false},
		"unknown line of sight":             {HideScene{Cover: "total"}, false},
		"unknown cover":                     {HideScene{LineOfSight: &no}, false},
		"invented cover":                    {HideScene{Cover: "full", LineOfSight: &no}, false},
	} {
		if reason := HideReason(tc.scene); (reason == "") != tc.want {
			t.Errorf("%s: %q", name, reason)
		}
	}
}

// 14 fails and 15 succeeds; the instance is one source-bound Invisible.
func TestHideCheckAndInstance(t *testing.T) {
	if HideSucceeds(14) || !HideSucceeds(15) || !HideSucceeds(30) {
		t.Fatal("the DC is 15")
	}
	i := HideInstance()
	if err := i.Validate(); err != nil || i.Condition != ConditionInvisible || i.Source != HideSource {
		t.Fatalf("%+v %v", i, err)
	}
	// Two Hides cannot both hold the condition.
	once, err := Conditions{}.WithInstance(i)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := once.WithInstance(i); err == nil {
		t.Fatal("hid twice")
	}
	if len(HideEndReasons) != 4 {
		t.Fatalf("the source lists four ends: %v", HideEndReasons)
	}
}

func TestSpellNeedsVerbal(t *testing.T) {
	sheet := &CharacterSheet{Spellcasting: &Spellcasting{Spells: []Spell{
		{ID: "cure-wounds", Components: []string{"verbal", "somatic"}},
		{ID: "silent", Components: []string{"somatic"}},
		{ID: "undescribed"},
		{ID: IllusoryScriptSpell, Components: []string{"somatic", "material"}},
		{ID: ExpeditiousRetreatSpell, Components: []string{"verbal", "somatic"}},
	}}}
	for spell, want := range map[string]bool{"cure-wounds": true, "silent": false, "undescribed": true, "unknown": true,
		IllusoryScriptSpell: false, IllusoryScriptSpell + ":" + ScriptDismiss: false,
		IllusoryScriptSpell + ":dismiss": true, IllusoryScriptSpell + ":" + ScriptDismiss + ":other": true,
		ExpeditiousRetreatSpell: true} {
		if got := SpellNeedsVerbal(sheet, spell); got != want {
			t.Errorf("%s: %v", spell, got)
		}
	}
	if !SpellNeedsVerbal(nil, "x") || !SpellNeedsVerbal(&CharacterSheet{}, "x") {
		t.Error("no spellcasting should end it")
	}
}
