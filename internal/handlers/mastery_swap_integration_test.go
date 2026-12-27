//go:build integration

package handlers_test

import (
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// swaps previews a Long Rest that replaces a mastered weapon on the web and in
// the terminal, confirms it, and returns the rest's receipt.
func (f *featureTable) swaps(choice string) srd521.EffectReceipt {
	f.t.Helper()
	intent := game.ActionIntent{Kind: srd521.LongRest, EntryID: "+weapon-mastery=" + choice}
	p := f.previewIntent(intent)
	terminal, err := f.featureEngine().PreviewRest(f.t.Context(), f.campaign, "rest-long+weapon-mastery="+choice)
	f.must(err)
	if !p.Available || !terminal.Available || terminal.ExpectedRevision != p.ExpectedRevision {
		f.t.Fatalf("web %+v, terminal %+v", p, terminal)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	f.replays(request, result)
	return receiptAs[srd521.EffectReceipt](f.t, result)
}

// A Barbarian's masteries are its class choices: the one level 4 gave works in
// an attack, and a Long Rest replaces one of them.
func TestIntegrationBarbarianMasterySwap(t *testing.T) {
	f := barbarianAdvanceTable(t, 5, classLevelXP[5])
	f.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, f.actor)
	list := f.previewIntent(game.ActionIntent{Kind: srd521.BarbarianMasteryChoice, EntryID: "list"})
	if list.Available || len(list.Options) != 2 || list.Options[1] != "Current mastery: Greataxe, Handaxe, Spear." {
		t.Fatalf("list: %+v", list)
	}
	for choice, why := range map[string]string{
		"Maul>Dagger": "not mastered", "Spear>Handaxe": "mastered twice", "Spear>Longbow": "a ranged weapon", "Spear>Maul>Dagger": "two at once",
	} {
		if p := f.previewIntent(game.ActionIntent{Kind: srd521.LongRest, EntryID: "+weapon-mastery=" + choice}); p.Available {
			t.Errorf("%s: %s was allowed", choice, why)
		}
	}
	f.refused(game.ActionIntent{Kind: srd521.ShortRest, EntryID: "+weapon-mastery=Spear>Maul"}, "requires a completed Long Rest")
	f.refused(game.ActionIntent{Kind: srd521.LongRest, EntryID: "stopped-after-1+weapon-mastery=Spear>Maul"}, "requires a completed Long Rest")

	masteryOf := func(id, name string) string {
		t.Helper()
		weapon := f.equip(id, name)
		p := f.previewIntent(game.ActionIntent{Kind: srd521.MartialAttack, EntryID: weapon.String()})
		if i := slices.IndexFunc(p.Options, func(o string) bool { return len(o) > 14 && o[:14] == "Weapon Mastery" }); i >= 0 {
			return p.Options[i]
		}
		return ""
	}
	fight := func() {
		f.monkWolfFoe(5)
		f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
		f.act(combat.EncounterStart, "", f.target, 18, 1)
	}

	rest := f.swaps("Greataxe>Maul")
	want := []string{"Maul", "Handaxe", "Spear"}
	if !slices.Equal(rest.WeaponMastery, want) || rest.Recharge == nil || rest.Recharge.Event != srd521.LongRestCompleted {
		t.Fatalf("rest: %+v", rest)
	}
	if f.number(`SELECT ((stats#>'{srd521,features,barbarian_choices,masteries}')='["Maul","Handaxe","Spear"]'::jsonb AND stats#>>'{srd521,features,barbarian_choices,primal_skill}'='survival')::int FROM player_characters WHERE id=$1`, f.actor) != 1 {
		t.Fatal("the choices were not saved, or another one was lost")
	}
	if !slices.ContainsFunc(f.sheet().Capabilities, func(c srd521.Capability) bool {
		return c.ID == "weapon-mastery" && c.Label == "Weapon Mastery (Maul, Handaxe, Spear)"
	}) {
		t.Errorf("sheet: %+v", f.sheet().Capabilities)
	}

	fight()
	if masteryOf("spear", "Spear") == "" || masteryOf("maul", "Maul") == "" || masteryOf("greataxe", "Greataxe") != "" {
		t.Errorf("spear %q, maul %q, greataxe %q", masteryOf("spear", "Spear"), masteryOf("maul", "Maul"), masteryOf("greataxe", "Greataxe"))
	}
	spear := f.equip("spear", "Spear")
	hit := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, spear.String(), f.target, 15, 3))
	if hit.Mastery == nil || hit.Mastery.Property != srd521.MasterySap || !hit.Mastery.Applied {
		t.Fatalf("a mastery from level 4: %+v", hit.Mastery)
	}
}

func TestIntegrationRogueMasterySwap(t *testing.T) {
	f, dagger := newRogueTable(t, 3)
	// An older Rogue recorded no choice, and makes it once.
	first := f.act(srd521.RogueMasteryChoice, "Dagger>Shortbow", uuid.Nil)
	if first.Narrative != "Mastered weapon kinds: Dagger and Shortbow." {
		t.Fatalf("first choice: %q", first.Narrative)
	}
	f.refused(game.ActionIntent{Kind: srd521.RogueMasteryChoice, EntryID: "Rapier>Shortsword"}, "Choose 2 distinct proficient Rogue weapon kinds once")
	f.refused(game.ActionIntent{Kind: srd521.LongRest, EntryID: "+weapon-mastery=Shortbow>Longsword"}, "different eligible kind")
	rest := f.swaps("Dagger>Shortsword")
	if want := []string{"Shortsword", "Shortbow"}; !slices.Equal(rest.WeaponMastery, want) {
		t.Fatalf("rest: %+v", rest.WeaponMastery)
	}
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	if hit := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, dagger.String(), f.target, 15, 3)); hit.Mastery != nil {
		t.Errorf("a replaced mastery still works: %+v", hit.Mastery)
	}
}
