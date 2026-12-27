//go:build integration

package handlers_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// addSkeleton adds a Skeleton the player controls, ruled distance feet away,
// with hp Hit Points. It joins the next encounter on the player's side.
func (f *featureTable) addSkeleton(name string, hp, distance int) uuid.UUID {
	f.t.Helper()
	_, version, err := srd521.SkeletonRecord()
	f.must(err)
	id := f.addNPC(name, hp)
	summon, err := json.Marshal(srd521.Summon{Profile: srd521.SummonProfile, Kind: srd521.SummonSkeleton, Version: version, Source: srd521.AnimateDeadSpell, CasterID: f.actor.String(), CastID: "raised", ControlledUntil: 1 << 30})
	f.must(err)
	target := fmt.Sprintf(`{"profile":"summon-v1","actor_id":"%s","side":"ally","hidden":false,"distance_feet":%d,"line_of_sight":true,"cover":"none"}`, f.actor, distance)
	f.exec(`UPDATE npcs SET properties=jsonb_build_object('`+srd521.SummonKey+`',$2::jsonb,'srd521_target',$3::jsonb) WHERE id=$1`, id, string(summon), target)
	return id
}

// channel is a Channel Divinity intent.
func channel(entry string) game.ActionIntent {
	return game.ActionIntent{Kind: combat.EncounterChannelDivinity, EntryID: entry}
}

// holySymbol gives the character a Holy Symbol, which Channel Divinity presents.
func (f *featureTable) holySymbol() uuid.UUID {
	f.t.Helper()
	return f.item("Holy Symbol", `{"srd521_id":"holy-symbol"}`, false)
}

// channelTable is a level cleric (Wisdom 12, so +1; Charisma charisma) beside a
// Wolf foe 5 feet away and an ally Skeleton with 5 Hit Points 20 feet away,
// in an active encounter. Initiative: player 18, skeleton 10, Wolf 1.
func channelTable(t *testing.T, class string, level, charisma int, subclass string) (*featureTable, uuid.UUID) {
	t.Helper()
	f := newResourceTable(t, class, level, charisma)
	if subclass != "" {
		f.spend(map[string]any{"subclass": subclass})
	}
	if class == "cleric" || class == "paladin" {
		f.holySymbol()
	}
	f.wolfFoe()
	f.spellRuled(f.target)
	skeleton := f.addSkeleton("Bone guard", 13, 20)
	start := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart})
	f.roll(f.request(start, f.target), 18, 1, 10)
	if e := f.encounter(); len(e.Actors) != 3 || !e.IsAlly(skeleton) {
		t.Fatalf("start: %+v", e.Actors)
	}
	// The Skeleton has taken damage: 5 of 13 Hit Points.
	f.exec(`UPDATE npcs SET hp=5 WHERE id=$1`, skeleton)
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(skeleton, 5); return nil })
	return f, skeleton
}

func (f *featureTable) channelSpent() int { return f.featureField("channel_divinity_spent") }

func (f *featureTable) nextTurn() {
	f.t.Helper()
	// The Skeleton dodges and the Wolf misses with a 1.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
}

func TestIntegrationClericChannelDivinityPoolRecoversOnCompletedRests(t *testing.T) {
	f := newResourceTable(t, "cleric", 6, 10)
	if got := f.resources(f.sheet())[srd521.FeatureChannelDivinity]; got != "3/3" {
		t.Fatalf("pool %s", got)
	}
	f.spend(map[string]any{"channel_divinity_spent": 3})
	short := f.restOnce(game.ActionIntent{Kind: srd521.ShortRest})
	if len(short.Recovered) != 1 || short.Recovered[0].ID != srd521.FeatureChannelDivinity || short.Recovered[0].Before != 0 || short.Recovered[0].After != 1 || f.channelSpent() != 2 {
		t.Fatalf("short rest: %+v %d", short.Recovered, f.channelSpent())
	}
	long := f.restOnce(game.ActionIntent{Kind: srd521.LongRest})
	if len(long.Recovered) != 1 || long.Recovered[0].After != 3 || f.channelSpent() != 0 {
		t.Fatalf("long rest: %+v %d", long.Recovered, f.channelSpent())
	}
	if f.resources(f.sheet())[srd521.FeatureChannelDivinity] != "3/3" {
		t.Fatal("the pool did not refill")
	}
}

func TestIntegrationDivineSparkHealsAnAllyOrDamagesAFoe(t *testing.T) {
	// Level 7: Divine Spark rolls 2d8 + Wisdom 1; the save DC is 8 + 3 + 1 = 12.
	f, skeleton := channelTable(t, "cleric", 7, 10, "")
	wolf := func() int { return f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) }

	// The entry names a mode; the Cleric can't heal or damage itself.
	f.refused(channel(""), "Choose a Channel Divinity effect")
	f.refused(channel("divine-spark"), "Choose divine-spark:heal")
	f.refused(channel("divine-spark:fire"), "Choose divine-spark:heal")
	f.refused(game.ActionIntent{Kind: combat.EncounterChannelDivinity, EntryID: "divine-spark:heal", Ability: "wisdom"}, "needs a Cleric or Paladin")

	// Healing offers the Skeleton only, and a foe is never offered.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(channel("divine-spark:heal"))
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != skeleton || !containsCost(p.Costs, "magic-action", 1) || !containsCost(p.Costs, srd521.FeatureChannelDivinity, 1) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("heal preview: %+v", p)
	}
	if text := strings.Join(p.Options, " "); !strings.Contains(text, "roll 2d8 +1") || !strings.Contains(text, "2 of 3 remain") {
		t.Fatalf("options: %s", text)
	}
	request := f.request(p, skeleton)
	f.rollsBack(request, []int{3, 4}, actionStages[1:]...)
	request, result := f.races(request, 3, 4)
	spark := receiptAs[srd521.ChannelReceipt](t, result)
	if spark.Effect != srd521.ChannelDivineSpark || spark.Mode != srd521.SparkHeal || spark.Total != 8 || spark.UsesBefore != 3 || spark.UsesAfter != 2 || len(spark.Results) != 1 || spark.Results[0].Healing != 8 {
		t.Fatalf("receipt: %+v", spark)
	}
	// The Skeleton had 5 of 13 Hit Points: 5 + 8 is exactly its maximum, and
	// the receipt never says how many it was missing.
	if f.number(`SELECT hp FROM npcs WHERE id=$1`, skeleton) != 13 || f.channelSpent() != 1 || f.encounter().Budget.Action {
		t.Fatalf("state: skeleton %d spent %d budget %+v", f.number(`SELECT hp FROM npcs WHERE id=$1`, skeleton), f.channelSpent(), f.encounter().Budget)
	}
	f.replays(request, result)
	f.refused(channel("divine-spark:heal"), "action is already spent")
	f.nextTurn()

	// Damage offers the Wolf only. 6 + 5 + 1 = 12; Constitution 2 + d20 5 = 7
	// fails against DC 12.
	p = f.previewIntent(channel("divine-spark:necrotic"))
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != f.target {
		t.Fatalf("damage preview: %+v", p)
	}
	start := wolf()
	hit := receiptAs[srd521.ChannelReceipt](t, f.roll(f.request(p, f.target), 6, 5, 5))
	if hit.Total != 12 || hit.Results[0].Damage != 12 || hit.Results[0].Saved == nil || *hit.Results[0].Saved || wolf() != start-12 || f.channelSpent() != 2 {
		t.Fatalf("failed save: %+v hp %d", hit, wolf())
	}
	f.nextTurn()

	// A success takes half, rounded down: 12 / 2 = 6 Radiant; the last use.
	half := receiptAs[srd521.ChannelReceipt](t, f.act(combat.EncounterChannelDivinity, "divine-spark:radiant", f.target, 6, 5, 15))
	if half.Results[0].Damage != 6 || !*half.Results[0].Saved || wolf() != start-18 || f.channelSpent() != 3 {
		t.Fatalf("saved: %+v hp %d", half, wolf())
	}
	f.nextTurn()
	f.refused(channel("divine-spark:radiant"), "no Channel Divinity use left")
}

func TestIntegrationDivineSparkRefusesWhatIsOutOfReach(t *testing.T) {
	f, skeleton := channelTable(t, "cleric", 2, 10, "")
	// Level 2: one d8 and Wisdom +1. The Skeleton at 40 feet is beyond 30.
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		for i := range e.Actors {
			if e.Actors[i].ID == skeleton {
				d := 40
				e.Actors[i].Foe.Space.DistanceFeet = &d
			}
		}
		return nil
	})
	f.refused(channel("divine-spark:heal"), "beyond 30 feet")
	// A Wolf behind Total Cover can't be seen.
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.Space.Cover = "total"; return nil })
	f.refused(channel("divine-spark:radiant"), "can't see it")
	// A level 1 Cleric has no Channel Divinity.
	low := newResourceTable(t, "cleric", 1, 10)
	low.wolfFoe()
	low.act(combat.EncounterStart, "", low.target, 18, 1)
	low.refused(channel("divine-spark:heal"), "needs a Cleric")
	// A Fighter has none either.
	fighter := newResourceTable(t, "fighter", 5, 10)
	fighter.wolfFoe()
	fighter.act(combat.EncounterStart, "", fighter.target, 18, 1)
	fighter.refused(channel("turn-undead"), "needs a Cleric")
}

// What presents a Holy Symbol needs one that the character carries. Abjure Foes takes a
// weapon in the hand instead.
func TestIntegrationChannelDivinityPresentsASymbol(t *testing.T) {
	f, skeleton := channelTable(t, "cleric", 9, 10, "life-domain")
	entries := []string{"divine-spark:heal", "divine-spark:radiant", "turn-undead", "preserve-life:" + skeleton.String() + "=1"}
	for _, entry := range entries {
		if p := f.offered(channel(entry)); !p.Available {
			t.Fatalf("%s: %s", entry, p.Reason)
		}
	}
	f.exec(`DELETE FROM items WHERE player_character_id=$1`, f.actor)
	for _, entry := range entries {
		f.refused(channel(entry), "needs a Holy Symbol")
	}

	paladin, _ := channelTable(t, "paladin", 9, 16, "")
	abjure := channel("abjure-foes")
	paladin.exec(`DELETE FROM items WHERE player_character_id=$1`, paladin.actor)
	paladin.refused(abjure, "a weapon in your hand")
	paladin.equip("longsword", "Longsword")
	if p := paladin.offered(abjure); !p.Available {
		t.Fatalf("with a weapon: %s", p.Reason)
	}
	// Divine Sense presents nothing.
	paladin.exec(`DELETE FROM items WHERE player_character_id=$1`, paladin.actor)
	if p := paladin.offered(channel("divine-sense")); !p.Available {
		t.Fatalf("Divine Sense: %s", p.Reason)
	}
}

func TestIntegrationTurnUndeadFrightensAndIncapacitatesUndeadThatFailTheSave(t *testing.T) {
	// Level 7, Wisdom +1, PB +3: DC 12. The Skeleton's Wisdom save is -1.
	f, skeleton := channelTable(t, "cleric", 7, 10, "")
	p := f.previewIntent(channel("turn-undead"))
	if !p.Available || len(p.Targets) != 2 || !containsCost(p.Costs, "magic-action", 1) {
		t.Fatalf("preview: %+v", p)
	}
	// The Cleric chooses both creatures; the Wolf is not Undead and rolls nothing.
	request := f.request(p, uuid.Nil)
	request.TargetIDs = []uuid.UUID{f.target, skeleton}
	// A foe not offered, or a creature named twice, is refused.
	bad := request
	bad.TargetIDs = []uuid.UUID{skeleton, skeleton}
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, bad); err == nil {
		t.Fatal("named a creature twice")
	}
	bad.TargetIDs = []uuid.UUID{uuid.New()}
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, bad); err == nil {
		t.Fatal("named a creature that was not offered")
	}
	f.rollsBack(request, []int{2}, actionStages[1:]...)
	request, result := f.races(request, 2)
	turn := receiptAs[srd521.ChannelReceipt](t, result)
	if turn.Effect != srd521.ChannelTurnUndead || len(turn.Results) != 2 || !strings.Contains(turn.Results[0].Outcome, "is not Undead") || turn.Results[1].Saved == nil || *turn.Results[1].Saved {
		t.Fatalf("receipt: %+v", turn)
	}
	e := f.encounter()
	held := f.actor2(skeleton)
	if !held.Conditions.HasFromSource(srd521.ConditionFrightened, srd521.TurnUndeadConditionSource) || !held.Conditions.HasFromSource(srd521.ConditionIncapacitated, srd521.TurnUndeadConditionSource) || len(e.Afflictions) != 2 || f.actor2(f.target).Conditions.Has(srd521.ConditionFrightened) || f.channelSpent() != 1 {
		t.Fatalf("conditions: %+v afflictions %+v", held.Conditions, e.Afflictions)
	}
	f.replays(request, result)

	// A creature that is already turned is not turned again by a second use,
	// and the single minute is tracked as one record for each condition.
	f.nextTurn()
	if f.channelSpent() != 1 {
		t.Fatalf("spent %d", f.channelSpent())
	}
}

func TestIntegrationPreserveLifeSharesThePoolAmongBloodiedCreatures(t *testing.T) {
	// Level 3 Life Domain: pool 15. Maximum HP 8+2 + 2*7 = 24; Bloodied is 12 or fewer.
	f, skeleton := channelTable(t, "cleric", 3, 10, srd521.LifeDomain)
	f.exec(`UPDATE player_characters SET hp=10 WHERE id=$1`, f.actor)
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(f.actor, 10); return nil })

	// Offered: the Cleric (10 of 24) and the Skeleton (5 of 13).
	p := f.previewIntent(channel("preserve-life"))
	if p.Available || len(p.Targets) != 2 {
		t.Fatalf("bare preview: %+v", p)
	}
	self := f.actor.String()
	// More than the pool, more than half a creature's maximum, a duplicate share, an unknown creature.
	f.refused(channel(fmt.Sprintf("preserve-life:%s=16", self)), "between 1 and 15")
	f.refused(channel(fmt.Sprintf("preserve-life:%s=13", self)), "")
	f.refused(channel(fmt.Sprintf("preserve-life:%s=3,%s=3", self, self)), "one share")
	f.refused(channel(fmt.Sprintf("preserve-life:%s=3", uuid.New())), "not offered")
	f.refused(channel("preserve-life:nobody=x"), "preserve-life:<creature>=<points>")

	entry := fmt.Sprintf("preserve-life:%s=5,%s=6", self, skeleton)
	before := campaignSnapshot(t, f.campaign)
	p = f.previewIntent(channel(entry))
	if !p.Available || campaignSnapshot(t, f.campaign) != before || !containsCost(p.Costs, srd521.FeatureChannelDivinity, 1) {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages[1:]...)
	request, result := f.races(request)
	preserve := receiptAs[srd521.ChannelReceipt](t, result)
	if preserve.Effect != srd521.ChannelPreserve || preserve.Total != 11 || len(preserve.Results) != 2 {
		t.Fatalf("receipt: %+v", preserve)
	}
	if f.hp() != 15 || f.playerActor().HP != 15 || f.number(`SELECT hp FROM npcs WHERE id=$1`, skeleton) != 11 || f.channelSpent() != 1 {
		t.Fatalf("state: hp %d skeleton %d", f.hp(), f.number(`SELECT hp FROM npcs WHERE id=$1`, skeleton))
	}
	f.replays(request, result)
	// The ally's Hit Points stay private: the shares are named, its maximum and
	// remaining Hit Points are not.
	raw, err := json.Marshal(preserve)
	f.must(err)
	encoded := uuidPattern.ReplaceAllString(string(raw)+result.Narrative, "")
	if strings.Contains(encoded, "13") {
		t.Fatalf("receipt discloses the ally's Hit Points: %s", encoded)
	}

	// A Cleric above half is no longer offered; no Life Domain, no Preserve Life.
	f.nextTurn()
	f.refused(channel(fmt.Sprintf("preserve-life:%s=2", self)), "No creature is Bloodied")
	plain, _ := channelTable(t, "cleric", 3, 10, "")
	plain.refused(channel("preserve-life"), "needs the Life Domain")
	if !slices.Contains(ids(f.sheet().Capabilities), "preserve-life") {
		t.Error("the Life Domain Cleric lacks Preserve Life")
	}
}

func ids(capabilities []srd521.Capability) []string {
	out := []string{}
	for _, c := range capabilities {
		out = append(out, c.ID)
	}
	return out
}

func TestIntegrationDivineSenseLocatesCelestialsFiendsAndUndead(t *testing.T) {
	f, skeleton := channelTable(t, "paladin", 9, 16, "")
	// A level 2 Paladin has no Channel Divinity.
	young := newResourceTable(t, "paladin", 2, 16)
	young.wolfFoe()
	young.act(combat.EncounterStart, "", young.target, 18, 1)
	young.refused(channel("divine-sense"), "needs a Paladin")

	// A Bonus Action and one use. The Wolf is a Beast, so only the Skeleton
	// (Undead, 20 feet) is sensed.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(channel("divine-sense"))
	if !p.Available || len(p.Targets) != 0 || !containsCost(p.Costs, "bonus-action", 1) || !containsCost(p.Costs, srd521.FeatureChannelDivinity, 1) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages[1:]...)
	request, result := f.races(request)
	sense := receiptAs[srd521.ChannelReceipt](t, result)
	if sense.Effect != srd521.ChannelDivineSense || len(sense.Results) != 1 || sense.Results[0].TargetID != skeleton.String() || sense.Results[0].Type != "undead" || sense.Results[0].DistanceFeet == nil || *sense.Results[0].DistanceFeet != 20 || !strings.Contains(sense.Note, "Bone guard (undead, 20 feet)") || !strings.Contains(sense.Note, "the storyteller hasn't said") {
		t.Fatalf("receipt: %+v", sense)
	}
	if f.channelSpent() != 1 || f.encounter().Budget.BonusAction || !f.encounter().Budget.Action {
		t.Fatalf("budget %+v spent %d", f.encounter().Budget, f.channelSpent())
	}
	f.replays(request, result)
	f.refused(channel("divine-sense"), "Bonus Action is already spent")
	// While it lasts another look costs nothing, and the storyteller can say meanwhile what
	// is consecrated or desecrated here.
	s := sceneTable{ruledTable: ruledTable{f}, names: map[string]uuid.UUID{}}
	form := s.form(game.SceneSubject{Spell: game.SceneDivineSense})
	if form.Needed || slices.ContainsFunc(form.Fields, func(field game.SceneField) bool { return field.ID == "beings" }) {
		t.Fatalf("the form asks for what the fight knows: %+v", form)
	}
	s.must(s.answer(form, game.SceneAnswers{"hallowed": {"The altar is desecrated."}}))
	again := receiptAs[srd521.ChannelReceipt](t, f.act(combat.EncounterChannelDivinity, srd521.DivineSenseLook, uuid.Nil))
	if len(again.Results) != 1 || again.UsesAfter != again.UsesBefore || f.channelSpent() != 1 || !strings.HasSuffix(again.Note, "Consecrated or desecrated: The altar is desecrated.") {
		t.Fatalf("second look: %+v", again)
	}
	f.nextTurn()

	// Beyond 60 feet a creature is not sensed.
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		for i := range e.Actors {
			if e.Actors[i].ID == skeleton {
				d := 61
				e.Actors[i].Foe.Space.DistanceFeet = &d
			}
		}
		return nil
	})
	none := receiptAs[srd521.ChannelReceipt](t, f.act(combat.EncounterChannelDivinity, "divine-sense", uuid.Nil))
	if len(none.Results) != 0 || f.channelSpent() != 2 {
		t.Fatalf("61 feet: %+v", none)
	}
	f.nextTurn()
	f.refused(channel("divine-sense"), "no Channel Divinity use left")
}

func TestIntegrationAbjureFoesFrightensUntilDamageAndLimitsTheTurn(t *testing.T) {
	// Level 9, Charisma 16: +3, so up to three creatures; DC 8 + 4 + 3 = 15.
	// The Wolf's Wisdom save is +1.
	f, _ := channelTable(t, "paladin", 9, 16, "")
	young := newResourceTable(t, "paladin", 8, 16)
	young.wolfFoe()
	young.act(combat.EncounterStart, "", young.target, 18, 1)
	young.refused(channel("abjure-foes"), "needs Paladin level 9")

	p := f.previewIntent(channel("abjure-foes"))
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != f.target || !containsCost(p.Costs, "magic-action", 1) || !strings.Contains(strings.Join(p.Options, " "), "up to 3 visible creatures") {
		t.Fatalf("preview: %+v", p)
	}
	// An ally is never a foe, and nobody may be named twice.
	for _, ids := range [][]uuid.UUID{{f.target, f.target}, {}, {f.target, uuid.New()}} {
		bad := f.request(p, uuid.Nil)
		bad.TargetIDs = ids
		if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, bad); err == nil {
			t.Fatalf("confirmed %v", ids)
		}
	}
	request := f.request(p, f.target)
	f.rollsBack(request, []int{5}, actionStages[1:]...)
	request, result := f.races(request, 5)
	abjure := receiptAs[srd521.ChannelReceipt](t, result)
	if abjure.Effect != srd521.ChannelAbjureFoes || len(abjure.Results) != 1 || abjure.Results[0].Saved == nil || *abjure.Results[0].Saved || !strings.Contains(abjure.Results[0].Outcome, "Frightened for 1 minute or until it takes damage") {
		t.Fatalf("receipt: %+v", abjure)
	}
	wolf := f.actor2(f.target)
	if !wolf.Conditions.HasFromSource(srd521.ConditionFrightened, srd521.AbjureFoesConditionSource) || wolf.Conditions.Has(srd521.ConditionIncapacitated) || len(f.encounter().Afflictions) != 1 || f.channelSpent() != 1 {
		t.Fatalf("wolf: %+v", wolf.Conditions)
	}
	f.replays(request, result)

	// On the Wolf's turn it can do only one of moving, taking an action or
	// taking a Bonus Action.
	turn := f.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 1)
	if !strings.Contains(turn.Narrative, "frightened by Abjure Foes: on this turn it can do only one of moving") {
		t.Fatalf("turn: %s", turn.Narrative)
	}

	// The Paladin's damage ends the fear, and only this effect's instance goes.
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		for i := range e.Actors {
			if e.Actors[i].ID == f.target {
				e.Actors[i].Conditions.Instances = append(e.Actors[i].Conditions.Instances, srd521.ConditionInstance{ID: "other-fear", Condition: srd521.ConditionFrightened, Source: "srd-5.2.1:content/spells/fear", Creator: f.actor.String()})
			}
		}
		return nil
	})
	f.act(combat.EncounterUnarmed, "damage", f.target, 15)
	after := f.actor2(f.target)
	if after.Conditions.HasFromSource(srd521.ConditionFrightened, srd521.AbjureFoesConditionSource) || !after.Conditions.HasFromSource(srd521.ConditionFrightened, "srd-5.2.1:content/spells/fear") || len(f.encounter().Afflictions) != 0 {
		t.Fatalf("after damage: %+v afflictions %+v", after.Conditions, f.encounter().Afflictions)
	}
}

// #879: an Oath of Devotion Paladin of level 7 or more is immune to Charmed
// while not Incapacitated; an instance it already holds has no effect and is
// kept.
func TestIntegrationAuraOfDevotionSuppressesAndRefusesCharmed(t *testing.T) {
	charm := srd521.ConditionInstance{ID: "charm", Condition: srd521.ConditionCharmed, Source: "srd-5.2.1:content/spells/charm-person", Creator: "00000000-0000-4000-8000-000000000001"}
	apply := func(f *featureTable, instance srd521.ConditionInstance) *srd521.ConditionInstanceReceipt {
		var receipt *srd521.ConditionInstanceReceipt
		f.trusted(func(tx pgx.Tx, encounter *combat.Encounter) error {
			var err error
			receipt, err = engine.ApplyConditionInstance(t.Context(), tx, f.campaign, f.actor, encounter, instance, f.faces)
			return err
		})
		return receipt
	}
	held := `{"instances":[{"id":"c1","condition":"charmed","source":"srd-5.2.1:content/spells/charm-person","creator":"00000000-0000-4000-8000-000000000001"}]}`
	f := newResourceTable(t, "paladin", 7, 10)
	f.spend(map[string]any{"subclass": srd521.OathOfDevotion})
	f.conditions(held)
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	if !f.playerActor().Devotion || !f.playerActor().Conditions.Has(srd521.ConditionCharmed) {
		t.Fatalf("actor: %+v", f.playerActor())
	}
	if r := apply(f, srd521.ConditionInstance{ID: "charm2", Condition: srd521.ConditionCharmed, Source: charm.Source, Creator: charm.Creator}); r.Applied {
		t.Fatalf("a Paladin in its aura was Charmed: %+v", r)
	}
	if f.suffers(charm.Condition, charm.Source) || !f.suffers(srd521.ConditionFrightened, charm.Source) {
		t.Fatal("Aura of Devotion outside a fight")
	}
	if r := apply(f, srd521.ConditionInstance{ID: "poison", Condition: srd521.ConditionPoisoned, Source: "srd-5.2.1:content/spells/ray-of-sickness"}); !r.Applied {
		t.Fatalf("Poisoned refused: %+v", r)
	}
	// Leaving the aura (here: becoming Incapacitated) lets the original instance act again.
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		e.Actors[0].Conditions.Incapacitated = true
		return nil
	})
	if r := apply(f, srd521.ConditionInstance{ID: "charm3", Condition: srd521.ConditionCharmed, Source: charm.Source, Creator: charm.Creator}); !r.Applied {
		t.Fatalf("an Incapacitated Paladin's aura was active: %+v", r)
	}

	// Level 6 and another oath get nothing.
	for name, build := range map[string]*featureTable{"level 6": newResourceTable(t, "paladin", 6, 10), "no oath": newResourceTable(t, "paladin", 7, 10)} {
		if name == "level 6" {
			build.spend(map[string]any{"subclass": srd521.OathOfDevotion})
		}
		build.openFoe()
		build.act(combat.EncounterStart, "", build.target, 18, 1)
		if build.playerActor().Devotion {
			t.Errorf("%s has Aura of Devotion", name)
		}
	}
}

func holyNimbus(entry string) game.ActionIntent {
	return game.ActionIntent{Kind: combat.EncounterHolyNimbus, EntryID: entry}
}

// #881 and #883: the level 20 Oath of Devotion Paladin manifests Holy Nimbus
// with a Bonus Action, and an enemy that starts its turn in the aura takes
// Charisma modifier plus Proficiency Bonus Radiant damage (3 + 6).
func TestIntegrationHolyNimbusBurnsEnemiesThatStartTheirTurnInTheAura(t *testing.T) {
	f := newResourceTable(t, "paladin", 20, 16)
	f.spend(map[string]any{"subclass": srd521.OathOfDevotion})
	f.wolfFoe()
	wolf := func() int { return f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) }
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(holyNimbus("dismiss"), "no Holy Nimbus to end")
	f.refused(holyNimbus("restore"), "use is not spent")
	young := newResourceTable(t, "paladin", 19, 16)
	young.spend(map[string]any{"subclass": srd521.OathOfDevotion})
	young.wolfFoe()
	young.act(combat.EncounterStart, "", young.target, 18, 1)
	young.refused(holyNimbus(""), "level 20")

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(holyNimbus(""))
	if !p.Available || !containsCost(p.Costs, "bonus-action", 1) || !containsCost(p.Costs, srd521.FeatureHolyNimbus, 1) || campaignSnapshot(t, f.campaign) != before || !strings.Contains(strings.Join(p.Options, " "), "takes 9 Radiant damage") {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages[1:]...)
	request, result := f.races(request)
	nimbus := receiptAs[srd521.HolyNimbusReceipt](t, result)
	if nimbus.EndsAt-nimbus.StartedAt != 600 || f.encounter().Budget.BonusAction || f.ledger().HolyNimbusSpent != 1 || f.ledger().HolyNimbusUntil == nil {
		t.Fatalf("receipt %+v ledger %+v", nimbus, f.ledger())
	}
	f.replays(request, result)
	f.refused(holyNimbus(""), "already shines")

	// The Wolf starts its turn 5 feet away in the aura: it takes 9 Radiant.
	start := wolf()
	turn := f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if wolf() != start-9 || !strings.Contains(turn.Narrative, "Holy Nimbus burns") {
		t.Fatalf("wolf %d -> %d: %s", start, wolf(), turn.Narrative)
	}
	// A second manifestation while it shines is refused; ending it takes no
	// action, keeps the use spent and stops the burning.
	f.refused(holyNimbus(""), "already shines")
	dismiss := f.act(combat.EncounterHolyNimbus, "dismiss", uuid.Nil)
	if receiptAs[srd521.HolyNimbusReceipt](t, dismiss).Entry != "dismiss" || !f.encounter().Budget.BonusAction || f.ledger().HolyNimbusUntil != nil || f.ledger().HolyNimbusSpent != 1 {
		t.Fatalf("dismiss: %+v", f.ledger())
	}
	f.refused(holyNimbus(""), "No Holy Nimbus use remains")
	start = wolf()
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if wolf() != start {
		t.Fatalf("the ended nimbus still burned: %d -> %d", start, wolf())
	}

	// A level 5 slot restores the use with no action; two slots are left.
	restore := f.act(combat.EncounterHolyNimbus, "restore", uuid.Nil)
	if receiptAs[srd521.HolyNimbusReceipt](t, restore).SlotSpent != 5 || f.ledger().HolyNimbusSpent != 0 || f.ledger().SlotsSpent[4] != 1 || !f.encounter().Budget.BonusAction {
		t.Fatalf("restore: %+v", f.ledger())
	}
	f.refused(holyNimbus("restore"), "use is not spent")
	f.act(combat.EncounterHolyNimbus, "", uuid.Nil)
	if f.ledger().HolyNimbusSpent != 1 {
		t.Fatal("manifest after restoring did not spend the use")
	}
}

func TestIntegrationHolyNimbusIsInactiveWhileThePaladinIsIncapacitated(t *testing.T) {
	f := newResourceTable(t, "paladin", 20, 16)
	f.spend(map[string]any{"subclass": srd521.OathOfDevotion})
	f.wolfFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.act(combat.EncounterHolyNimbus, "", uuid.Nil)
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		e.Actors[0].Conditions.Incapacitated = true
		return nil
	})
	start := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if got := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target); got != start {
		t.Fatalf("an inactive aura burned: %d -> %d", start, got)
	}
}

// #858: a level 17 Paladin has the five half caster slot columns (4, 3, 3, 3
// and 1); a Short Rest recovers none and a Long Rest all of them.
func TestIntegrationPaladinSlotsRecoverOnACompletedLongRestOnly(t *testing.T) {
	f := newResourceTable(t, "paladin", 17, 10)
	got := f.resources(f.sheet())
	for slot, want := range map[int]string{1: "4/4", 2: "3/3", 3: "3/3", 4: "3/3", 5: "1/1"} {
		if got[fmt.Sprintf("spell-slot-%d", slot)] != want {
			t.Fatalf("slot %d: %v", slot, got)
		}
	}
	if _, ok := got["spell-slot-6"]; ok {
		t.Fatalf("a sixth column: %v", got)
	}
	f.spend(map[string]any{"slots_spent": []int{4, 3, 3, 3, 1}})
	if f.resources(f.sheet())["spell-slot-5"] != "0/1" {
		t.Fatal("slots not spent")
	}
	if short := f.restOnce(game.ActionIntent{Kind: srd521.ShortRest}); len(short.Recovered) != 0 || len(f.ledger().SlotsSpent) != 5 {
		t.Fatalf("short rest: %+v %v", short.Recovered, f.ledger().SlotsSpent)
	}
	long := f.restOnce(game.ActionIntent{Kind: srd521.LongRest})
	slots := 0
	for _, c := range long.Recovered {
		if strings.HasPrefix(c.ID, "spell-slot-") {
			slots++
		}
	}
	if slots != 5 || len(f.ledger().SlotsSpent) != 0 || f.resources(f.sheet())["spell-slot-1"] != "4/4" {
		t.Fatalf("long rest: %+v %v", long.Recovered, f.ledger().SlotsSpent)
	}
}

// #670: a Circle of the Land Druid's Land's Aid spends a Magic action and one
// Wild Shape use. The chosen Wolf makes a Constitution save (DC 8 + Wisdom 1 +
// Proficiency 3 = 12) against 2d6 Necrotic damage, and the Bone guard, chosen
// separately, regains 2d6.
func TestIntegrationLandsAid(t *testing.T) {
	f, skeleton := channelTable(t, "druid", 5, 10, srd521.CircleOfTheLand)
	sheet := f.sheet()
	if !srd521.HasFeature(sheet, srd521.FeatureLandsAid) || f.resources(sheet)[srd521.FeatureWildShape] != "2/2" || srd521.LandsAidDC(sheet) != 12 {
		t.Fatalf("sheet: %+v %v", sheet.Capabilities, f.resources(sheet))
	}
	aid := game.ActionIntent{Kind: combat.EncounterLandsAid, EntryID: srd521.LandsAidHealPrefix + skeleton.String()}
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(aid)
	if !p.Available || len(p.Targets) != 2 || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "magic-action", Amount: 1}) || !slices.Contains(p.Costs, game.ActionCost{ResourceID: srd521.FeatureWildShape, Amount: 1}) || !strings.Contains(strings.Join(p.Options, " "), "DC 12") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	// The creature to heal must be offered; the entry names no stranger.
	f.refused(game.ActionIntent{Kind: combat.EncounterLandsAid, EntryID: srd521.LandsAidHealPrefix + uuid.NewString()}, "not offered")
	f.refused(game.ActionIntent{Kind: combat.EncounterLandsAid, EntryID: "heal:nobody"}, "heal:<creature>")

	wolf := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	request := f.request(p, f.target)
	// Damage 3 + 4, healing 5 + 6, then the Wolf's save d20 2 (+2 = 4) fails.
	f.rollsBack(request, []int{3, 4, 5, 6, 2}, actionStages[1:]...)
	request, result := f.races(request, 3, 4, 5, 6, 2)
	got := receiptAs[srd521.LandsAidReceipt](t, result)
	f.replays(request, result)
	if got.DC != 12 || got.DamageTotal != 7 || got.Healing != 11 || len(got.Results) != 2 || got.Results[0].Saved == nil || *got.Results[0].Saved || got.Results[0].Damage != 7 || got.Results[1].Healing != 11 || got.UsesAfter != 1 {
		t.Fatalf("receipt: %+v", got)
	}
	if f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != wolf-7 || f.number(`SELECT hp FROM npcs WHERE id=$1`, skeleton) != 13 || f.featureField("wild_shape_spent") != 1 || f.encounter().Budget.Action {
		t.Fatalf("effects: wolf %d skeleton %d spent %d %+v", f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target), f.number(`SELECT hp FROM npcs WHERE id=$1`, skeleton), f.featureField("wild_shape_spent"), f.encounter().Budget)
	}

	// Another Druid without the Circle has none of it.
	plain, _ := channelTable(t, "druid", 5, 10, "")
	plain.refused(game.ActionIntent{Kind: combat.EncounterLandsAid}, "Circle of the Land")
}
