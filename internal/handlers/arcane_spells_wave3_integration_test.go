//go:build integration

package handlers_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// The third wave of Sorcerer and Wizard spells runs through the cohort path
// too, so these tests entitle the isolated Cleric fixture to them. Mira is level
// 11 (spell save DC 15, spell attack +7). A die shows min(face, sides): face 3
// fails a save and rolls 3 on every damage die, face 20 passes a save.

func (e *circleEnv) setMagical(id uuid.UUID, magical bool) {
	e.t.Helper()
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_object,magical}',$2::jsonb) WHERE id=$1`, id, e.encode(magical))
}

func (e *circleEnv) casterHP() string {
	return e.scalar(`SELECT hp::text FROM player_characters WHERE id=$1`, e.mira)
}

func TestIntegrationThunderwave(t *testing.T) {
	e := newCircleEnv(t, "Thunderwave")
	e.entitle("thunderwave")
	a := e.creature("Ghoul A", 200, 10, "none")
	b := e.creature("Ghoul B", 200, 10, "none")
	crate := e.object("Loose crate", 10, false, false)
	torch := e.object("Carried torch", 10, true, true)

	// A 15-foot Cube from the caster: exactly 15 feet, starting at the caster.
	for name, o := range map[string]areaOptions{
		"cube of 10":     {distance: 0, size: 10, creatures: []uuid.UUID{a}},
		"cube of 20":     {distance: 0, size: 20, creatures: []uuid.UUID{a}},
		"away from you":  {distance: 5, size: 15, creatures: []uuid.UUID{a}},
		"blocked":        {distance: 0, size: 15, creatures: []uuid.UUID{a}, clear: true},
		"names the self": {distance: 0, size: 15, creatures: []uuid.UUID{e.mira}},
	} {
		e.area("thunderwave", o)
		if p := e.prepare(e.spell("thunderwave", 1)); p.Available {
			t.Fatalf("%s: offered", name)
		}
	}
	e.area("thunderwave", areaOptions{distance: 0, size: 15, creatures: []uuid.UUID{a, b}, objects: []uuid.UUID{crate, torch}})
	e.unavailable("thunderwave", 0, "level 1")

	// d20 3 + Constitution 2 fails DC 15: 2d8 (3 each) Thunder and a push.
	wave := e.cast("thunderwave", 1, e.mira)
	if wave.Total != 6 || len(wave.Dice) != 2 || e.hp(a) != "194" || e.hp(b) != "194" {
		t.Fatalf("Thunderwave: %+v a=%s", wave, e.hp(a))
	}
	for _, r := range wave.Results[:2] {
		if !strings.Contains(r.Outcome, "fails the Constitution save") || !strings.Contains(r.Outcome, "6 thunder") || !strings.Contains(r.Outcome, "pushed 10 feet away from you") {
			t.Errorf("creature result: %+v", r)
		}
	}
	// Only the unsecured object is pushed; the carried torch is not, and the boom
	// is heard from the caster.
	out := e.encode(wave.Results)
	if !strings.Contains(out, "Loose crate") || !strings.Contains(out, "is pushed 10 feet away from you") || strings.Contains(out, "Carried torch") || !strings.Contains(out, "within 300 feet of you") {
		t.Errorf("objects and boom: %s", out)
	}
	if e.isBurning(crate) || e.isBurning(torch) {
		t.Error("thunder set an object burning")
	}
	// One more die for each slot level above 1.
	e.refill()
	if up := e.cast("thunderwave", 3, e.mira); up.Total != 12 || len(up.Dice) != 4 || e.hp(a) != "182" {
		t.Fatalf("slot 3: %+v a=%s", up, e.hp(a))
	}
	// A success takes half (2d8 of 8 is 16, half 8) and no push.
	e.refill()
	e.dice.face = 20
	ok := e.cast("thunderwave", 1, e.mira)
	if ok.Total != 16 || e.hp(a) != "174" || !strings.Contains(ok.Results[0].Outcome, "succeeds on the Constitution save") || !strings.Contains(ok.Results[0].Outcome, "8 thunder") || strings.Contains(ok.Results[0].Outcome, "pushed") {
		t.Fatalf("success: %+v a=%s", ok, e.hp(a))
	}
}

func TestIntegrationShatterConstructsAndObjects(t *testing.T) {
	e := newCircleEnv(t, "Shatter constructs and objects")
	e.entitle("shatter")
	e.promoteTo(13)
	flesh := e.creature("Ghoul", 200, 40, "none")
	golem := e.creature("Clay golem", 200, 40, "none")
	crate := e.object("Loose crate", 40, false, false)
	pack := e.object("Carried pack", 40, false, true)
	wand := e.object("Wand", 40, false, false)

	// Whether each creature is a Construct and each object magical must be
	// stated: a ruled area that holds one that isn't is not offered.
	e.area("shatter", areaOptions{distance: 60, size: 10, creatures: []uuid.UUID{flesh, golem}, objects: []uuid.UUID{crate, pack, wand}})
	if p := e.prepare(e.spell("shatter", 2)); p.Available {
		t.Fatalf("offered before any creature stated its type: %+v", p)
	}
	e.defense(flesh, "construct", false)
	e.defense(golem, "construct", true)
	if p := e.prepare(e.spell("shatter", 2)); p.Available {
		t.Fatalf("offered before any object stated whether it is magical: %+v", p)
	}
	e.setMagical(crate, false)
	e.setMagical(pack, false)
	e.setMagical(wand, true)

	// The caster's saves resolve in the ruled order. 3d8 of 3 each, then the
	// Ghoul's d20 shows 20 and passes (DC 16 from level 13), then the Construct
	// rolls two d20s, 20 and 3, and keeps the lower: it fails.
	e.dice.queue = []int{3, 3, 3, 20, 20, 3}
	shatter := e.cast("shatter", 2, e.mira)
	if shatter.Total != 9 || len(shatter.Dice) != 3 {
		t.Fatalf("Shatter: %+v", shatter)
	}
	if e.hp(flesh) != "196" || !strings.Contains(shatter.Results[0].Outcome, "succeeds on the Constitution save") || strings.Contains(shatter.Results[0].Outcome, "Construct") {
		t.Errorf("the Ghoul: %+v hp=%s", shatter.Results[0], e.hp(flesh))
	}
	if e.hp(golem) != "191" || !strings.Contains(shatter.Results[1].Outcome, "fails the Constitution save (a Construct, with Disadvantage)") || !strings.Contains(shatter.Results[1].Outcome, "9 thunder") {
		t.Errorf("the Construct: %+v hp=%s", shatter.Results[1], e.hp(golem))
	}
	// A nonmagical object nobody wears or carries takes the whole roll; a worn
	// one and a magical one are unaffected.
	objects := map[string]string{}
	for _, r := range shatter.Results[2:] {
		objects[r.Target] = r.Outcome
	}
	if objects["Loose crate"] != "takes 9 thunder damage" || !strings.Contains(objects["Carried pack"], "unaffected") || !strings.Contains(objects["Wand"], "unaffected") {
		t.Errorf("objects: %v", objects)
	}
}

func TestIntegrationSunbeam(t *testing.T) {
	e := newCircleEnv(t, "Sunbeam")
	e.entitle("sunbeam")
	e.promoteTo(13)
	// Outside an encounter no turn order ends the Blinded condition: the receipt
	// says so and nothing is saved.
	stray := e.creature("Stray", 200, 20, "none")
	e.area("sunbeam", areaOptions{distance: 0, size: 60, creatures: []uuid.UUID{stray}})
	e.unavailable("sunbeam", 5, "level 6")
	loose := e.cast("sunbeam", 6, e.mira)
	if loose.Total != 18 || len(loose.Dice) != 6 || e.hp(stray) != "182" || !strings.Contains(loose.Results[0].Outcome, "radiant") || !strings.Contains(loose.Results[0].Outcome, "blinded condition until the start of your next turn (no turn order is tracked") {
		t.Fatalf("outside an encounter: %+v hp=%s", loose, e.hp(stray))
	}
	if e.concentrating() != "sunbeam" || !strings.Contains(e.encode(loose.Results), "Bright Light 30 feet and Dim Light 30 feet") {
		t.Fatalf("concentration or light: %s", e.concentrating())
	}

	rival := startWaveEncounter(t, e, false)
	e.refill()
	e.area("sunbeam", areaOptions{distance: 0, size: 60, creatures: []uuid.UUID{rival}})
	beam := e.cast("sunbeam", 7, e.mira)
	// A higher slot adds nothing: 6d8 of 3 is 18.
	if beam.Total != 18 || len(beam.Dice) != 6 || e.hp(rival) != "182" || !strings.Contains(beam.Results[0].Outcome, "fails the Constitution save") || !strings.Contains(beam.Results[0].Outcome, "blinded condition until the start of your next turn") {
		t.Fatalf("Sunbeam: %+v hp=%s", beam, e.hp(rival))
	}
	if !e.actorOf(rival).HasFromSource(srd521.ConditionBlinded, srd521.SunbeamSource) {
		t.Fatal("the foe is not Blinded")
	}
	if tm := e.encounter().Timed; len(tm) != 1 || !tm[0].AtStart || tm[0].Source != srd521.SunbeamSource {
		t.Fatalf("timed: %+v", tm)
	}
	// The condition ends as the caster's next turn starts, not before.
	e.endTurnWith(3)
	if e.actorOf(rival).Has(srd521.ConditionBlinded) || len(e.encounter().Timed) != 0 {
		t.Fatal("Blinded outlived the start of the caster's next turn")
	}

	// A Magic action creates a new line with no slot: the same damage, taken at
	// the slot the spell was cast with, which adds nothing here.
	slots := e.slotsLeft()
	e.area("sunbeam", areaOptions{distance: 0, size: 60, creatures: []uuid.UUID{rival}})
	again := e.cast("sunbeam:repeat", 0, e.mira)
	if again.Total != 18 || len(again.Dice) != 6 || e.hp(rival) != "164" || e.slotsLeft() != slots || e.concentrating() != "sunbeam" || !e.actorOf(rival).HasFromSource(srd521.ConditionBlinded, srd521.SunbeamSource) {
		t.Fatalf("repeat: %+v hp=%s slots=%s", again, e.hp(rival), e.slotsLeft())
	}
	// A success takes half and no condition.
	e.endTurnWith(3)
	e.dice.face = 20
	e.area("sunbeam", areaOptions{distance: 0, size: 60, creatures: []uuid.UUID{rival}})
	if ok := e.cast("sunbeam:repeat", 0, e.mira); ok.Total != 48 || e.hp(rival) != "140" || e.actorOf(rival).Has(srd521.ConditionBlinded) || !strings.Contains(ok.Results[0].Outcome, "succeeds on the Constitution save") {
		t.Fatalf("success: %+v hp=%s", ok, e.hp(rival))
	}
	// Without the concentration there is nothing to repeat.
	e.action(srd521.EndConcentration)
	e.unavailable("sunbeam:repeat", 0, "concentration is required")
	e.unavailable("sunbeam:repeat", 6, "no slot")
}

func TestIntegrationVampiricTouch(t *testing.T) {
	e := newCircleEnv(t, "Vampiric Touch")
	e.entitle("vampiric-touch")
	foe := e.creature("Ghoul", 200, 5, "none")
	far := e.creature("Distant", 200, 10, "none")
	e.exec(`UPDATE player_characters SET hp=40 WHERE id=$1`, e.mira)

	// A melee spell attack: a creature within reach only.
	p := e.prepare(e.spell("vampiric-touch", 3))
	if !p.Available || slices.ContainsFunc(p.Targets, func(t game.ActionTarget) bool { return t.ID == far }) || !slices.ContainsFunc(p.Targets, func(t game.ActionTarget) bool { return t.ID == foe }) {
		t.Fatalf("preview: %+v", p)
	}
	e.unavailable("vampiric-touch", 2, "level 3")
	e.unavailable("vampiric-touch:repeat", 0, "concentration is required")

	// d20 12 + 7 meets AC 14: 3d6 of 6 is 18 Necrotic, and half is regained.
	e.dice.face = 12
	touch := e.cast("vampiric-touch", 3, foe)
	if touch.Total != 18 || len(touch.Dice) != 3 || e.hp(foe) != "182" || e.casterHP() != "49" || !strings.Contains(touch.Results[0].Outcome, "18 necrotic") || !strings.Contains(touch.Results[0].Outcome, "Mira regains 9 Hit Points (40 to 49)") {
		t.Fatalf("Vampiric Touch: %+v foe=%s caster=%s", touch, e.hp(foe), e.casterHP())
	}
	if e.concentrating() != "vampiric-touch" {
		t.Fatal("no concentration")
	}
	// A miss deals and heals nothing; a repeat spends no slot and no components.
	slots := e.slotsLeft()
	e.dice.face = 3
	miss := e.cast("vampiric-touch:repeat", 0, foe)
	if miss.Total != 0 || e.hp(foe) != "182" || e.casterHP() != "49" || strings.Contains(e.encode(miss.Results), "regains") || e.slotsLeft() != slots {
		t.Fatalf("miss: %+v", miss)
	}
	e.dice.face = 12
	if again := e.cast("vampiric-touch:repeat", 0, foe); again.Total != 18 || e.hp(foe) != "164" || e.casterHP() != "58" || e.slotsLeft() != slots || e.concentrating() != "vampiric-touch" {
		t.Fatalf("repeat: %+v foe=%s caster=%s", again, e.hp(foe), e.casterHP())
	}
	// Healing stops at the maximum, and the damage is the part dealt.
	e.exec(`UPDATE player_characters SET hp=75 WHERE id=$1`, e.mira)
	if _, full := e.cast("vampiric-touch:repeat", 0, foe), e.casterHP(); full != "80" {
		t.Fatalf("capped heal: %s", full)
	}

	// The repeat uses the slot the spell was cast with: 4d6 from a level 4 slot.
	e.refill()
	e.dice.face = 12
	if up := e.cast("vampiric-touch", 4, foe); up.Total != 24 || len(up.Dice) != 4 {
		t.Fatalf("slot 4: %+v", up)
	}
	if again := e.cast("vampiric-touch:repeat", 0, foe); again.Total != 24 || len(again.Dice) != 4 {
		t.Fatalf("repeat at slot 4: %+v", again)
	}
	// Ending the concentration ends the repeat.
	e.action(srd521.EndConcentration)
	e.unavailable("vampiric-touch:repeat", 0, "concentration is required")
}

func TestIntegrationFleshToStone(t *testing.T) {
	e := newCircleEnv(t, "Flesh to Stone")
	e.entitle("flesh-to-stone")
	e.promoteTo(13)
	rival := startWaveEncounter(t, e, false)

	// The creature must state whether it is a Construct: unstated, it isn't offered.
	if p := e.prepare(e.spell("flesh-to-stone", 6)); p.Available {
		t.Fatalf("offered a creature that didn't state its type: %+v", p)
	}
	e.defense(rival, "construct", false)
	e.unavailable("flesh-to-stone", 5, "level 6")

	// A failed save (d20 3 + Constitution 2 against DC 16) Restrains it while the
	// caster concentrates.
	cast := e.cast("flesh-to-stone", 6, rival)
	if !strings.Contains(cast.Results[0].Outcome, "fails the Constitution save: it is Restrained while you concentrate, for up to 1 minute") || !e.actorOf(rival).HasFromSource(srd521.ConditionRestrained, srd521.FleshToStoneSource) || e.concentrating() != "flesh-to-stone" || e.hp(rival) != "200" {
		t.Fatalf("Flesh to Stone: %+v", cast)
	}
	if a := e.encounter().Afflictions; len(a) != 1 || !a[0].Concentration || a[0].Ability != "constitution" || a[0].Spell != "flesh-to-stone" {
		t.Fatalf("afflictions: %+v", a)
	}
	// Ending the concentration releases it at the next turn change.
	e.action(srd521.EndConcentration)
	e.endTurnWith(3)
	if e.actorOf(rival).Has(srd521.ConditionRestrained) || len(e.encounter().Afflictions) != 0 {
		t.Fatal("the Restrained condition outlived the concentration")
	}

	// A success leaves it unrestrained with its Speed taken until the start of
	// the caster's next turn.
	e.refill()
	e.dice.face = 20
	ok := e.cast("flesh-to-stone", 6, rival)
	if !strings.Contains(ok.Results[0].Outcome, "succeeds on the Constitution save: it is not restrained, but its Speed is 0 until the start of your next turn") || e.actorOf(rival).Has(srd521.ConditionRestrained) || e.actorOf(rival).SlowedFeet == 0 {
		t.Fatalf("success: %+v slow=%d", ok, e.actorOf(rival).SlowedFeet)
	}
	e.endTurnWith(3)
	if e.actorOf(rival).SlowedFeet != 0 {
		t.Fatal("the Speed was not given back")
	}

	// A Construct succeeds without rolling, whatever the dice show.
	e.defense(rival, "construct", true)
	e.refill()
	e.dice.face = 3
	calls := e.dice.calls
	golem := e.cast("flesh-to-stone", 6, rival)
	if !strings.Contains(golem.Results[0].Outcome, "is a Construct and succeeds on the Constitution save without rolling: it is not restrained, but its Speed is 0") || e.actorOf(rival).Has(srd521.ConditionRestrained) || e.actorOf(rival).SlowedFeet == 0 {
		t.Fatalf("Construct: %+v", golem)
	}
	_ = calls
}

// #1333, #1334, #1444: three failed repeated saves, not in a row, petrify the
// creature; held for the whole minute, it stays Petrified.
func TestIntegrationFleshToStonePetrifies(t *testing.T) {
	e := newCircleEnv(t, "Flesh to Stone petrifies")
	e.entitle("flesh-to-stone")
	e.promoteTo(13)
	rival := startWaveEncounter(t, e, false)
	e.defense(rival, "construct", false)
	e.cast("flesh-to-stone", 6, rival)
	stone := func() combat.Affliction {
		t.Helper()
		a := e.encounter().Afflictions
		if len(a) != 1 {
			t.Fatalf("afflictions: %+v", a)
		}
		return a[0]
	}
	// Fail, succeed, fail: still Restrained, counting.
	e.endTurnWith(3)
	e.endTurnWith(20)
	e.endTurnWith(3)
	if a := stone(); a.Failures != 2 || a.Successes != 1 || a.Petrified != "" || e.actorOf(rival).Has(srd521.ConditionPetrified) {
		t.Fatalf("after three saves: %+v", a)
	}
	e.endTurnWith(3)
	a := stone()
	rock := e.actorOf(rival)
	if a.Failures != 3 || a.Petrified == "" || a.Ability != "" || !rock.Has(srd521.ConditionPetrified) || !rock.Has(srd521.ConditionRestrained) || !rock.IsIncapacitated() {
		t.Fatalf("petrified: %+v %+v", a, rock.Conditions)
	}
	// Petrified halves the damage it takes, once. Fire Bolt hits with
	// Advantage on a 20.
	e.dice.face = 20
	bolt := e.cast("fire-bolt", 0, rival)
	e.dice.face = 3
	if got, want := e.hp(rival), fmt.Sprint(200-bolt.Total/2); got != want {
		t.Fatalf("Petrified damage: hp %s, want %s (%+v)", got, want, bolt)
	}
	// No more saves; ten rounds after the cast the spell ends and the creature
	// stays Petrified, its Restrained gone.
	for range 7 {
		e.endTurnWith(3)
	}
	rock = e.actorOf(rival)
	if len(e.encounter().Afflictions) != 0 || !rock.Has(srd521.ConditionPetrified) || rock.Has(srd521.ConditionRestrained) {
		t.Fatalf("after the minute: %+v %+v", e.encounter().Afflictions, rock.Conditions)
	}
}

func TestIntegrationPrestidigitation(t *testing.T) {
	e := newCircleEnv(t, "Prestidigitation")
	e.entitle("prestidigitation")
	e.unavailable("prestidigitation", 0, "Choose one")
	e.unavailable("prestidigitation:fireball", 0, "Choose one")
	e.unavailable("prestidigitation:sensory", 1, "no slot")

	// An instant effect leaves nothing saved, however often it is cast.
	for _, option := range []string{"sensory", "light", "snuff", "clean", "soil"} {
		r := e.cast("prestidigitation:"+option, 0, e.mira)
		if len(r.Results) != 1 || r.Results[0].Outcome == "" || r.SlotsAfter != r.SlotsBefore {
			t.Fatalf("%s: %+v", option, r)
		}
	}
	if saved := e.scalar(`SELECT COALESCE(stats#>>'{srd521,casting,spell_cohort,prestidigitation}','none') FROM player_characters WHERE id=$1`, e.mira); saved != "none" {
		t.Fatalf("an instant effect was saved: %s", saved)
	}
	if got := e.cast("prestidigitation:light", 0, e.mira).Results[0].Outcome; !strings.Contains(got, "no larger than a small campfire") {
		t.Errorf("light: %s", got)
	}

	// Three lasting effects fit, across casts; a fourth is refused and nothing
	// is swapped. An instant effect is still allowed.
	e.setClock(1000)
	for _, option := range []string{"chill", "mark", "trinket"} {
		e.cast("prestidigitation:"+option, 0, e.mira)
	}
	if n := e.scalar(`SELECT jsonb_array_length(stats#>'{srd521,casting,spell_cohort,prestidigitation}')::text FROM player_characters WHERE id=$1`, e.mira); n != "3" {
		t.Fatalf("saved effects: %s", n)
	}
	for _, option := range []string{"warm", "flavor", "mark", "image"} {
		e.unavailable("prestidigitation:"+option, 0, "three noninstantaneous effects")
	}
	e.cast("prestidigitation:snuff", 0, e.mira)
	// The trinket lasts only until the end of the next turn, a round; the others
	// last an hour.
	e.setClock(1007)
	warm := e.cast("prestidigitation:warm", 0, e.mira)
	if !strings.Contains(warm.Results[0].Outcome, "warmed for 1 hour") {
		t.Fatalf("warm: %+v", warm)
	}
	e.unavailable("prestidigitation:flavor", 0, "three noninstantaneous effects")
	// The warm effect, cast at 1007, is the last to end, at 4607.
	e.setClock(1007 + 3601)
	e.cast("prestidigitation:flavor", 0, e.mira)
	if n := e.scalar(`SELECT jsonb_array_length(stats#>'{srd521,casting,spell_cohort,prestidigitation}')::text FROM player_characters WHERE id=$1`, e.mira); n != "1" {
		t.Fatalf("effects after the hour: %s", n)
	}

	// It is a downtime cast.
	startWaveEncounter(t, e, false)
	e.unavailable("prestidigitation:sensory", 0, "outside encounters only")
}

func (e *circleEnv) tokens(gp int) {
	e.give(e.mira, "Divinatory bones", 1, e.encode(map[string]any{"srd521_id": "divinatory-tokens", "value_gp": gp}))
}

func TestIntegrationAugury(t *testing.T) {
	e := newCircleEnv(t, "Augury")
	e.entitle("augury")
	e.setClock(10000)
	// It needs the GM's omen and tokens worth 25 GP or more.
	e.unavailable("augury", 2, "omen the GM has ruled")
	ruling := func(omen string, location uuid.UUID) {
		e.setStat("srd521_omen", map[string]any{"profile": "omen-v1", "location_id": location, "omen": omen})
	}
	for name, r := range map[string]struct {
		omen     string
		location uuid.UUID
	}{"foreign scene": {"weal", uuid.New()}, "no such omen": {"doom", e.location}} {
		ruling(r.omen, r.location)
		if p := e.prepare(e.spell("augury", 2)); p.Available || !strings.Contains(p.Reason, "omen the GM has ruled") {
			t.Fatalf("%s: %+v", name, p)
		}
	}
	e.setStat("srd521_omen", map[string]any{"profile": "omen-v1", "location_id": e.location, "omen": "woe", "extra": 1})
	e.unavailable("augury", 2, "omen the GM has ruled")
	ruling("woe", e.location)
	e.unavailable("augury", 2, "divinatory tokens")
	e.tokens(24)
	e.unavailable("augury", 2, "25 GP or more")
	e.tokens(25)
	preview := e.prepare(e.spell("augury", 2))
	if !preview.Available || strings.Contains(e.encode(preview), "the results will be bad") {
		t.Fatalf("preview: %+v", preview)
	}
	e.unavailable("augury", 1, "level 2")

	// The first casting always answers, takes a minute and uses no tokens.
	e.dice.face = 99
	first := e.cast("augury", 2, e.mira)
	if first.Results[0].Target != "Omen" || first.Results[0].Outcome != "Woe: the results will be bad" || first.TimeAfter-first.TimeBefore != 60 || len(first.Dice) != 0 {
		t.Fatalf("first: %+v", first)
	}
	if e.scalar(`SELECT SUM(quantity)::text FROM items WHERE campaign_id=$1`, e.campaign) != "2" {
		t.Fatal("the tokens were consumed")
	}
	// Each casting is for one plan, so the next needs an omen of its own. Each
	// after the first has a cumulative 25 percent chance of no answer: a d100 of
	// 25 or less (second), 50 (third) or 75 (fourth) fails.
	e.unavailable("augury", 2, "omen the GM has ruled")
	ruling("woe", e.location)
	e.refill()
	e.dice.face = 25
	second := e.cast("augury", 2, e.mira)
	if !strings.HasPrefix(second.Results[0].Outcome, "no answer comes: this is casting 2 of Augury since your last Long Rest, with a 25 percent chance") || !slices.Equal(second.Dice, []int{25}) {
		t.Fatalf("second: %+v", second)
	}
	e.dice.face = 50
	ruling("woe", e.location)
	e.refill()
	if third := e.cast("augury", 2, e.mira); !strings.Contains(third.Results[0].Outcome, "casting 3 of Augury") || !strings.Contains(third.Results[0].Outcome, "50 percent chance") {
		t.Fatalf("third failed with a 50 against 50: %+v", third)
	}
	// The third had no answer too, so this one is the fourth: a 76 against 75.
	e.dice.face = 76
	ruling("woe", e.location)
	e.refill()
	if fourth := e.cast("augury", 2, e.mira); fourth.Results[0].Outcome != "Woe: the results will be bad" || !slices.Equal(fourth.Dice, []int{76}) {
		t.Fatalf("fourth answered with a 76 against 75: %+v", fourth)
	}
	ruling("woe", e.location)
	e.refill()
	e.dice.face = 75
	if fifth := e.cast("augury", 2, e.mira); !strings.Contains(fifth.Results[0].Outcome, "casting 5 of Augury") || !strings.Contains(fifth.Results[0].Outcome, "100 percent chance") {
		t.Fatalf("fifth: %+v", fifth)
	}
	// A Ritual counts too: the sixth casting never answers either.
	ruling("woe", e.location)
	e.dice.face = 100
	ritual := e.cast("augury:ritual", 0, e.mira)
	if !strings.Contains(ritual.Results[0].Outcome, "casting 6 of Augury") || !strings.Contains(ritual.Results[0].Outcome, "100 percent chance") || ritual.TimeAfter-ritual.TimeBefore != 60+600 || ritual.SlotsAfter != ritual.SlotsBefore {
		t.Fatalf("ritual: %+v", ritual)
	}
	if e.scalar(`SELECT stats#>>'{srd521,casting,spell_cohort,divinations,casts,augury}' FROM player_characters WHERE id=$1`, e.mira) != "6" {
		t.Fatal("the castings were not counted")
	}
}

func TestIntegrationDivination(t *testing.T) {
	e := newCircleEnv(t, "Divination")
	e.entitle("divination", "augury")
	e.setClock(10000)
	e.unavailable("divination", 4, "reply the GM has ruled")
	for _, answer := range []string{"", "two\nlines", strings.Repeat("a", 201)} {
		e.setStat("srd521_divination", map[string]any{"profile": "divination-v1", "location_id": e.location, "answer": answer})
		e.unavailable("divination", 4, "reply the GM has ruled")
	}
	e.setStat("srd521_divination", map[string]any{"profile": "divination-v1", "location_id": uuid.New(), "answer": "Take the north road."})
	e.unavailable("divination", 4, "reply the GM has ruled")
	road := func() {
		e.setStat("srd521_divination", map[string]any{"profile": "divination-v1", "location_id": e.location, "answer": "Take the north road."})
	}
	road()
	e.unavailable("divination", 4, "incense")
	incense := func(gp int) {
		e.give(e.mira, "Incense", 1, e.encode(map[string]any{"srd521_id": "incense", "value_gp": gp}))
	}
	incense(24)
	e.unavailable("divination", 4, "25 GP or more")
	incense(25)
	e.unavailable("divination", 3, "level 4")
	p := e.prepare(e.spell("divination", 4))
	if !p.Available || strings.Contains(e.encode(p), "north road") {
		t.Fatalf("preview: %+v", p)
	}

	// The reply is the GM's ruled one, and the incense is consumed.
	e.dice.face = 99
	reply := e.cast("divination", 4, e.mira)
	if reply.Results[0].Target != "Reply" || reply.Results[0].Outcome != "Take the north road." || len(reply.Dice) != 0 {
		t.Fatalf("reply: %+v", reply)
	}
	if e.scalar(`SELECT COALESCE(SUM(quantity),0)::text FROM items WHERE campaign_id=$1 AND name='Incense' AND (properties->>'value_gp')::int=25`, e.campaign) != "0" {
		t.Fatal("the incense was not consumed")
	}
	// The reply was for one question. The second casting can fail, and still
	// consumes its incense. Augury keeps its own count.
	e.unavailable("divination", 4, "reply the GM has ruled")
	road()
	incense(25)
	e.refill()
	e.dice.face = 10
	none := e.cast("divination", 4, e.mira)
	if !strings.Contains(none.Results[0].Outcome, "no answer comes: this is casting 2 of Divination") || strings.Contains(e.encode(none), "north road") {
		t.Fatalf("no answer: %+v", none)
	}
	if e.scalar(`SELECT COALESCE(SUM(quantity),0)::text FROM items WHERE campaign_id=$1 AND name='Incense' AND (properties->>'value_gp')::int=25`, e.campaign) != "0" {
		t.Fatal("the incense was kept")
	}
	road()
	e.unavailable("divination", 4, "incense")
	e.setStat("srd521_omen", map[string]any{"profile": "omen-v1", "location_id": e.location, "omen": "weal"})
	e.tokens(25)
	e.dice.face = 10
	if first := e.cast("augury", 2, e.mira); first.Results[0].Outcome != "Weal: the results will be good" {
		t.Fatalf("Augury's own count: %+v", first)
	}
	// As a Ritual it takes no slot.
	incense(25)
	e.dice.face = 99
	ritual := e.cast("divination:ritual", 0, e.mira)
	if ritual.SlotsAfter != ritual.SlotsBefore || ritual.TimeAfter-ritual.TimeBefore != 606 {
		t.Fatalf("ritual: %+v", ritual)
	}
}

func TestIntegrationContinualFlame(t *testing.T) {
	e := newCircleEnv(t, "Continual Flame")
	e.entitle("continual-flame")
	e.give(e.mira, "Brass lantern", 1, `{}`)
	e.give(e.mira, "Stack of arrows", 20, `{}`)
	e.unavailable("continual-flame", 2, "ruby dust")
	e.give(e.mira, "Ruby dust", 1, e.encode(map[string]any{"srd521_id": "ruby-dust", "value_gp": 49}))
	e.unavailable("continual-flame", 2, "50 GP or more")
	e.give(e.mira, "Fine ruby dust", 1, e.encode(map[string]any{"srd521_id": "ruby-dust", "value_gp": 50}))
	p := e.prepare(e.spell("continual-flame", 2))
	// Only a single carried object is offered; a stack of twenty arrows is not.
	if !p.Available || len(p.Targets) == 0 || slices.ContainsFunc(p.Targets, func(t game.ActionTarget) bool { return strings.Contains(t.Label, "arrows") }) {
		t.Fatalf("preview: %+v", p)
	}
	lantern := uuid.MustParse(e.scalar(`SELECT id::text FROM items WHERE campaign_id=$1 AND name='Brass lantern'`, e.campaign))
	e.unavailable("continual-flame", 1, "level 2")

	flame := e.cast("continual-flame", 2, lantern)
	if !strings.Contains(flame.Results[0].Outcome, "Bright Light in a 20-foot radius and Dim Light 20 feet beyond it") || !strings.Contains(flame.Results[0].Outcome, "no heat") || !strings.Contains(flame.Results[0].Outcome, "until dispelled") {
		t.Fatalf("flame: %+v", flame)
	}
	if e.scalar(`SELECT properties#>>'{srd521_continual_flame,caster_id}' FROM items WHERE id=$1`, lantern) != e.mira.String() {
		t.Fatal("the flame is not saved on the object")
	}
	// The cheaper dust is not touched: the cast uses the least valuable that
	// qualifies, which is the 50 GP one.
	if e.quantity("Fine ruby dust") != "0" || e.quantity("Ruby dust") != "1" {
		t.Fatalf("dust: fine=%s plain=%s", e.quantity("Fine ruby dust"), e.quantity("Ruby dust"))
	}
	// It has its flame already, and the dust is gone.
	e.refill()
	e.unavailable("continual-flame", 2, "ruby dust")
}
