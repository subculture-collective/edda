package combat

import (
	"encoding/json"
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// roster is the stat block of a roster creature.
func roster(t *testing.T, slug string) *srd521.FoeStatBlock {
	t.Helper()
	_, version, err := srd521.FoeRecord(slug)
	if err != nil {
		t.Fatal(err)
	}
	return &srd521.FoeStatBlock{Slug: slug, Version: version}
}

// sunken is a fight underwater: the player, and one creature with this stat block feet
// away. The player acts first.
func sunken(t *testing.T, slug string, feet int) (*Encounter, *EncounterActor, *EncounterActor) {
	t.Helper()
	dice := queueEncounterDice{9, 5}
	foe := roster(t, slug)
	m, err := foe.Record()
	if err != nil {
		t.Fatal(err)
	}
	e, err := NewEncounterWith(EncounterActor{ID: uuid.New(), Name: "Mira", HP: 12, Speed: 30}, []FoeStart{{
		Actor: EncounterActor{ID: uuid.New(), Name: "Foe", HP: 10, Speed: m.Pace()},
		Facts: FoeFacts{Space: &Space{DistanceFeet: &feet, LineOfSight: ptr(true), Cover: "none"}, Foe: foe},
	}}, 0, &dice)
	if err != nil || !e.Active().Player {
		t.Fatalf("start: %v", err)
	}
	e.Submerge(srd521.CalmWater)
	return e, e.player(), e.npc()
}

func TestSwimmingCostsMore(t *testing.T) {
	e, player, _ := sunken(t, srd521.FoeSkeleton, 30)
	if !e.Underwater() || e.Swims(player.ID) || e.MoveCost() != 10 || e.Budget.Movement != 30 {
		t.Fatalf("a step costs %d feet of %d", e.MoveCost(), e.Budget.Movement)
	}
	if err := e.Spend(player.ID, EncounterMove); err != nil || e.Budget.Movement != 20 {
		t.Fatalf("after a step %d feet are left: %v", e.Budget.Movement, err)
	}
	// A Swim Speed is the Speed underwater. What was spent stays spent.
	e.Swim(player.ID, 40)
	if !e.Swims(player.ID) || e.MoveCost() != 5 || e.Budget.Movement != 30 {
		t.Fatalf("with a Swim Speed a step costs %d feet of %d", e.MoveCost(), e.Budget.Movement)
	}
	e.Swim(player.ID, 0)
	// Freedom of Movement gives one equal to the Speed, and a Ring of Free Action none.
	player.FreeMovement = true
	if !e.Swims(player.ID) || e.MoveCost() != 5 {
		t.Error("Freedom of Movement swims")
	}
	player.RingFree = true
	if e.Swims(player.ID) || e.MoveCost() != 10 {
		t.Error("a Ring of Free Action doesn't")
	}

	// On land nothing of this holds, and an unknown water is none.
	land, p, _ := meleeEncounter(t, 30)
	land.Submerge("lava")
	land.Swim(p, 40)
	if land.Underwater() || land.MoveCost() != 5 || land.actor(p).Swims != 0 {
		t.Errorf("on land: %+v", land.actor(p))
	}
}

func TestCreaturesSwimWithTheirStatBlock(t *testing.T) {
	for slug, want := range map[string]struct{ speed, cost int }{
		srd521.FoeSkeleton: {30, 10},
		"crocodile":        {30, 5},
		"giant-octopus":    {60, 5},
		"blood-hawk":       {10, 10}, // nobody flies underwater
	} {
		e, _, foe := sunken(t, slug, 30)
		e.Advance()
		if e.Active().ID != foe.ID || actorSpeed(*foe) != want.speed || e.Budget.Movement != want.speed || e.MoveCost() != want.cost {
			t.Errorf("%s: Speed %d, %d feet to spend, %d a step", slug, actorSpeed(*foe), e.Budget.Movement, e.MoveCost())
		}
	}
	// Whoever joins later is in the water too.
	e, _, _ := sunken(t, srd521.FoeSkeleton, 30)
	hawk := EncounterActor{ID: uuid.New(), Name: "Hawk", HP: 7, Speed: 60, WalkBeforeFlight: 10}
	e.JoinAlly(hawk)
	if a := e.actor(hawk.ID); a.Speed != 10 || a.WalkBeforeFlight != 0 {
		t.Errorf("it flies: %+v", a)
	}
}

func TestAnAllySwimsToItsFoe(t *testing.T) {
	// The foe is 30 feet from the player, and the ally beside the player.
	e, ally, foes := closingFight(t, 30)
	if !e.CanReach(ally) {
		t.Fatal("on land it gets there")
	}
	e.Submerge(srd521.StrongCurrent)
	if e.CanReach(ally) {
		t.Error("underwater 30 feet of Speed are 15 feet")
	}
	e.actor(ally).Swims = 30
	if !e.CanReach(ally) {
		t.Errorf("with a Swim Speed it gets there: %d", e.DistanceTo(foes[0]))
	}
}

func TestWaterHindersThePlayersWeapons(t *testing.T) {
	e, player, foe := sunken(t, srd521.FoeSkeleton, 5)
	attack := func(id string, thrown bool) ([]string, []string) {
		t.Helper()
		w, ok := srd521.LookupWeapon(id)
		if !ok {
			t.Fatal(id)
		}
		w.Thrown = thrown
		facts, sources, err := e.PlayerWeaponAttack(w)
		if err != nil {
			t.Fatal(err)
		}
		return facts.Disadvantage, sources
	}
	reasons, sources := attack("longsword", false)
	if !slices.Contains(reasons, srd521.WaterMeleeDisadvantage) || !slices.Contains(sources, srd521.UnderwaterSource) {
		t.Errorf("a longsword: %v %v", reasons, sources)
	}
	if reasons, sources = attack("spear", false); len(reasons) != 0 || slices.Contains(sources, srd521.UnderwaterSource) {
		t.Errorf("a spear: %v %v", reasons, sources)
	}
	e.Place(foe.ID, 20)
	if reasons, _ = attack("spear", true); !slices.Contains(reasons, srd521.WaterRangedDisadvantage) {
		t.Errorf("a thrown spear: %v", reasons)
	}
	e.Place(foe.ID, 25)
	spear, _ := srd521.LookupWeapon("spear")
	spear.Thrown = true
	if err := e.Shoots(spear, foe.ID); err == nil || err.Error() != "Underwater the Spear always misses beyond its normal range of 20 feet." {
		t.Errorf("a spear thrown 25 feet: %v", err)
	}
	e.Place(foe.ID, 5)
	e.Swim(player.ID, 30)
	if reasons, _ = attack("longsword", false); len(reasons) != 0 {
		t.Errorf("a longsword of one that swims: %v", reasons)
	}
}

func TestWaterHindersCreatures(t *testing.T) {
	bow := srd521.MonsterAction{Name: "Shortbow", Attack: &srd521.MonsterAttack{Kind: "ranged", Range: 80, LongRange: 320, DamageType: "piercing"}}
	club := srd521.MonsterAction{Name: "Club", Attack: &srd521.MonsterAttack{Kind: "melee", Reach: 5, DamageType: "bludgeoning"}}
	e, _, foe := sunken(t, srd521.FoeSkeleton, 80)
	if e.WaterHinders(foe.ID, bow) != srd521.WaterRangedDisadvantage || e.WaterHinders(foe.ID, club) != srd521.WaterMeleeDisadvantage || e.drowned(bow) || e.drowned(club) {
		t.Error("a skeleton in the water")
	}
	e.Place(foe.ID, 85)
	if !e.drowned(bow) || e.drowned(club) {
		t.Error("an arrow goes too far")
	}
	foe.Swims = 30
	if e.WaterHinders(foe.ID, club) != "" {
		t.Error("one that swims strikes well")
	}
	e.Water = ""
	if e.WaterHinders(foe.ID, bow) != "" || e.drowned(bow) {
		t.Error("there is no water")
	}
}

func TestTheWaterIsSavedWithTheFight(t *testing.T) {
	e, player, _ := sunken(t, "crocodile", 30)
	e.Swim(player.ID, 25)
	saved, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	var read Encounter
	if err := json.Unmarshal(saved, &read); err != nil || read.Water != srd521.CalmWater || read.player().Swims != 25 || read.npc().Swims != 30 {
		t.Fatalf("%+v: %v", read.Actors, err)
	}
}
