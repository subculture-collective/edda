//go:build integration

package handlers_test

import (
	"encoding/json"
	"io"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	wish        = srd521.WishSpell
	wishObject  = wish + ":" + srd521.WishObject
	wishReality = wish + ":" + srd521.WishReality
	wishHealth  = wish + ":" + srd521.WishHealth
	wishFire    = wish + ":" + srd521.WishResistance + "fire"
	wishRest    = wish + ":" + srd521.WishRestDay
)

// wished duplicates a spell with the caster's own Wish.
func wished(entry string) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.SpellCast, EntryID: entry, ItemID: game.WishSource}
}

// character is the caster as the server reads them.
func (s sceneTable) character() domain.PlayerCharacter {
	s.t.Helper()
	_, pc, err := game.ReadActionSnapshot(s.t.Context(), testPool, s.campaign, s.actor, testUserID, false)
	s.must(err)
	return pc
}

// stress is what the caster still suffers from Wish, or nil.
func (s sceneTable) stress() *srd521.WishStress {
	s.t.Helper()
	stress, err := srd521.DecodeWishStress([]byte(s.word(`SELECT stats::text FROM player_characters WHERE id=$1`, s.actor)))
	s.must(err)
	return stress
}

// wishes has the caster use a Wish on these creatures, with these dice.
func (s sceneTable) wishes(entry string, names []string, faces ...int) srd521.CohortCastReceipt {
	s.t.Helper()
	s.refill()
	p := s.previewIntent(castIntent(entry, 9))
	if !p.Available || p.MaxTargets < 2 {
		s.t.Fatalf("%s: %+v", entry, p)
	}
	request := s.request(p, uuid.Nil)
	for _, name := range names {
		request.TargetIDs = append(request.TargetIDs, s.names[name])
	}
	return receiptAs[srd521.CohortCastReceipt](s.t, s.roll(request, faces...))
}

// strains has the caster wish for Resistance, whose stress rolls 3 and 4 on 2d4 and this on
// the d100, and gives them their slots and Hit Points back.
func (s sceneTable) strains(loss int) {
	s.t.Helper()
	s.wishes(wishFire, []string{"me"}, 3, 4, loss)
	s.refill()
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
}

// A Wish casts every spell of level 8 or lower that Edda plays without what the spell
// itself needs, for one level 9 slot (#583).
func TestIntegrationWishDuplicatesSpells(t *testing.T)         { wishDuplicates(t, false) }
func TestIntegrationWishDuplicatesSpellsInAFight(t *testing.T) { wishDuplicates(t, true) }

func wishDuplicates(t *testing.T, fight bool) {
	// The caster holds a dagger and a focus and owns no costly component.
	s := newSceneTable(t, "wizard", 4, fight, map[string]int{"near": 5, "far": 20})
	s.hold(wish)
	s.refill()
	if fight {
		s.fight(s.names["near"])
		s.healthy("near", "far")
	}
	spells, err := game.WishSpells(t.Context(), testPool, s.character(), game.WishSource)
	s.must(err)
	cast, refused := 0, map[string][]string{}
	for _, spell := range spells {
		entries := []string{spell.ID}
		for _, c := range spell.Choices {
			entries = append(entries, spell.ID+":"+c.ID)
		}
		if spell.ChoiceRequired {
			entries = entries[1:]
		}
		for _, entry := range entries {
			p := s.previewIntent(wished(entry))
			if !p.Available {
				refused[p.Reason] = append(refused[p.Reason], entry)
				continue
			}
			if !containsCost(p.Costs, "spell-slot-9", 1) || !strings.Contains(strings.Join(p.Options, " "), "Wish duplicates "+spell.Label) || strings.Contains(strings.Join(p.Options, " "), "33 percent") {
				t.Errorf("%s: %+v %q", entry, p.Costs, p.Options)
			}
			said := s.try(p, `(SELECT 1-COALESCE((c.stats#>>'{srd521,features,slots_spent,8}')::int,0) FROM player_characters c WHERE c.id='`+s.actor.String()+`')`)
			if strings.Contains(said, wishStressSays) {
				t.Errorf("%s: %s", entry, said)
			}
			cast++
		}
	}
	for reason, entries := range refused {
		t.Logf("%s: %s", reason, strings.Join(entries, ", "))
	}
	t.Logf("%d duplicates cast", cast)
}

const wishStressSays = "The stress of Wish"

// A Wish makes one nonmagical object, which goes into the inventory when somebody can
// carry it, and puts its caster under stress (#584, #591).
func TestIntegrationWishMakesAnObject(t *testing.T) {
	s := travelTable(t, "wizard", wish, srd521.MagicMissileSpell)
	cast := castIntent(wishObject, 9)
	s.refused(cast, "ask the storyteller whether it can be done")
	form := s.shown(cast).SceneForm
	diamond := words("A flawless diamond")
	diamond["tells"] = []string{"It lies in the grass before you."}
	for item, want := range map[string]string{
		"Cloak of Protection":          "Cloak of Protection is a magic item. A Wish makes only an object without magic.",
		"Potion of Healing":            "A Potion of Healing is a magic item.",
		"a diamond worth 25,001 GP":    "Diamond is a spell component worth",
		"a diamond worth 1,000,000 GP": "Diamond is a spell component worth",
	} {
		diamond["item"] = []string{item}
		s.mustRefuse(form, diamond, want)
	}
	diamond["item"] = []string{"a diamond worth 25,000 GP"}
	s.must(s.answer(form, diamond))
	p := s.previewIntent(cast)
	has(t, strings.Join(p.Options, " "), "You said: “A flawless diamond”. Your inventory then holds: a diamond worth 25,000 GP.", "33 percent chance")
	if !containsCost(p.Costs, "spell-slot-9", 1) || !containsCost(p.Costs, "magic-action", 1) {
		t.Fatalf("%+v", p.Costs)
	}
	strength := s.sheet().Abilities["strength"].Score
	r := s.trip(wishObject, 9, nil, 3, 4, 34)
	has(t, outcomes(r), "“A flawless diamond”: appears. It lies in the grass before you. You take it with you: Diamond", "The stress of Wish: 2d4 (3, 4): your Strength is at most 3 for 7 days; d100 34: you can cast Wish again.")
	if s.left(srd521.RevivifyDiamondID) != 1 || s.number(`SELECT (properties->>'value_gp')::int FROM items WHERE player_character_id=$1 AND properties->>'srd521_id'=$2`, s.actor, srd521.RevivifyDiamondID) != 25000 {
		t.Fatal("no diamond")
	}
	stress := s.stress()
	if stress == nil || !stress.Strained || stress.Lost || stress.StrengthDays != 7 || r.WishStress == nil || strength <= 3 || s.sheet().Abilities["strength"].Score != 3 {
		t.Fatalf("%+v, Strength %d", stress, s.sheet().Abilities["strength"].Score)
	}
	s.mustTell("is hurt by each spell they cast until their next Long Rest, because of the stress of Wish")
	s.mustTell("their Strength is at most 3 for 7 days more")

	// Something too large to carry stands where the storyteller says.
	tower := words("A tower of grey stone")
	tower["tells"] = []string{"It stands on the hill."}
	before := s.number(`SELECT count(*) FROM items WHERE player_character_id=$1`, s.actor)
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	r = s.trip(wishObject, 9, tower, slices.Concat([]int{1, 1, 100}, slices.Repeat([]int{1}, 9))...)
	if got := outcomes(r); strings.Contains(got, "You take it") || s.number(`SELECT count(*) FROM items WHERE player_character_id=$1`, s.actor) != before {
		t.Fatal(got)
	}
	// What no list knows is a thing of the story.
	portrait := words("A portrait of my mother")
	portrait["tells"], portrait["item"] = []string{"She smiles in it."}, []string{"Portrait of Mother"}
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	s.trip(wishObject, 9, portrait, slices.Concat([]int{1, 1, 100}, slices.Repeat([]int{1}, 9))...)
	if s.word(`SELECT description FROM items WHERE player_character_id=$1 AND name='Portrait of Mother'`, s.actor) != "She smiles in it." {
		t.Fatal("no portrait")
	}
}

// A wish for something else is what the storyteller decides, which the player learns only
// from the cast (#590).
func TestIntegrationWishReshapesReality(t *testing.T) {
	s := travelTable(t, "wizard", wish)
	cast := castIntent(wishReality, 9)
	s.refused(cast, "ask the storyteller whether it can be done")
	king := words("The old king never fell ill")
	king["tells"] = []string{"He lives, and he has forgotten his daughter."}
	form := s.shown(cast).SceneForm
	s.mustRefuse(form, king, "How the wish turns out")
	king["outcome"] = []string{"twisted"}
	s.must(s.answer(form, king))
	p := s.previewIntent(cast)
	if text := strings.Join(p.Options, " "); !p.Available || strings.Contains(text, "forgotten") || strings.Contains(text, "didn't foresee") {
		t.Fatalf("the preview tells: %s", text)
	}
	for _, f := range s.shown(cast).SceneForm.Fields {
		if (f.ID == "outcome" || f.ID == "tells") && len(f.Value) > 0 {
			t.Fatalf("the form tells: %+v", f)
		}
	}
	r := s.trip(wishReality, 9, nil, 1, 1, 100)
	has(t, outcomes(r), "“The old king never fell ill”: it comes true with a consequence the caster didn't foresee. He lives, and he has forgotten his daughter.", wishStressSays)
	// The wish is spent: the next one is asked about again.
	s.refill()
	s.refused(cast, "ask the storyteller whether it can be done")
	no := game.SceneAnswers{"what": {"I am a god"}, "possible": {"no"}, "why": {"That would undo the multiverse."}}
	s.must(s.answer(s.shown(cast).SceneForm, no))
	s.refused(cast, "That would undo the multiverse.")
}

// Instant Health heals its caster and those they see, and ends what Greater Restoration
// ends, whatever else is on them (#585).
func TestIntegrationWishHeals(t *testing.T) {
	s := travelTable(t, "wizard", wish)
	s.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, s.actor)
	s.exec(`UPDATE player_characters SET hp=2,stats=stats||$2::jsonb WHERE id=$1`, s.names["Ash"], s.encode(map[string]any{
		"srd521_exhaustion":         map[string]any{"levels": []map[string]any{{"id": "a", "source": "srd-5.2.1:test/source"}, {"id": "b", "source": "srd-5.2.1:test/source"}}},
		srd521.CursesKey:            []srd521.Curse{{ID: "curse-1", Source: srd521.SourceID(srd521.BestowCurseSpell), StartedAt: 1}},
		srd521.AbilityReductionsKey: []srd521.AbilityReduction{{ID: "weak", Source: srd521.WightSource, Ability: "wisdom", Amount: 2}},
	}))
	s.beside("Bram")
	s.exec(`UPDATE npcs SET hp=1 WHERE id=$1`, s.names["Bram"])
	told := outcomes(s.wishes(wishHealth, []string{"Ash", "Bram"}, 1, 1, 100))
	has(t, told, "Exhaustion level 2 to 0", "regains 2 Wisdom", "is freed from every curse", "Bram: has all its Hit Points", wishStressSays)
	if s.myHP() != s.maxHP() || s.hp(s.names["Bram"]) != 4 {
		t.Fatalf("%d of %d Hit Points, Bram %d: %s", s.myHP(), s.maxHP(), s.hp(s.names["Bram"]), told)
	}
	if left := s.word(`SELECT concat_ws(' ',hp=max_hp,stats ? 'srd521_exhaustion',stats ? 'srd521_curses',stats ? 'srd521_ability_reductions') FROM player_characters WHERE id=$1`, s.names["Ash"]); left != "t f f f" {
		t.Fatalf("Ash: %s: %s", left, told)
	}
}

// In a fight the caster and their allies see each other, and a foe is never healed.
func TestIntegrationWishHealsInAFight(t *testing.T) {
	s := travelTable(t, "wizard", wish, srd521.FingerOfDeathSpell)
	s.here("Commoner", 30, "Bram")
	s.at(srd521.FingerOfDeathSpell, 7, "Bram", 1)
	const zombie = "Bram (Zombie)"
	s.named(zombie)
	s.meets("Rex")
	s.against(30, map[string]string{"Rex": "brown-bear"})
	// The zombie is hurt, charmed, and has lost 5 of its Hit Point maximum.
	s.exec(`UPDATE player_characters SET hp=max_hp-9 WHERE id=$1`, s.actor)
	s.exec(`UPDATE npcs SET properties=jsonb_set(properties,ARRAY[$2::text],$3::jsonb) WHERE id=$1`, s.names[zombie], srd521.HPMaxReductionsKey, s.encode([]srd521.HPMaxReduction{{ID: "harm", Source: srd521.SourceID(srd521.HarmSpell), Amount: 5}}))
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		for i := range e.Actors {
			if a := &e.Actors[i]; a.ID == s.names[zombie] {
				a.HP, a.MaxHP = 1, a.MaxHP-5
				a.Conditions.Instances = append(a.Conditions.Instances, srd521.ConditionInstance{ID: "charm", Condition: srd521.ConditionCharmed, Source: "srd-5.2.1:test/source", Creator: s.names["Rex"].String()})
			}
		}
		return nil
	})
	s.refill()
	if s.offers(wishHealth, 9, "Rex") || !s.offers(wishHealth, 9, zombie) {
		t.Fatalf("%+v", s.previewIntent(castIntent(wishHealth, 9)).Targets)
	}
	has(t, outcomes(s.wishes(wishHealth, []string{zombie}, 1, 1, 100)), zombie+": has all its Hit Points; is no longer Charmed; its Hit Point maximum is restored")
	if a := s.actor2(s.names[zombie]); s.myHP() != s.maxHP() || a.HP != 15 || a.MaxHP != 15 || a.Has(srd521.ConditionCharmed) {
		t.Fatalf("%d of %d Hit Points, %+v", s.myHP(), s.maxHP(), a)
	}
}

// Resistance from a Wish stays for good, on each creature that gets it (#586).
func TestIntegrationWishGrantsResistance(t *testing.T) {
	s := travelTable(t, "wizard", wish, srd521.FireBoltSpell)
	s.beside("Bram")
	has(t, outcomes(s.wishes(wishFire, []string{"me", "Ash", "Bram"}, 1, 1, 100)), "Ash: has Resistance to fire damage from now on", "Bram: has Resistance to fire damage from now on")
	for _, name := range []string{"me", "Ash", "Bram"} {
		if got := s.word(`SELECT COALESCE((SELECT stats#>>'{srd521_resistances,0,damage_type}' FROM player_characters WHERE id=$1),(SELECT properties#>>'{srd521_resistances,0,damage_type}' FROM npcs WHERE id=$1),'')`, s.names[name]); got != "fire" {
			t.Fatalf("%s resists %q", name, got)
		}
	}
	// It outlasts rests and days, and goes into a fight.
	s.featureTable.act(srd521.LongRest, "", uuid.Nil)
	s.passes(30 * day)
	if resistances := s.sheet().Resistances; !slices.ContainsFunc(resistances, func(r srd521.ResistanceSource) bool { return r.DamageType == "fire" && r.Name == "Wish" }) {
		t.Fatalf("%+v", resistances)
	}
	s.against(30, map[string]string{"Bram": "commoner"})
	s.healthy("Bram")
	// 4d10 showing 5 each and the Evoker's +3 are 23, halved.
	s.refill()
	s.roll(s.request(s.previewIntent(castIntent(srd521.FireBoltSpell, 0)), s.names["Bram"]), 15, 5, 5, 5, 5)
	if s.hurt("Bram") != 11 {
		t.Fatalf("a Fire Bolt for 23 took %d", s.hurt("Bram"))
	}
}

// Until a Long Rest each spell hurts its caster for its level, whatever protects them, and
// the Strength comes back later (#591).
func TestIntegrationWishStress(t *testing.T) {
	s := travelTable(t, "wizard", wish, srd521.FireballSpell, srd521.FireBoltSpell, srd521.MageArmorSpell, srd521.LightSpell, srd521.LongstriderSpell)
	s.strains(50)
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_resistances}',COALESCE(stats->'srd521_resistances','[]'::jsonb)||$2::jsonb) WHERE id=$1`, s.actor,
		s.encode([]srd521.ResistanceSource{{ID: "test", DamageType: "necrotic", Name: "Test", Origin: "test", Ends: "never"}}))
	hp := s.myHP()
	p := s.previewIntent(castIntent(srd521.MageArmorSpell, 2))
	has(t, strings.Join(p.Options, " "), "casting this deals you 2d10 Necrotic damage, and nothing reduces it")
	r := s.trip(srd521.MageArmorSpell, 2, nil, 4, 7)
	has(t, outcomes(r), "deals you 11 Necrotic damage (2d10), past Resistance and Immunity.")
	if s.myHP() != hp-11 || r.StressDamage == nil || r.StressDamage.Total != 11 {
		t.Fatalf("%d of %d Hit Points", s.myHP(), hp)
	}
	// A cantrip costs nothing, Light included.
	torch := s.item("Torch", `{"srd521_id":"torch"}`, false)
	light := s.previewIntent(castIntent(srd521.LightSpell+":blue", 0))
	if !light.Available || strings.Contains(strings.Join(light.Options, " "), wishStressSays) {
		t.Fatalf("%+v", light)
	}
	s.confirm(s.request(light, torch), 1)
	if s.myHP() != hp-11 {
		t.Fatalf("Light cost %d", hp-11-s.myHP())
	}
	// A second Wish costs 9d10, and its own stress replaces the first.
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	s.refill()
	has(t, strings.Join(s.previewIntent(castIntent(wishFire, 9)).Options, " "), "deals you 9d10 Necrotic")
	s.wishes(wishFire, []string{"me"}, 1, 1, 99, 1, 1, 1, 1, 1, 1, 1, 1, 1)
	if s.myHP() != s.maxHP()-9 || s.stress().LossRoll != 99 {
		t.Fatalf("%d of %d Hit Points, %+v", s.myHP(), s.maxHP(), s.stress())
	}
	// A duplicate is a Wish too, a level 9 spell.
	s.refill()
	has(t, strings.Join(s.previewIntent(wished(srd521.LongstriderSpell)).Options, " "), "deals you 9d10 Necrotic")

	// The Long Rest ends the strain and leaves the weakness.
	s.featureTable.act(srd521.LongRest, "", uuid.Nil)
	if stress := s.stress(); stress == nil || stress.Strained || !stress.Weakened() || s.sheet().Abilities["strength"].Score != 3 {
		t.Fatalf("after a rest: %+v", stress)
	}
	hp = s.myHP()
	s.trip(srd521.MageArmorSpell, 1, nil)
	if s.myHP() != hp {
		t.Fatal("a spell hurts after the rest")
	}
	// A day of light activity takes two off the days that are left.
	if !s.lists(wishRest) {
		t.Fatal("no day of rest")
	}
	now, left := s.clock(), s.stress().RecoversAt
	if p := s.previewIntent(castIntent(wishRest, 0)); !containsCost(p.Costs, "campaign-minute", 24*60) || strings.Contains(strings.Join(p.Options, " "), "33 percent") {
		t.Fatalf("%+v", p)
	}
	has(t, s.follow(wishRest), "2 days are off the time that your Strength stays lowered.")
	if s.clock() != now+day || s.stress().RecoversAt != left-day {
		t.Fatalf("%d seconds passed, %d off", s.clock()-now, left-s.stress().RecoversAt)
	}
	for s.stress() != nil {
		s.follow(wishRest)
	}
	if s.sheet().Abilities["strength"].Score <= 3 || s.lists(wishRest) {
		t.Fatalf("Strength %d", s.sheet().Abilities["strength"].Score)
	}
	s.refused(castIntent(wishRest, 0), "Your Strength isn't lowered by the stress of Wish.")

	// Time alone does it as well.
	s.strains(50)
	s.featureTable.act(srd521.LongRest, "", uuid.Nil)
	s.passes(6*day - 60)
	if s.stress() == nil {
		t.Fatal("the Strength came back too early")
	}
	s.passes(day)
	if s.stress() != nil || s.sheet().Abilities["strength"].Score <= 3 {
		t.Fatalf("after 7 days: %+v", s.stress())
	}
}

// One time in three the caster loses Wish for good (#591).
func TestIntegrationWishIsLost(t *testing.T) {
	s := travelTable(t, "wizard", wish)
	has(t, outcomes(s.wishes(wishFire, []string{"me"}, 3, 4, 33)), "d100 33: you can never cast Wish again.")
	const lost = "You can never cast Wish again."
	check := func() {
		t.Helper()
		s.refill()
		s.refused(castIntent(wishFire, 9), lost)
		s.refused(castIntent(wishObject, 9), lost)
		s.refused(wished(srd521.FireballSpell), lost)
		s.refused(scrollIntent(wishFire, s.scrollOf(wish, 9)), lost)
		s.refused(scrollIntent(srd521.FireballSpell, s.scrollOf(wish, 9)), lost)
		if spells, err := game.WishSpells(t.Context(), testPool, s.character(), game.WishSource); err != nil || len(spells) != 0 {
			t.Fatalf("%d duplicates, %v", len(spells), err)
		}
	}
	check()
	s.featureTable.act(srd521.LongRest, "", uuid.Nil)
	s.passes(10 * day)
	if stress := s.stress(); stress == nil || stress.Strained || stress.Weakened() || !stress.Lost {
		t.Fatalf("%+v", stress)
	}
	check()
	s.mustTell("can never cast Wish again")
}

// A Spell Scroll of Wish does what the spell does. A caster who can't cast level 9 spells
// makes a check first, and a failed one wastes the scroll.
func TestIntegrationWishFromAScroll(t *testing.T) {
	s := travelTable(t, "wizard", srd521.MagicMissileSpell)
	scroll := s.scrollOf(wish, 9)
	slots := s.resources()
	p := s.previewIntent(scrollIntent(srd521.StoneskinSpell, scroll))
	if !p.Available || !containsCost(p.Costs, "item:"+scroll.String(), 1) || len(p.Costs) != 2 {
		t.Fatalf("%+v", p)
	}
	has(t, strings.Join(p.Options, " "), "Wish duplicates Stoneskin at level 4.")
	r := receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, s.actor)))
	if !r.Wished() || r.SlotLevel != 4 || s.stress() != nil || s.resources() != slots || s.concentrationOf() == nil {
		t.Fatalf("%+v", r)
	}
	// Its own uses strain the caster as their own spell would.
	second := s.scrollOf(wish, 9)
	p = s.previewIntent(scrollIntent(wishFire, second))
	request := s.request(p, uuid.Nil)
	request.TargetIDs = []uuid.UUID{s.actor}
	r = receiptAs[srd521.CohortCastReceipt](t, s.roll(request, 3, 4, 50))
	if s.stress() == nil || s.resources() != slots {
		t.Fatalf("%+v", r)
	}

	// A level 5 Wizard needs 19 on an Intelligence check.
	f := newWizardCastTable(t)
	third := f.scrollOf(wish, 9)
	p = f.previewIntent(scrollIntent(srd521.StoneskinSpell, third))
	has(t, strings.Join(p.Options, " "), "Intelligence check, DC 19")
	r = receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(p, f.actor), 18))
	if r.Scroll == nil || r.Scroll.Cast || !r.Scroll.Consumed || len(r.Results) != 0 || f.concentrationOf() != nil {
		t.Fatalf("%+v", r)
	}
}

// Bless and Light, whose castings are their own, can be wished for like any other spell.
func TestIntegrationWishDuplicatesBlessAndLight(t *testing.T) {
	s := travelTable(t, "wizard", wish)
	for _, own := range []bool{true, false} {
		s.refill()
		intent := wished(srd521.BlessSpell)
		if !own {
			intent.ItemID = s.scrollOf(wish, 9)
		}
		p := s.previewIntent(intent)
		if !p.Available || containsCost(p.Costs, "spell-slot-9", 1) != own {
			t.Fatalf("own %v: %+v", own, p)
		}
		has(t, strings.Join(p.Options, " "), "Wish duplicates Bless at level 1.")
		request := s.request(p, uuid.Nil)
		request.TargetIDs = []uuid.UUID{s.actor}
		s.confirm(request, 1)
		if c := s.concentrationOf(); c == nil || c.Spell != srd521.BlessSpell || s.slotsSpent(9) != map[bool]int{true: 1, false: 0}[own] {
			t.Fatalf("own %v: %+v, %d slots", own, c, s.slotsSpent(9))
		}
		s.does(srd521.EndConcentration)

		s.refill()
		torch := s.item("Torch", `{"srd521_id":"torch"}`, false)
		intent.EntryID = srd521.LightSpell + ":blue"
		if !own {
			intent.ItemID = s.scrollOf(wish, 9)
		}
		p = s.previewIntent(intent)
		if !p.Available || containsCost(p.Costs, "spell-slot-9", 1) != own {
			t.Fatalf("own %v: %+v", own, p)
		}
		s.confirm(s.request(p, torch), 1)
		if s.word(`SELECT COALESCE(stats#>>'{srd521,casting,light,item_id}','') FROM player_characters WHERE id=$1`, s.actor) != torch.String() || s.slotsSpent(9) != map[bool]int{true: 1, false: 0}[own] {
			t.Fatalf("own %v: no light, or %d slots", own, s.slotsSpent(9))
		}
	}
	if s.stress() != nil {
		t.Fatal("a duplicate strains")
	}
}

// What a Wish can't do is refused before any roll, and says why.
func TestIntegrationWishRefusals(t *testing.T) {
	s := travelTable(t, "wizard", wish)
	s.refused(wished(srd521.ShieldSpell), "A Wish can't duplicate Shield in Edda.")
	s.refused(wished("meteor-swarm"), "A Wish can't duplicate Meteor Swarm in Edda.")
	s.refused(wished(srd521.FireballSpell+"+quickened-spell"), "Metamagic can't change a spell cast from an item, nor one that a Wish duplicates.")
	s.refused(wished("detect-magic:ritual"), "from an item")
	s.refused(scrollIntent("meteor-swarm", s.scrollOf(wish, 9)), "does not hold Meteor Swarm")
	s.refused(castIntent(wish, 9), "")
	// By day only a Wish casts Create Undead, which finds no corpse here.
	s.passes((day + 12*3600 - s.clock()%day) % day)
	s.refused(scrollIntent(srd521.CreateUndeadSpell, s.scrollOf(srd521.CreateUndeadSpell, 6)), "only at night")
	s.refused(wished(srd521.CreateUndeadSpell), "No eligible known target.")
	s.wishes(wishFire, []string{"me"}, 1, 1, 100)
	s.refused(wished(srd521.FireballSpell), "No level 9 spell slot remains.")
	other := storyMagicTable(t, "druid")
	other.refused(wished(srd521.FireballSpell), "Wish is not available to this caster.")
	if spells, err := game.WishSpells(t.Context(), testPool, other.character(), game.WishSource); err != nil || len(spells) != 0 {
		t.Fatalf("%d duplicates, %v", len(spells), err)
	}
}

// The storyteller can answer what a wish asks. An answer that a Wish can't give goes back to
// them, and a duplicate asks what its spell asks.
func TestIntegrationStorytellerAnswersAWish(t *testing.T) {
	s := travelTable(t, "wizard", wish)
	cast := castIntent(wishObject, 9)
	teller := &sceneTeller{replies: []map[string]any{
		{"possible": "yes", "tells": "It hangs on your shoulders.", "item": "Cloak of Protection"},
		{"possible": "yes", "tells": "It is warm.", "item": "Traveler's Clothes"},
	}}
	s.must(s.asks(teller, s.shown(cast).SceneForm, game.SceneAnswers{"what": {"A warm cloak"}}, ""))
	if len(teller.asked) != 2 || !strings.Contains(teller.question(), "Cloak of Protection is a magic item.") {
		t.Fatalf("asked %d times, last:\n%s", len(teller.asked), teller.question())
	}
	has(t, outcomes(s.trip(wishObject, 9, nil, 1, 1, 100)), "“A warm cloak”: appears. It is warm. You take it with you: Clothes, Traveler’s")

	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	cast = castIntent(wishReality, 9)
	teller = &sceneTeller{replies: []map[string]any{{"possible": "yes", "outcome": "granted", "tells": "The bells ring again."}}}
	s.must(s.asks(teller, s.shown(cast).SceneForm, game.SceneAnswers{"what": {"The siege never happened"}}, ""))
	s.refill()
	has(t, outcomes(s.trip(wishReality, 9, nil, append([]int{1, 1, 100}, slices.Repeat([]int{1}, 9)...)...)), "The bells ring again.")

	// The gate is dust once the storyteller agrees, and the next Wish asks again.
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	s.featureTable.act(srd521.LongRest, "", uuid.Nil)
	cast = wished(srd521.DisintegrateSpell + ":object")
	s.refused(cast, "ask the storyteller whether it can be done")
	teller = &sceneTeller{replies: []map[string]any{{"possible": "yes", "tells": "The gate is gone."}}}
	s.must(s.asks(teller, s.shown(cast).SceneForm, game.SceneAnswers{"what": {"The iron gate"}}, ""))
	r := receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(s.previewIntent(cast), s.actor)))
	has(t, outcomes(r), "The gate is gone.")
	s.refill()
	s.refused(cast, "ask the storyteller whether it can be done")
}

// The clients list what a Wish duplicates, and the terminal names a duplicate after the
// Wish or its scroll.
func TestIntegrationClientsListWishes(t *testing.T) {
	s := travelTable(t, "wizard", wish)
	scroll := s.scrollOf(wish, 9)
	h := &handlers.CharacterHandlers{Queries: statedb.New(testPool), Pool: testPool, Logger: log.New(io.Discard)}
	list := func(user uuid.UUID, query string, want int) (r api.WishSpellsResponse) {
		t.Helper()
		router := chi.NewRouter()
		router.Use(auth.NewNoOpMiddleware(user).Authenticate)
		router.Get("/campaigns/{id}/character/wish-spells", h.GetWishSpells)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest("GET", "/campaigns/"+s.campaign.String()+"/character/wish-spells?"+query, nil))
		if rec.Code != want {
			t.Fatalf("%s: %d %s", query, rec.Code, rec.Body)
		}
		if want == 200 {
			s.must(json.Unmarshal(rec.Body.Bytes(), &r))
		}
		return r
	}
	mine := "actor_id=" + s.actor.String()
	own, held := list(testUserID, mine, 200), list(testUserID, mine+"&item_id="+scroll.String(), 200)
	if own.ItemID != game.WishSource.String() || held.ItemID != scroll.String() || len(own.Spells) < 200 || len(held.Spells) != len(own.Spells) {
		t.Fatalf("%s: %d spells, %s: %d", own.ItemID, len(own.Spells), held.ItemID, len(held.Spells))
	}
	if got := list(testUserID, mine+"&item_id="+s.scrollOf(srd521.FireballSpell, 3).String(), 200); len(got.Spells) != 0 {
		t.Fatalf("a scroll of Fireball duplicates %d spells", len(got.Spells))
	}
	list(testUserID, "", 400)
	list(testUserID, mine+"&item_id=wish", 400)
	list(testUserID, "actor_id="+uuid.NewString(), 404)
	list(uuid.New(), mine, 404)

	for entry, want := range map[string]game.ActionIntent{
		"wish:" + srd521.StoneskinSpell: wished(srd521.StoneskinSpell),
		"wish:light:blue":               wished("light:blue"),
		wishFire:                        castIntent(wishFire, 9),
		"scroll:" + scroll.String() + ":" + srd521.StoneskinSpell:          scrollIntent(srd521.StoneskinSpell, scroll),
		"scroll:" + scroll.String() + ":" + srd521.WishResistance + "fire": scrollIntent(wishFire, scroll),
	} {
		slot := 0
		if want.SlotLevel > 0 {
			slot = want.SlotLevel
		}
		p, err := s.featureEngine().PreviewSpellCohort(engine.WithActor(t.Context(), s.actor), s.campaign, entry, slot)
		if err != nil || !p.Available || p.Intent.EntryID != want.EntryID || p.Intent.ItemID != want.ItemID {
			t.Fatalf("%s: %v, %+v", entry, err, p)
		}
	}
}
