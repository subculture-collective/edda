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
	"github.com/jackc/pgx/v5"
)

// wolfFoe makes the target a wolf 5 feet away with no pack ally.
func (f *featureTable) wolfFoe() {
	f.t.Helper()
	_, version, err := srd521.BeastRecord("wolf-v1")
	f.must(err)
	f.exec(`UPDATE npcs SET properties=$2 WHERE id=$1`, f.target, fmt.Sprintf(`{"srd521_target":{"profile":"wolf-v1","actor_id":"%s","distance_feet":5,"line_of_sight":true,"cover":"none","pack_ally":{"present":false},"beast":{"version":"%s","action_id":"bite","target_size":"medium"}}}`, f.actor, version))
}

func (f *featureTable) featureField(field string) int {
	return f.number(`SELECT COALESCE((stats->'srd521'->'features'->>$2)::int,0) FROM player_characters WHERE id=$1`, f.actor, field)
}

func (f *featureTable) persistentRageUsed() bool {
	var used bool
	f.must(testPool.QueryRow(f.t.Context(), `SELECT COALESCE((stats->'srd521'->'features'->>'persistent_rage_used')::boolean,false) FROM player_characters WHERE id=$1`, f.actor).Scan(&used))
	return used
}

func (f *featureTable) playerActor() combat.EncounterActor {
	f.t.Helper()
	for _, a := range f.encounter().Actors {
		if a.Player {
			return a
		}
	}
	f.t.Fatal("no player")
	return combat.EncounterActor{}
}

func TestIntegrationPersistentAndRelentlessRage(t *testing.T) {
	f := newFeatureTable(t, "barbarian18")
	f.wolfFoe()
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,rage_spent}','3') WHERE id=$1`, f.actor)

	// Persistent Rage regains every spent use as Initiative is rolled.
	start := game.ActionIntent{Kind: combat.EncounterStart, EntryID: srd521.PersistentRageEntry}
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(start)
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "regain all spent Rage uses (3 to 6)") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("start preview: %+v", p)
	}
	request := f.request(p, f.target)
	f.rollsBack(request, []int{18, 2, 2}, actionStages[:1]...)
	request, result := f.races(request, 18, 2, 2)
	recovery := receiptAs[srd521.InitiativeRecovery](t, result)
	if recovery.Rage == nil || *recovery.Rage != (srd521.UsesChange{Before: 3, After: 6}) || f.rageSpent() != 0 || !f.persistentRageUsed() || !strings.Contains(result.Narrative, "Persistent Rage") {
		t.Fatalf("recovery: %+v %s", recovery, result.Narrative)
	}
	f.replays(request, result)

	// The Rage lasts without extension.
	f.act(combat.EncounterRage, "", uuid.Nil)
	if r := f.encounter().PlayerRage(); r == nil || !r.Persistent || r.LastRound() != 100 {
		t.Fatalf("rage: %+v", r)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if f.encounter().PlayerRage() == nil {
		t.Fatal("ended without extension")
	}
	f.refused(game.ActionIntent{Kind: combat.EncounterRage}, "Persistent Rage lasts 10 minutes")

	// At 2 HP the wolf's bite (6 + 2, halved to 4) drops the raging player:
	// Relentless Rage's DC 10 save, 1 + Constitution 3 + proficiency 6,
	// succeeds and HP becomes 36.
	f.exec(`UPDATE player_characters SET hp=2 WHERE id=$1`, f.actor)
	end := f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil)
	f.rollsBack(end, []int{15, 6, 1}, actionStages...)
	end, result = f.races(end, 15, 6, 1)
	if f.hp() != 36 || f.featureField("relentless_uses") != 1 || !strings.Contains(result.Narrative, "Relentless Rage") || f.encounter().PlayerRage() == nil || f.playerActor().Unconscious {
		t.Fatalf("relentless: hp %d uses %d %s", f.hp(), f.featureField("relentless_uses"), result.Narrative)
	}
	f.replays(end, result)

	// The next drop needs DC 15: the same 1 fails, the player falls
	// Unconscious and the Rage ends. The first bite left the player Prone, so
	// the wolf rolls two d20s; the next turn starts with a Death Saving Throw.
	f.exec(`UPDATE player_characters SET hp=2 WHERE id=$1`, f.actor)
	result = f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 15, 6, 1, 10)
	if f.hp() != 0 || f.featureField("relentless_uses") != 2 || !f.playerActor().Unconscious || f.encounter().PlayerRage() != nil || f.encounter().RageEnded != "you have the Unconscious condition" || !strings.Contains(result.Narrative, "DC 15 fails") {
		t.Fatalf("failed save: hp %d %s", f.hp(), result.Narrative)
	}
}

func TestIntegrationBrutalStrikeForcefulAndHamstringBlows(t *testing.T) {
	f := newFeatureTable(t, "barbarian18")
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 2, 2)
	f.act(combat.EncounterRage, "", uuid.Nil)

	// A blocked path refuses Forceful Blow; the follow can't pass half the
	// 30-foot Speed.
	f.trusted(func(tx pgx.Tx, e *combat.Encounter) error { e.Space.Cover = "half"; return nil })
	f.refused(strike("damage-reckless+brutal-forceful-blow"), "can't push the target 15 feet")
	f.trusted(func(tx pgx.Tx, e *combat.Encounter) error { e.Space.Cover = "none"; return nil })
	f.refused(strike("damage-reckless+brutal-forceful-blow+follow-20"), "half your Speed")

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(strike("damage-reckless+brutal-forceful-blow+follow-10"))
	options := strings.Join(p.Options, " ")
	if !p.Available || !strings.Contains(options, "pushed 15 feet") || !strings.Contains(options, "move 10 feet") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	// Level 17 Brutal Strike: 2d10, so two d10s follow the d20.
	f.rollsBack(request, []int{15, 6, 6}, actionStages[1:]...)
	request, result := f.races(request, 15, 6, 6)
	hit := receiptAs[srd521.UnarmedReceipt](t, result)
	e := f.encounter()
	if hit.Attack == nil || hit.Attack.BrutalStrike == nil || hit.Attack.BrutalStrike.Effect != srd521.BrutalForcefulBlow || hit.Attack.BrutalStrike.FollowFeet != 10 || *e.Space.DistanceFeet != 10 || e.Budget.Movement != 30 || !strings.Contains(hit.Effect, "Forceful Blow pushes") {
		t.Fatalf("forceful: %+v distance %d %+v %s", hit.Attack, *e.Space.DistanceFeet, e.Budget, hit.Effect)
	}
	f.replays(request, result)

	// Hamstring Blow on a fresh table: the foe's Speed drops until the
	// player's next turn starts.
	h := newFeatureTable(t, "barbarian18")
	h.openFoe()
	h.act(combat.EncounterStart, "", h.target, 18, 2, 2)
	h.act(combat.EncounterRage, "", uuid.Nil)
	hit = receiptAs[srd521.UnarmedReceipt](t, h.act(combat.EncounterUnarmed, "damage-reckless+brutal-hamstring-blow", h.target, 15, 6, 6))
	if hit.Attack.BrutalStrike == nil || h.foe().HamstrungBy != h.actor || !strings.Contains(hit.Effect, "Speed drops by 15 feet") {
		t.Fatalf("hamstring: %+v %s", h.foe(), hit.Effect)
	}
	// The foe attacks the reckless player with two d20s and misses; the
	// player's next turn starts and the Hamstring Blow ends.
	h.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 1)
	if h.foe().HamstrungBy != uuid.Nil {
		t.Fatal("Hamstring Blow lasted into the player's turn")
	}

	// Staggering Blow (level 13): the foe has Disadvantage on its next saving
	// throw and can't make Opportunity Attacks until the player's next turn.
	hit = receiptAs[srd521.UnarmedReceipt](t, h.act(combat.EncounterUnarmed, "damage-reckless+brutal-staggering-blow", h.target, 15, 3, 3))
	if hit.Attack.BrutalStrike == nil || hit.Attack.BrutalStrike.Effect != srd521.BrutalStaggeringBlow || !strings.Contains(hit.Effect, "Disadvantage on the next saving throw") {
		t.Fatalf("staggering: %+v %s", hit.Attack, hit.Effect)
	}
	if foe := h.foe(); !foe.StaggeredSave || foe.StaggeredBy != h.actor {
		t.Fatalf("staggered: %+v", foe)
	}
	// The next saving throw the foe makes rolls two d20s and spends the rider;
	// the opportunity suppression stays until the player's next turn starts.
	h.exec(`UPDATE npcs SET properties=properties||'{"srd521_physical_saves":{"profile":"physical-saves-v1","strength":0,"dexterity":0}}'::jsonb WHERE id=$1`, h.target)
	grapple := receiptAs[srd521.UnarmedReceipt](t, h.act(combat.EncounterUnarmed, "grapple", h.target, 20, 1))
	if grapple.Save == nil || grapple.Save.Mode != "disadvantage" || len(grapple.Save.Dice) != 2 || !slices.Contains(grapple.Save.DisadvantageFrom, srd521.StaggeringBlowSave) {
		t.Fatalf("save: %+v", grapple.Save)
	}
	if foe := h.foe(); foe.StaggeredSave || foe.StaggeredBy != h.actor {
		t.Fatalf("spent: %+v", foe)
	}
}

func TestIntegrationTacticalShift(t *testing.T) {
	f := newResourceTable(t, "fighter", 5, 10)
	f.exec(`UPDATE player_characters SET hp=20 WHERE id=$1`, f.actor)
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 2)
	wind := func(entry string) game.ActionIntent {
		return game.ActionIntent{Kind: combat.EncounterSecondWind, EntryID: entry}
	}
	if p := f.previewIntent(wind("")); !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Tactical Shift is declined") {
		t.Fatalf("plain: %+v", p)
	}
	f.refused(wind("shift-away-20"), "half your Speed")
	f.refused(wind("shift-toward-5"), "Already within 5 feet")
	f.refused(wind("shift-sideways-5"), "Tactical Shift requires")

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(wind("shift-away-15"))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "move 15 feet away") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, []int{4}, actionStages...)
	request, result := f.races(request, 4)
	got := receiptAs[srd521.SecondWindReceipt](t, result)
	e := f.encounter()
	// d10 4 + Fighter level 5.
	if got.ShiftFeet != 15 || got.ShiftDirection != "away" || got.HPAfter != 29 || f.hp() != 29 || *e.Space.DistanceFeet != 20 || e.Budget.Movement != 30 || e.Budget.BonusAction {
		t.Fatalf("shift: %+v %+v", got, e.Budget)
	}
	f.replays(request, result)

	// A level 4 Fighter has no Tactical Shift.
	young := newResourceTable(t, "fighter", 4, 10)
	young.exec(`UPDATE player_characters SET hp=20 WHERE id=$1`, young.actor)
	young.openFoe()
	young.act(combat.EncounterStart, "", young.target, 18, 2)
	young.refused(wind("shift-away-5"), "level 5")
}

func TestIntegrationArchdruidRegainsWildShapeOnInitiative(t *testing.T) {
	f := newResourceTable(t, "druid", 20, 10)
	f.spend(map[string]any{"wild_shape_spent": 4})
	f.openFoe()
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart})
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Archdruid") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	f.rollsBack(request, []int{18, 2}, actionStages[:1]...)
	request, result := f.races(request, 18, 2)
	got := receiptAs[srd521.InitiativeRecovery](t, result)
	if got.WildShape == nil || *got.WildShape != (srd521.UsesChange{Before: 0, After: 1}) || got.Rage != nil || f.ledger().WildShapeSpent != 3 || !strings.Contains(result.Narrative, "Archdruid") {
		t.Fatalf("recovery: %+v %s", got, result.Narrative)
	}
	f.replays(request, result)

	// With a use left, or below level 20, Initiative regains nothing.
	for _, tc := range []struct{ level, spent int }{{20, 3}, {19, 4}} {
		g := newResourceTable(t, "druid", tc.level, 10)
		g.spend(map[string]any{"wild_shape_spent": tc.spent})
		g.openFoe()
		g.act(combat.EncounterStart, "", g.target, 18, 2)
		if g.ledger().WildShapeSpent != tc.spent {
			t.Fatalf("level %d spent %d recovered", tc.level, tc.spent)
		}
	}
	// Persistent Rage's entry is refused for a Druid.
	h := newResourceTable(t, "druid", 20, 10)
	h.openFoe()
	h.refused(game.ActionIntent{Kind: combat.EncounterStart, EntryID: srd521.PersistentRageEntry}, "Persistent Rage")
}

// #458: a level 17 Barbarian's Brutal Strike deals 2d10 and applies two
// different effects on the one hit, from one attack receipt and one set of
// dice; a repeated, extra or level 13 only choice is refused.
func TestIntegrationBrutalStrikeTwoEffects(t *testing.T) {
	f := newFeatureTable(t, "barbarian18")
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 2, 2)
	f.act(combat.EncounterRage, "", uuid.Nil)
	strike := func(entry string) game.ActionIntent {
		return game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: entry}
	}
	f.refused(strike("damage-reckless+brutal-forceful-blow+brutal-forceful-blow"), "Choose Unarmed Strike")
	f.refused(strike("damage-reckless+brutal-forceful-blow+brutal-hamstring-blow+brutal-staggering-blow"), "Choose Unarmed Strike")

	before := campaignSnapshot(t, f.campaign)
	both := strike("damage-reckless+brutal-hamstring-blow+brutal-staggering-blow")
	p := f.previewIntent(both)
	options := strings.Join(p.Options, " ")
	if !p.Available || !strings.Contains(options, "extra 2d10") || !strings.Contains(options, "two different effects") || !strings.Contains(options, "Hamstring Blow") || !strings.Contains(options, "Staggering Blow") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	// d20 15, then the 2d10 once: 6 and 3. Both effects commit together or not
	// at all.
	f.rollsBack(request, []int{15, 6, 3}, actionStages[1:]...)
	request, result := f.races(request, 15, 6, 3)
	hit := receiptAs[srd521.UnarmedReceipt](t, result)
	b := hit.Attack.BrutalStrike
	if b == nil || b.Damage != 9 || len(b.Dice) != 2 || !slices.Equal(b.Effects, []string{srd521.BrutalHamstringBlow, srd521.BrutalStaggeringBlow}) || f.foe().HamstrungBy != f.actor || !f.foe().StaggeredSave || f.foe().StaggeredBy != f.actor || !strings.Contains(hit.Effect, "Hamstring Blow and Staggering Blow") {
		t.Fatalf("two effects: %+v %+v %s", b, f.foe(), hit.Effect)
	}
	f.replays(request, result)

	// Below level 17 a second effect is refused outright.
	low := newFeatureTable(t, "barbarian7")
	low.openFoe()
	low.act(combat.EncounterStart, "", low.target, 18, 2, 1)
	low.act(combat.EncounterRage, "", uuid.Nil)
	low.refused(strike("damage-reckless+brutal-hamstring-blow+brutal-forceful-blow"), "level 9")
}
