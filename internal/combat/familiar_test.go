package combat

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// familiarFight is a fight with a familiar 5 feet from its caster, on its turn, and one foe
// at each of these distances from the caster, the other way from nobody.
func familiarFight(t *testing.T, choice string, feet ...int) (*Encounter, uuid.UUID, []uuid.UUID) {
	t.Helper()
	e, ally, foes := closingFight(t, feet...)
	bond, m, err := srd521.NewFamiliar(srd521.ChainCastPrefix+choice, e.player().ID.String(), "cast")
	if err != nil {
		t.Fatal(err)
	}
	a := e.actor(ally)
	a.Foe.Summon, a.Foe.Foe = &bond, bond.Roster()
	a.Name, a.HP, a.MaxHP = m.Name, m.HP.Average, m.HP.Average
	if a.Speed, err = bond.FormPace(""); err != nil {
		t.Fatal(err)
	}
	e.Budget.Movement = a.Speed
	return e, ally, foes
}

func wantOrder(t *testing.T, e *Encounter, id uuid.UUID, order, want string) {
	t.Helper()
	if got := e.OrderReason(id, order); (got == "") != (want == "") || !strings.Contains(got, want) {
		t.Errorf("%s: %q, want %q", order, got, want)
	}
}

func TestOrdersOfAFamiliar(t *testing.T) {
	// A Pseudodragon flies 60 feet: to a foe at 70 feet, not to one at 75.
	e, dragon, _ := familiarFight(t, srd521.FoePseudodragon, 75)
	wantOrder(t, e, dragon, srd521.FoeSting, "can't get to a foe in one turn")
	wantOrder(t, e, dragon, srd521.FoeTacticScare, "has no such action")
	e, dragon, _ = familiarFight(t, srd521.FoePseudodragon, 70)
	wantOrder(t, e, dragon, srd521.FoeSting, "")
	wantOrder(t, e, uuid.New(), srd521.FoeSting, "not in this encounter")

	// Scare reaches 20 feet, after 40 feet of movement, once until a Long Rest.
	e, quasit, _ := familiarFight(t, srd521.FoeQuasit, 70)
	wantOrder(t, e, quasit, srd521.FoeTacticScare, "can't get within 20 feet")
	e, quasit, _ = familiarFight(t, srd521.FoeQuasit, 65)
	wantOrder(t, e, quasit, srd521.FoeTacticScare, "")
	e.actor(quasit).SpentUses = []string{srd521.FoeTacticScare}
	wantOrder(t, e, quasit, srd521.FoeTacticScare, "after a Long Rest")

	e, sprite, _ := familiarFight(t, srd521.FoeSprite, 10)
	wantOrder(t, e, sprite, srd521.FoeTacticHeartSight, "")
	wantOrder(t, e, sprite, srd521.FoeTacticInvisibility, "")
	e.actor(sprite).SpentUses = []string{srd521.FoeTacticHeartSight}
	wantOrder(t, e, sprite, srd521.FoeTacticHeartSight, "already used")
	e.actor(sprite).FoeInvisibility = &srd521.Concentration{ID: "i", Spell: srd521.InvisibilitySpell}
	wantOrder(t, e, sprite, srd521.FoeTacticInvisibility, "already invisible")
	e.actor(sprite).FoeInvisibility, e.actor(sprite).Quelled = nil, true
	wantOrder(t, e, sprite, srd521.FoeTacticInvisibility, "Antimagic Field")
}

func TestAFamiliarShiftsItsShape(t *testing.T) {
	e, imp, _ := familiarFight(t, srd521.FoeImp, 30)
	wantOrder(t, e, imp, "shape-shift-true", "already has that form")
	wantOrder(t, e, imp, "shape-shift-toad", "no such action")
	if e.actor(imp).Speed != 40 || !e.flies(e.actor(imp)) {
		t.Fatalf("Speed %d", e.actor(imp).Speed)
	}
	if err := e.ShapeShiftFamiliar(imp, "rat"); err != nil || e.actor(imp).Speed != 20 || e.Budget.Movement != 20 || e.actor(imp).Foe.Foe.Form != "rat" || e.flies(e.actor(imp)) {
		t.Fatalf("a rat: %+v %v", e.actor(imp), err)
	}
	wantOrder(t, e, imp, "shape-shift-rat", "already has that form")
	wantOrder(t, e, imp, "shape-shift-true", "")
	// One that is up in the air takes only a form that flies.
	if err := e.ShapeShiftFamiliar(imp, srd521.FoeTrueForm); err != nil || e.actor(imp).Foe.Foe.Form != "" || e.actor(imp).Speed != 40 {
		t.Fatalf("true form: %+v %v", e.actor(imp).Foe.Foe, err)
	}
	e.actor(imp).Height = 20
	wantOrder(t, e, imp, "shape-shift-spider", "that form can't fly")
	wantOrder(t, e, imp, "shape-shift-raven", "")
	if e.ShapeShiftFamiliar(imp, "wolf") == nil || e.ShapeShiftFamiliar(e.player().ID, "rat") == nil {
		t.Fatal("shifted to no form of its own")
	}
}

func TestAFamiliarSpendsItsAction(t *testing.T) {
	e, _, _ := familiarFight(t, srd521.FoePseudodragon, 10)
	if err := e.SpendFamiliarAction(); err != nil || e.Budget.Action || !e.Budget.Acted {
		t.Fatalf("budget %+v %v", e.Budget, err)
	}
	if e.SpendFamiliarAction() == nil {
		t.Fatal("two actions in one turn")
	}
	e.to(e.player().ID)
	if e.SpendFamiliarAction() == nil {
		t.Fatal("the player spent a familiar's action")
	}
}

// A Sprite shoots a foe that isn't beside it, to 160 feet, and only one that it sees.
func TestWhatAFamiliarCanShoot(t *testing.T) {
	e, sprite, foes := familiarFight(t, srd521.FoeSprite, 50, 10, 170)
	if shot, feet := e.ShotAt(sprite, foes[0]); shot != srd521.SpriteEnchantingBow || feet != 45 {
		t.Fatalf("at 45 feet: %q %d", shot, feet)
	}
	e.CloseIn(false)
	if shot, _ := e.ShotAt(sprite, foes[1]); shot != "" {
		t.Fatal("it shot at the foe beside it")
	}
	if shot, _ := e.ShotAt(sprite, foes[2]); shot != "" {
		t.Fatal("it shot 165 feet")
	}
	if got := e.FamiliarStrikes(sprite); !slices.Equal(got, foes[1:2]) {
		t.Fatalf("beside a foe it strikes %v", got)
	}
	e.SetHP(foes[1], 0)
	if got := e.FamiliarStrikes(sprite); !slices.Equal(got, foes[:1]) || e.Shot(sprite) == nil || e.Shot(sprite).ID != foes[0] {
		t.Fatalf("it shoots at %v", got)
	}
	// A Wind Wall between them stops the arrow.
	e.Walled = foes[:1]
	if got := e.FamiliarStrikes(sprite); len(got) != 0 {
		t.Fatalf("through a Wind Wall: %v", got)
	}
	e.Walled = append(e.Walled, sprite)
	if got := e.FamiliarStrikes(sprite); len(got) != 1 {
		t.Fatalf("both behind the wall: %v", got)
	}
	e.Walled = nil
	blind := condition(t, srd521.ConditionBlinded, "")
	e.actor(sprite).Conditions = blind
	if got := e.FamiliarStrikes(sprite); len(got) != 0 {
		t.Fatalf("Blinded: %v", got)
	}
	// A Pseudodragon has nothing to shoot with.
	e, dragon, _ := familiarFight(t, srd521.FoePseudodragon, 50)
	if e.Shot(dragon) != nil || len(e.FamiliarStrikes(dragon)) != 0 {
		t.Fatal("a Pseudodragon shot")
	}
}

// Within 20 feet is near enough for Scare, and the familiar goes no farther.
func TestAFamiliarComesWithinRange(t *testing.T) {
	e, quasit, foes := familiarFight(t, srd521.FoeQuasit, 45)
	if e.InSight(quasit, srd521.ScareRangeFeet) != nil {
		t.Fatal("in range already")
	}
	went := e.ComeWithin(srd521.ScareRangeFeet, false)
	if went.Foe == nil || went.Feet != 20 || !went.Beside || went.Dashed || e.Faced(quasit) != nil {
		t.Fatalf("went %+v", went)
	}
	if foe := e.InSight(quasit, srd521.ScareRangeFeet); foe == nil || foe.ID != foes[0] {
		t.Fatalf("in sight: %+v", foe)
	}
}

// A foe that an ally Charmed doesn't go for that one.
func TestACharmedFoeSparesWhoCharmedIt(t *testing.T) {
	e, sprite, foes := familiarFight(t, srd521.FoeSprite, 10)
	e.CloseIn(false)
	if e.EngagedAlly(foes[0]) == nil {
		t.Fatal("nobody beside the foe")
	}
	e.actor(foes[0]).Conditions = condition(t, srd521.ConditionCharmed, sprite.String())
	if ally := e.EngagedAlly(foes[0]); ally != nil {
		t.Fatalf("it attacks %s", ally.Name)
	}
}
