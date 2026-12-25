package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func rosterStart(t *testing.T, slug string, feet int) (*Encounter, uuid.UUID, uuid.UUID) {
	t.Helper()
	_, version, err := srd521.FoeRecord(slug)
	if err != nil {
		t.Fatal(err)
	}
	p, foe := uuid.New(), uuid.New()
	// The foe rolls 15 and the player 4, so the foe takes the first turn.
	dice := queueEncounterDice{3, 14}
	e, err := NewEncounterWith(EncounterActor{ID: p, Name: "Mira", HP: 40}, []FoeStart{
		{Actor: EncounterActor{ID: foe, Name: slug, HP: 20}, Facts: FoeFacts{Space: foeSpace(feet), Foe: &srd521.FoeStatBlock{Slug: slug, Version: version}}},
	}, 0, &dice)
	if err != nil {
		t.Fatal(err)
	}
	return e, p, foe
}

func TestFoeAttackNowClawsUnlessTheTargetIsParalyzed(t *testing.T) {
	e, _, _ := rosterStart(t, srd521.FoeGhoul, 5)
	if id := e.FoeAttackNow(); id != "claw" {
		t.Fatalf("attack %q", id)
	}
	held, err := e.player().Conditions.WithInstance(srd521.ConditionInstance{ID: "hold", Condition: srd521.ConditionParalyzed, Source: "srd-5.2.1:spells/hold-person"})
	if err != nil {
		t.Fatal(err)
	}
	e.player().Conditions = held
	if id := e.FoeAttackNow(); id != "bite" {
		t.Fatalf("attack on a Paralyzed target %q", id)
	}
}

func TestFoeHoldPersonNow(t *testing.T) {
	e, _, foe := rosterStart(t, srd521.FoeCultistFanatic, 30)
	if e.Active().ID != foe || !e.Budget.Action {
		t.Fatalf("active %v, action %t", e.Active().Name, e.Budget.Action)
	}
	if !e.FoeHoldPersonNow() {
		t.Fatal("a Cultist 30 feet away casts Hold Person")
	}
	// Hold Person has a Verbal component: no casting from inside a Silence.
	e.Zone = &SpellZone{Spell: srd521.SilenceSpell, Members: []uuid.UUID{foe}}
	if e.FoeHoldPersonNow() {
		t.Fatal("cast inside a Silence")
	}
	e.Zone = nil
	// Out of 60 feet, not seen, spent, held or Action gone: no cast.
	far := *e.Space.DistanceFeet + 31
	e.Space.DistanceFeet = &far
	if e.FoeHoldPersonNow() {
		t.Fatal("beyond 60 feet")
	}
	near := 30
	e.Space.DistanceFeet = &near
	e.Active().SpentUses = append(e.Active().SpentUses, srd521.FoeHoldPerson)
	if e.FoeHoldPersonNow() {
		t.Fatal("spent")
	}
	e.Active().SpentUses = nil
	e.Budget.Action = false
	if e.FoeHoldPersonNow() {
		t.Fatal("no Action")
	}
	e.Budget.Action = true
	held, _ := e.player().Conditions.WithInstance(srd521.ConditionInstance{ID: "hold", Condition: srd521.ConditionParalyzed, Source: "srd-5.2.1:spells/hold-person"})
	e.player().Conditions = held
	if e.FoeHoldPersonNow() {
		t.Fatal("already held")
	}
	// Only the Cultist casts it.
	g, _, _ := rosterStart(t, srd521.FoeGhoul, 30)
	if g.FoeHoldPersonNow() {
		t.Fatal("a Ghoul casts nothing")
	}
}

// A Night Hag casts Magic Missile at a player it sees within 120 feet when it has no
// attack to make from where it stands.
func TestFoeMissilesNow(t *testing.T) {
	e, _, foe := rosterStart(t, "night-hag", 30)
	at := func(feet int) *int { return &feet }
	for name, change := range map[string]struct {
		set, back func()
		casts     bool
	}{
		"30 feet away":     {func() {}, func() {}, true},
		"120 feet away":    {func() { e.Space.DistanceFeet = at(120) }, func() { e.Space.DistanceFeet = at(30) }, true},
		"121 feet away":    {func() { e.Space.DistanceFeet = at(121) }, func() { e.Space.DistanceFeet = at(30) }, false},
		"in reach":         {func() { e.Space.DistanceFeet = at(5) }, func() { e.Space.DistanceFeet = at(30) }, false},
		"no Action":        {func() { e.Budget.Action = false }, func() { e.Budget.Action = true }, false},
		"in a Silence":     {func() { e.Zone = &SpellZone{Spell: srd521.SilenceSpell, Members: []uuid.UUID{foe}} }, func() { e.Zone = nil }, false},
		"saw them blocked": {func() { e.Active().SpentUses = []string{srd521.FoeMissiles} }, func() { e.Active().SpentUses = nil }, false},
		"player at 0 HP":   {func() { e.player().HP = 0 }, func() { e.player().HP = 40 }, false},
	} {
		change.set()
		if got := e.FoeMissilesNow(); got != change.casts {
			t.Errorf("%s: casts %v", name, got)
		}
		change.back()
	}
	if !e.FoeMissilesNow() {
		t.Fatal("the hag no longer casts")
	}
	g, _, _ := rosterStart(t, srd521.FoeGhoul, 30)
	if g.FoeMissilesNow() {
		t.Fatal("a Ghoul casts nothing")
	}
}

// What a foe is casting decides which spells can answer it.
func TestFoeSpellAnswers(t *testing.T) {
	for want, s := range map[string]FoeSpellTrigger{
		"casting Magic Missile at you: Shield or Counterspell": {Spell: srd521.MagicMissileSpell, Shield: true},
		"casting Magic Missile at you: Shield":                 {Spell: srd521.MagicMissileSpell, Shield: true, Uncountered: true},
		"casting Hold Person on you: Counterspell":             {Spell: srd521.HoldPersonSpell},
		"casting Healing Word on itself: Counterspell":         {Spell: srd521.HealingWordSpell},
	} {
		if got := s.Casting() + ": " + s.Answers(); got != want {
			t.Errorf("%q, not %q", got, want)
		}
	}
	e, _, foe := rosterStart(t, "night-hag", 30)
	wait := func(s FoeSpellTrigger) {
		e.Reaction = &ReactionState{Available: true, Pending: &ReactionTrigger{ID: uuid.New(), TargetID: foe, SpaceRevision: e.Space.Revision, FoeSpell: &s}}
	}
	wait(FoeSpellTrigger{Spell: srd521.MagicMissileSpell, Shield: true, Uncountered: true})
	if e.SpendCounterspell() == nil || !e.Reaction.Available {
		t.Error("Counterspell answers what can't be countered")
	}
	if err := e.SpendShield(); err != nil || e.Reaction.Available {
		t.Error("Shield doesn't answer Magic Missile:", err)
	}
	wait(FoeSpellTrigger{Spell: srd521.HoldPersonSpell})
	if e.SpendShield() == nil || e.SpendCounterspell() != nil {
		t.Error("only Counterspell answers Hold Person")
	}
}

func TestFoeSpellEndsWhenItsCasterFalls(t *testing.T) {
	e, p, foe := rosterStart(t, srd521.FoeCultistFanatic, 30)
	held, err := e.player().Conditions.WithInstance(srd521.ConditionInstance{ID: "hold-person:c", Condition: srd521.ConditionParalyzed, Source: "srd-5.2.1:spells/hold-person"})
	if err != nil {
		t.Fatal(err)
	}
	e.player().Conditions = held
	e.StartAffliction(Affliction{CastID: "c", Spell: srd521.HoldPersonSpell, CasterID: foe, TargetID: p, InstanceID: "hold-person:c", Source: "srd-5.2.1:spells/hold-person", Ability: "wisdom", DC: 12, FoeCast: true}, 10)
	if got := e.AfflictionsOn(p); len(got) != 1 {
		t.Fatalf("afflictions %v", got)
	}
	if ended := e.EndFoeCasts(uuid.New()); len(ended) != 0 || !e.player().Conditions.Has(srd521.ConditionParalyzed) {
		t.Fatal("another creature's fall ends nothing")
	}
	if ended := e.EndFoeCasts(foe); len(ended) != 1 || e.player().Conditions.Has(srd521.ConditionParalyzed) || len(e.AfflictionsOn(p)) != 0 {
		t.Fatalf("the caster's fall ends Hold Person: %v", ended)
	}
	var nilEncounter *Encounter
	if len(nilEncounter.EndFoeCasts(foe)) != 0 {
		t.Fatal("nil encounter")
	}
}

func TestPackTacticsBetweenNPCs(t *testing.T) {
	e, p, ids := newPack(t)
	// A is 5 feet from the player; B and C are farther.
	if !e.PackAllyOf(ids[1], p) || !e.PackAllyOf(ids[2], p) {
		t.Fatal("B and C have A within 5 feet of the player")
	}
	if e.PackAllyOf(ids[0], p) {
		t.Fatal("A has no other foe within 5 feet of the player")
	}
	// A foe that is down or Incapacitated is no pack ally.
	e.SetHP(ids[0], 0)
	if e.PackAllyOf(ids[1], p) {
		t.Fatal("a defeated foe is no ally")
	}
	e.SetHP(ids[0], 10)
	for i := range e.Actors {
		if e.Actors[i].ID == ids[0] {
			e.Actors[i].Incapacitated = true
		}
	}
	if e.PackAllyOf(ids[1], p) {
		t.Fatal("an Incapacitated foe is no ally")
	}
}

func TestBeastFactsReadPackTacticsFromTheOtherFoes(t *testing.T) {
	_, version, err := srd521.BeastRecord("wolf-v1")
	if err != nil {
		t.Fatal(err)
	}
	wolf := &srd521.BeastProfile{Version: version, ActionID: "bite", TargetSize: "medium"}
	space := foeSpace(5)
	if err := BeastFacts(wolf, space); err == nil {
		t.Fatal("a lone wolf needs a declared ally fact")
	}
	if err := BeastFactsWith(wolf, space, true); err != nil {
		t.Fatalf("a wolf with a pack reads its pack: %v", err)
	}
	// A declared ally fact is still read first and still validated.
	yes := true
	space.PackAlly = &PackAlly{Present: &yes}
	if err := BeastFactsWith(wolf, space, true); err == nil {
		t.Fatal("a present ally needs its distance")
	}
}

// Beside an ally a roster foe claws until the Claw's condition can add nothing:
// against an Undead creature or a Paralyzed one it bites.
func TestMeleeAttackOnAnotherCreature(t *testing.T) {
	held, err := srd521.Conditions{}.WithInstance(srd521.ConditionInstance{ID: "hold", Condition: srd521.ConditionParalyzed, Source: "srd-5.2.1:spells/hold-person"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		slug, creatureType, want string
		held                     srd521.Conditions
	}{
		{slug: srd521.FoeGhast, creatureType: "humanoid", want: "claw"},
		{slug: srd521.FoeGhast, creatureType: "undead", want: "bite"},
		{slug: srd521.FoeGhast, creatureType: "humanoid", want: "bite", held: held},
		{slug: srd521.FoeGhoul, creatureType: "beast", want: "claw"},
		{slug: srd521.FoeGhoul, creatureType: "undead", want: "bite"},
		{slug: srd521.FoeWight, creatureType: "humanoid", want: srd521.WightSword},
	} {
		_, version, err := srd521.FoeRecord(tc.slug)
		if err != nil {
			t.Fatal(err)
		}
		if got := MeleeAttackOn(&srd521.FoeStatBlock{Slug: tc.slug, Version: version}, tc.creatureType, tc.held); got != tc.want {
			t.Fatalf("%s on a %s = %q", tc.slug, tc.creatureType, got)
		}
	}
}

// #1703 in sunlight a Wight rolls Initiative twice and keeps the lower; other
// foes and a Wight out of the sun roll once.
func TestSunlightGivesInitiativeDisadvantage(t *testing.T) {
	start := func(slug string, sunlight bool, dice ...int) (*Encounter, uuid.UUID) {
		t.Helper()
		_, version, err := srd521.FoeRecord(slug)
		if err != nil {
			t.Fatal(err)
		}
		id := uuid.New()
		space := foeSpace(5)
		space.Sunlight = sunlight
		queue := queueEncounterDice(dice)
		e, err := NewEncounterWith(EncounterActor{ID: uuid.New(), Name: "Mira", HP: 40}, []FoeStart{
			{Actor: EncounterActor{ID: id, Name: slug, HP: 20}, Facts: FoeFacts{Space: space, Foe: &srd521.FoeStatBlock{Slug: slug, Version: version}}},
		}, 0, &queue)
		if err != nil {
			t.Fatal(err)
		}
		if len(queue) != 0 {
			t.Fatalf("unused dice %v", queue)
		}
		return e, id
	}
	// The player rolls 10; the Wight's 15 and 2 keep the 2.
	e, id := start(srd521.FoeWight, true, 9, 14, 1)
	if e.Active().ID == id || e.actor(id).InitiativeDie != 2 || !e.SunlightSensitive(id) {
		t.Fatalf("sunlit Wight acts first: %+v", e.Actors)
	}
	// A higher second die changes nothing.
	e, id = start(srd521.FoeWight, true, 9, 14, 19)
	if e.Active().ID != id || e.actor(id).InitiativeDie != 15 {
		t.Fatalf("kept the higher die: %+v", e.Actors)
	}
	e, id = start(srd521.FoeWight, false, 9, 14)
	if e.Active().ID != id || e.SunlightSensitive(id) {
		t.Fatalf("Wight out of the sun: %+v", e.Actors)
	}
	e, id = start(srd521.FoeZombie, true, 1, 14)
	if e.SunlightSensitive(id) {
		t.Fatal("a Zombie has no Sunlight Sensitivity")
	}
}
