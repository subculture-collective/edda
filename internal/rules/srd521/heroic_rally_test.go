package srd521

import "testing"

func TestHeroicRallySourceAndHealing(t *testing.T) {
	turn := TurnIdentity{"encounter", 1, "actor", 1}
	for _, tc := range []struct{ hp, maximum, con, after int }{
		{74, 148, 2, 81}, {75, 148, 2, 0}, {0, 148, 2, 0}, {1, 148, 2, 8}, {47, 94, -1, 51}, {3, 7, 5, 7}, {4, 7, 5, 0}, {2, 7, -5, 0},
	} {
		b := creationBuild("fighter")
		b.CreationChoices.Subclass = "champion"
		s, err := projectCreation(b, creationVitals{18, 148, 305000})
		if err != nil {
			t.Fatal(err)
		}
		s.HP.Value, s.MaxHP.Value = tc.hp, tc.maximum
		a := s.Abilities["constitution"]
		a.Modifier.Value = tc.con
		s.Abilities["constitution"] = a
		r := ResolveHeroicRally(s, turn)
		if tc.after == 0 && r != nil || tc.after != 0 && (r == nil || r.HPAfter != tc.after || r.Turn != turn) {
			t.Fatalf("%+v: %+v", tc, r)
		}
		s.Scope = "paladin-18-creation-choices-isolated-fixture"
		if ResolveHeroicRally(s, turn) != nil {
			t.Fatal("foreign source healed")
		}
	}
}
