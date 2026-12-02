package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestMirrorImagesCountDownAndEndTheSpell(t *testing.T) {
	e, p, _ := meleeEncounter(t, 30)
	e.AddSelfSpell(TurnEffect{ID: "a", Kind: TurnEffectMirrorImage, Spell: srd521.MirrorImageSpell, CasterID: p, TargetID: p, Amount: 3}, 10)
	if e.MirrorImages(p) != 3 {
		t.Fatalf("images: %d", e.MirrorImages(p))
	}
	e.SetMirrorImages(p, 2)
	if e.MirrorImages(p) != 2 || len(e.TurnEffects) != 1 {
		t.Fatalf("after one hit: %+v", e.TurnEffects)
	}
	// A second casting replaces the first rather than adding duplicates.
	e.AddSelfSpell(TurnEffect{ID: "b", Kind: TurnEffectMirrorImage, Spell: srd521.MirrorImageSpell, CasterID: p, TargetID: p, Amount: 3}, 10)
	if e.MirrorImages(p) != 3 || len(e.TurnEffects) != 1 {
		t.Fatalf("recast: %+v", e.TurnEffects)
	}
	e.SetMirrorImages(p, 0)
	if e.MirrorImages(p) != 0 || len(e.TurnEffects) != 0 {
		t.Fatalf("the last duplicate: %+v", e.TurnEffects)
	}
}

func TestMirrorImageEndsAfterAMinuteOfRounds(t *testing.T) {
	e, p, _ := meleeEncounter(t, 30)
	e.AddSelfSpell(TurnEffect{ID: "a", Kind: TurnEffectMirrorImage, CasterID: p, TargetID: p, Amount: 3}, srd521.EncounterRoundsPerMinute)
	for range 2 * srd521.EncounterRoundsPerMinute {
		e.Advance()
		e.ExpireTurnEffects()
	}
	if e.MirrorImages(p) != 0 {
		t.Fatalf("still shadowed after a minute: %+v", e.TurnEffects)
	}
}

func TestFireShieldIsReadOnlyWhileItLasts(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	e.AddSelfSpell(TurnEffect{ID: "fs", Kind: TurnEffectFireShield, Spell: srd521.FireShieldSpell, CasterID: p, TargetID: p, Choice: srd521.FireShieldChill}, 100)
	if cast, choice := e.FireShieldOf(p); cast != "fs" || choice != srd521.FireShieldChill {
		t.Fatalf("shield: %q %q", cast, choice)
	}
	if cast, _ := e.FireShieldOf(n); cast != "" {
		t.Fatalf("the foe has a shield: %q", cast)
	}
	if cast, _ := (*Encounter)(nil).FireShieldOf(p); cast != "" {
		t.Fatal("no encounter has a shield")
	}
	e.EndTurnEffect("fs", p)
	if cast, _ := e.FireShieldOf(p); cast != "" {
		t.Fatal("the shield outlived its record")
	}
}

func TestHasteDoublesSpeedAddsArmorAndAGatedExtraAction(t *testing.T) {
	e, p, _ := meleeEncounter(t, 30)
	e.AddSelfSpell(TurnEffect{ID: "h", Kind: TurnEffectHaste, Spell: srd521.HasteSpell, CasterID: p, TargetID: p, Concentration: true}, 10)
	e.Hasten(p)
	if !e.Hasted(p) || e.BaseSpeed() != 60 || e.ArmorBonus(p) != 2 || e.Budget.Movement != 60 || !e.Budget.HasteAction {
		t.Fatalf("hasted: speed %d bonus %d budget %+v", e.BaseSpeed(), e.ArmorBonus(p), e.Budget)
	}
	// Dash goes to the extra action first, so the action stays free.
	if err := e.Spend(p, EncounterDash); err != nil || e.Budget.HasteAction || !e.Budget.Action || e.Budget.Movement != 120 {
		t.Fatalf("dash: %v %+v", err, e.Budget)
	}
	// An attack then uses the action and keeps Extra Attack.
	player(e).AttacksPerAction = 2
	if err := e.Spend(p, srd521.MartialAttack); err != nil || e.Budget.Action || e.Budget.Attacks != 1 {
		t.Fatalf("attack: %v %+v", err, e.Budget)
	}
	// The next turn gives the extra action again, and an attack with it is one
	// attack, never two, when the action is spent.
	e.Advance()
	e.Advance()
	if !e.Budget.HasteAction {
		t.Fatalf("no extra action on the next turn: %+v", e.Budget)
	}
	e.Budget.Action = false
	if err := e.Spend(p, srd521.MartialAttack); err != nil || e.Budget.HasteAction || e.Budget.Attacks != 0 {
		t.Fatalf("hasted attack: %v %+v", err, e.Budget)
	}
	if err := e.Spend(p, srd521.MartialAttack); err == nil {
		t.Fatal("a second attack with the extra action")
	}
	// Magic is not an extra action, and ending the spell restores the Speed.
	e.Budget.HasteAction = true
	if err := e.Spend(p, srd521.SpellCast); err == nil {
		t.Fatal("a spell with the extra action")
	}
	e.EndTurnEffect("h", p)
	if e.Hasted(p) || e.BaseSpeed() != 30 || e.ArmorBonus(p) != 0 || e.Budget.HasteAction {
		t.Fatalf("after: speed %d bonus %d budget %+v", e.BaseSpeed(), e.ArmorBonus(p), e.Budget)
	}
}

func TestExpeditiousRetreatDashesNowWithoutAnAction(t *testing.T) {
	e, p, _ := meleeEncounter(t, 30)
	e.GrantDash()
	if e.Budget.Movement != 60 || !e.Budget.Action || !e.Budget.BonusAction {
		t.Fatalf("budget: %+v", e.Budget)
	}
	e.AddSelfSpell(TurnEffect{ID: "er", Kind: TurnEffectExpeditious, CasterID: p, TargetID: p, Concentration: true}, 100)
	if !e.Expeditious(p) {
		t.Fatal("not expeditious")
	}
	if got := e.EndConcentrationEffects(""); len(got) != 1 || e.Expeditious(p) {
		t.Fatalf("concentration did not end it: %+v", got)
	}
}

func TestBestowCurseNamesOneCurseAndOneAbility(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	if e.Cursed(n) != "" || e.CursedSave(n, "strength") {
		t.Fatal("cursed before the spell")
	}
	e.AddTurnEffect(TurnEffect{ID: "bc", Kind: TurnEffectBestowCurse, Spell: srd521.BestowCurseSpell, CasterID: p, TargetID: n, Choice: "strength", Concentration: true}, 10)
	if e.Cursed(n) != "strength" || !e.CursedSave(n, "strength") || e.CursedSave(n, "dexterity") || e.Cursed(p) != "" {
		t.Fatalf("curse: %q", e.Cursed(n))
	}
	// A curse that is not an ability gives no ability a Disadvantage.
	e.EndTurnEffect("bc", n)
	e.AddTurnEffect(TurnEffect{ID: "bc2", Kind: TurnEffectBestowCurse, CasterID: p, TargetID: n, Choice: srd521.BestowCurseAttack, Concentration: true}, 10)
	if e.CursedSave(n, "strength") || e.Cursed(n) != srd521.BestowCurseAttack {
		t.Fatalf("attack curse: %q", e.Cursed(n))
	}
	// It ends with the caster's Concentration.
	if got := e.EndConcentrationEffects(""); len(got) != 1 || e.Cursed(n) != "" {
		t.Fatalf("concentration: %+v", got)
	}
}

// Irresistible Dance's success (#1896): the creature's Speed is 0 until the end
// of its next turn, whichever side of the round the cast falls on, and then comes
// back. A second cast does not extend it, and a creature outside the encounter
// is not danced.
func TestIrresistibleDanceHoldsOneTurn(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	if e.Dancing(n) || e.actor(n).Dancing || actorSpeed(*e.actor(n)) != 30 {
		t.Fatal("dancing before the spell")
	}
	// The player casts on its own turn: the foe's next turn is this round's.
	e.AddDance(n, p, "dance")
	if !e.Dancing(n) || actorSpeed(*e.actor(n)) != 0 || len(e.TurnEffects) != 1 {
		t.Fatalf("dance: %+v speed %d", e.TurnEffects, actorSpeed(*e.actor(n)))
	}
	// A second cast on the same creature changes nothing; a stranger is no one.
	e.AddDance(n, p, "again")
	e.AddDance(uuid.New(), p, "nobody")
	if len(e.TurnEffects) != 1 || e.TurnEffects[0].ID != "dance" {
		t.Fatalf("recast: %+v", e.TurnEffects)
	}
	// The foe's turn starts with no movement, and the effect is still there.
	e.Advance()
	e.ExpireTurnEffects()
	if e.Active().ID != n || e.Budget.Movement != 0 || !e.Dancing(n) {
		t.Fatalf("foe turn: active %v movement %d dancing %v", e.Active().ID == n, e.Budget.Movement, e.Dancing(n))
	}
	// It ends as that turn ends: the player's next turn has it gone.
	e.Advance()
	e.ExpireTurnEffects()
	if e.Dancing(n) || e.actor(n).Dancing || len(e.TurnEffects) != 0 || e.Active().ID != p {
		t.Fatalf("after: %+v dancing %v", e.TurnEffects, e.actor(n).Dancing)
	}
	// Ending the effect early, as a fall does, clears the flag too.
	e.AddDance(n, p, "second")
	e.EndTurnEffect("second", n)
	if e.actor(n).Dancing || e.Dancing(n) {
		t.Fatal("the dance outlived its record")
	}
}
