package srd521

import (
	"slices"
	"testing"
)

func scrollOf(spell string, level int) ScrollRequest {
	s := ownedItem(SpellScrollID)
	return ScrollRequest{ItemFacts: s, Spell: spell, Level: level, EffectQualified: true}
}

// #1133: any Spell Scroll with Intelligence: a cantrip and level 1 reliably;
// levels 2 to 9 with Intelligence (Arcana) against 10 plus the level.
func TestThiefReadsAnyScroll(t *testing.T) {
	// Intelligence 10 (+0) and no Arcana proficiency: the die is the total.
	sheet := thiefBuild(t, 13).sheet()
	for level := 0; level <= 1; level++ {
		dice := zeroFaces{1}
		r, err := UseScroll(sheet, scrollOf("shield", level), &dice)
		if err != nil || !r.Cast || !r.Consumed || r.Outcome != ScrollCast || r.Check != nil || len(dice) != 1 || r.CastAbility != "intelligence" || r.SlotSpent != 0 {
			t.Errorf("level %d: %v %+v", level, err, r)
		}
	}
	for level, dc := range map[int]int{2: 12, 3: 13, 4: 14, 5: 15, 6: 16, 7: 17, 8: 18, 9: 19} {
		if ThiefScrollCheckDC(level) != dc {
			t.Errorf("level %d DC %d", level, ThiefScrollCheckDC(level))
		}
		// DC - 1 fails and disintegrates the scroll with no effect; DC casts.
		fail, err := UseScroll(sheet, scrollOf("fireball", level), &zeroFaces{dc - 1})
		if err != nil || fail.Cast || fail.Outcome != ScrollDisintegrate || !fail.Consumed || fail.Check == nil || fail.Check.Outcome != "failure" || fail.Check.Skill != "arcana" || fail.Check.Ability != "intelligence" || fail.CheckDC != dc || *fail.Check.DC != dc {
			t.Errorf("level %d fail: %v %+v", level, err, fail)
		}
		ok, err := UseScroll(sheet, scrollOf("fireball", level), &zeroFaces{dc})
		if err != nil || !ok.Cast || ok.Outcome != ScrollCast || !ok.Consumed || ok.Check.Outcome != "success" {
			t.Errorf("level %d success: %v %+v", level, err, ok)
		}
	}
	if ThiefScrollCheckDC(0) != 0 || ThiefScrollCheckDC(1) != 0 || ThiefScrollCheckDC(10) != 0 {
		t.Error("DC outside 2 to 9")
	}
	// Expertise and Reliable Talent apply if the Thief has them.
	f := thiefBuild(t, 13)
	f.build.Skills = append(f.build.Skills, "arcana")
	f.build.Expertise = []string{"arcana", "stealth"}
	rich := f.sheet()
	r, err := UseScroll(rich, scrollOf("fireball", 9), &zeroFaces{3})
	// Intelligence +0, Proficiency +5 doubled, and the die counts as 10: 20 vs DC 19.
	if err != nil || !r.Cast || r.Check.ReliableTalent == nil || r.Check.Total != 10+10 {
		t.Errorf("%v %+v", err, r)
	}
	// It grants no Spellcasting.
	if sheet.Spellcasting != nil {
		t.Error("the Thief gained Spellcasting")
	}
}

// #1142: the printed table, the interrupted casting, the ordinary rules and
// the refusals that come before any roll.
func TestSpellScrollTableAndConsumption(t *testing.T) {
	for level, want := range map[int][2]int{0: {13, 5}, 1: {13, 5}, 2: {13, 5}, 3: {15, 7}, 4: {15, 7}, 5: {17, 9}, 6: {17, 9}, 7: {18, 10}, 8: {18, 10}, 9: {19, 11}} {
		if ScrollSaveDC(level) != want[0] || ScrollAttackBonus(level) != want[1] {
			t.Errorf("level %d: %d %d", level, ScrollSaveDC(level), ScrollAttackBonus(level))
		}
	}
	if ScrollSaveDC(-1) != 0 || ScrollSaveDC(10) != 0 || ScrollAttackBonus(10) != 0 {
		t.Error("table bounds")
	}
	thief := thiefBuild(t, 13).sheet()
	// The Thief supplies Intelligence but the DC and attack stay the scroll's.
	r, err := UseScroll(thief, scrollOf("fireball", 3), &zeroFaces{20})
	if err != nil || r.SaveDC != 15 || r.AttackBonus != 7 || r.CastAbility != "intelligence" {
		t.Errorf("%v %+v", err, r)
	}
	// An interrupted casting rolls nothing and consumes nothing.
	interrupted := scrollOf("fireball", 5)
	interrupted.Interrupted = true
	dice := zeroFaces{1}
	if r, err := UseScroll(thief, interrupted, &dice); err != nil || r.Consumed || r.Cast || r.Outcome != ScrollInterrupted || len(dice) != 1 {
		t.Errorf("%v %+v", err, r)
	}
	// Refusals come before any die.
	foreign, unqualified, noSpell, wrongItem := scrollOf("fireball", 5), scrollOf("fireball", 5), scrollOf("", 5), scrollOf("fireball", 5)
	foreign.Owned, unqualified.EffectQualified, wrongItem.ID = false, false, "potion-of-healing"
	for name, req := range map[string]ScrollRequest{"a foreign scroll": foreign, "an unqualified effect": unqualified, "no spell": noSpell, "another item": wrongItem, "level 10": scrollOf("wish", 10), "level -1": scrollOf("light", -1)} {
		dice := zeroFaces{20}
		if r, err := UseScroll(thief, req, &dice); err == nil || len(dice) != 1 {
			t.Errorf("%s accepted: %+v", name, r)
		}
	}

	// A reader without Use Magic Device needs the spell on its class's list,
	// and a check with its spellcasting ability for a higher level: the spell
	// is removed on a failure, not the scroll destroyed by the Thief rule.
	plain := rogueBuild(t, 3).sheet()
	ordinary := scrollOf("fireball", 5)
	ordinary.OnClassList, ordinary.NormalMax, ordinary.Ability = true, 2, "intelligence"
	if r, err := UseScroll(plain, ordinary, &zeroFaces{14}); err != nil || r.Cast || r.Outcome != ScrollSpellGone || !r.Consumed || r.CheckDC != 15 || r.ThiefReading || r.Check.Skill != "" {
		t.Errorf("%v %+v", err, r)
	}
	if r, err := UseScroll(plain, ordinary, &zeroFaces{15}); err != nil || !r.Cast || r.Outcome != ScrollCast {
		t.Errorf("%v %+v", err, r)
	}
	// A level the reader can normally cast needs no check; one off the list is refused.
	easy := ordinary
	easy.Level, easy.NormalMax = 1, 2
	if r, err := UseScroll(plain, easy, &zeroFaces{1}); err != nil || !r.Cast || r.Check != nil {
		t.Errorf("%v %+v", err, r)
	}
	off, noAbility := ordinary, ordinary
	off.OnClassList, noAbility.Ability = false, ""
	for name, req := range map[string]ScrollRequest{"off the class list": off, "no spellcasting ability": noAbility} {
		if _, err := UseScroll(plain, req, &zeroFaces{20}); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// A Thief below level 13 is an ordinary reader.
	if _, err := UseScroll(thiefBuild(t, 12).sheet(), scrollOf("fireball", 5), &zeroFaces{20}); err == nil {
		t.Error("a level 12 Thief read any scroll")
	}
}

// #1143: an Aid scroll: DC 12, up to three creatures within 30 feet, +5.
func TestAidScroll(t *testing.T) {
	sheet := thiefBuild(t, 13).sheet()
	targets := []AidTarget{{ID: "ally", DistanceFeet: 30, HP: 10, MaxHP: 20}}
	aid := scrollOf(AidSpell, AidScrollLevel)
	r, err := ScrollAid(sheet, aid, targets, "cast-1", "rogue", 100, &zeroFaces{12})
	if err != nil || !r.Scroll.Cast || len(r.Grants) != 1 {
		t.Fatalf("%v %+v", err, r)
	}
	g := r.Grants[0]
	if g.HPBefore != 10 || g.HPAfter != 15 || g.MaxAfter != 25 || g.Gain != 5 || g.Effect.Bonus != 5 || g.Effect.ExpiresAt != 100+8*3600 {
		t.Errorf("%+v", g)
	}
	// 11 fails: the scroll disintegrates and nothing is granted.
	fail, err := ScrollAid(sheet, aid, targets, "cast-2", "rogue", 100, &zeroFaces{11})
	if err != nil || fail.Scroll.Cast || fail.Scroll.Outcome != ScrollDisintegrate || !fail.Scroll.Consumed || len(fail.Grants) != 0 {
		t.Errorf("%v %+v", err, fail)
	}
	// Three creatures work; each keeps its own stored Aid through the shared stacking.
	stored := &AidEffect{CastID: "old", CasterID: "cleric", Bonus: 10, StartedAt: 0, ExpiresAt: 8 * 3600}
	three := []AidTarget{{ID: "a", DistanceFeet: 5, HP: 1, MaxHP: 10}, {ID: "b", DistanceFeet: 30, HP: 5, MaxHP: 5}, {ID: "c", DistanceFeet: 10, HP: 8, MaxHP: 8, Stored: stored}}
	r, err = ScrollAid(sheet, aid, three, "cast-3", "rogue", 100, &zeroFaces{15})
	if err != nil || len(r.Grants) != 3 || r.Grants[0].Gain != 5 || r.Grants[2].Gain != 0 || r.Grants[2].Effect.Bonus != 10 || len(r.Grants[2].Effect.Suppressed) != 1 {
		t.Fatalf("%v %+v", err, r)
	}
	// Four targets, 31 feet, a repeat, a bad HP and the wrong scroll are
	// refused before any die is rolled.
	four := append(slices.Clone(three), AidTarget{ID: "d", DistanceFeet: 5, HP: 1, MaxHP: 1})
	far := []AidTarget{{ID: "a", DistanceFeet: 31, HP: 1, MaxHP: 10}}
	repeat := []AidTarget{{ID: "a", DistanceFeet: 5, HP: 1, MaxHP: 10}, {ID: "a", DistanceFeet: 5, HP: 1, MaxHP: 10}}
	overhealed := []AidTarget{{ID: "a", DistanceFeet: 5, HP: 11, MaxHP: 10}}
	for name, tc := range map[string]struct {
		req     ScrollRequest
		targets []AidTarget
	}{"four targets": {aid, four}, "31 feet": {aid, far}, "a repeated target": {aid, repeat}, "impossible HP": {aid, overhealed}, "no target": {aid, nil}, "a level 3 scroll": {scrollOf(AidSpell, 3), targets}, "another spell": {scrollOf("bless", 2), targets}} {
		dice := zeroFaces{20}
		if r, err := ScrollAid(sheet, tc.req, tc.targets, "cast-4", "rogue", 100, &dice); err == nil || len(dice) != 1 {
			t.Errorf("%s accepted: %+v", name, r)
		}
	}
	if _, err := ScrollAid(sheet, aid, targets, "", "rogue", 100, &zeroFaces{12}); err == nil {
		t.Error("no cast identity")
	}
	// It needs an effect qualified owner, like any scroll.
	unqualified := aid
	unqualified.EffectQualified = false
	if _, err := ScrollAid(sheet, unqualified, targets, "cast-5", "rogue", 100, &zeroFaces{12}); err == nil {
		t.Error("an unqualified Aid read")
	}
}

func visibleSubject(id string, feet int, visible bool) DetectMagicSubject {
	hidden := false
	return DetectMagicSubject{ID: id, Label: id, Facts: DetectMagicFacts{Profile: DetectMagicFactsProfile, Bearer: "object", ActorIDs: []string{"a"}, LocationID: "l", Hidden: &hidden, DistanceFeet: &feet, Barrier: "none", Visible: &visible, Origin: "spell", School: "evocation"}}
}

// #1135: a Detect Magic scroll: Intelligence, concentration, no slot, no Ritual.
func TestDetectMagicScroll(t *testing.T) {
	sheet := thiefBuild(t, 13).sheet()
	scroll := scrollOf(DetectMagicID, 1)
	subjects := []DetectMagicSubject{visibleSubject("sword", 20, true), visibleSubject("ring", 10, false), visibleSubject("far", 40, true)}
	r, err := ScrollDetectMagic(sheet, scroll, subjects, "act-1", 50, &zeroFaces{1})
	if err != nil || !r.Scroll.Cast || r.Scroll.SlotSpent != 0 || r.Ritual || !r.Presence || r.Concentration == nil || r.Concentration.Spell != DetectMagicID || r.Concentration.StartedAt != 50 || r.Concentration.ExpiresAt != 650 || r.Scroll.CastAbility != "intelligence" {
		t.Fatalf("%v %+v", err, r)
	}
	// The study discloses only visible sensed subjects: not an invisible
	// object's aura, not one beyond 30 feet.
	auras, err := StudyScrollDetectMagic(r.Concentration, subjects, 100)
	if err != nil || len(auras) != 1 || auras[0].SubjectID != "sword" {
		t.Errorf("%v %+v", err, auras)
	}
	if _, err := StudyScrollDetectMagic(r.Concentration, subjects, 650); err == nil {
		t.Error("a study after the concentration ended")
	}
	if _, err := StudyScrollDetectMagic(nil, subjects, 100); err == nil {
		t.Error("a study with no concentration")
	}
	// Nothing sensed: presence is false and no claim is made.
	if r, err := ScrollDetectMagic(sheet, scroll, nil, "act-2", 50, &zeroFaces{1}); err != nil || r.Presence || r.Concentration == nil {
		t.Errorf("%v %+v", err, r)
	}
	// An interrupted casting starts no concentration and consumes nothing.
	interrupted := scroll
	interrupted.Interrupted = true
	if r, err := ScrollDetectMagic(sheet, interrupted, subjects, "act-3", 50, nil); err != nil || r.Concentration != nil || r.Scroll.Consumed || r.Presence {
		t.Errorf("%v %+v", err, r)
	}
	if _, err := ScrollDetectMagic(sheet, scrollOf("light", 0), subjects, "act-4", 50, &zeroFaces{1}); err == nil {
		t.Error("another spell accepted")
	}
	if _, err := ScrollDetectMagic(sheet, scroll, subjects, "", 50, &zeroFaces{1}); err == nil {
		t.Error("no action identity")
	}
}
