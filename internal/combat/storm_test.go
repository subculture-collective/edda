package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// stormy puts these creatures under a Storm of Vengeance on this turn of the spell.
func stormy(e *Encounter, stage int, members ...uuid.UUID) {
	e.Zone = &SpellZone{CastID: "cast", Spell: srd521.StormOfVengeanceSpell, CasterID: e.player().ID, Slot: 9, Members: members, Stage: stage}
}

func TestNobodyShootsInAStormsWind(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	bow, _ := srd521.LookupWeapon("shortbow")
	mace, _ := srd521.LookupWeapon("mace")
	dagger, _ := srd521.LookupWeapon("dagger")
	thrown := dagger
	thrown.Thrown = true
	for name, tc := range map[string]struct {
		stage   int
		members []uuid.UUID
		blows   bool
	}{
		"before the wind":     {4, []uuid.UUID{p, n}, false},
		"both are in it":      {5, []uuid.UUID{p, n}, true},
		"the shooter is":      {10, []uuid.UUID{p}, true},
		"the target is":       {5, []uuid.UUID{n}, true},
		"neither of them is":  {5, []uuid.UUID{uuid.New()}, false},
		"nobody is under it ": {5, nil, false},
	} {
		stormy(e, tc.stage, tc.members...)
		if e.StormWind(p, n) != tc.blows {
			t.Errorf("%s: the wind blows: %t", name, !tc.blows)
		}
		for weapon, stopped := range map[string]bool{"bow": tc.blows, "thrown dagger": tc.blows, "dagger": false, "mace": false} {
			w := map[string]srd521.Weapon{"bow": bow, "thrown dagger": thrown, "dagger": dagger, "mace": mace}[weapon]
			if err := e.Shoots(w, n); (err != nil) != stopped {
				t.Errorf("%s: %s: %v", name, weapon, err)
			}
		}
	}
	stormy(e, 5, n)
	if _, _, err := e.PlayerWeaponAttack(bow); err != errStormWind {
		t.Errorf("a shot into the wind: %v", err)
	}
	if _, _, err := e.PlayerWeaponAttack(mace); err != nil {
		t.Errorf("a blow in the wind: %v", err)
	}
	e.Zone = &SpellZone{Spell: srd521.TsunamiSpell, Members: []uuid.UUID{p, n}, Stage: 5}
	if e.StormWind(p, n) {
		t.Error("a wave has no wind")
	}
}

func TestAFoeDrawsItsSwordInAStormsWind(t *testing.T) {
	shoot := func(stage int) (*Encounter, string) {
		t.Helper()
		e, p, foe := rosterStart(t, srd521.FoeSkeleton, 60)
		e.actor(foe).Speed = 30
		e.Budget.Movement = 30
		stormy(e, stage, p, foe)
		_, attack, err := e.FoeTurn()
		if err != nil {
			t.Fatal(err)
		}
		return e, attack
	}
	if e, attack := shoot(4); attack != srd521.SkeletonShortbow || *e.Space.DistanceFeet != 60 {
		t.Fatalf("before the wind it attacks with %q from %d feet", attack, *e.Space.DistanceFeet)
	}
	// The wind takes away its bow and half its steps.
	if e, attack := shoot(5); attack != "" || *e.Space.DistanceFeet != 45 {
		t.Fatalf("in the wind it attacks with %q from %d feet", attack, *e.Space.DistanceFeet)
	}
}

func TestABanditDrawsItsSwordInAStormsWind(t *testing.T) {
	_, version, err := srd521.BanditRecord()
	if err != nil {
		t.Fatal(err)
	}
	for stage, want := range map[int]struct {
		weapon string
		after  int
	}{4: {"light-crossbow", 20}, 5: {"scimitar", 5}} {
		player, bandit := uuid.New(), uuid.New()
		e := &Encounter{Status: "active", Turn: 1, Bandit: &srd521.BanditProfile{Version: version, ActionID: "light-crossbow"}, Actors: []EncounterActor{{ID: player, Player: true, HP: 12}, {ID: bandit, HP: 11, Speed: 30}}, Budget: TurnBudget{Action: true, Movement: 30}, Space: &Space{DistanceFeet: ptr(20), LineOfSight: ptr(true), Cover: "none"}}
		stormy(e, stage, player, bandit)
		_, profile, err := e.BanditTurn()
		if err != nil || profile == nil || profile.ActionID != want.weapon || *e.Space.DistanceFeet != want.after {
			t.Errorf("turn %d: %+v from %d feet: %v", stage, profile, *e.Space.DistanceFeet, err)
		}
	}
}

func TestTheWaveSweepsACreatureAlong(t *testing.T) {
	e, p, _ := meleeEncounter(t, 30)
	e.Sweep()
	if e.Budget.Movement != 0 || !e.Budget.SpeedZero {
		t.Fatalf("%+v", e.Budget)
	}
	if err := e.Spend(p, EncounterDash); err != nil || e.Budget.Movement != 0 {
		t.Fatalf("a Dash gives it %d feet: %v", e.Budget.Movement, err)
	}
}
