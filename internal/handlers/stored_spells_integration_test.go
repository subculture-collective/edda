//go:build integration

package handlers_test

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// storedSpell is a spell as a glyph holds it: its ID, or "id:choice".
func storedSpell(entry string) srd521.HeldSpell {
	id, choice, _ := strings.Cut(entry, ":")
	spell, _ := srd521.CohortSpellByID(id)
	h := srd521.HeldSpell{ID: id, Slot: spell.Level, Choice: choice, Modifier: 5}
	if srd521.StoredAsks(id) {
		h.Words = "Leave this place"
	}
	return h
}

// storesInGlyph has the character own one glyph, which holds a spell, besides the magic to
// keep. The tests of casting one are TestIntegrationSpellGlyph and TestIntegrationSpellGlyphAsks.
func (s sceneTable) storesInGlyph(held srd521.HeldSpell, keep ...game.StoryMagic) {
	s.t.Helper()
	_, pc, err := game.ReadActionSnapshot(s.t.Context(), testPool, s.campaign, s.actor, testUserID, false)
	s.must(err)
	s.must(game.SaveStoryMagic(s.t.Context(), testPool, s.campaign, s.actor, append(keep, game.StoryMagic{Cast: uuid.New(), Spell: srd521.GlyphSpell, Choice: srd521.StoredGlyph, Slot: 9, What: "The door", Location: *pc.CurrentLocationID, Place: "The hall", DC: 19,
		Ward: &game.WardRecord{Stored: held.ID, StoredChoice: held.Choice, StoredSlot: held.Slot, StoredWords: held.Words, StoredModifier: held.Modifier}})))
}

// intruder is one creature that sets off the glyph outside a fight.
func (s sceneTable) intruder(name, block string) tools.WardSpring {
	if name == "me" {
		return tools.WardSpring{Spell: "Glyph of Warding", Reason: "the door opens", Character: true}
	}
	return tools.WardSpring{Spell: "Glyph of Warding", Reason: "the door opens", Creatures: []tools.WardedCreature{{NPCID: s.names[name], StatBlock: block}}}
}

// setsOff has a creature set off the glyph outside a fight. Every d20 shows the face, and
// every other die its highest one.
func (s sceneTable) setsOff(held srd521.HeldSpell, plan tools.WardSpring, face int) string {
	s.t.Helper()
	s.storesInGlyph(held)
	tx, err := testPool.Begin(s.t.Context())
	s.must(err)
	defer tx.Rollback(s.t.Context())
	out, err := engine.SpringWard(s.t.Context(), tx, s.campaign, s.actor, plan, d20Dice(face))
	if err != nil {
		s.t.Fatalf("%+v: %v", held, err)
	}
	s.must(tx.Commit(s.t.Context()))
	return strings.Join(out["results"].([]string), " ")
}

// setsOffInFight has a creature of the fight set off the glyph.
func (s sceneTable) setsOffInFight(held srd521.HeldSpell, who string, face int, keep ...game.StoryMagic) (engine.PreparedAction, *engine.TurnResult) {
	s.t.Helper()
	s.storesInGlyph(held, keep...)
	if who == "me" {
		who = s.actor.String()
	}
	spring := castIntent(srd521.GlyphSpell+":"+srd521.StorySpring, 0)
	s.must(s.answer(s.shown(spring).SceneForm, game.SceneAnswers{"what": {"It opens the door"}, "possible": {"yes"}, "who": {who}}))
	p := s.previewIntent(spring)
	if !p.Available {
		s.t.Fatalf("%+v: %s", held, p.Reason)
	}
	request := s.request(p, p.Targets[0].ID)
	return request, s.confirm(request, face)
}

// endsTurn ends the character's turn: every creature takes its own.
func (s sceneTable) endsTurn(face int) string {
	s.t.Helper()
	return s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), face).Narrative
}

// starts returns what puts the fight, the character and Bram back as they are now.
func (s sceneTable) starts() func() {
	s.t.Helper()
	var stats, properties []byte
	var hp, most int
	s.must(testPool.QueryRow(s.t.Context(), `SELECT stats,hp,max_hp FROM player_characters WHERE id=$1`, s.actor).Scan(&stats, &hp, &most))
	s.must(testPool.QueryRow(s.t.Context(), `SELECT properties FROM npcs WHERE id=$1`, s.names["Bram"]).Scan(&properties))
	saved, err := json.Marshal(s.encounter())
	s.must(err)
	return func() {
		s.t.Helper()
		s.exec(`UPDATE player_characters SET stats=$2,hp=$3,max_hp=$4 WHERE id=$1`, s.actor, stats, hp, most)
		s.exec(`UPDATE npcs SET properties=$2,hp=200,alive=true WHERE id=$1`, s.names["Bram"], properties)
		s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
			*e = combat.Encounter{}
			return json.Unmarshal(saved, e)
		})
	}
}

// twosDice shows its number on every d20, and 2 on every other die.
type twosDice int

func (d twosDice) Intn(n int) int {
	if n == 20 {
		return int(d) - 1
	}
	return 1
}

// Every spell that a glyph can hold takes effect on a creature and on the character that
// cast it, whether they save or not, and the glyph keeps a record of whom it holds.
func TestIntegrationGlyphStoresEverySpell(t *testing.T) {
	raw, err := os.ReadFile("../../docs/investigations/issue-277-spell-reconciliation.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Records []struct {
			ID string `json:"id"`
		} `json:"records"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	s := wardTable(t, srd521.GlyphSpell)
	s.exec(`UPDATE npcs SET hp=NULL WHERE id=$1`, s.names["Bram"])
	s.exec(`UPDATE player_characters SET hp=max_hp/2 WHERE id=$1`, s.actor)
	stored := 0
	for _, r := range file.Records {
		id := strings.TrimPrefix(r.ID, "srd-5.2.1:content/spells/")
		if !srd521.GlyphStores(id) {
			continue
		}
		stored++
		choices := []string{""}
		if all := srd521.StoredChoices(id); len(all) > 0 {
			choices = []string{all[0].ID, all[len(all)-1].ID}
		}
		for _, choice := range slices.Compact(choices) {
			held := storedSpell(strings.TrimSuffix(id+":"+choice, ":"))
			s.storesInGlyph(held)
			for _, who := range []string{"Bram", "me"} {
				for _, face := range []int{1, 20} {
					tx, err := testPool.Begin(t.Context())
					s.must(err)
					out, err := engine.SpringWard(t.Context(), tx, s.campaign, s.actor, s.intruder(who, "Guard"), twosDice(face))
					if err != nil {
						t.Errorf("%s:%s, %s, %d: %v", id, choice, who, face, err)
						s.must(tx.Rollback(t.Context()))
						continue
					}
					said := strings.Join(out["results"].([]string), " ")
					if said == "" || strings.Contains(said, "%!") || strings.Contains(said, "  ") || strings.Contains(said, "..") || !strings.HasSuffix(strings.TrimRight(said, "”)"), ".") {
						t.Errorf("%s:%s, %s, %d: %q", id, choice, who, face, said)
					}
					s.must(tx.Rollback(t.Context()))
				}
			}
		}
	}
	if stored < 160 {
		t.Fatalf("a glyph holds %d spells", stored)
	}
}

func TestIntegrationStoredSpellsInAFight(t *testing.T) {
	s := wardTable(t, srd521.GlyphSpell)
	s.against(20, map[string]string{"Bram": "guard"})
	s.sturdy("Bram")
	again := s.starts()
	for _, c := range []struct {
		held string
		// face is what every d20 shows when the glyph goes off, and later what they show on
		// Bram's turn afterwards.
		face, later int
		want, then  string
	}{
		{srd521.HoldPersonSpell, 1, 1, "Bram: fails the Wisdom save: it is Paralyzed for 1 minute", "stays Paralyzed"},
		{srd521.HoldPersonSpell, 1, 20, "it is Paralyzed for 1 minute", "Hold Person ends on it"},
		{srd521.ConjureElementalSpell + ":elemental-water", 1, 1, "fails the Dexterity save and takes 64 Cold damage: it is Restrained for 10 minutes", "against Conjure Elemental (Restrained gives Disadvantage) and takes 32 Cold damage: it is still Restrained."},
		{srd521.ConjureElementalSpell + ":elemental-water", 1, 20, "it is Restrained for 10 minutes", "Conjure Elemental ends on it."},
		{srd521.BlackTentaclesSpell, 1, 1, "fails the Strength save and takes 18 Bludgeoning damage: it is Restrained for 1 minute", "fails the repeated Strength save against Black Tentacles and takes 18 Bludgeoning damage: it is still Restrained."},
		{srd521.HideousLaughterSpell, 1, 1, "it is Incapacitated for 1 minute. It falls Prone and laughs", "Bram fails the repeated Wisdom save; Hideous Laughter holds."},
		{srd521.HideousLaughterSpell, 1, 20, "it is Incapacitated for 1 minute", "Hideous Laughter ends on it."},
		{srd521.SleepSpell, 1, 1, "it is Incapacitated for 1 minute. At the end of its next turn it saves again", "against Sleep: it is Unconscious now."},
		{srd521.SleepSpell, 1, 20, "it is Incapacitated for 1 minute", "against Sleep: it is free."},
		{srd521.FleshToStoneSpell, 1, 1, "it is Restrained for 1 minute. It saves again at the end of each of its turns", "against Flesh to Stone (0 succeeded and 1 failed so far): it is still Restrained."},
		{srd521.FleshToStoneSpell, 20, 1, "succeeds on the Constitution save. Its Speed is 0 until the start of the caster's next turn", "Spear (ranged): miss"},
		{srd521.ContagionSpell + ":wisdom", 1, 20, "takes 88 Necrotic damage: it is Poisoned for 7 days. It has Disadvantage on Wisdom saving throws", "against Contagion (1 succeeded and 0 failed so far): it is still Poisoned."},
		{srd521.BanishmentSpell, 1, 1, "it is Incapacitated for 1 minute. It is gone to a harmless demiplane", "Round 2"},
		{srd521.MazeSpell, 1, 20, "is lost in a maze for 10 minutes", "and escapes. Maze ends, and it is back in the space it left."},
		{srd521.LevitateSpell, 1, 1, "it is held in the air for 10 minutes", "Spear (ranged): miss"},
		{srd521.DominatePersonSpell, 1, 1, "fails the Wisdom save (it is fighting, which gives Advantage): it is Charmed for 1 minute", "Bram protects itself."},
		{srd521.FearSpell, 1, 1, "it is Frightened for 1 minute. It drops what it holds and runs away", "Bram runs away in fear"},
		{srd521.CommandSpell + ":halt", 1, 1, "it is commanded for 6 seconds. The word is Halt", "Bram follows your Command (halt) on this turn."},
		{srd521.ConfusionSpell, 1, 1, "it is confused for 1 minute", "Confusion holds."},
		{srd521.SlowSpell, 1, 1, "it is slowed for 1 minute", "Slow holds."},
		{srd521.WeirdSpell, 1, 1, "takes 100 Psychic damage: it is Frightened for 1 minute", "fails the repeated Wisdom save and takes 50 psychic damage"},
		{srd521.PhantasmalKillerSpell, 20, 1, "succeeds on the Wisdom save and takes 20 Psychic damage", "Spear: miss"},
		{srd521.IrresistibleDanceSpell, 20, 1, "It dances comically until the end of its next turn", "Spear (ranged): miss"},
		{srd521.RayOfEnfeeblementSpell, 20, 1, "It has Disadvantage on its next attack roll", "Disadvantage (Ray of Enfeeblement"},
		{srd521.PowerWordStunSpell, 1, 1, "has too many Hit Points to be Stunned. Its Speed is 0", "Spear (ranged): miss"},
		{srd521.PowerWordKillSpell, 1, 1, "has too many Hit Points to die of it and takes 144 Psychic damage", "Spear: miss"},
		{srd521.AcidArrowSpell, 20, 1, "is hit by the spell attack (31, a Critical Hit) and takes 32 Acid damage; 2d4 more", "Acid Arrow deals 8 more Acid damage."},
		{srd521.AcidArrowSpell, 5, 1, "is hit by the spell attack (16) and takes 16 Acid damage", "Acid Arrow deals 8 more Acid damage."},
		{srd521.VitriolicSphereSpell, 1, 1, "takes 40 Acid damage; 5d4 more Acid damage waits for the end of its next turn", "Vitriolic Sphere deals 20 more Acid damage."},
		{srd521.GuidingBoltSpell, 19, 1, "takes 24 Radiant damage: it is lit up for 6 seconds", "Spear: miss"},
		{srd521.IceKnifeSpell, 19, 1, "is hit by the spell attack (30) and takes 10 Piercing damage; then it succeeds on the Dexterity save", "Spear: miss"},
		{srd521.IceKnifeSpell, 1, 1, "isn't hit by the spell attack (12); then it fails the Dexterity save and takes 12 Cold damage", "Spear: miss"},
		{srd521.ScorchingRaySpell, 19, 1, "takes 12 Fire damage; is hit by the spell attack (30) and takes 12 Fire damage; is hit by the spell attack (30) and takes 12 Fire damage", "Spear: miss"},
		{srd521.MagicMissileSpell, 1, 1, "takes 15 Force damage. All the darts hit it", "Spear: miss"},
		{srd521.GuardianOfFaithSpell, 20, 1, "succeeds on the Dexterity save and takes 10 Radiant damage", "Spear: miss"},
		{srd521.HarmSpell, 1, 1, "takes 84 Necrotic damage; its Hit Point maximum is reduced by", "Spear: miss"},
		{srd521.PolymorphSpell + ":tyrannosaurus-rex", 1, 1, "isn't affected, because that Beast has a higher Challenge Rating than 1/8 allows", "Spear: miss"},
		{srd521.PolymorphSpell + ":rat", 1, 1, "fails the Wisdom save: it becomes a Rat for 1 hour", "miss"},
		{srd521.BefuddlementSpell, 1, 1, "takes 120 Psychic damage: it is befuddled", "Spear: miss"},
		{srd521.DispelMagicLow, 1, 1, "is under no spell that Dispel Magic can end", "Spear: miss"},
		{srd521.CureWoundsSpell, 1, 1, "has all its Hit Points", "Spear: miss"},
		{srd521.HasteSpell, 1, 1, "isn't willing, so the spell does nothing to it", "Spear: miss"},
		{srd521.EnlargeReduceSpell + ":" + srd521.ReduceChoice, 1, 1, "fails the Constitution save: it is under Enlarge/Reduce (Reduce) for 1 minute", "Spear: miss"},
		{srd521.StinkingCloudSpell, 1, 1, "it is Poisoned for 6 seconds. It can't take an action", "Stinking Cloud ends on Bram: its time has run out."},
		{srd521.EarthquakeSpell, 1, 1, "fails the Dexterity save. It falls Prone and loses its Concentration", "Bram stands up from Prone."},
		{srd521.SuggestionSpell, 1, 1, "it is Charmed for 8 hours. It does what was suggested: “Leave this place”", "Round 2"},
	} {
		again()
		_, result := s.setsOffInFight(storedSpell(c.held), "Bram", c.face)
		said := outcomes(receiptAs[srd521.CohortCastReceipt](t, result))
		then := ""
		if e := s.encounter(); e != nil && e.Status == "active" {
			then = s.endsTurn(c.later)
		}
		if !strings.Contains(said, c.want) || !strings.Contains(then, c.then) {
			t.Errorf("%s, %d, %d:\n%s\nwant %s\n%s\nwant %s", c.held, c.face, c.later, said, c.want, then, c.then)
		}
	}
}

// A creature takes a hold of the glyph with it into a fight and out of it again.
func TestIntegrationStoredSpellFollowsIntoAFight(t *testing.T) {
	s := wardTable(t, srd521.GlyphSpell)
	s.exec(`UPDATE npcs SET hp=NULL WHERE id=$1`, s.names["Bram"])
	stands := func(condition string) bool {
		return slices.ContainsFunc(s.encounter().Actors, func(a combat.EncounterActor) bool { return a.ID == s.names["Bram"] && a.Has(condition) })
	}
	has(t, s.setsOff(storedSpell(srd521.HoldMonsterSpell), s.intruder("Bram", "Guard"), 1), "Bram fails the Wisdom save: it is Paralyzed for 1 minute.")
	s.mustTell("Bram is Paralyzed by it for 1 minute more")
	s.against(20, map[string]string{"Bram": "guard"})
	s.sturdy("Bram")
	if !stands(srd521.ConditionParalyzed) {
		t.Fatalf("the hold didn't follow Bram into the fight: %+v", s.encounter().Afflictions)
	}
	has(t, s.endsTurn(1), "Bram fails the repeated Wisdom save and stays Paralyzed.")
	has(t, s.endsTurn(20), "Hold Monster ends on it.")
	if stands(srd521.ConditionParalyzed) || s.holding() != "" {
		t.Fatalf("still held: %q", s.holding())
	}

	// Three failures turn a creature to stone, and it stays stone after the fight.
	s.setsOffInFight(storedSpell(srd521.FleshToStoneSpell), "Bram", 1)
	s.endsTurn(1)
	s.endsTurn(1)
	has(t, s.endsTurn(1), "against Flesh to Stone (0 succeeded and 3 failed so far): it is Petrified now.")
	if !stands(srd521.ConditionPetrified) || stands(srd521.ConditionRestrained) {
		t.Fatalf("%+v", s.encounter().Afflictions)
	}
	s.ends()
	s.mustTell("Bram is Petrified by it")
	if s.holding() != "glyph-of-warding Bram" {
		t.Fatalf("held: %q", s.holding())
	}
}

// Taking damage, a creature that laughs or is dominated saves again.
func TestIntegrationDamageBreaksStoredSpells(t *testing.T) {
	s := wardTable(t, srd521.GlyphSpell, srd521.MagicMissileSpell)
	s.against(20, map[string]string{"Bram": "guard"})
	s.sturdy("Bram")
	again := s.starts()
	for spell, want := range map[string]string{srd521.HideousLaughterSpell: "Hideous Laughter ends on it", srd521.DominatePersonSpell: "Dominate Person ends on it", srd521.HypnoticPatternSpell: "", srd521.CharmPersonSpell: ""} {
		again()
		s.setsOffInFight(storedSpell(spell), "Bram", 1)
		if s.holding() == "" {
			t.Fatalf("%s holds nobody", spell)
		}
		p := s.previewIntent(castIntent(srd521.MagicMissileSpell, 1))
		missiles := s.request(p, uuid.Nil)
		missiles.TargetIDs = slices.Repeat([]uuid.UUID{s.names["Bram"]}, 3)
		result := s.confirm(missiles, 20)
		if !strings.Contains(result.Narrative, want) {
			t.Errorf("%s: %s", spell, result.Narrative)
		}
		if e := s.encounter(); s.holding() != "" || len(e.Afflictions)+len(e.TurnEffects) != 0 {
			t.Errorf("%s still holds %q: %+v, %+v", spell, s.holding(), e.Afflictions, e.TurnEffects)
		}
	}
}

// Setting off a glyph in a fight is one action: replayed it rolls nothing, raced it
// happens once, and a write that fails leaves everything as it was.
func TestIntegrationStoredSpellIsAtomic(t *testing.T) {
	s := wardTable(t, srd521.GlyphSpell)
	s.against(20, map[string]string{"Bram": "guard"})
	s.sturdy("Bram")
	again := s.starts()
	spring := castIntent(srd521.GlyphSpell+":"+srd521.StorySpring, 0)
	ready := func() engine.PreparedAction {
		s.storesInGlyph(storedSpell(srd521.ConjureElementalSpell + ":elemental-water"))
		s.must(s.answer(s.shown(spring).SceneForm, game.SceneAnswers{"what": {"It opens the door"}, "possible": {"yes"}, "who": {"Bram"}}))
		p := s.previewIntent(spring)
		return s.request(p, p.Targets[0].ID)
	}
	dice := []int{8, 8, 8, 8, 8, 8, 8, 8, 1}
	request := ready()
	before := campaignSnapshot(t, s.campaign)
	s.previewIntent(spring)
	if campaignSnapshot(t, s.campaign) != before {
		t.Fatal("a preview changed something")
	}
	s.rollsBack(request, dice, actionStages...)
	s.replays(request, s.roll(request, dice...))
	if s.holding() != "glyph-of-warding Bram" || s.hp(s.names["Bram"]) != 200-64 {
		t.Fatalf("held %q, %d Hit Points", s.holding(), s.hp(s.names["Bram"]))
	}
	again()
	s.races(ready(), dice...)
	if s.holding() != "glyph-of-warding Bram" || s.hp(s.names["Bram"]) != 200-64 {
		t.Fatalf("raced: held %q, %d Hit Points", s.holding(), s.hp(s.names["Bram"]))
	}
}

// The caster of a glyph gets what a beneficial spell in it gives, without concentrating on
// it. Another creature is healed and freed of conditions, and the story tells the rest.
func TestIntegrationStoredGifts(t *testing.T) {
	s := wardTable(t, srd521.GlyphSpell, srd521.BlurSpell)
	s.confirm(s.request(s.previewIntent(castIntent(srd521.BlurSpell, 2)), s.actor), 10)
	blur := s.concentrationOf()
	if blur == nil {
		t.Fatal("no Concentration")
	}
	armor := func() int { return s.sheet().Defenses["armor-class"].Value }
	naked := armor()
	s.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, s.actor)
	for _, c := range []struct {
		held, outcome, tells string
		armor                int
	}{
		{srd521.CureWoundsSpell, "New Wizard regains 19 Hit Points (1 to 20).", "", 0},
		{srd521.MageArmorSpell, "New Wizard has a base Armor Class of 13 plus its Dexterity modifier for 8 hours, until it dons armor.", "", 3},
		{srd521.ShieldOfFaithSpell, "New Wizard is under Shield of Faith for 10 minutes. It has a +2 bonus to Armor Class.", "", 5},
		{srd521.HasteSpell, "New Wizard is under Haste for 1 minute.", "New Wizard is under Haste by it for 1 minute more.", 5},
		{srd521.FlySpell, "New Wizard is under Fly for 10 minutes. It has a Fly Speed of 60 feet and can hover.", "can fly", 5},
		{srd521.GreaterInvisibilitySpell, "New Wizard is under Greater Invisibility for 1 minute. It has the Invisible condition.", "is Invisible", 5},
		{srd521.ProtectionFromEnergySpell + ":fire", "New Wizard is under Protection from Energy (Fire) for 1 hour. It has Resistance to that damage.", "", 5},
		{srd521.DeathWardSpell, "New Wizard is warded for 8 hours: its first drop to 0 Hit Points leaves it at 1", "", 5},
		{srd521.GaseousFormSpell, "New Wizard is under Gaseous Form for 1 hour.", "mist", 5},
	} {
		if got := s.setsOff(storedSpell(c.held), s.intruder("me", ""), 1); !strings.HasPrefix(got, c.outcome) {
			t.Errorf("%s: %q", c.held, got)
		}
		if got := armor(); got != naked+c.armor {
			t.Errorf("%s: Armor Class %d, then %d", c.held, naked, got)
		}
		if got := s.tells(); !strings.Contains(got, c.tells) {
			t.Errorf("%s: the storyteller reads %q", c.held, got)
		}
	}
	if now := s.concentrationOf(); now == nil || now.ID != blur.ID {
		t.Fatalf("Concentration %+v, then %+v", blur, now)
	}
	s.exec(`UPDATE npcs SET hp=1 WHERE id=$1`, s.names["Bram"])
	for _, c := range [][3]string{
		{srd521.CureWoundsSpell, "Bram regains up to 10 Hit Points."},
		{srd521.FlySpell, "Bram is under Fly for 10 minutes, if it is willing. It has a Fly Speed of 60 feet and can hover.", "glyph-of-warding Bram"},
		{srd521.HoldMonsterSpell, "Bram fails the Wisdom save: it is Paralyzed for 1 minute.", "glyph-of-warding Bram"},
	} {
		if got := s.setsOff(storedSpell(c[0]), s.intruder("Bram", "Guard"), 1); got != c[1] || s.holding() != c[2] {
			t.Errorf("%s: %q, holding %q", c[0], got, s.holding())
		}
	}
	if hp := s.hp(s.names["Bram"]); hp != 11 {
		t.Errorf("Bram has %d Hit Points", hp)
	}
	s.passes(601)
	if got := armor(); got != naked+3 {
		t.Errorf("after 10 minutes: Armor Class %d, with Mage Armor %d", got, naked+3)
	}
}

// An area takes in everyone the storyteller names, with one roll of the damage, and the
// character too. Another spell works only on the creature that sets the glyph off.
func TestIntegrationStoredAreas(t *testing.T) {
	s := wardTable(t, srd521.GlyphSpell)
	s.healthy()
	s.exec(`UPDATE npcs SET hp=200 WHERE id=ANY($1)`, []uuid.UUID{s.names["Bram"], s.names["Hound"]})
	both := s.intruder("Bram", "Wight")
	both.Creatures = append(both.Creatures, s.intruder("Hound", "Owlbear").Creatures...)
	both.Character = true
	me := func() int { return s.number(`SELECT hp FROM player_characters WHERE id=$1`, s.actor) }
	hp := me()
	for _, c := range []struct {
		held, outcome string
		face, hurts   int
	}{
		{srd521.FireballSpell, "Bram succeeds on the Dexterity save and takes 24 Fire damage (176 Hit Points left). Hound succeeds on the Dexterity save and takes 24 Fire damage (176 Hit Points left). New Wizard succeeds on the Dexterity save and takes 24 Fire damage.", 20, 24},
		{srd521.IceKnifeSpell, "Bram isn't hit by the spell attack (12); then it fails the Dexterity save and takes 12 Cold damage (164 Hit Points left). Hound fails the Dexterity save and takes 12 Cold damage (164 Hit Points left). New Wizard fails the Dexterity save and takes 12 Cold damage.", 1, 12},
		{srd521.StinkingCloudSpell, "Bram fails the Constitution save, but it is immune to the Poisoned condition. Hound fails the Constitution save: it is Poisoned for 6 seconds. It can't take an action or a Bonus Action that turn. New Wizard fails the Constitution save: it is Poisoned for 6 seconds. It can't take an action or a Bonus Action that turn.", 1, 0},
	} {
		if got := s.setsOff(storedSpell(c.held), both, c.face); got != c.outcome {
			t.Errorf("%s: %q", c.held, got)
		}
		if hp -= c.hurts; me() != hp {
			t.Errorf("%s: the character has %d Hit Points, not %d", c.held, me(), hp)
		}
	}
	if s.holding() != "glyph-of-warding Hound, glyph-of-warding New Wizard" {
		t.Errorf("Stinking Cloud holds %q", s.holding())
	}
	s.storesInGlyph(storedSpell(srd521.HoldMonsterSpell))
	s.wontSpring(both, "Hold Monster affects only one creature at a time; name the one that set it off")
}

// In a fight the caster has the numbers of a beneficial spell too, and an enemy gets nothing
// from one.
func TestIntegrationStoredGiftsInAFight(t *testing.T) {
	s := wardTable(t, srd521.GlyphSpell)
	s.against(20, map[string]string{"Bram": "guard"})
	s.sturdy("Bram")
	s.healthy()
	again := s.starts()
	naked := s.sheet().Defenses["armor-class"].Value
	for _, c := range []struct {
		held, goes, turn string
		armor, movement  int
	}{
		{srd521.HasteSpell, "is under Haste for 1 minute.", "movement: 70 feet", 0, 70},
		{srd521.HeroismSpell, "is under Heroism for 1 minute.", "Heroism: New Wizard has 5 Temporary Hit Points.", 0, 35},
		{srd521.ShieldOfFaithSpell, "is under Shield of Faith for 10 minutes.", "", 2, 35},
		{srd521.InvisibilitySpell, "is under Invisibility for 1 hour.", "Disadvantage (target is Invisible)", 0, 35},
	} {
		_, result := s.setsOffInFight(storedSpell(c.held), "me", 1)
		if e := s.encounter(); !strings.Contains(result.Narrative, c.goes) || e.Budget.Movement != c.movement || !e.Budget.Action {
			t.Errorf("%s: %+v, %s", c.held, e.Budget, result.Narrative)
		}
		if got := s.sheet().Defenses["armor-class"].Value; got != naked+c.armor {
			t.Errorf("%s: Armor Class %d, then %d", c.held, naked, got)
		}
		if got := s.endsTurn(2); !strings.Contains(got, c.turn) {
			t.Errorf("%s: %s", c.held, got)
		}
		again()
	}
	s.setsOffInFight(storedSpell(srd521.HasteSpell), "me", 1)
	last := ""
	for range srd521.EncounterRoundsPerMinute {
		last = s.endsTurn(1)
	}
	if !strings.Contains(last, "Haste ends on New Wizard: a wave of lethargy leaves it Incapacitated") || s.holding() != "" {
		t.Errorf("Haste after a minute, holding %q: %s", s.holding(), last)
	}
	again()
	_, result := s.setsOffInFight(storedSpell(srd521.HasteSpell), "Bram", 1)
	if !strings.Contains(result.Narrative, "Bram: isn't willing, so the spell does nothing to it.") || len(s.encounter().TurnEffects) != 0 {
		t.Errorf("Haste on an enemy: %s", result.Narrative)
	}
}

// Casting a glyph with a spell in it asks for the spell, its option and its words, and uses
// up its slot and its costly component along with the glyph's own.
func TestIntegrationSpellGlyphAsks(t *testing.T) {
	s := wardTable(t, srd521.GlyphSpell, srd521.SuggestionSpell, srd521.StoneskinSpell, srd521.BlindnessDeafnessSpell)
	spell := srd521.GlyphSpell + ":" + srd521.StoredGlyph
	form := func() *game.SceneForm { return s.shown(castIntent(spell, 4)).SceneForm }
	door := func(values game.SceneAnswers) game.SceneAnswers {
		values["what"], values["possible"] = []string{"The door"}, []string{"yes"}
		return values
	}
	field := func(id string) *game.SceneField {
		for _, f := range form().Fields {
			if f.ID == id {
				return &f
			}
		}
		t.Fatalf("the form doesn't ask %s", id)
		return nil
	}
	offered := []string{}
	for _, o := range field("spell").Options {
		offered = append(offered, o.ID)
	}
	for _, want := range []string{"suggestion::2", "suggestion::4", "stoneskin::4", "blindness-deafness:deafened:2"} {
		if !slices.Contains(offered, want) {
			t.Errorf("%s isn't offered: %v", want, offered)
		}
	}
	for _, no := range []string{srd521.GlyphSpell, srd521.WishSpell, srd521.ShieldSpell} {
		if slices.ContainsFunc(offered, func(id string) bool { return strings.HasPrefix(id, no+":") }) {
			t.Errorf("%s is offered", no)
		}
	}
	if words := field("words"); !words.Player || !words.Optional || !strings.Contains(words.Label, "Suggestion") {
		t.Errorf("words: %+v", words)
	}
	s.mustRefuse(form(), door(game.SceneAnswers{"spell": {"suggestion::2"}}), "Say what the stored Suggestion says or shows.")
	dust := func() int {
		return s.number(`SELECT COALESCE(sum(quantity),0) FROM items WHERE player_character_id=$1 AND properties->>'srd521_id'=$2`, s.actor, srd521.RestorationDustID)
	}
	heaps, spent := dust(), s.slotsSpent(4)
	s.ward(spell, 4, door(game.SceneAnswers{"spell": {"stoneskin::4"}}))
	if now := dust(); now != heaps-2 || s.slotsSpent(4) != spent+2 {
		t.Errorf("%d heaps of dust, then %d; %d slots spent, then %d", heaps, now, spent, s.slotsSpent(4))
	}
	s.mustTell("It holds Stoneskin, cast with a level 4 slot. Call spring_ward when a creature sets it off")
	s.setsOffNow("me")
	s.exec(`UPDATE items SET quantity=1 WHERE player_character_id=$1 AND properties->>'srd521_id'=$2`, s.actor, srd521.RestorationDustID)
	s.refill()
	s.must(s.answer(form(), door(game.SceneAnswers{"spell": {"stoneskin::4"}})))
	if p := s.previewIntent(castIntent(spell, 4)); p.Available || p.Reason != "Stoneskin needs diamond dust you own recorded at 100 GP or more besides what the glyph itself uses up." {
		t.Errorf("one heap of dust for two components: %t, %q", p.Available, p.Reason)
	}
	s.ward(spell, 4, door(game.SceneAnswers{"spell": {"suggestion::2"}, "words": {"Go home and lock the door"}}))
	if got := s.setsOffNow("Bram", 1); !strings.Contains(got, "“Go home and lock the door”") {
		t.Errorf("Suggestion: %q", got)
	}
	s.mustTell("It held Suggestion, cast with a level 2 slot. It has gone off, and nothing sets it off again.")
	if got := s.tells(); strings.Contains(got, "Call spring_ward") || strings.Contains(got, "DC to notice") {
		t.Errorf("the storyteller reads %q", got)
	}
}

// setsOffNow has a creature set off the only glyph there is.
func (s sceneTable) setsOffNow(name string, faces ...int) string {
	s.t.Helper()
	block := "Guard"
	if name == "me" {
		block = ""
	}
	out, err := s.springs(s.intruder(name, block), faces...)
	s.must(err)
	return out
}

// A Dispel Magic cast at a creature finds what a glyph holds it with once, at the level of
// the stored spell, and one stored in a second glyph ends it too.
func TestIntegrationStoredDispelMagic(t *testing.T) {
	s := wardTable(t, srd521.GlyphSpell, srd521.DispelMagicLow)
	s.against(20, map[string]string{"Bram": "guard"})
	s.sturdy("Bram")
	hold := srd521.HeldSpell{ID: srd521.HoldMonsterSpell, Slot: 5, Modifier: 5}
	freed := func(how, got, want string) {
		if e := s.encounter(); !strings.Contains(got, want) || s.holding() != "" || len(e.Afflictions) != 0 {
			t.Errorf("%s: holding %q, %+v: %s", how, s.holding(), e.Afflictions, got)
		}
	}
	s.setsOffInFight(hold, "Bram", 1)
	p, _ := s.effect(3, "Bram")
	result := s.confirm(s.request(p, s.names["Bram"]), 20)
	freed("cast", result.Narrative, "Bram: 1 spell effect ended on this target after 1 separate ability check.")
	s.setsOffInFight(hold, "Bram", 1)
	if s.holding() == "" {
		t.Fatal("the glyph holds nobody")
	}
	_, result = s.setsOffInFight(storedSpell(srd521.DispelMagicLow), "Bram", 20, s.storyMagic()...)
	freed("stored", result.Narrative, "Glyph of Warding: Intelligence check total 23: success; Glyph of Warding: ends on Bram.")
}
