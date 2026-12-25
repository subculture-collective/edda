package combat

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestHeavilyObscuredZoneBlocksSightForAttacks(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	e.Zone = &SpellZone{Spell: srd521.FogCloudSpell, CasterID: p, Members: []uuid.UUID{n}}
	if e.Obscurement(n) != srd521.ObscurementHeavy || e.Obscurement(p) != "" || !e.Unseen(n) || e.Unseen(p) {
		t.Fatalf("obscurement: %q %q", e.Obscurement(n), e.Obscurement(p))
	}
	// The player attacks a foe it can't see; the foe attacks a player it can.
	attack, _, err := e.PlayerAttack()
	if err != nil || len(attack.Disadvantage) != 1 || attack.Disadvantage[0] != srd521.TargetObscured {
		t.Fatalf("player's attack: %+v %v", attack, err)
	}
	incoming, err := e.IncomingAttack()
	if err != nil || len(incoming.Advantage) != 1 || incoming.Advantage[0] != srd521.AttackerObscured {
		t.Fatalf("the foe's attack: %+v %v", incoming, err)
	}
	// The player in the fog too: nobody sees the player either.
	e.Zone.Members = []uuid.UUID{p, n}
	if attack, _, _ = e.PlayerAttack(); len(attack.Disadvantage) != 1 || len(attack.Advantage) != 1 {
		t.Fatalf("both inside: %+v", attack)
	}
	// Fog Cloud is no Difficult Terrain and no movement penalty.
	if e.MoveCost() != 5 {
		t.Fatalf("Fog Cloud cost %d", e.MoveCost())
	}
	// Once the zone ends the sight rule reads nothing.
	e.Zone = nil
	if e.Unseen(n) || e.Obscurement(n) != "" {
		t.Fatal("no zone, no obscurement")
	}
	if attack, _, _ = e.PlayerAttack(); len(attack.Disadvantage) != 0 {
		t.Fatalf("after the fog: %+v", attack)
	}
}

func TestLightObscurementIsNotHeavyAndNeverBlocksAttacks(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	e.Zone = &SpellZone{Spell: srd521.WebSpell, CasterID: p, Members: []uuid.UUID{n}, Anchor: srd521.WebAnchored}
	if e.Obscurement(n) != srd521.ObscurementLight || e.Unseen(n) {
		t.Fatalf("Web is Lightly Obscured: %q", e.Obscurement(n))
	}
	if attack, _, _ := e.PlayerAttack(); len(attack.Disadvantage)+len(attack.Advantage) != 0 {
		t.Fatalf("Light obscurement changed an attack: %+v", attack)
	}
	// Web is Difficult Terrain, but only for creatures it is ruled around.
	if e.MoveCost() != 5 {
		t.Fatalf("outside the web: %d", e.MoveCost())
	}
	e.Zone.Members = append(e.Zone.Members, p)
	if e.MoveCost() != 10 {
		t.Fatalf("in the web: %d", e.MoveCost())
	}
	// Freedom of Movement ignores it.
	player(e).FreeMovement = true
	if e.MoveCost() != 5 || e.Difficult(p) {
		t.Fatalf("under Freedom of Movement: %d", e.MoveCost())
	}
}

func TestUnanchoredWebCollapsesAtTheStartOfTheCastersNextTurn(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	e.Zone = &SpellZone{Spell: srd521.WebSpell, CasterID: p, Members: []uuid.UUID{n}, Anchor: srd521.WebUnanchored, Round: e.Round, Turn: e.Turn}
	if e.Collapsed() {
		t.Fatal("it collapsed the turn it was cast")
	}
	e.Advance()
	if e.Collapsed() {
		t.Fatal("the foe's turn is not the caster's")
	}
	e.Advance()
	if e.Active().ID != p || !e.Collapsed() {
		t.Fatal("it holds at the start of the caster's next turn")
	}
	// Anchored and surface webs and other zones don't collapse.
	for _, anchor := range []string{srd521.WebAnchored, srd521.WebSurface} {
		e.Zone.Anchor = anchor
		if e.Collapsed() {
			t.Errorf("a %s web collapsed", anchor)
		}
	}
	e.Zone = &SpellZone{Spell: srd521.FogCloudSpell, CasterID: p, Anchor: srd521.WebUnanchored}
	if e.Collapsed() {
		t.Error("Fog Cloud doesn't collapse")
	}
}

// holds puts a creature under Hold Person.
func holds(t *testing.T, e *Encounter, caster, target uuid.UUID, cast string) {
	t.Helper()
	instance, _ := srd521.AfflictionInstance(srd521.HoldPersonSpell, "", cast, "")
	addInstance(t, npcActor(e), instance)
	e.StartAffliction(Affliction{CastID: cast, Spell: srd521.HoldPersonSpell, CasterID: caster, TargetID: target, InstanceID: instance.ID, Source: instance.Source, Ability: "wisdom", DC: 15, Concentration: true}, 10)
}

func TestHoldPersonEndsOnlyItsOwnParalysis(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	other := srd521.ConditionInstance{ID: "ghoul-claws", Condition: srd521.ConditionParalyzed, Source: "srd-5.2.1:content/monsters/ghoul"}
	addInstance(t, npcActor(e), other)
	holds(t, e, p, n, "cast-1")
	if len(e.Afflictions) != 1 || !npcActor(e).IsIncapacitated() {
		t.Fatalf("hold: %+v", e.Afflictions)
	}
	if e.EndAffliction(n, "cast-1") == nil || len(e.Afflictions) != 0 {
		t.Fatal("the save ended the spell on its target")
	}
	// The spell's own contribution is gone; the other Paralyzed stays.
	if !npcActor(e).Has(srd521.ConditionParalyzed) || len(npcActor(e).Instances) != 1 || npcActor(e).Instances[0].ID != "ghoul-claws" {
		t.Fatalf("instances: %+v", npcActor(e).Instances)
	}
	if e.EndAffliction(n, "cast-1") != nil {
		t.Fatal("a second end is not a hold")
	}
	// Concentration ending ends every target's.
	holds(t, e, p, n, "cast-1")
	if ended := e.EndConcentrationAfflictions(""); len(ended) != 1 || ended[0].TargetID != n || len(e.Afflictions) != 0 || len(npcActor(e).Instances) != 1 {
		t.Fatalf("ended %v: %+v", ended, npcActor(e).Instances)
	}
}

func TestTimedConditionsEndOnTheirOwnTurn(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	// Ray of Sickness: until the end of the caster's NEXT turn.
	ray := srd521.ConditionInstance{ID: "ray:1", Condition: srd521.ConditionPoisoned, Source: srd521.RayOfSicknessSource}
	addInstance(t, npcActor(e), ray)
	e.AddTimed(TimedCondition{HolderID: n, InstanceID: ray.ID, Source: ray.Source, EndsOn: p, SkipApplied: true})
	// The caster's own turn it was cast on doesn't end it.
	if ended := e.EndTimed(); len(ended) != 0 || !npcActor(e).Has(srd521.ConditionPoisoned) {
		t.Fatalf("ended on the cast turn: %v", ended)
	}
	e.Advance()
	if ended := e.EndTimed(); len(ended) != 0 {
		t.Fatal("the foe's turn is not the caster's")
	}
	e.Advance()
	if ended := e.EndTimed(); len(ended) != 1 || npcActor(e).Has(srd521.ConditionPoisoned) || len(e.Timed) != 0 {
		t.Fatalf("at the end of the caster's next turn: %v", ended)
	}
	// Stinking Cloud: until the end of the creature's current turn, and no other
	// source of the same condition goes with it.
	e.Advance()
	stink := srd521.ConditionInstance{ID: "stink:1", Condition: srd521.ConditionPoisoned, Source: srd521.StinkingCloudSource}
	addInstance(t, npcActor(e), stink)
	addInstance(t, npcActor(e), srd521.ConditionInstance{ID: "venom", Condition: srd521.ConditionPoisoned, Source: "srd-5.2.1:content/monsters/spider"})
	e.AddTimed(TimedCondition{HolderID: n, InstanceID: stink.ID, Source: stink.Source, EndsOn: n})
	if !npcActor(e).CantTakeActions() {
		t.Fatal("poisoned by the cloud")
	}
	if ended := e.EndTimed(); len(ended) != 1 || npcActor(e).CantTakeActions() || !npcActor(e).Has(srd521.ConditionPoisoned) {
		t.Fatalf("Stinking Cloud's poison ends at the end of this turn: %v", ended)
	}
	// A poisoned creature can't take an action or a Bonus Action, but can move.
	addInstance(t, npcActor(e), stink)
	if reason := npcActor(e).UnavailableReason(false); !strings.Contains(reason, "Stinking Cloud") || npcActor(e).UnavailableReason(true) != "" {
		t.Fatalf("reasons: %q", reason)
	}
	// Source removal clears a spell's instances and records everywhere.
	e.AddTimed(TimedCondition{HolderID: n, InstanceID: stink.ID, Source: stink.Source, EndsOn: n})
	if holders := e.EndSource(srd521.StinkingCloudSource); len(holders) != 1 || len(e.Timed) != 0 || npcActor(e).CantTakeActions() {
		t.Fatalf("EndSource: %v", holders)
	}
}

func TestStinkingCloudPoisonBlocksPlayerSpend(t *testing.T) {
	e, p, _ := meleeEncounter(t, 30)
	addInstance(t, player(e), srd521.ConditionInstance{ID: "stink", Condition: srd521.ConditionPoisoned, Source: srd521.StinkingCloudSource})
	if err := e.Spend(p, srd521.SpellCast); err == nil || !strings.Contains(err.Error(), "Stinking Cloud") {
		t.Fatalf("an action was spent: %v", err)
	}
	if err := e.Spend(p, srd521.ConsumableUse); err == nil {
		t.Fatal("a Bonus Action was spent")
	}
	if err := e.Spend(p, EncounterMove); err != nil {
		t.Fatalf("movement is open: %v", err)
	}
	if err := e.Spend(p, EncounterEndTurn); err != nil {
		t.Fatalf("a turn can end: %v", err)
	}
}

func TestFreedomOfMovementEscapesOnlyNonmagicalRestraints(t *testing.T) {
	e, p, _ := meleeEncounter(t, 30)
	a := player(e)
	// Without the spell there's nothing free to escape.
	addInstance(t, a, srd521.ConditionInstance{ID: "manacles", Condition: srd521.ConditionRestrained, Source: "srd-5.2.1:content/equipment/manacles"})
	if e.FreeEscapable() != nil {
		t.Fatal("no Freedom of Movement, no free escape")
	}
	a.FreeMovement = true
	if _, err := e.SpendFreeEscape(p); err == nil {
		// Restrained gives Speed 0 and the turn started with no movement: the
		// 5 feet come from the Speed the release gives back.
		if e.Budget.Movement != 25 || a.Has(srd521.ConditionRestrained) {
			t.Fatalf("budget %+v conditions %+v", e.Budget, a.Conditions)
		}
	} else {
		t.Fatalf("escape: %v", err)
	}
	// A web is magical: no free escape, however much movement remains.
	addInstance(t, a, srd521.ConditionInstance{ID: "web:1", Condition: srd521.ConditionRestrained, Source: srd521.WebSource})
	if e.FreeEscapable() != nil {
		t.Fatal("a web is a magical restraint")
	}
	if _, err := e.SpendFreeEscape(p); err == nil {
		t.Fatal("escaped a web for free")
	}
	// Webs are escaped by check: Escapable names them.
	if held := e.Escapable(); held == nil || held.Source != srd521.WebSource {
		t.Fatalf("Escapable: %+v", held)
	}
}

func TestFreeEscapeCostsFiveFeetOfMovement(t *testing.T) {
	e, p, _ := meleeEncounter(t, 30)
	a := player(e)
	a.FreeMovement = true
	grapple := srd521.ConditionInstance{ID: "g", Condition: srd521.ConditionGrappled, Source: "srd-5.2.1:content/rules-glossary/unarmed-strike", Creator: uuid.NewString(), Hand: srd521.GrappleHandMain, ReachFeet: 5, EscapeDC: 12}
	addInstance(t, a, grapple)
	// Speed 0 from the grapple, and movement already spent: no escape.
	e.Budget.Movement, e.Budget.Moved = 0, 5
	if _, err := e.SpendFreeEscape(p); err == nil || !strings.Contains(err.Error(), "5 feet of movement") {
		t.Fatalf("no movement left: %v", err)
	}
	if !a.Has(srd521.ConditionGrappled) {
		t.Fatal("a refused escape changed nothing")
	}
	// With 5 feet or more remaining it just spends them.
	e.Budget.Movement, e.Budget.Moved = 10, 0
	freed, err := e.SpendFreeEscape(p)
	if err != nil || freed.ID != "g" || e.Budget.Movement != 5 || a.Has(srd521.ConditionGrappled) || !e.Budget.Action {
		t.Fatalf("escape: %+v %v budget=%+v", freed, err, e.Budget)
	}
	// Slow doesn't reduce the Speed of a creature under Freedom of Movement.
	e.Slow(p, uuid.New(), 10)
	if a.SlowedFeet != 0 {
		t.Fatal("a spell reduced the Speed")
	}
	// Another creature's turn isn't a free escape either.
	if _, err := e.SpendFreeEscape(uuid.New()); err == nil {
		t.Fatal("the wrong actor escaped")
	}
}

func TestCompletedEncounterKeepsNoTrackedSpellCondition(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	addInstance(t, player(e), srd521.ConditionInstance{ID: "web:1", Condition: srd521.ConditionRestrained, Source: srd521.WebSource})
	addInstance(t, player(e), srd521.ConditionInstance{ID: "stink", Condition: srd521.ConditionPoisoned, Source: srd521.StinkingCloudSource})
	keep := srd521.ConditionInstance{ID: "venom", Condition: srd521.ConditionPoisoned, Source: "srd-5.2.1:content/monsters/spider"}
	addInstance(t, player(e), keep)
	holds(t, e, p, n, "c")
	e.AddTimed(TimedCondition{HolderID: p, InstanceID: "stink", Source: srd521.StinkingCloudSource, EndsOn: p})
	e.EndSpellConditions()
	if got := player(e).Instances; len(got) != 1 || got[0] != keep || len(e.Afflictions) != 0 || len(e.Timed) != 0 || len(npcActor(e).Instances) != 0 {
		t.Fatalf("instances left: %+v", got)
	}
}
