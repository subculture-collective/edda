package game

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const againStory = "again-" + srd521.FloatStory

func TestWhatLevitateHoldsDecidesItsLaterUses(t *testing.T) {
	for name, c := range map[string]struct {
		lift  *LiftRecord
		uses  string
		fight string
		note  string
		line  string
	}{
		"the caster": {&LiftRecord{On: uuid.New(), Self: true, Up: 20}, srd521.FloatRise, srd521.FloatRise, "you are 20 feet up", " The character is 20 feet up."},
		"a creature": {&LiftRecord{On: uuid.New(), Name: "Bram", Up: 5}, srd521.FloatShift + "," + againStory, srd521.FloatShift, "Bram is 5 feet up", " Bram is 5 feet up."},
		"an object":  {&LiftRecord{}, againStory, againStory, "on the ground", " It is on the ground."},
	} {
		m := StoryMagic{Spell: srd521.LevitateSpell, Lift: c.lift}
		var uses, fight []string
		for _, choice := range []string{srd521.FloatRise, srd521.FloatShift, againStory} {
			if m.lifts(choice) {
				uses = append(uses, choice)
				if m.liftPlays(choice, true) {
					fight = append(fight, choice)
				}
			}
		}
		if got := strings.Join(uses, ","); got != c.uses {
			t.Errorf("%s: uses %s", name, got)
		}
		if got := strings.Join(fight, ","); got != c.fight {
			t.Errorf("%s: in a fight %s", name, got)
		}
		if got := strings.Join(m.liftNotes(), ""); got != c.note || m.liftLine() != c.line {
			t.Errorf("%s: %q and %q", name, got, m.liftLine())
		}
	}
	grip := StoryMagic{Spell: srd521.TelekinesisSpell}
	if !grip.liftPlays("again-"+srd521.GripLift, true) || grip.liftPlays("again-"+srd521.GripLift, false) || !grip.liftPlays("again-"+srd521.GripStory, false) || grip.liftNotes() != nil || grip.liftLine() != "" {
		t.Error("Telekinesis offers a use at the wrong time")
	}
}

func TestTheSpaceAboveAFightIsRuledForThatFight(t *testing.T) {
	location, enc := uuid.New(), &combat.Encounter{ID: uuid.New()}
	ruling := func(changes ...string) []byte {
		out := `{"srd521_headroom":{"profile":"headroom-v1","location_id":"` + location.String() + `","encounter_id":"` + enc.ID.String() + `","feet":30}}`
		return []byte(strings.NewReplacer(changes...).Replace(out))
	}
	if feet, ok := readHeadroom(ruling(), &location, enc); !ok || feet != 30 {
		t.Fatalf("%d, %v", feet, ok)
	}
	elsewhere := uuid.New()
	for name, got := range map[string]func() (int, bool){
		"another place":  func() (int, bool) { return readHeadroom(ruling(), &elsewhere, enc) },
		"another fight":  func() (int, bool) { return readHeadroom(ruling(), &location, &combat.Encounter{ID: uuid.New()}) },
		"no fight":       func() (int, bool) { return readHeadroom(ruling(), &location, nil) },
		"no answer":      func() (int, bool) { return readHeadroom([]byte(`{}`), &location, enc) },
		"another shape":  func() (int, bool) { return readHeadroom(ruling("headroom-v1", "v0"), &location, enc) },
		"below the feet": func() (int, bool) { return readHeadroom(ruling(`"feet":30`, `"feet":-5`), &location, enc) },
	} {
		if _, ok := got(); ok {
			t.Errorf("%s: the answer counts", name)
		}
	}
}

func TestTheHeightsThatLevitateOffers(t *testing.T) {
	on := uuid.New()
	for name, c := range map[string]struct {
		from, most, room int
		want             string
	}{
		"from the ground":   {0, 20, 500, "5 feet up,10 feet up,15 feet up,20 feet up"},
		"under a ceiling":   {0, 20, 12, "5 feet up,10 feet up"},
		"up or down":        {10, 10, 500, "On the ground,5 feet up,15 feet up,20 feet up"},
		"with no move left": {10, 0, 500, ""},
	} {
		lift, plan := &LiftPlan{Room: c.room}, &CohortPlan{}
		lift.offers(plan, on, c.from, c.most, func(int) bool { return true })
		var names []string
		for _, target := range plan.Targets {
			names = append(names, target.Name)
			if h, ok := lift.Height(target.ID); !ok || h.On != on {
				t.Errorf("%s: %s stands for %+v", name, target.Name, h)
			}
		}
		if got := strings.Join(names, ","); got != c.want {
			t.Errorf("%s: %s", name, got)
		}
		if slices.ContainsFunc(lift.Heights, func(h LiftHeight) bool { return h.Feet == c.from }) {
			t.Errorf("%s: offers where it is", name)
		}
	}
	if _, ok := (&LiftPlan{}).Height(uuid.New()); ok {
		t.Error("an unknown target stands for a height")
	}
}
