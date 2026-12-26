package combat

import (
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// antimagicField is the field of the player p.
func antimagicField(p uuid.UUID) Barrier {
	return Barrier{CastID: uuid.New(), Label: "Antimagic Field", Spell: srd521.AntimagicFieldSpell, Inside: []uuid.UUID{p}}
}

// The field reaches 10 feet and goes with its caster. Whoever is inside is free of ongoing
// spells, and only of those, until the field leaves them.
func TestAntimagicFieldGoesWithItsCaster(t *testing.T) {
	e, p, n := apart(t, 15)
	foe := npcActor(e)
	addInstance(t, foe, srd521.ConditionInstance{ID: "blind", Condition: srd521.ConditionBlinded, Source: srd521.SourceID(srd521.BlindnessDeafnessSpell)})
	addInstance(t, foe, srd521.ConditionInstance{ID: "sick", Condition: srd521.ConditionPoisoned, Source: "srd-5.2.1:content/items/poison"})
	e.SetBarriers([]Barrier{antimagicField(p)})
	at := func(feet int, in bool) {
		t.Helper()
		if e.Quelled(n) != in || !e.Quelled(p) || e.Barriers[0].has(n) != in || foe.Has(srd521.ConditionBlinded) == in || !foe.Has(srd521.ConditionPoisoned) {
			t.Fatalf("%d feet away: quelled %v, %+v", feet, e.Quelled(n), foe.Conditions)
		}
	}
	at(15, false)
	from := 15
	for _, move := range []struct {
		mover uuid.UUID
		to    int
		in    bool
	}{{n, 10, true}, {n, 5, true}, {p, 10, true}, {p, 15, false}, {p, 10, true}, {n, 15, false}, {n, 10, true}} {
		if err := e.step(move.mover, n, from, gap(move.to), false); err != nil {
			t.Fatal(err)
		}
		e.Space, from = gap(move.to), move.to
		at(move.to, move.in)
	}
	// Overhead is outside.
	e.setHeight(n, 15)
	e.settleQuelled()
	if e.Quelled(n) || !foe.Has(srd521.ConditionBlinded) {
		t.Fatal("15 feet up is inside")
	}
	e.setHeight(n, 0)
	e.settleQuelled()
	at(10, true)
	e.SetBarriers(nil)
	if e.Quelled(n) || e.Quelled(p) || !foe.Has(srd521.ConditionBlinded) || foe.AnyQuelled() {
		t.Fatalf("over: %+v", foe)
	}
}

// Other barriers stop nobody inside the field, and guard nobody there.
func TestAntimagicFieldOpensOtherBarriers(t *testing.T) {
	e, p, n := apart(t, 15)
	circle := Barrier{CastID: uuid.New(), Label: "circle", Spell: srd521.MagicCircleSpell, Stops: []uuid.UUID{n}, Inside: []uuid.UUID{p}, Middle: new(int)}
	e.SetBarriers([]Barrier{circle})
	if !e.CircleAgainst(n, p) || e.step(n, n, 15, gap(10), false) == nil {
		t.Fatal("the circle stops nobody")
	}
	e.SetBarriers([]Barrier{circle, antimagicField(p)})
	if e.CircleAgainst(n, p) {
		t.Fatal("the circle guards its caster inside the field")
	}
	if err := e.step(n, n, 15, gap(10), false); err != nil {
		t.Fatalf("the circle stops a creature that enters the field: %v", err)
	}
}

// The effects that a fight keeps of ongoing spells do nothing inside the field, and their
// time runs on.
func TestAntimagicFieldSuppressesTurnEffects(t *testing.T) {
	e, p, n := apart(t, 5)
	for _, effect := range []TurnEffect{
		{ID: "images", Kind: TurnEffectMirrorImage, Spell: srd521.MirrorImageSpell, CasterID: p, TargetID: p, Amount: 3},
		{ID: "warm", Kind: TurnEffectFireShield, Spell: srd521.FireShieldSpell, CasterID: p, TargetID: p, Choice: "warm"},
		{ID: "shield", Kind: TurnEffectShield, Spell: srd521.ShieldSpell, CasterID: p, TargetID: p},
		{ID: "potion", Kind: TurnEffectHaste, Spell: srd521.HasteSpell, CasterID: p, TargetID: p, Choice: HasteFromPotion},
		{ID: "curse", Kind: TurnEffectBestowCurse, Spell: srd521.BestowCurseSpell, CasterID: p, TargetID: n, Choice: srd521.BestowCurseDodge, At: TurnStart},
	} {
		e.AddTurnEffect(effect, 10)
	}
	round, turn := e.UntilTurnEndOf(p)
	e.AddAdvantageRider(TurnEffect{ID: "bolt", Spell: srd521.GuidingBoltSpell, CasterID: p, TargetID: n, Choice: srd521.GuidingBoltAdvantage, Amount: 1}, round, turn)
	e.Hasten(p)
	speed := actorSpeed(*player(e))
	if got := e.Suppressible(); !slices.Equal(got, []string{"Mirror Image", "Fire Shield", "Shield", "Potion of Speed"}) {
		t.Fatalf("suppressible: %q", got)
	}
	works := func(want bool) {
		t.Helper()
		_, warm := e.FireShieldOf(p)
		if (e.MirrorImages(p) == 3) != want || (warm == "warm") != want || (e.ArmorBonus(p) == 7) != want || (e.Cursed(n) != "") != want ||
			(len(e.AdvantageAgainst(n, p).Labels) == 1) != want || (actorSpeed(*player(e)) == speed) != want {
			t.Fatalf("want %v: %d images, %q, AC +%d, curse %q", want, e.MirrorImages(p), warm, e.ArmorBonus(p), e.Cursed(n))
		}
	}
	works(true)
	e.SetBarriers([]Barrier{antimagicField(p)})
	works(false)
	e.SpendAdvantageAgainst(n, p)
	e.Advance()
	if due := e.TurnEffectsDue(TurnStart); e.Active().ID != n || len(due) != 0 {
		t.Fatalf("the curse acts: %+v", due)
	}
	if len(e.TurnEffects) != 6 {
		t.Fatalf("%+v", e.TurnEffects)
	}
	e.SetBarriers(nil)
	works(true)
	if due := e.TurnEffectsDue(TurnStart); len(due) != 1 {
		t.Fatalf("the curse is over: %+v", due)
	}
}

// An ally that an ongoing spell keeps in being is gone inside the field: its rider is on
// foot, and nobody can target it.
func TestAntimagicFieldMakesAPhantomSteedVanish(t *testing.T) {
	e, rider, steed, _ := ridingFight(t)
	if err := e.Spend(rider, EncounterMount); err != nil {
		t.Fatal(err)
	}
	e.SetBarriers([]Barrier{antimagicField(rider)})
	if e.Ridden() != nil || e.RidingHorse(rider) || !e.Winked(steed) || !e.Away(steed) || e.MountFor(EncounterMount) != nil {
		t.Fatalf("still there: %+v", e.Mount)
	}
	if got := e.TakeWinks(); len(got) != 1 || got[0] != "Mira's phantom steed vanishes: it is inside the Antimagic Field." || e.TakeWinks() != nil {
		t.Fatalf("%q", got)
	}
	e.SetBarriers(nil)
	if got := e.TakeWinks(); e.Away(steed) || len(got) != 1 || got[0] != "Mira's phantom steed is back: the Antimagic Field no longer reaches it." || e.MountFor(EncounterMount) == nil {
		t.Fatalf("%q", got)
	}
}
