//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const antimagic = srd521.AntimagicFieldSpell

// maxHP is the caster's saved Hit Point maximum.
func (s sceneTable) maxHP() int {
	s.t.Helper()
	return s.number(`SELECT max_hp FROM player_characters WHERE id=$1`, s.actor)
}

// ac is the Armor Class on the caster's sheet.
func (s sceneTable) ac() int {
	s.t.Helper()
	return s.sheet().Defenses["armor-class"].Value
}

// suffers reports a condition that works on a creature of the fight.
func (s sceneTable) suffers(name, condition string) bool {
	s.t.Helper()
	return s.actor2(s.names[name]).Conditions.Has(condition)
}

// quells reports a creature inside the caster's Antimagic Field: the saved spell lists it,
// and the fight counts it in.
func (s sceneTable) quells(name string) bool {
	s.t.Helper()
	in := s.encounter().Quelled(s.names[name])
	if listed := strings.Contains(s.within(), name); listed != in {
		s.t.Fatalf("%s: the spell has %q inside, the fight says %v", name, s.within(), in)
	}
	return in
}

// The caster of an Antimagic Field gives up its own magic for as long as the field lasts:
// spells, magic items, and the Hit Points that Aid and an amulet gave (#1824, #1826).
func TestIntegrationAntimagicFieldSuppressesItsCaster(t *testing.T) {
	s := travelTable(t, "cleric", antimagic, srd521.AidSpell, srd521.DeathWardSpell, "light", srd521.SacredFlameSpell, srd521.GuidanceSpell)
	max, ac := s.maxHP(), s.ac()
	s.item("Cloak of Protection", `{"srd521_id":"cloak-of-protection","srd521_attuned":true}`, true)
	s.item("Amulet of Health", `{"srd521_id":"amulet-of-health","srd521_attuned":true}`, true)
	potion := s.item("Potion of Healing", `{"srd521_id":"potion-of-healing"}`, false)
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	for _, spell := range []string{srd521.AidSpell, srd521.DeathWardSpell} {
		s.refill()
		s.at(spell, 4, "me", 2)
	}
	if s.maxHP() <= max+15 || s.ac() != ac+1 {
		t.Fatalf("maximum %d, was %d; AC %d, was %d", s.maxHP(), max, s.ac(), ac)
	}
	raised := s.maxHP()

	s.refill()
	p := s.previewIntent(castIntent(antimagic, 8))
	has(t, strings.Join(p.Options, " "), "While it lasts, these do nothing for you: Aid, Amulet of Health, Cloak of Protection and Death Ward.")
	has(t, outcomes(s.trip(antimagic, 8, nil)), "An aura of antimagic reaches 10 feet from the caster")
	if s.maxHP() != max || s.myHP() != max || s.ac() != ac {
		t.Fatalf("%d of %d Hit Points, AC %d", s.myHP(), s.maxHP(), s.ac())
	}
	has(t, s.shownMagic(antimagic), "Antimagic Field (")
	s.mustTell("Suppressed on the caster: Aid, Amulet of Health, Cloak of Protection and Death Ward")

	s.refill()
	for _, spell := range []string{srd521.SacredFlameSpell, srd521.GuidanceSpell, "light"} {
		s.refused(castIntent(spell, 0), srd521.InsideAntimagic)
	}
	s.refused(castIntent(antimagic, 8), srd521.InsideAntimagic)
	s.refused(game.ActionIntent{Kind: srd521.ConsumableUse, ItemID: potion}, srd521.InsideAntimagic)

	has(t, s.does(srd521.EndConcentration), "The Antimagic Field is over, and magic works there again.")
	if s.maxHP() != raised || s.myHP() != max || s.ac() != ac+1 {
		t.Fatalf("%d of %d Hit Points, AC %d", s.myHP(), s.maxHP(), s.ac())
	}
	if s.number(`SELECT CASE WHEN stats ? 'srd521_death_ward' AND NOT stats ? 'srd521_quelled' THEN 1 ELSE 0 END FROM player_characters WHERE id=$1`, s.actor) != 1 {
		t.Fatal("Death Ward is not back")
	}

	// The clock ends the field too, and what ran out inside it stays gone. The amulet's Hit
	// Points come back with the next action.
	s.trip(antimagic, 8, nil)
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_quelled,keys,srd521_aid,expires_at}',to_jsonb($2::int)) WHERE id=$1`, s.actor, s.clock()+600)
	s.passes(3600)
	s.refill()
	s.at(srd521.DeathWardSpell, 4, "me", 2)
	if s.maxHP() != raised-15 || s.ac() != ac+1 || s.concentrationOf() != nil && s.concentrationOf().ExpiresAt > s.clock() {
		t.Fatalf("maximum %d, AC %d, concentration %+v", s.maxHP(), s.ac(), s.concentrationOf())
	}
	if s.shownMagic(antimagic) != "" {
		t.Fatal("the field goes on")
	}
}

// In a fight the field follows its caster. A foe inside it no longer suffers what an ongoing
// spell did to it, and suffers it again outside (#1824, #1826).
func TestIntegrationAntimagicFieldInAFight(t *testing.T) {
	s := travelTable(t, "cleric", antimagic, srd521.BlindnessDeafnessSpell)
	s.against(60, map[string]string{"Bram": "wolf"})
	s.healthy("Bram")
	s.refill()
	s.at(srd521.BlindnessDeafnessSpell+":"+srd521.ConditionBlinded, 2, "Bram", 1)
	if !s.suffers("Bram", srd521.ConditionBlinded) {
		t.Fatal("Bram sees")
	}
	for range 4 {
		if s.feet("Bram") == 5 {
			break
		}
		s.healthy("Bram")
		s.all(1)
	}
	if s.feet("Bram") != 5 || !s.suffers("Bram", srd521.ConditionBlinded) {
		t.Fatalf("Bram is %d feet away and sees", s.feet("Bram"))
	}
	s.trip(antimagic, 8, nil)
	if !s.quells("Bram") || s.suffers("Bram", srd521.ConditionBlinded) {
		t.Fatalf("inside: %s", s.within())
	}
	// It saves against nothing while the field suppresses the spell, and the minute runs on.
	before := len(s.encounter().Afflictions)
	s.healthy("Bram")
	if told := s.all(1); strings.Contains(told, "onstitution") || len(s.encounter().Afflictions) != before {
		t.Fatalf("%s; %+v", told, s.encounter().Afflictions)
	}
	s.featureTable.act(combat.EncounterRetreat, "", uuid.Nil, 1)
	if !s.quells("Bram") || s.suffers("Bram", srd521.ConditionBlinded) {
		t.Fatalf("10 feet away: %s", s.within())
	}
	s.steps(combat.EncounterRetreat, 1)
	if s.quells("Bram") || !s.suffers("Bram", srd521.ConditionBlinded) {
		t.Fatalf("15 feet away: inside %q", s.within())
	}
	// The field goes where its caster goes, and its end frees everybody.
	s.steps(combat.EncounterApproach, 1)
	if !s.quells("Bram") || s.suffers("Bram", srd521.ConditionBlinded) {
		t.Fatalf("approached: inside %q", s.within())
	}
	has(t, s.does(srd521.EndConcentration), "The Antimagic Field is over, and magic works there again.")
	if s.within() != "no barrier" || !s.suffers("Bram", srd521.ConditionBlinded) || s.quells("Bram") {
		t.Fatalf("over: inside %q", s.within())
	}
}

// Nobody inside the field casts a spell, and no foe's spell reaches its caster (#1824). A
// spell that a foe keeps for a better moment works again once the field is over.
func TestIntegrationAntimagicFieldStopsFoesSpells(t *testing.T) {
	s := travelTable(t, "cleric", antimagic)
	s.trip(antimagic, 8, nil)
	if told := s.against(60, map[string]string{"Bram": "cultist-fanatic"}); strings.Contains(told, "Hold Person") {
		t.Fatal(told)
	}
	s.healthy("Bram")
	if told := s.all(2); strings.Contains(told, "Hold Person") {
		t.Fatal(told)
	}
	has(t, s.does(srd521.EndConcentration), "The Antimagic Field is over")
	s.healthy("Bram")
	has(t, s.all(2), "Bram casts Hold Person on")

	healer := travelTable(t, "cleric", antimagic)
	healer.trip(antimagic, 8, nil)
	healer.against(20, map[string]string{"Bram": "priest-acolyte"})
	wound := func() {
		t.Helper()
		healer.healthy()
		healer.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
			healer.exec(`UPDATE npcs SET hp=5 WHERE id=$1`, healer.names["Bram"])
			e.SetHP(healer.names["Bram"], 5)
			return nil
		})
	}
	healer.steps(combat.EncounterApproach, 2)
	for range 2 {
		wound()
		if told := healer.all(2); healer.quells("Bram") && strings.Contains(told, "Healing Word") {
			t.Fatalf("%d feet away: %s", healer.feet("Bram"), told)
		}
	}
	if !healer.quells("Bram") {
		t.Fatalf("Bram is %d feet away", healer.feet("Bram"))
	}
	healer.does(srd521.EndConcentration)
	wound()
	has(t, healer.all(2), "Healing Word")
}

// A Phantom Steed vanishes inside the field, and its rider is on foot. It comes back once
// the field is over (#1826).
func TestIntegrationAntimagicFieldAndAPhantomSteed(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.hold(srd521.PhantomSteedSpell)
	s.hold(antimagic)
	s.exec(`UPDATE player_characters SET stats=stats||'{"srd521_size":"medium"}' WHERE id=$1`, s.actor)
	s.saddles()
	s.meets("Bones")
	s.admit("skeleton", s.names["Bones"], 60, "none")
	s.fight(s.names["Bones"])
	s.healthy("Bones")
	s.mounts("ride")
	s.refill()
	field := s.previewIntent(castIntent(antimagic, 8))
	has(t, s.roll(s.request(field, field.Targets[0].ID)).Narrative, "phantom steed vanishes: it is inside the Antimagic Field.")
	if e := s.encounter(); e.RidingHorse(s.actor) || !e.Winked(s.names["steed"]) {
		t.Fatalf("rides %+v", e.Mount)
	}
	s.refused(mountIntent("ride"), "No eligible Riding Horse")
	s.healthy("Bones")
	s.all(2)
	if bond := s.steed("steed"); bond == nil || bond.Fading {
		t.Fatalf("the steed: %+v", bond)
	}
	has(t, s.does(srd521.EndConcentration), "phantom steed is back", "The Antimagic Field is over")
	has(t, s.mounts("ride"), "steed")
}

// The Hit Points of an Aid leave the fight with the field and come back after it. One that
// runs out during a fight takes them from the fight too.
func TestIntegrationAntimagicFieldAndAidInAFight(t *testing.T) {
	s := travelTable(t, "cleric", antimagic, srd521.AidSpell)
	max := s.maxHP()
	s.at(srd521.AidSpell, 4, "me", 2)
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	s.against(60, map[string]string{"Bram": "zombie"})
	s.healthy("Bram")
	at := func(hp, maximum int) {
		t.Helper()
		if a := s.actor2(s.actor); a.HP != hp || a.MaxHP != maximum || s.myHP() != hp || s.maxHP() != maximum {
			t.Fatalf("the fight has %d of %d, the sheet %d of %d; want %d of %d", a.HP, a.MaxHP, s.myHP(), s.maxHP(), hp, maximum)
		}
	}
	at(max+15, max+15)
	s.trip(antimagic, 8, nil)
	at(max, max)
	has(t, s.does(srd521.EndConcentration), "The Antimagic Field is over")
	at(max, max+15)
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_aid,expires_at}',to_jsonb($2::int)) WHERE id=$1`, s.actor, s.clock()+3)
	s.all(1)
	at(max, max)
}

// A Contingency and a Blink are set aside inside the field, and nobody makes one on another
// plane (#1825, #1826).
func TestIntegrationAntimagicFieldSetsStorySpellsAside(t *testing.T) {
	s := contingencyTable(t, "wizard", antimagic, srd521.BlinkSpell, srd521.StoneskinSpell, srd521.EtherealnessSpell, "mage-armor")
	s.keeps("stoneskin::4")
	s.refill()
	bare := s.ac()
	s.at("mage-armor", 1, "me", 2)
	armored := s.ac()
	if armored <= bare {
		t.Fatalf("AC %d in Mage Armor, %d without", armored, bare)
	}
	s.roll(s.request(s.previewIntent(castIntent(srd521.BlinkSpell, 3)), s.actor))
	kept := strings.Join(s.lasting(), " ")
	p := s.previewIntent(castIntent(antimagic, 8))
	has(t, strings.Join(p.Options, " "), "While it lasts, these do nothing for you: Blink, Contingency and Mage Armor.")
	s.trip(antimagic, 8, nil)
	if got := s.lasting(); len(got) != 1 || got[0] != antimagic || s.ac() != bare {
		t.Fatalf("lasting: %v, AC %d", got, s.ac())
	}
	s.refused(castIntent(setsOff, 0), "")
	has(t, s.does(srd521.EndConcentration), "The Antimagic Field is over")
	if got := strings.Join(s.lasting(), " "); got != kept || s.ac() != armored {
		t.Fatalf("lasting %q, want %q; AC %d", got, kept, s.ac())
	}
	s.trip(srd521.EtherealnessSpell, 7, nil)
	s.refill()
	s.refused(castIntent(antimagic, 8), "Come back from the Ethereal Plane first")
}

// Another character's spells don't reach the caster of a field, and Dispel Magic does
// nothing to it (#1824, #1827).
func TestIntegrationAntimagicFieldOfAnotherCharacter(t *testing.T) {
	s := travelTable(t, "wizard", antimagic, "mage-armor", srd521.DispelMagicLow)
	s.beside("Bram")
	if !s.offers("mage-armor", 1, "Ash") {
		t.Fatalf("%+v", s.previewIntent(castIntent("mage-armor", 1)))
	}
	s.trip(antimagic, 8, nil)
	s.exec(`UPDATE player_characters a SET stats=p.stats FROM player_characters p WHERE a.id=$1 AND p.id=$2`, s.names["Ash"], s.actor)
	s.does(srd521.EndConcentration)
	s.beside("Bram")
	if n := s.number(`SELECT count(*) FROM player_characters WHERE id=$1 AND stats ? 'srd521_quelled'`, s.names["Ash"]); n != 1 {
		t.Fatal("the field of Ash is over too")
	}
	s.refill()
	if s.offers("mage-armor", 1, "Ash") || !s.offers("mage-armor", 1, "me") {
		t.Fatal("a spell reaches Ash inside the field")
	}
	if _, target := s.effect(3, "Antimagic Field"); target != nil {
		t.Fatalf("Dispel Magic reaches the field: %+v", target)
	}
	s.exec(`UPDATE player_characters SET stats=stats-'srd521_quelled' WHERE id=$1`, s.names["Ash"])
	if !s.offers("mage-armor", 1, "Ash") {
		t.Fatal("something else kept the spell from Ash")
	}
}

// Mirror Image and Fire Shield do nothing inside the field, and a lasting curse doesn't
// trouble a foe inside it (#1826).
func TestIntegrationAntimagicFieldAndEffectsOfAFight(t *testing.T) {
	s := travelTable(t, "wizard", antimagic, srd521.MirrorImageSpell, srd521.BestowCurseSpell)
	s.against(60, map[string]string{"Bram": "wolf"})
	s.healthy("Bram")
	s.refill()
	s.roll(s.request(s.previewIntent(castIntent(srd521.MirrorImageSpell, 2)), s.actor))
	for s.feet("Bram") > 5 {
		s.healthy("Bram")
		s.all(1)
	}
	s.healthy("Bram")
	s.refill()
	s.at(srd521.BestowCurseSpell+":"+srd521.BestowCurseAttack, 5, "Bram", 1)
	s.all(1)
	bram := s.names["Bram"]
	if e := s.encounter(); e.MirrorImages(s.actor) != 3 || e.Cursed(bram) != srd521.BestowCurseAttack {
		t.Fatalf("%d images, curse %q", e.MirrorImages(s.actor), e.Cursed(bram))
	}
	s.healthy("Bram")
	s.refill()
	has(t, strings.Join(s.previewIntent(castIntent(antimagic, 8)).Options, " "), "While it lasts, these do nothing for you: Mirror Image.")
	s.trip(antimagic, 8, nil)
	if e := s.encounter(); e.MirrorImages(s.actor) != 0 || e.Cursed(bram) != "" {
		t.Fatalf("inside: %d images, curse %q", e.MirrorImages(s.actor), e.Cursed(bram))
	}
	s.does(srd521.EndConcentration)
	if e := s.encounter(); e.MirrorImages(s.actor) != 3 || e.Cursed(bram) != srd521.BestowCurseAttack {
		t.Fatalf("after: %d images, curse %q", e.MirrorImages(s.actor), e.Cursed(bram))
	}
}
