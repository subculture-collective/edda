//go:build integration

package handlers_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// The second wave of Sorcerer and Wizard spells runs through the cohort path
// too, so these tests entitle the isolated Cleric fixture to them. A die shows
// min(face, sides): face 3 rolls a 3 on every die and fails a save, face 20
// passes a save and rolls the highest number on every damage die.

// promoteTo makes Mira a Cleric of level 13 or 15 (spell save DC 16 or 17).
// uuidPattern drops random IDs and revision hashes, which may contain any
// digits, before a receipt is searched for a number it must not disclose.
var uuidPattern = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}|[0-9a-f]{16,}`)

func (e *circleEnv) promoteTo(level int) {
	e.t.Helper()
	hp, xp, slots := 94, 120000, "[4,3,3,3,2,1,1,0,0]"
	switch level {
	case 15:
		hp, xp, slots = 108, 165000, "[4,3,3,3,2,1,1,1,0]"
	case 17:
		hp, xp, slots = 122, 225000, "[4,3,3,3,2,1,1,1,1]"
	}
	e.slots = slots
	e.exec(`UPDATE player_characters SET level=$2,hp=$3,max_hp=$3,experience=$4,stats=jsonb_set(stats,'{srd521,casting,spell_cohort,slots}',$5::jsonb) WHERE id=$1`, e.mira, level, hp, xp, slots)
}

func TestIntegrationDisintegrateAndFingerOfDeath(t *testing.T) {
	e := newCircleEnv(t, "Disintegrate and Finger of Death")
	e.entitle("disintegrate", "finger-of-death")
	e.promoteTo(13)
	ogre := e.creature("Ogre", 200, 40, "none")
	far := e.creature("Distant", 200, 61, "none")

	// A visible creature within 60 feet; one at 61 feet isn't offered.
	p := e.prepare(e.spell("disintegrate", 6))
	if !p.Available || slices.ContainsFunc(p.Targets, func(t game.ActionTarget) bool { return t.ID == far }) || !slices.ContainsFunc(p.Targets, func(t game.ActionTarget) bool { return t.ID == ogre }) {
		t.Fatalf("preview: %+v", p)
	}
	e.unavailable("disintegrate", 5, "level 6")
	e.unavailable("finger-of-death", 6, "level 7")

	// Finger of Death: d20 3 + Constitution 2 fails DC 16: 7d8 (3 each) + 30.
	finger := e.cast("finger-of-death", 7, ogre)
	if finger.Total != 51 || len(finger.Dice) != 7 || e.hp(ogre) != "149" || !strings.Contains(finger.Results[0].Outcome, "fails the Constitution save") || !strings.Contains(finger.Results[0].Outcome, "51 necrotic") {
		t.Fatalf("Finger of Death: %+v hp=%s", finger, e.hp(ogre))
	}
	// A success takes half of 7d8 (8 each) + 30 = 86.
	e.refill()
	e.dice.face = 20
	if ok := e.cast("finger-of-death", 7, ogre); ok.Total != 86 || e.hp(ogre) != "106" || !strings.Contains(ok.Results[0].Outcome, "succeeds on the Constitution save") {
		t.Fatalf("success: %+v hp=%s", ok, e.hp(ogre))
	}

	// Disintegrate: a failed Dexterity save takes 10d6 (3 each) + 40 Force.
	e.refill()
	e.dice.face = 3
	dis := e.cast("disintegrate", 6, ogre)
	if dis.Total != 70 || len(dis.Dice) != 10 || e.hp(ogre) != "36" || !strings.Contains(dis.Results[0].Outcome, "fails the Dexterity save") || strings.Contains(dis.Results[0].Outcome, "dust") {
		t.Fatalf("Disintegrate: %+v hp=%s", dis, e.hp(ogre))
	}
	// A success takes nothing at all.
	e.refill()
	e.dice.face = 20
	if ok := e.cast("disintegrate", 6, ogre); e.hp(ogre) != "36" || !strings.HasSuffix(ok.Results[0].Outcome, "no effect") {
		t.Fatalf("success: %+v hp=%s", ok, e.hp(ogre))
	}
	// A level 7 slot adds 3d6; damage that brings it to 0 leaves only dust.
	e.refill()
	e.dice.face = 3
	up := e.cast("disintegrate", 7, ogre)
	if up.Total != 79 || len(up.Dice) != 13 || e.hp(ogre) != "0" || !strings.Contains(up.Results[0].Outcome, "disintegrates: only fine dust remains") {
		t.Fatalf("slot 7: %+v hp=%s", up, e.hp(ogre))
	}
	if e.scalar(`SELECT alive::text FROM npcs WHERE id=$1`, ogre) != "false" {
		t.Fatal("the creature is still alive")
	}
	// Revivify and Raise Dead need a body.
	if cause := e.scalar(`SELECT properties->'srd521_death'->>'cause' FROM npcs WHERE id=$1`, ogre); cause != srd521.DeathByDust {
		t.Fatalf("it died of %q", cause)
	}
}

func TestIntegrationShatterAndFreezingSphere(t *testing.T) {
	e := newCircleEnv(t, "Shatter and Freezing Sphere")
	e.entitle("shatter", "freezing-sphere")
	e.promoteTo(13)
	a := e.creature("Ghoul A", 200, 40, "none")
	b := e.creature("Ghoul B", 200, 40, "none")
	e.defense(a, "construct", false)
	e.defense(b, "construct", false)

	// Shatter: a 10-foot-radius sphere within 60 feet.
	e.area("shatter", areaOptions{distance: 60, size: 10, creatures: []uuid.UUID{a, b}})
	for name, o := range map[string]areaOptions{
		"61 feet":   {distance: 61, size: 10, creatures: []uuid.UUID{a}},
		"radius 20": {distance: 60, size: 20, creatures: []uuid.UUID{a}},
	} {
		e.area("shatter", o)
		if p := e.prepare(e.spell("shatter", 2)); p.Available {
			t.Fatalf("%s: offered", name)
		}
	}
	e.area("shatter", areaOptions{distance: 60, size: 10, creatures: []uuid.UUID{a, b}})
	// d20 3 + Constitution 2 fails DC 16: 3d8 Thunder (3 each), 4d8 from a level 3 slot.
	shatter := e.cast("shatter", 2, e.mira)
	if shatter.Total != 9 || len(shatter.Dice) != 3 || e.hp(a) != "191" || e.hp(b) != "191" || !strings.Contains(shatter.Results[0].Outcome, "Constitution") || !strings.Contains(shatter.Results[0].Outcome, "thunder") {
		t.Fatalf("Shatter: %+v a=%s", shatter, e.hp(a))
	}
	if up := e.cast("shatter", 3, e.mira); up.Total != 12 || len(up.Dice) != 4 || e.hp(a) != "179" {
		t.Fatalf("slot 3: %+v a=%s", up, e.hp(a))
	}
	// A success takes half of 3d8 (8 each): 12.
	e.refill()
	e.dice.face = 20
	if ok := e.cast("shatter", 2, e.mira); ok.Total != 24 || e.hp(a) != "167" || !strings.Contains(ok.Results[0].Outcome, "succeeds") {
		t.Fatalf("success: %+v a=%s", ok, e.hp(a))
	}

	// Freezing Sphere: a 60-foot-radius sphere within 300 feet; 10d6 Cold.
	e.dice.face = 3
	e.area("freezing-sphere", areaOptions{distance: 301, size: 60, creatures: []uuid.UUID{a}})
	if p := e.prepare(e.spell("freezing-sphere", 6)); p.Available {
		t.Fatal("301 feet offered")
	}
	e.area("freezing-sphere", areaOptions{distance: 300, size: 60, creatures: []uuid.UUID{a, b}})
	freeze := e.cast("freezing-sphere", 6, e.mira)
	if freeze.Total != 30 || len(freeze.Dice) != 10 || e.hp(b) != "137" || !strings.Contains(freeze.Results[0].Outcome, "cold") {
		t.Fatalf("Freezing Sphere: %+v b=%s", freeze, e.hp(b))
	}
	e.refill()
	if up := e.cast("freezing-sphere", 7, e.mira); up.Total != 33 || len(up.Dice) != 11 || e.hp(b) != "104" {
		t.Fatalf("slot 7: %+v b=%s", up, e.hp(b))
	}
}

func TestIntegrationVitriolicSphere(t *testing.T) {
	e := newCircleEnv(t, "Vitriolic Sphere")
	e.entitle("vitriolic-sphere")
	rival := startWaveEncounter(t, e, false)
	e.area("vitriolic-sphere", areaOptions{distance: 150, size: 20, creatures: []uuid.UUID{rival}})
	e.unavailable("vitriolic-sphere", 3, "level 4")

	// d20 3 + Dexterity 1 fails DC 15: 12d4 (3 each) from a level 5 slot now,
	// and 5d4 at the end of its next turn, however high the slot.
	sphere := e.cast("vitriolic-sphere", 5, e.mira)
	if sphere.Total != 36 || len(sphere.Dice) != 12 || e.hp(rival) != "164" || !strings.Contains(sphere.Results[0].Outcome, "5d4 more acid damage waits for the end of its next turn") {
		t.Fatalf("Vitriolic Sphere: %+v hp=%s", sphere, e.hp(rival))
	}
	if d := e.encounter().Delayed; len(d) != 1 || d[0].Spell != "vitriolic-sphere" || d[0].Status != srd521.DelayedPending {
		t.Fatalf("delayed: %+v", d)
	}
	e.refill()
	e.endTurnWith(3)
	if d := e.encounter().Delayed; len(d) != 1 || d[0].Status != srd521.DelayedResolved || len(d[0].Dice) != 5 || d[0].Damage != 15 || !strings.Contains(d[0].Reason, "Vitriolic Sphere deals 15 more Acid damage") || e.hp(rival) != "149" {
		t.Fatalf("later damage: %+v hp=%s", d, e.hp(rival))
	}
	// A success takes half of the first damage (12d4 at 4 each) and nothing later.
	e.dice.face = 20
	if ok := e.cast("vitriolic-sphere", 5, e.mira); ok.Total != 48 || e.hp(rival) != "125" || len(e.encounter().Delayed) != 1 || !strings.Contains(ok.Results[0].Outcome, "succeeds on the Dexterity save") {
		t.Fatalf("success: %+v hp=%s delayed=%+v", ok, e.hp(rival), e.encounter().Delayed)
	}
}

func TestIntegrationSunburst(t *testing.T) {
	e := newCircleEnv(t, "Sunburst")
	e.entitle("sunburst")
	e.promoteTo(15)
	// Outside a fight it is Blinded too, and saves as time passes.
	stray := e.creature("Stray", 200, 100, "none")
	e.area("sunburst", areaOptions{distance: 150, size: 60, creatures: []uuid.UUID{stray}})
	e.unavailable("sunburst", 7, "level 8")
	loose := e.cast("sunburst", 8, e.mira)
	if loose.Total != 36 || len(loose.Dice) != 12 || e.hp(stray) != "164" || !strings.Contains(loose.Results[0].Outcome, "radiant") || !strings.Contains(loose.Results[0].Outcome, "it has the Blinded condition for up to 1 minute and saves again about every 6 seconds of game time") {
		t.Fatalf("outside an encounter: %+v hp=%s", loose, e.hp(stray))
	}

	rival := startWaveEncounter(t, e, false)
	e.refill()
	e.area("sunburst", areaOptions{distance: 150, size: 60, creatures: []uuid.UUID{rival}})
	burst := e.cast("sunburst", 8, e.mira)
	if e.hp(rival) != "164" || !strings.Contains(burst.Results[0].Outcome, "fails the Constitution save") || !strings.Contains(burst.Results[0].Outcome, "blinded condition for up to 1 minute and saves again") || !e.actorOf(rival).HasFromSource(srd521.ConditionBlinded, srd521.SunburstSource) {
		t.Fatalf("Sunburst: %+v hp=%s", burst, e.hp(rival))
	}
	if a := e.encounter().Afflictions; len(a) != 1 || a[0].Ability != "constitution" || a[0].Spell != "sunburst" {
		t.Fatalf("afflictions: %+v", a)
	}
	// A failed save at the end of its turn keeps the spell; a success ends only
	// the spell's own instance.
	turn := e.endTurnWith(3)
	if len(turn.Saves) != 1 || turn.Saves[0].Trigger != "repeat" || turn.Saves[0].Success || !e.actorOf(rival).Has(srd521.ConditionBlinded) {
		t.Fatalf("failed repeat: %+v", turn.Saves)
	}
	turn = e.endTurnWith(20)
	if len(turn.Saves) != 1 || !turn.Saves[0].Success || e.actorOf(rival).Has(srd521.ConditionBlinded) || len(e.encounter().Afflictions) != 0 {
		t.Fatalf("successful repeat: %+v", turn.Saves)
	}
	// A success on the first save takes half and leaves no condition.
	e.refill()
	e.dice.face = 20
	if ok := e.cast("sunburst", 8, e.mira); ok.Total != 72 || e.hp(rival) != "128" || e.actorOf(rival).Has(srd521.ConditionBlinded) || strings.Contains(ok.Results[0].Outcome, "blinded") {
		t.Fatalf("success: %+v hp=%s", ok, e.hp(rival))
	}
}

func TestIntegrationHoldMonster(t *testing.T) {
	e := newCircleEnv(t, "Hold Monster")
	e.entitle("hold-monster")
	e.unavailable("hold-monster", 5, "No eligible known target")
	// Unlike Hold Person, any creature qualifies: the rival isn't ruled Humanoid.
	rival := startWaveEncounter(t, e, false)
	e.unavailable("hold-monster", 4, "level 5")

	held := e.cast("hold-monster", 5, rival)
	if !strings.Contains(held.Results[0].Outcome, "fails the Wisdom save") || !strings.Contains(held.Results[0].Outcome, "Paralyzed condition") || e.concentrating() != "hold-monster" || !e.actorOf(rival).HasFromSource(srd521.ConditionParalyzed, srd521.HoldMonsterSource) {
		t.Fatalf("Hold Monster: %+v", held)
	}
	if len(e.encounter().Afflictions) != 1 || gripOf(e.encounter(), "hold-monster") == nil {
		t.Fatalf("hold: %+v", e.encounter().Afflictions)
	}
	// A failed save at the end of its turn keeps it held; a success ends the
	// spell on it and names Hold Monster.
	turn := e.endTurnWith(3)
	if len(turn.Saves) != 1 || turn.Saves[0].Spell != "hold-monster" || turn.Saves[0].Success || !strings.Contains(turn.Saves[0].Reason, "stays Paralyzed") {
		t.Fatalf("failed repeat: %+v", turn.Saves)
	}
	turn = e.endTurnWith(20)
	if len(turn.Saves) != 1 || !turn.Saves[0].Success || !strings.Contains(turn.Saves[0].Reason, "Hold Monster ends on it") || e.actorOf(rival).Has(srd521.ConditionParalyzed) || gripOf(e.encounter(), "hold-monster") != nil {
		t.Fatalf("successful repeat: %+v", turn.Saves)
	}
	// A level 6 slot takes up to two creatures, and a new concentration ends it.
	e.refill()
	e.dice.face = 3
	if p := e.prepare(e.spell("hold-monster", 6)); p.MaxTargets != 2 {
		t.Fatalf("slot 6: %+v", p)
	}
	e.cast("hold-monster", 6, rival)
	if !e.actorOf(rival).Has(srd521.ConditionParalyzed) {
		t.Fatal("not held at level 6")
	}
	e.endTurnWith(3)
	e.refill()
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_defense,humanoid}','true') WHERE id=$1`, rival)
	e.cast("hold-person", 2, rival)
	if e.concentrating() != "hold-person" {
		t.Fatalf("concentrating on %q", e.concentrating())
	}
}

func TestIntegrationPowerWordStun(t *testing.T) {
	e := newCircleEnv(t, "Power Word Stun")
	e.entitle("power-word-stun")
	e.promoteTo(15)
	e.unavailable("power-word-stun", 8, "No eligible known target")
	rival := startWaveEncounter(t, e, false)
	e.unavailable("power-word-stun", 7, "level 8")

	// More than 150 Hit Points: no save, no Stunned, but Speed 0 until the start
	// of the caster's next turn.
	e.exec(`UPDATE npcs SET hp=151 WHERE id=$1`, rival)
	strong := e.cast("power-word-stun", 8, rival)
	if !strings.Contains(strong.Results[0].Outcome, "not Stunned") || !strings.Contains(strong.Results[0].Outcome, "Speed is 0") || strings.Contains(strong.Results[0].Outcome, "Constitution") || e.actorOf(rival).Has(srd521.ConditionStunned) || e.actorOf(rival).SlowedFeet < 30 || len(e.encounter().Afflictions) != 0 {
		t.Fatalf("151 Hit Points: %+v %+v", strong, e.actorOf(rival))
	}
	e.endTurnWith(3)
	if e.actorOf(rival).SlowedFeet != 0 {
		t.Fatal("the Speed loss outlived the caster's next turn start")
	}

	// 150 Hit Points: Stunned with no save at first.
	e.refill()
	e.exec(`UPDATE npcs SET hp=150 WHERE id=$1`, rival)
	stun := e.cast("power-word-stun", 8, rival)
	if !strings.HasPrefix(stun.Results[0].Outcome, "needs no saving throw: it is Stunned") || !e.actorOf(rival).HasFromSource(srd521.ConditionStunned, srd521.PowerWordStunSource) || strings.Contains(uuidPattern.ReplaceAllString(e.encode(stun), ""), "150") || e.concentrating() != "" {
		t.Fatalf("150 Hit Points: %+v", stun)
	}
	// At the end of its turns it saves Constitution: a failure keeps it, a
	// success ends only this instance.
	turn := e.endTurnWith(3)
	if len(turn.Saves) != 1 || turn.Saves[0].Success || !e.actorOf(rival).Has(srd521.ConditionStunned) {
		t.Fatalf("failed repeat: %+v", turn.Saves)
	}
	turn = e.endTurnWith(20)
	if len(turn.Saves) != 1 || !turn.Saves[0].Success || e.actorOf(rival).Has(srd521.ConditionStunned) || len(e.encounter().Afflictions) != 0 {
		t.Fatalf("successful repeat: %+v", turn.Saves)
	}
}

func TestIntegrationMagicMissile(t *testing.T) {
	e := newCircleEnv(t, "Magic Missile")
	e.entitle("magic-missile")
	a := e.creature("Ghoul A", 200, 40, "none")
	b := e.creature("Ghoul B", 200, 90, "none")
	far := e.creature("Distant", 200, 121, "none")

	p := e.prepare(e.spell("magic-missile", 1))
	if !p.Available || p.MaxTargets != 3 || slices.ContainsFunc(p.Targets, func(t game.ActionTarget) bool { return t.ID == far }) {
		t.Fatalf("preview: %+v", p)
	}
	// One named creature takes every dart: 3 darts of 1d4 + 1 (a 3 shows) = 12.
	one := e.cast("magic-missile", 1, a)
	if one.Total != 12 || len(one.Dice) != 3 || e.hp(a) != "188" || !strings.Contains(one.Results[0].Outcome, "3 darts hit: takes 12 force damage") {
		t.Fatalf("one target: %+v hp=%s", one, e.hp(a))
	}
	// One entry for each dart, repeats allowed: two at A and one at B.
	e.refill()
	split := e.cast("magic-missile", 1, a, b, a)
	if split.Total != 12 || len(split.Results) != 2 || e.hp(a) != "180" || e.hp(b) != "196" || !strings.Contains(split.Results[0].Outcome, "2 darts") || !strings.Contains(split.Results[1].Outcome, "1 dart hit") {
		t.Fatalf("split: %+v a=%s b=%s", split, e.hp(a), e.hp(b))
	}
	// A level 2 slot adds a dart. The number of entries must match the darts.
	e.refill()
	up := e.request(e.spell("magic-missile", 2), a, b, a, b)
	for _, targets := range [][]uuid.UUID{{a, b}, {a, b, a}, {a, b, a, b, a}, {a, far, a, b}, {a, uuid.New(), a, b}} {
		bad := up
		bad.ActionID, bad.TargetIDs = uuid.New(), targets
		e.refused(bad)
	}
	if r := receiptAs[srd521.CohortCastReceipt](t, e.confirm(up)); r.Total != 16 || len(r.Dice) != 4 || e.hp(a) != "172" || e.hp(b) != "188" {
		t.Fatalf("slot 2: %+v a=%s b=%s", r, e.hp(a), e.hp(b))
	}
	// A dart never misses and allows no save, whatever the dice show.
	e.refill()
	e.dice.face = 1
	if r := e.cast("magic-missile", 1, a); r.Total != 6 || strings.Contains(strings.ToLower(e.encode(r)), "save") {
		t.Fatalf("minimum: %+v", r)
	}
}

func TestIntegrationScorchingRay(t *testing.T) {
	e := newCircleEnv(t, "Scorching Ray")
	e.entitle("scorching-ray")
	a := e.creature("Ghoul A", 200, 40, "none")
	b := e.creature("Ghoul B", 200, 90, "none")
	e.unavailable("scorching-ray", 1, "level 2")

	// Each ray is its own attack (d20 3 + 7 misses Armor Class 14); a die of 8
	// hits and rolls 2d6 of 6 each.
	if miss := e.cast("scorching-ray", 2, a); e.hp(a) != "200" || len(miss.Results) != 3 || len(miss.Dice) != 0 || !strings.HasPrefix(miss.Results[2].Outcome, "ray 3: miss") {
		t.Fatalf("misses: %+v hp=%s", miss, e.hp(a))
	}
	e.refill()
	e.dice.face = 8
	hit := e.cast("scorching-ray", 2, a)
	if len(hit.Results) != 3 || len(hit.Dice) != 6 || hit.Total != 36 || e.hp(a) != "164" || !strings.HasPrefix(hit.Results[0].Outcome, "ray 1: hit") || !strings.Contains(hit.Results[1].Outcome, "12 fire damage") {
		t.Fatalf("hits: %+v hp=%s", hit, e.hp(a))
	}
	// Rays may be split: two at A and one at B.
	e.refill()
	split := e.cast("scorching-ray", 2, a, b, a)
	if e.hp(a) != "140" || e.hp(b) != "188" || len(split.Results) != 3 {
		t.Fatalf("split: %+v a=%s b=%s", split, e.hp(a), e.hp(b))
	}
	// A higher slot adds a ray, not damage; the entries must match the rays.
	e.refill()
	four := e.request(e.spell("scorching-ray", 3), a, b, a, b)
	for _, targets := range [][]uuid.UUID{{a, b}, {a, b, a}, {a, b, a, b, a}} {
		bad := four
		bad.ActionID, bad.TargetIDs = uuid.New(), targets
		e.refused(bad)
	}
	if r := receiptAs[srd521.CohortCastReceipt](t, e.confirm(four)); len(r.Results) != 4 || r.Total != 48 || e.hp(b) != "164" {
		t.Fatalf("slot 3: %+v b=%s", r, e.hp(b))
	}
	// A ray at a creature an earlier ray brought down is spent.
	e.refill()
	e.exec(`UPDATE npcs SET hp=20 WHERE id=$1`, b)
	down := e.cast("scorching-ray", 2, b)
	if e.hp(b) != "0" || !strings.Contains(down.Results[2].Outcome, "already down") {
		t.Fatalf("down: %+v hp=%s", down, e.hp(b))
	}
}

func TestIntegrationSorcerousBurst(t *testing.T) {
	e := newCircleEnv(t, "Sorcerous Burst")
	e.entitle("sorcerous-burst")
	rival := e.creature("Ghoul", 200, 40, "none")
	crate := e.object("Crate", 100, true, false)

	// The damage type is a required choice of seven; Force and Radiant aren't.
	e.unavailable("sorcerous-burst", 0, "Choose")
	for _, bad := range []string{"sorcerous-burst:force", "sorcerous-burst:radiant", "sorcerous-burst:necrotic"} {
		if p := e.prepare(e.spell(bad, 0)); p.Available {
			t.Fatalf("%s offered", bad)
		}
	}
	// A creature or an object within 120 feet.
	if p := e.prepare(e.spell("sorcerous-burst:psychic", 0)); !p.Available || !slices.ContainsFunc(p.Targets, func(t game.ActionTarget) bool { return t.ID == rival }) || !slices.ContainsFunc(p.Targets, func(t game.ActionTarget) bool { return t.ID == crate }) {
		t.Fatalf("preview: %+v", p)
	}
	// A miss (d20 3 + 7 against Armor Class 14) does nothing.
	if miss := e.cast("sorcerous-burst:psychic", 0, rival); e.hp(rival) != "200" || len(miss.Dice) != 0 {
		t.Fatalf("miss: %+v", miss)
	}
	// d20 8 hits, and every d8 shows an 8: 3d8 at total level 11, and each 8 may
	// add a d8 until Wisdom +3 extra dice have been added (the fixture's
	// casting modifier): 6 dice of 8 more than 3 dice.
	e.dice.face = 8
	hit := e.cast("sorcerous-burst:psychic", 0, rival)
	if len(hit.Dice) != 6 || hit.Total != 48 || e.hp(rival) != "152" || !strings.Contains(hit.Results[0].Outcome, "48 psychic damage") {
		t.Fatalf("hit: %+v hp=%s", hit, e.hp(rival))
	}
	// A roll below 8 never explodes: d20 7 hits and each d8 shows a 7.
	e.dice.face = 7
	plain := e.cast("sorcerous-burst:acid", 0, rival)
	if len(plain.Dice) != 3 || plain.Total != 21 || e.hp(rival) != "131" || !strings.Contains(plain.Results[0].Outcome, "21 acid damage") {
		t.Fatalf("plain: %+v hp=%s", plain, e.hp(rival))
	}
	// An object takes the damage too.
	e.dice.face = 8
	if obj := e.cast("sorcerous-burst:fire", 0, crate); !strings.Contains(obj.Results[0].Outcome, "48 fire damage") || strings.Contains(obj.Results[0].Outcome, "burning") {
		t.Fatalf("object: %+v", obj)
	}
}

func TestIntegrationBlackTentacles(t *testing.T) {
	e := newCircleEnv(t, "Black Tentacles")
	e.entitle("black-tentacles")
	rival := e.creature("Rival", 200, 5, "none")
	e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',jsonb_build_object('profile','unarmored-fixture-v1','actor_id',$2::text,'distance_feet',5)) WHERE id=$1`, rival, e.mira.String())
	e.area("black-tentacles", areaOptions{distance: 90, size: 20, creatures: []uuid.UUID{rival}})
	// The creature's Strength saving throw must be ruled outside an encounter too.
	e.unavailable("black-tentacles", 4, "can't resolve")
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterStart}, rival))
	if !e.encounter().Active().Player {
		e.action(combat.EncounterEndTurn)
	}
	// The creature's Strength saving throw must be ruled; guessing is refused.
	e.unavailable("black-tentacles", 4, "can't resolve")
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_defense,strength_save_modifier}','2') WHERE id=$1`, rival)
	e.unavailable("black-tentacles", 3, "level 4")
	for name, o := range map[string]areaOptions{
		"too far":   {distance: 91, size: 20, creatures: []uuid.UUID{rival}},
		"too small": {distance: 90, size: 15, creatures: []uuid.UUID{rival}},
	} {
		e.area("black-tentacles", o)
		if p := e.prepare(e.spell("black-tentacles", 4)); p.Available {
			t.Fatalf("%s offered", name)
		}
	}
	e.area("black-tentacles", areaOptions{distance: 90, size: 20, creatures: []uuid.UUID{rival}})

	// A success (d20 20 + 2) takes nothing and restrains nothing, but the
	// ground is still Difficult Terrain.
	e.dice.face = 20
	saved := e.cast("black-tentacles", 4, e.mira)
	if e.hp(rival) != "200" || len(e.actorOf(rival).Instances) != 0 || strings.Contains(e.encode(saved), "DC") || !strings.Contains(saved.Results[0].Outcome, "succeeds on the Strength save") {
		t.Fatalf("success: %+v", saved)
	}
	if z := e.encounter().Zone; z == nil || z.Spell != "black-tentacles" || !z.Rule().Difficult || !slices.Equal(z.Members, []uuid.UUID{rival}) || e.concentrating() != "black-tentacles" {
		t.Fatalf("zone: %+v", e.encounter().Zone)
	}
	e.action(srd521.EndConcentration)
	e.refill()
	e.endTurnWith(3)

	// A failure (3 + 2 = 5): 3d6 (3 each) Bludgeoning now and Restrained.
	e.dice.face = 3
	held := e.cast("black-tentacles", 4, e.mira)
	instances := e.actorOf(rival).Instances
	if e.hp(rival) != "191" || len(instances) != 1 || instances[0].Condition != srd521.ConditionRestrained || instances[0].Source != srd521.BlackTentaclesSource || !strings.Contains(held.Results[0].Outcome, "takes 9 bludgeoning damage") || !strings.Contains(held.Results[0].Outcome, "Restrained condition until the spell ends") {
		t.Fatalf("held: %+v hp=%s instances=%+v", held, e.hp(rival), instances)
	}
	// It saves again at the end of its turn, once, and takes the damage again
	// on a failure; it stays restrained by the one instance.
	turn := e.endTurnWith(3)
	if len(turn.Saves) != 1 || turn.Saves[0].Trigger != "turn-end" || turn.Saves[0].Success || turn.Saves[0].Damage != 9 || e.hp(rival) != "182" || len(e.actorOf(rival).Instances) != 1 {
		t.Fatalf("turn end: %+v hp=%s", turn.Saves, e.hp(rival))
	}
	turn = e.endTurnWith(20)
	if len(turn.Saves) != 1 || !turn.Saves[0].Success || e.hp(rival) != "182" || len(e.actorOf(rival).Instances) != 1 {
		t.Fatalf("success at turn end: %+v hp=%s", turn.Saves, e.hp(rival))
	}
	// A creature the tentacles hold breaks free with Strength (Athletics) against
	// the caster's save DC, which stays hidden: the caster, held here, tries.
	e.mutateEncounter(func(enc *combat.Encounter) {
		for i := range enc.Actors {
			if enc.Actors[i].ID == e.mira {
				enc.Actors[i].Instances = append(enc.Actors[i].Instances, srd521.ConditionInstance{ID: "black-tentacles:" + enc.Zone.CastID, Condition: srd521.ConditionRestrained, Source: srd521.BlackTentaclesSource})
			}
		}
	})
	escape := game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterEscape, Skill: "athletics"}
	e.dice.face = 3
	if failed := receiptAs[engine.EscapeReceipt](t, e.confirm(e.request(escape))); failed.Escaped || failed.Check.DC != nil || !e.actorOf(e.mira).Has(srd521.ConditionRestrained) {
		t.Fatalf("failed escape: %+v", failed)
	}
	e.endTurnWith(3)
	e.dice.face = 20
	if freed := receiptAs[engine.EscapeReceipt](t, e.confirm(e.request(escape))); !freed.Escaped || e.actorOf(e.mira).Has(srd521.ConditionRestrained) {
		t.Fatalf("escape: %+v", freed)
	}
	e.dice.face = 3
	// The tentacles disappear with the spell.
	e.action(srd521.EndConcentration)
	if e.encounter().Zone != nil || len(e.actorOf(rival).Instances) != 0 {
		t.Fatalf("after the spell: zone=%+v instances=%+v", e.encounter().Zone, e.actorOf(rival).Instances)
	}
}

// A Staggering Blow's Disadvantage reaches a spell's creature save through the
// shared saver, and the next save spends it.
func TestIntegrationStaggeringBlowGivesASpellSaveDisadvantage(t *testing.T) {
	e := newCircleEnv(t, "Staggering Blow spell save")
	e.entitle("disintegrate")
	e.promoteTo(13)
	rival := startWaveEncounter(t, e, false)
	e.mutateEncounter(func(enc *combat.Encounter) {
		for i := range enc.Actors {
			if enc.Actors[i].ID == rival {
				enc.Actors[i].StaggeredSave = true
			}
		}
	})
	// Ten damage dice, then the Dexterity save's two d20s: 20 and 1 keep the
	// 1, which fails; a single d20 of 20 would have passed.
	e.dice.queue = append(slices.Repeat([]int{3}, 10), 20, 1)
	dis := e.cast("disintegrate", 6, rival)
	if !strings.Contains(dis.Results[0].Outcome, "fails the Dexterity save") || e.actorOf(rival).StaggeredSave {
		t.Fatalf("staggered: %+v %+v", dis.Results, e.actorOf(rival))
	}
}
