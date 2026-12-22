package srd521

import "testing"

func TestSuperiorHuntersPreyNeedsLevelElevenTheMarkAndAnUnusedTurn(t *testing.T) {
	const marked = "marked"
	mark := &Concentration{Spell: HuntersMarkSpell, ExpiresAt: 100, RecipientIDs: []string{marked}}
	for _, row := range []struct {
		name     string
		level    int
		subclass string
		mark     *Concentration
		target   string
		now      int
		used     bool
		want     string
	}{
		{"level 11 Hunter", 11, Hunter, mark, marked, 1, false, ""},
		{"level 10", 10, Hunter, mark, marked, 1, false, "Superior Hunter's Prey needs a level 11 Hunter."},
		{"no subclass", 11, "", mark, marked, 1, false, "Superior Hunter's Prey needs a level 11 Hunter."},
		{"used", 11, Hunter, mark, marked, 1, true, "Superior Hunter's Prey was already used this turn."},
		{"no mark", 11, Hunter, nil, marked, 1, false, "Superior Hunter's Prey needs damage to the creature your Hunter's Mark is on."},
		{"another creature", 11, Hunter, mark, "other", 1, false, "Superior Hunter's Prey needs damage to the creature your Hunter's Mark is on."},
		{"expired", 11, Hunter, mark, marked, 100, false, "Superior Hunter's Prey needs damage to the creature your Hunter's Mark is on."},
	} {
		sheet := hunterBuild(t, row.level, row.subclass, "").sheet()
		sheet.Concentration = row.mark
		if got := SuperiorHuntersPreyReason(sheet, row.target, row.now, row.used); got != row.want {
			t.Errorf("%s: %q", row.name, got)
		}
	}
	if _, options, ok := ParseWeaponEntry("sword+superior-abc"); !ok || options.SuperiorPrey != "abc" {
		t.Errorf("parsed %+v %t", options, ok)
	}
}
