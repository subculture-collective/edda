package combat

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// helped counts the openings of the Help action that attacker has against target.
func helped(e *Encounter, target, attacker uuid.UUID) int {
	n := 0
	for _, label := range e.AdvantageAgainst(target, attacker).Labels {
		if strings.HasPrefix(label, "Help from ") {
			n++
		}
	}
	return n
}

func TestHelpGivesAnAllyAdvantage(t *testing.T) {
	e, ally, foes := closingFight(t, 5, 10)
	me := e.player().ID
	e.to(me)
	if e.HelpReason(foes[1]) == "" || e.HelpReason(ally) == "" || e.Help(foes[1]) == nil {
		t.Fatal("a creature 10 feet away, or an ally, was distracted")
	}
	if err := e.Spend(me, EncounterHelp); err != nil || e.Budget.Action {
		t.Fatalf("the action: %v, %+v", err, e.Budget)
	}
	if err := e.Help(foes[0]); err != nil {
		t.Fatal(err)
	}
	// The helper's own attack, a foe's and a trap's get nothing; the ally's one attack does.
	for who, want := range map[uuid.UUID]int{me: 0, ally: 1, foes[1]: 0, uuid.Nil: 0} {
		if got := helped(e, foes[0], who); got != want {
			t.Errorf("%s has %d openings, want %d", who, got, want)
		}
	}
	e.SpendAdvantageAgainst(foes[0], me)
	if helped(e, foes[0], ally) != 1 {
		t.Error("the helper's own attack used the opening up")
	}
	e.SpendAdvantageAgainst(foes[0], ally)
	if helped(e, foes[0], ally) != 0 {
		t.Error("the opening lasted for a second attack")
	}
	// Unused, it ends at the start of the helper's next turn.
	if err := e.Help(foes[0]); err != nil {
		t.Fatal(err)
	}
	e.Advance()
	e.to(ally)
	e.ExpireTurnEffects()
	if helped(e, foes[0], ally) != 1 {
		t.Error("the opening ended before the ally's turn")
	}
	e.to(me)
	e.ExpireTurnEffects()
	if helped(e, foes[0], ally) != 0 {
		t.Error("the opening outlasted the helper's next turn")
	}
	e.actor(ally).HP = 0
	if reason := e.HelpReason(foes[0]); !strings.Contains(reason, "Nobody fights at your side") {
		t.Errorf("alone: %q", reason)
	}
}

func TestAFamiliarHelpsAndAnOwlFliesBack(t *testing.T) {
	owlFight := func(form string, feet ...int) (*Encounter, uuid.UUID, []uuid.UUID) {
		e, ally, foes := closingFight(t, feet...)
		bond, m, err := srd521.NewFamiliar(form, e.player().ID.String(), "cast")
		if err != nil {
			t.Fatal(err)
		}
		a := e.actor(ally)
		a.Foe.Summon, a.Name, a.HP, a.MaxHP = &bond, m.Name, m.HP.Average, m.HP.Average
		a.Speed = max(m.Speeds["walk"], m.Speeds["fly"])
		e.Budget.Movement = a.Speed
		return e, ally, foes
	}
	e, owl, foes := owlFight("owl.fey", 30, 10)
	wantOrder(t, e, owl, srd521.FamiliarHelp, "")
	if got := e.Distractable(owl); !slices.Equal(got, foes) {
		t.Fatalf("foes it can help against: %v", got)
	}
	e.OrderBeside(owl, srd521.FamiliarHelp, foes[0])
	if e.Distracted(owl) != nil {
		t.Fatal("it helped from 25 feet away, or against the other foe beside it")
	}
	if went := e.CloseIn(false); went.Foe.ID != foes[0] || went.Feet != 20 || !went.Beside {
		t.Fatalf("the way to the foe it was told to help against: %+v", went)
	}
	if foe := e.Distracted(owl); foe == nil || foe.ID != foes[0] {
		t.Fatalf("it distracts %+v", foe)
	}
	back, err := e.FamiliarHelps(foes[0])
	if err != nil || back != 20 || e.DistanceTo(owl) != 5 || e.Budget.Action || helped(e, foes[0], e.player().ID) != 1 || helped(e, foes[0], owl) != 0 {
		t.Fatalf("back %d (%v), now at %d, %+v", back, err, e.DistanceTo(owl), e.Budget)
	}
	if e.EngagedFoe(owl) != nil && e.EngagedFoe(owl).ID == foes[0] {
		t.Error("it still counts as beside the foe")
	}
	// With that foe gone it helps against the next one it can get to.
	e.SetHP(foes[0], 0)
	if foe, feet := e.Quarry(owl); foe == nil || foe.ID != foes[1] || feet != 0 {
		t.Errorf("the next foe: %+v at %d", foe, feet)
	}
	// Any other order ends this one.
	e.Command([]uuid.UUID{owl}, "")
	if s := e.bond(owl); s.Command != "" || s.CommandFoe != "" {
		t.Errorf("still told to help: %+v", s)
	}

	// A Cat has no Flyby and stays.
	e, cat, foes := owlFight("cat.fey", 30)
	e.OrderBeside(cat, srd521.FamiliarHelp, uuid.Nil)
	if went := e.CloseIn(false); !went.Beside {
		t.Fatalf("the cat: %+v", went)
	}
	if back, err := e.FamiliarHelps(foes[0]); err != nil || back != 0 || e.DistanceTo(cat) != 25 {
		t.Errorf("the cat went back %d feet: %v", back, err)
	}
}

// A familiar told to stay goes beside its foe and remains there, from where it can deliver
// the player's touch spells.
func TestAFamiliarStaysToDeliverTouches(t *testing.T) {
	e, owl, foes := familiarFight(t, "owl.fey", 30, 10)
	me := e.player().ID
	wantOrder(t, e, owl, srd521.FamiliarStay, "")
	e.OrderBeside(owl, srd521.FamiliarStay, foes[0])
	if e.Distracted(owl) != nil || e.TouchedBy(foes[0]) != nil {
		t.Fatal("it is beside a foe 25 feet away")
	}
	if went := e.CloseIn(false); went.Foe.ID != foes[0] || !went.Beside {
		t.Fatalf("the way to the foe: %+v", went)
	}
	by := e.TouchedBy(foes[0])
	if by == nil || by.ID != owl || e.Distracted(owl) == nil || e.TouchedBy(foes[1]) != nil || e.TouchedBy(owl) != nil || e.TouchedBy(me) != nil {
		t.Fatalf("it delivers a touch: %+v", by)
	}
	for name, breaks := range map[string]func(a *EncounterActor){
		"no Reaction":   func(a *EncounterActor) { a.ReactionSpent = true },
		"0 Hit Points":  func(a *EncounterActor) { a.HP = 0 },
		"another's":     func(a *EncounterActor) { a.Foe.Summon.CasterID = uuid.NewString() },
		"over 100 feet": func(a *EncounterActor) { a.Foe.Space = foeSpace(105) },
		"a plain ally":  func(a *EncounterActor) { a.Foe.Summon = nil },
	} {
		e, owl, foes := familiarFight(t, "owl.fey", 30, 60)
		e.OrderBeside(owl, srd521.FamiliarStay, foes[0])
		e.CloseIn(false)
		if e.TouchedBy(foes[0]) == nil {
			t.Fatalf("%s: it didn't get there", name)
		}
		breaks(e.actor(owl))
		if by := e.TouchedBy(foes[0]); by != nil {
			t.Errorf("%s: %s delivers a touch", name, by.Name)
		}
	}
	// The player's own hand is near enough.
	*e.SpaceOf(foes[0]) = *foeSpace(5)
	if e.TouchedBy(foes[0]) != nil {
		t.Error("it touches a foe beside the player")
	}
}

func TestACompanionComesToThePlayer(t *testing.T) {
	e, ally, _ := closingFight(t, 60)
	place := func(feet int) { e.actor(ally).Foe.Space = foeSpace(feet) }
	for feet, want := range map[int]bool{5: true, 35: true, 40: false} {
		place(feet)
		if e.Tends(ally) != want {
			t.Errorf("at %d feet: %v", feet, !want)
		}
	}
	place(35)
	if feet, there := e.ComeToPlayer(false); feet != 30 || !there || e.DistanceTo(ally) != 5 || e.Budget.Movement != 0 {
		t.Fatalf("came %d feet (%v), now at %d with %+v", feet, there, e.DistanceTo(ally), e.Budget)
	}
	// Half its Speed goes to standing up.
	e.Budget.Movement = 30
	place(25)
	e.actor(ally).Prone = true
	if feet, there := e.ComeToPlayer(false); feet != 15 || there {
		t.Errorf("a Prone companion came %d feet (%v)", feet, there)
	}
	// Farther than one move it takes the Dash action, and may still not get there.
	for feet, there := range map[int]bool{60: true, 90: false} {
		place(feet)
		e.Budget.Movement, e.Budget.Action = 30, true
		if e.Tends(ally) || !e.CanCome(ally) {
			t.Fatalf("from %d feet: %v %v", feet, e.Tends(ally), e.CanCome(ally))
		}
		if went, got := e.ComeToPlayer(true); went != min(60, feet-5) || got != there || e.Budget.Action {
			t.Errorf("dashed %d of %d feet (%v), %+v", went, feet, got, e.Budget)
		}
	}

	// Healing Word reaches 60 feet, once, with a voice.
	a := e.actor(ally)
	place(60)
	a.Foe.Foe = &srd521.FoeStatBlock{Slug: srd521.FoePriestAcolyte}
	me := e.player().ID
	if !e.CastsDivineAid(ally, me) || !e.CastsDivineAid(ally, ally) {
		t.Error("an Acolyte can't cast Healing Word at 60 feet")
	}
	place(65)
	if e.CastsDivineAid(ally, me) {
		t.Error("Healing Word reached 65 feet")
	}
	a.SpentUses = []string{srd521.FoeHealingWord}
	if e.CastsDivineAid(ally, ally) {
		t.Error("a second Divine Aid")
	}
}
