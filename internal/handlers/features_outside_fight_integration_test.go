//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const dying = `{"srd521_conditions":{"unconscious":true,"prone":true},"srd521_death_saves":{"failures":2}}`

// invokes confirms a class feature and returns what the player reads.
func (s sceneTable) invokes(kind, entry, name string, faces ...int) string {
	s.t.Helper()
	target := uuid.Nil
	if name != "" {
		target = s.names[name]
	}
	p := s.offered(game.ActionIntent{Kind: kind, EntryID: entry})
	if !p.Available {
		s.t.Fatalf("%s %s: %s", kind, entry, p.Reason)
	}
	result := s.featureTable.act(kind, entry, target, faces...)
	playerText(s.t, result.Narrative)
	if e := s.number(`SELECT COUNT(*) FROM session_logs WHERE campaign_id=$1 AND tool_calls::text LIKE '%"gathered"%'`, s.campaign); e != 0 {
		s.t.Fatal("the gathering was saved")
	}
	return result.Narrative
}

// choices are the labels a preview offers.
func (s sceneTable) choices(kind, entry string) map[string]string {
	s.t.Helper()
	out := map[string]string{}
	for _, c := range s.offered(game.ActionIntent{Kind: kind, EntryID: entry}).Choices {
		out[c.Label] = c.EntryID
	}
	return out
}

func (s sceneTable) spent(resource string) string {
	return s.featureTable.resources(s.sheet())[resource]
}

// A Paladin's hands heal whoever is close enough to touch, a dying companion too, and end
// conditions, with no fight anywhere.
func TestIntegrationLayOnHandsOutsideAFight(t *testing.T) {
	s := newSceneTable(t, "paladin", 10, false, nil)
	s.party("Ash", 0, 40)
	s.exec(`UPDATE player_characters SET stats=stats||$2::jsonb WHERE id=$1`, s.names["Ash"], dying)
	s.meets("Bram", "Mara")
	s.exec(`UPDATE player_characters SET hp=max_hp-30 WHERE id=$1`, s.actor)

	// Until the storyteller says who is near, the hands reach only the Paladin, and the
	// owner sees the question.
	touch := s.layOnHands("heal-5")
	if p := s.offered(touch); !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != s.actor || p.SceneForm == nil || p.SceneForm.Spell != game.SceneCompany || p.TargetChoice != game.TargetRequired {
		t.Fatalf("alone: %+v", p)
	}
	has(t, s.invokes(combat.EncounterLayOnHands, "heal-max", "me"), "you spend 30 pool points (100 to 70 left) and regain 30 HP")

	s.near(5, "Ash", "Bram", "Mara")
	s.exec(`UPDATE npcs SET hp=10,properties=properties||$2::jsonb WHERE id=$1`, s.names["Bram"], `{"srd521_conditions":{"instances":[{"id":"fear","condition":"frightened","source":"srd-5.2.1:content/spells/fear","creator":"`+s.names["Mara"].String()+`"},{"id":"dark","condition":"blinded","source":"srd-5.2.1:content/spells/blindness-deafness"}]}}`)
	// The healing wakes the dying character.
	has(t, s.invokes(combat.EncounterLayOnHands, "heal-5", "Ash"), "you spend 5 pool points (70 to 65 left)", "Ash regains 5 Hit Points")
	if hp := s.number(`SELECT hp FROM player_characters WHERE id=$1`, s.names["Ash"]); hp != 5 {
		t.Fatalf("Ash has %d Hit Points", hp)
	}
	if n := s.number(`SELECT COUNT(*) FROM player_characters WHERE id=$1 AND (stats#>>'{srd521_conditions,unconscious}'='true' OR stats ? 'srd521_death_saves' AND stats#>>'{srd521_death_saves,failures}'='2')`, s.names["Ash"]); n != 0 {
		t.Fatal("Ash is still dying")
	}

	// The preview offers other amounts, and each condition of someone within reach.
	more := s.choices(combat.EncounterLayOnHands, "heal-5")
	entry := more["Also end Frightened (5 points): Bram"]
	if entry == "" || more["Also end Blinded (5 points): Bram"] == "" || more["Heal 65 Hit Points"] == "" || more["Heal 70 Hit Points"] != "" {
		t.Fatalf("choices: %v", more)
	}
	entry = s.choices(combat.EncounterLayOnHands, entry)["Also end Blinded (5 points): Bram"]
	has(t, s.invokes(combat.EncounterLayOnHands, entry, "Bram"), "you spend 15 pool points (65 to 50 left)", "Bram regains up to 5 Hit Points", "ends 2 condition")
	if hp := s.hp(s.names["Bram"]); hp != 15 {
		t.Fatalf("Bram has %d Hit Points", hp)
	}
	if n := s.number(`SELECT COUNT(*) FROM npcs WHERE id=$1 AND properties ? 'srd521_conditions'`, s.names["Bram"]); n != 0 {
		t.Fatal("Bram still has a condition")
	}
	// Conditions can go without any healing, on the Paladin itself too.
	s.conditions(`{"instances":[{"id":"venom","condition":"poisoned","source":"srd-5.2.1:content/monsters/giant-spider"}]}`)
	has(t, s.invokes(combat.EncounterLayOnHands, "poison", "me"), "Poisoned condition is removed")
	if n := s.number(`SELECT COUNT(*) FROM player_characters WHERE id=$1 AND stats::text LIKE '%"venom"%'`, s.actor); n != 0 {
		t.Fatal("still Poisoned")
	}

	// Ten feet away nobody can be touched, and a stale confirmation is refused.
	s.exec(`UPDATE npcs SET hp=10 WHERE id=$1`, s.names["Bram"])
	stale := s.request(s.previewIntent(touch), s.names["Bram"])
	s.near(10, "Ash", "Bram", "Mara")
	if p := s.offered(touch); slices.ContainsFunc(p.Targets, func(o game.ActionTarget) bool { return o.ID == s.names["Bram"] && o.UnavailableReason == "" }) {
		t.Fatalf("ten feet: %+v", p.Targets)
	}
	if _, err := s.featureEngine().ConfirmAction(t.Context(), s.campaign, stale); err == nil {
		t.Fatal("touched somebody who had stepped away")
	}
}

// Divine Sense lasts 10 minutes. Outside a fight the storyteller says what there is.
func TestIntegrationDivineSenseOutsideAFight(t *testing.T) {
	s := newSceneTable(t, "paladin", 10, false, nil)
	sense, look := channel(srd521.ChannelDivineSense), channel(srd521.DivineSenseLook)
	subject := game.SceneSubject{Spell: game.SceneDivineSense}
	p := s.offered(sense)
	if p.Available || !strings.Contains(p.Reason, "storyteller has to say first") || p.SceneForm == nil || p.SceneForm.SceneSubject != subject || !p.SceneForm.Needed {
		t.Fatalf("before the answer: %+v", p)
	}
	s.refused(look, "has ended")
	before := s.spent(srd521.FeatureChannelDivinity)
	s.must(s.answer(s.form(subject), game.SceneAnswers{"beings": {"a Fiend behind the east wall."}, "hallowed": {"the altar is desecrated"}}))
	has(t, s.invokes(combat.EncounterChannelDivinity, srd521.ChannelDivineSense, ""), "for 10 minutes", "a Fiend behind the east wall. Consecrated or desecrated: the altar is desecrated.")
	left := s.spent(srd521.FeatureChannelDivinity)
	if left == before {
		t.Fatalf("no use spent: %s", left)
	}
	s.mustTell("senses every Celestial, Fiend and Undead within 60 feet")
	offers := func() bool {
		return slices.ContainsFunc(s.sheet().ClassActions, func(a srd521.ClassAction) bool { return a.EntryID == srd521.DivineSenseLook })
	}
	if !offers() || !srd521.SensesDivinely(s.sheet()) {
		t.Fatal("the sheet doesn't show the live sense")
	}

	// The answer was for that look. Looking again asks anew and costs nothing.
	if p := s.offered(look); p.Available || len(p.Costs) != 0 && p.Costs[0].Amount != 0 {
		t.Fatalf("a second look without an answer: %+v", p)
	}
	s.must(s.answer(s.form(subject), game.SceneAnswers{}))
	has(t, s.invokes(combat.EncounterChannelDivinity, srd521.DivineSenseLook, ""), "look again", "no Celestial, Fiend or Undead is within 60 feet. Nothing here has been consecrated or desecrated.")
	if s.spent(srd521.FeatureChannelDivinity) != left {
		t.Fatal("a second look spent a use")
	}

	// It ends when the Paladin is Incapacitated.
	tx, err := testPool.Begin(t.Context())
	s.must(err)
	_, err = engine.ApplyConditionInstance(t.Context(), tx, s.campaign, s.actor, nil, srd521.ConditionInstance{ID: "held", Condition: srd521.ConditionParalyzed, Source: "srd-5.2.1:content/spells/hold-person"}, nil)
	s.must(err)
	s.must(tx.Commit(t.Context()))
	if offers() || strings.Contains(s.tells(), "senses every Celestial") {
		t.Fatal("the sense outlasted being Paralyzed")
	}

	// And after 10 minutes.
	s.conditions(`{}`)
	s.must(s.answer(s.form(subject), game.SceneAnswers{}))
	s.invokes(combat.EncounterChannelDivinity, srd521.ChannelDivineSense, "")
	s.passes(540)
	if !offers() {
		t.Fatal("ended early")
	}
	s.passes(60)
	if offers() {
		t.Fatal("lasted too long")
	}
	s.refused(look, "has ended")
}

// A Sacred Weapon shines, stays imbued while its Paladin carries it, and ends at will. A
// Holy Nimbus begun before a fight is sunlight on the foes in the aura.
func TestIntegrationSacredWeaponAndHolyNimbusAroundAFight(t *testing.T) {
	s := newSceneTable(t, "paladin", 10, false, nil)
	s.meets("Bram")
	var sword uuid.UUID
	s.must(testPool.QueryRow(t.Context(), `SELECT id FROM items WHERE player_character_id=$1 AND name='Longsword'`, s.actor).Scan(&sword))
	s.exec(`UPDATE items SET equipped=true WHERE id=$1`, sword)
	imbue := srd521.ChannelSacredWeapon + ":" + sword.String()
	s.refused(channel(imbue), "works only in a fight")

	has(t, s.invokes(combat.EncounterHolyNimbus, "", ""), "Holy Nimbus with a Bonus Action")
	s.mustTell("sunlight")
	s.against(5, map[string]string{"Bram": "ghast"})
	bram := func() combat.EncounterActor { return s.actor2(s.names["Bram"]) }
	if !bram().Sunlit {
		t.Fatal("a foe in the aura isn't in sunlight")
	}
	s.refused(channel(srd521.SacredWeaponEnd), "is a Sacred Weapon now")
	s.featureTable.act(combat.EncounterChannelDivinity, imbue, uuid.Nil)
	s.breaksOff()
	s.mustTell("holds a Longsword that glows with holy light, bright for 20 feet")
	// The aura is bright for 30 feet, the weapon's Dim Light reaches 40.
	light := func(bright, dim int) {
		t.Helper()
		_, pc, err := game.ReadActionSnapshot(t.Context(), testPool, s.campaign, s.actor, testUserID, false)
		s.must(err)
		e, err := game.ReadCarriedIllumination(t.Context(), testPool, s.campaign, pc, s.clock(), false)
		s.must(err)
		if e == nil || e.BrightFeet != bright || e.DimFeet != dim {
			t.Fatalf("light %+v, want %d and %d feet", e, bright, dim)
		}
	}
	light(30, 10)

	// Putting the weapon away hides its light and doesn't end it.
	s.featureTable.act(srd521.EquipmentRemove, sword.String(), uuid.Nil)
	if !s.itemHas(sword, srd521.SacredWeaponKey) || strings.Contains(s.tells(), "glows") {
		t.Fatal("stowing the weapon ended Sacred Weapon, or left its light")
	}
	light(30, 0)
	if !slices.ContainsFunc(s.sheet().ClassActions, func(a srd521.ClassAction) bool {
		return a.EntryID == srd521.SacredWeaponEnd && strings.HasPrefix(a.Label, "End the Sacred Weapon on your Longsword, ")
	}) {
		t.Fatal("the sheet doesn't offer to end it")
	}
	has(t, s.invokes(combat.EncounterChannelDivinity, srd521.SacredWeaponEnd, ""), "You end the Sacred Weapon on your Longsword")
	if s.itemHas(sword, srd521.SacredWeaponKey) {
		t.Fatal("still imbued")
	}
	has(t, s.invokes(combat.EncounterHolyNimbus, srd521.HolyNimbusDismissEntry, ""), "You end your Holy Nimbus")
	if strings.Contains(s.tells(), "sunlight") {
		t.Fatal("the light stayed")
	}
}

// Preserve Life and Divine Spark reach the companions a Cleric can see. They need a Holy
// Symbol, and what harms works only in a fight.
func TestIntegrationClericChannelsOutsideAFight(t *testing.T) {
	s := storyMagicTable(t, "cleric")
	s.party("Ash", 0, 40)
	s.exec(`UPDATE player_characters SET stats=stats||$2::jsonb WHERE id=$1`, s.names["Ash"], dying)
	s.meets("Bram")
	s.near(30, "Ash", "Bram")
	s.exec(`UPDATE npcs SET hp=10 WHERE id=$1`, s.names["Bram"])
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)

	for _, entry := range []string{srd521.ChannelTurnUndead, srd521.ChannelDivineSpark + ":" + srd521.SparkRadiant} {
		s.refused(channel(entry), "works only in a fight")
	}
	spark := srd521.ChannelDivineSpark + ":" + srd521.SparkHeal
	symbol := s.holySymbols()
	if len(symbol) == 0 {
		t.Fatal("a Cleric starts without a Holy Symbol")
	}
	s.exec(`UPDATE items SET quantity=0 WHERE id=ANY($1)`, symbol)
	s.refused(channel(spark), "needs a Holy Symbol")
	// A Talisman of Pure Good is one too.
	talisman := s.holdsWonder("talisman-of-pure-good", 0, true)
	if p := s.offered(channel(spark)); !p.Available {
		t.Fatalf("with a talisman: %q", p.Reason)
	}
	s.exec(`DELETE FROM items WHERE id=$1`, talisman)
	s.exec(`UPDATE items SET quantity=1 WHERE id=ANY($1)`, symbol)

	if p := s.offered(channel(spark)); !p.Available || len(p.Targets) != 2 {
		t.Fatalf("Divine Spark: %+v", p)
	}
	// Supreme Healing uses the dice's highest numbers.
	has(t, s.invokes(combat.EncounterChannelDivinity, spark, "Bram"), "4d8 +3, Bram regains up to 35 Hit Points")
	if s.hp(s.names["Bram"]) <= 10 {
		t.Fatal("Divine Spark healed nothing")
	}

	// A creature at 0 Hit Points is Bloodied.
	s.exec(`UPDATE npcs SET hp=10 WHERE id=$1`, s.names["Bram"])
	entry := srd521.ChannelPreserve + ":" + s.names["Ash"].String() + "=20," + s.names["Bram"].String() + "=5"
	has(t, s.invokes(combat.EncounterChannelDivinity, entry, ""), "Ash regains 20", "Bram regains up to 5")
	if hp := s.number(`SELECT hp FROM player_characters WHERE id=$1`, s.names["Ash"]); hp != 20 || s.hp(s.names["Bram"]) != 15 {
		t.Fatalf("Ash %d, Bram %d", hp, s.hp(s.names["Bram"]))
	}
}

// Land's Aid heals one creature outside a fight and hurts nobody.
func TestIntegrationLandsAidOutsideAFight(t *testing.T) {
	s := storyMagicTable(t, "druid")
	s.meets("Bram")
	s.near(60, "Bram")
	s.exec(`UPDATE npcs SET hp=10 WHERE id=$1`, s.names["Bram"])
	aid := game.ActionIntent{Kind: combat.EncounterLandsAid}
	if p := s.offered(aid); p.Available || !strings.Contains(p.Reason, "only heals") || len(p.Targets) != 0 {
		t.Fatalf("nobody chosen: %+v", p)
	}
	entry := s.choices(aid.Kind, "")["Heal Bram"]
	before := s.spent(srd521.FeatureWildShape)
	faces := slices.Repeat([]int{1}, 8)
	p := s.offered(game.ActionIntent{Kind: aid.Kind, EntryID: entry})
	if !p.Available || p.TargetChoice != "" {
		t.Fatalf("heal Bram: %+v", p)
	}
	has(t, s.invokes(aid.Kind, entry, "", faces...), "Bram regains")
	if s.hp(s.names["Bram"]) <= 10 || s.spent(srd521.FeatureWildShape) == before {
		t.Fatalf("Bram %d, uses %s", s.hp(s.names["Bram"]), s.spent(srd521.FeatureWildShape))
	}
}

// What a character does for itself works outside a fight too, spends the same uses and
// leaves no fight behind.
func TestIntegrationSelfFeaturesOutsideAFight(t *testing.T) {
	quiet := func(f *featureTable) {
		f.t.Helper()
		if n := f.number(`SELECT COUNT(*) FROM session_logs WHERE campaign_id=$1 AND tool_calls::text LIKE '%"encounter"%'`, f.campaign); n != 0 {
			f.t.Fatal("a fight was saved")
		}
	}
	t.Run("Second Wind", func(t *testing.T) {
		f := newFighterTable(t, 5)
		f.exec(`UPDATE player_characters SET hp=10 WHERE id=$1`, f.actor)
		f.refused(game.ActionIntent{Kind: combat.EncounterSecondWind, EntryID: srd521.TacticalShiftEntry("away", 5)}, "fight")
		has(t, f.act(combat.EncounterSecondWind, "", uuid.Nil, 4).Narrative, "rolled 4 + 5, regained 9 HP (10 to 19)")
		quiet(f)
	})
	t.Run("Wholeness of Body", func(t *testing.T) {
		f := newMonkTable(t, 6, classLevelXP[6])
		f.openHand()
		f.exec(`UPDATE player_characters SET hp=10 WHERE id=$1`, f.actor)
		has(t, f.act(combat.EncounterWholeness, "", uuid.Nil, 4).Narrative, "Wholeness of Body")
		if f.hp() <= 10 {
			t.Fatal("no healing")
		}
		quiet(f)
	})
	t.Run("Innate Sorcery", func(t *testing.T) {
		f := newSorcererTable(t, 3)
		has(t, f.act(combat.EncounterInnateSorcery, "", uuid.Nil).Narrative, "It lasts 1 minute")
		if got := f.resources(f.sheet())["innate-sorcery"]; got != "1/2" {
			t.Fatalf("uses: %s", got)
		}
		quiet(f)
	})
	t.Run("Dragon Wings", func(t *testing.T) {
		f := newDragonTable(t, 14)
		told := f.act(combat.EncounterDragonWings, "", uuid.Nil).Narrative
		has(t, told, "a 60-foot Fly Speed for 1 hour")
		if strings.Contains(told, "this encounter") {
			t.Fatalf("outside a fight: %s", told)
		}
		quiet(f)
		// A fight that starts meanwhile has the wings' Speed.
		f.act(combat.EncounterStart, "", f.target, 18, 1)
		if speed := f.playerActor().Speed; speed != 60 {
			t.Fatalf("Speed %d", speed)
		}
	})
}

// holySymbols are the character's Holy Symbols.
func (s sceneTable) holySymbols() (ids []uuid.UUID) {
	s.t.Helper()
	rows, err := testPool.Query(s.t.Context(), `SELECT id FROM items WHERE player_character_id=$1 AND quantity>0 AND (properties->>'srd521_id' LIKE '%holy-symbol%' OR properties->>'srd521_item' LIKE '%holy-symbol%')`, s.actor)
	s.must(err)
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		s.must(rows.Scan(&id))
		ids = append(ids, id)
	}
	return ids
}
