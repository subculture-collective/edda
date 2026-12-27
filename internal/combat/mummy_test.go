package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestMummyGlareRequiresLiveSightAndOneNormalAction(t *testing.T) {
	_, v, err := srd521.FoeRecord(srd521.FoeMummy)
	if err != nil {
		t.Fatal(err)
	}
	player, mummy := uuid.New(), uuid.New()
	e, err := NewEncounter(EncounterActor{ID: player, Name: "Target", HP: 10}, EncounterActor{ID: mummy, Name: "Mummy", HP: 58}, 0, &queueEncounterDice{3, 15})
	if err != nil {
		t.Fatal(err)
	}
	e.Foe = &srd521.FoeStatBlock{Slug: srd521.FoeMummy, Version: v, Size: "medium"}
	if e.Active().ID != mummy {
		e.Advance()
	}
	e.Space = foeSpace(60)
	e.Light = &SceneLight{Levels: map[uuid.UUID]string{player: LightDark}, Darkvision: map[uuid.UUID]int{mummy: 60}}
	if e.MummyGlareTarget() != player {
		t.Fatal("actual Darkvision at 60 feet should see the target")
	}
	e.Space = foeSpace(61)
	if e.MummyGlareTarget() != uuid.Nil {
		t.Fatal("61 feet")
	}
	e.Space = foeSpace(60)
	e.Space.Cover = "total"
	if e.MummyGlareTarget() != uuid.Nil {
		t.Fatal("total cover")
	}
	e.Space = foeSpace(60)
	e.player().SpellInvisible = "invisibility"
	if e.MummyGlareTarget() != uuid.Nil {
		t.Fatal("Invisible target offered")
	}
	e.player().SpellInvisible = ""
	if err := e.SpendMummyGlare(player); err != nil || e.Budget.Action || !e.Budget.Acted {
		t.Fatalf("first Action: %v %+v", err, e.Budget)
	}
	if err := e.SpendMummyGlare(player); err == nil {
		t.Fatal("same Action used twice")
	}
}

// #1708: the Mummy walks its 20 feet, uses its Fists only within 5 feet, and
// its Multiattack's Glare needs the same sight without a second Action.
func TestMummyApproachesAndUsesItsFists(t *testing.T) {
	_, v, err := srd521.FoeRecord(srd521.FoeMummy)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		from, to int
		attack   string
	}{{5, 5, srd521.MummyRottingFist}, {25, 5, srd521.MummyRottingFist}, {30, 10, ""}} {
		player, mummy := uuid.New(), uuid.New()
		e, err := NewEncounter(EncounterActor{ID: player, Name: "Target", HP: 10}, EncounterActor{ID: mummy, Name: "Mummy", HP: 58, Speed: 20}, 0, &queueEncounterDice{3, 15})
		if err != nil {
			t.Fatal(err)
		}
		e.Foe = &srd521.FoeStatBlock{Slug: srd521.FoeMummy, Version: v, Size: "medium"}
		if e.Active().ID != mummy {
			e.Advance()
		}
		e.Space = foeSpace(tc.from)
		_, attack, err := e.FoeTurn()
		if err != nil || attack != tc.attack || *e.Space.DistanceFeet != tc.to {
			t.Fatalf("from %d feet: %q at %d feet, %v", tc.from, attack, *e.Space.DistanceFeet, err)
		}
		if err := e.Spend(mummy, srd521.MartialAttack); err != nil {
			t.Fatal(err)
		}
		if e.MummyGlareTarget() != uuid.Nil || e.MummySees() != player {
			t.Fatal("the Glare of a Multiattack is part of the Action already spent")
		}
	}
	p := &srd521.FoeStatBlock{Slug: srd521.FoeMummy, Version: v, Size: "medium"}
	if MeleeAttack(p) != srd521.MummyRottingFist || MeleeAttackOn(p, "humanoid", srd521.Conditions{}) != srd521.MummyRottingFist {
		t.Fatal("a Mummy strikes with its Rotting Fist")
	}
}

// A Mummy's curse keeps whoever has it from regaining Hit Points until it ends.
func TestCurseRottingStopsHealing(t *testing.T) {
	e, player, foe := meleeEncounter(t, 30)
	e.Rot(foe, true)
	if !e.HealingBlocked(foe) || e.HealingBlocked(player) {
		t.Fatal("the curse blocks healing for its holder alone")
	}
	e.Rot(foe, false)
	if e.HealingBlocked(foe) || e.Rots(foe) {
		t.Fatal("the curse is over")
	}
	var none *Encounter
	none.Rot(foe, true)
	if none.Rots(foe) || e.Rots(uuid.New()) {
		t.Fatal("nobody is cursed without an encounter or outside it")
	}
}
