package srd521

import (
	"strings"
	"testing"
)

func TestParseSleight(t *testing.T) {
	for _, task := range SleightTasks() {
		for _, fast := range []bool{false, true} {
			got, fastHands, ok := ParseSleight(task.Entry(fast))
			if !ok || got != task || fastHands != fast {
				t.Errorf("%s: %+v %v %v", task.Entry(fast), got, fastHands, ok)
			}
		}
	}
	for _, entry := range []string{"", "knock", ":fast-hands", "pick-lock:quickly", "pick-lock:fast-hands:fast-hands"} {
		if _, _, ok := ParseSleight(entry); ok {
			t.Errorf("%q accepted", entry)
		}
	}
}

// #1126, #1138: Dexterity (Sleight of Hand) against DC 15: 14 fails and 15 succeeds.
func TestSleightCheck(t *testing.T) {
	trained, untrained := &CheckGear{Identity: EquipmentIdentityForSlug(ThievesToolsID), Name: ThievesToolsName, Proficient: true}, &CheckGear{Identity: EquipmentIdentityForSlug(ThievesToolsID), Name: ThievesToolsName}
	if gear, ok := CheckGearFor(trained.Identity, ThievesToolsName, nil); !ok {
		t.Fatalf("the tools are unknown: %+v", gear)
	} else {
		trained.Identity, untrained.Identity = gear.Identity, gear.Identity
	}
	sheet := thiefBuild(t, 3).sheet()
	roll := func(sheet *CharacterSheet, tools *CheckGear, faces ...int) CheckReceipt {
		t.Helper()
		dice := zeroFaces(faces)
		r, err := ResolveCheck(sheet, SleightCheck(tools), Difficulty{Value: SleightDC, OutcomeKnown: true}, &dice)
		if err != nil || len(dice) != 0 {
			t.Fatalf("%v, %d dice left", err, len(dice))
		}
		rc := r.PlayerReceipt()
		if rc.Skill != "sleight-of-hand" || rc.DC != nil {
			t.Errorf("receipt %+v", rc)
		}
		return rc
	}
	// Dexterity +3, and +2 for the tools.
	for _, tc := range []struct {
		tools   *CheckGear
		die     int
		total   int
		outcome string
	}{{nil, 11, 14, "failure"}, {nil, 12, 15, "success"}, {untrained, 11, 14, "failure"}, {trained, 9, 14, "failure"}, {trained, 10, 15, "success"}} {
		if rc := roll(sheet, tc.tools, tc.die); rc.Total != tc.total || rc.Outcome != tc.outcome {
			t.Errorf("%+v: %d %s", tc, rc.Total, rc.Outcome)
		}
	}
	// Proficiency with both the tools and the skill counts once and gives Advantage. Expertise
	// and Reliable Talent (level 7) count too.
	f := thiefBuild(t, 7)
	f.build.Skills = append(f.build.Skills, "sleight-of-hand")
	both := f.sheet()
	if rc := roll(both, trained, 3, 12); rc.Total != 12+6 || len(rc.Dice) != 2 {
		t.Errorf("both proficiencies: %+v", rc)
	}
	f.build.Expertise = []string{"sleight-of-hand", "stealth"}
	if rc := roll(f.sheet(), nil, 4); rc.ReliableTalent == nil || rc.Total != 10+9 || rc.Outcome != "success" {
		t.Errorf("Expertise and Reliable Talent: %+v", rc)
	}
}

func TestSleightResult(t *testing.T) {
	for id, want := range map[string][2]string{
		PickLock:   {"the lock opens (the thing).", "the lock stays shut (the thing)."},
		DisarmTrap: {"the trap is disarmed (the thing).", "the trap stays armed (the thing)."},
		PickPocket: {"you take this from Mara: the thing.", "you don't get this from Mara: the thing."},
	} {
		task, _, _ := ParseSleight(id)
		if got := task.Result("the thing.", "Mara", true); got != want[0] {
			t.Error(got)
		}
		if got := task.Result("the thing", "Mara", false); got != want[1] || strings.Contains(got, "..") {
			t.Error(got)
		}
	}
}
