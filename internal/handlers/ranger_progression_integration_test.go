//go:build integration

package handlers_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// rangerPrepared are count cohort Ranger spells a Ranger of level has slots
// for, besides Hunter's Mark.
func rangerPrepared(level, count int) []string {
	var spells []string
	for _, s := range srd521.RangerSpellList() {
		if _, ok := srd521.CohortSpellByID(s.ID); ok && len(spells) < count && s.ID != srd521.HuntersMarkSpell && s.Level >= 1 && srd521.RangerSlots(level)[s.Level-1] > 0 {
			spells = append(spells, s.ID)
		}
	}
	return spells
}

// newCastingRanger is a class feature Ranger of level with the cast
// entitlement and every earlier level's choices made.
func newCastingRanger(t *testing.T, level int) *featureTable {
	t.Helper()
	f := newResourceTable(t, "ranger", level, 10)
	features := map[string]any{}
	cohort := map[string]any{"profile": srd521.RangerCastProfile, "isolated_entitlement": true, "spells": rangerPrepared(level, srd521.RangerPreparedCount(level))}
	expertise := []string{}
	if level >= 2 {
		cohort["fighting_style"] = "defense"
		expertise = []string{"athletics"}
	}
	if level >= 3 {
		features["subclass"], features["hunters_prey"] = srd521.Hunter, srd521.FeatureColossusSlayer
	}
	if level >= 7 {
		features["defensive_tactics"] = srd521.FeatureEscapeTheHorde
	}
	if level >= 9 {
		expertise = []string{"athletics", "arcana", "survival"}
	}
	patch, err := json.Marshal(map[string]any{
		"features": features, "expertise": expertise,
		"skills":  []string{"athletics", "arcana", "survival", "stealth"},
		"casting": map[string]any{"verbal": true, "somatic": true, "focus": true, "spell_cohort": cohort},
	})
	f.must(err)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521}',(stats->'srd521')||jsonb_build_object(
		'features',(stats#>'{srd521,features}')||($2::jsonb->'features'),
		'expertise',$2::jsonb->'expertise','skills',$2::jsonb->'skills','casting',$2::jsonb->'casting')) WHERE id=$1`, f.actor, string(patch))
	return f
}

// levelEntry takes the first offered options of every group.
func levelEntry(groups []srd521.CasterLevelChoice) string {
	parts := []string{"fixed"}
	for _, g := range groups {
		switch g.Verb {
		case "spell":
			for _, id := range g.Options[:g.Count] {
				parts = append(parts, g.Verb+"/"+id)
			}
		default:
			parts = append(parts, g.Verb+"/"+strings.Join(g.Options[:g.Count], "/"))
		}
	}
	return strings.Join(parts, "+")
}

// #1016-#1034: each casting Ranger level takes the next one's row through the
// shared confirmation.
func TestIntegrationRangerTakesEachLevel(t *testing.T) {
	for level := 1; level < 20; level++ {
		f := newCastingRanger(t, level)
		if f.sheet().RangerLevelChoices != nil {
			t.Fatalf("level %d: offered without XP", level)
		}
		f.exec(`UPDATE player_characters SET experience=$2 WHERE id=$1`, f.actor, classLevelXP[level+1])
		groups := f.sheet().RangerLevelChoices
		if groups == nil {
			t.Fatalf("level %d: no offer", level)
		}
		advance := game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: levelEntry(groups)}
		if len(groups) > 0 {
			f.refused(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: "fixed"}, "choose ")
		}
		f.refused(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: advance.EntryID + "+spell/fireball"}, "")
		result := f.roll(f.request(f.previewIntent(advance), uuid.Nil))
		receipt := receiptAs[srd521.AdvancementReceipt](t, result)
		sheet := f.sheet()
		b := f.savedBuild()
		if receipt.ClassLevel != level+1 || sheet.MaxHP.Value != 12+level*8 || !strings.HasPrefix(sheet.Scope, "ranger-") ||
			len(b.Casting.SpellCohort.Spells) != srd521.RangerPreparedCount(level+1) || b.Casting.SpellCohort.Spells == nil ||
			(level+1 >= 3) != (b.Features.Subclass == srd521.Hunter) || (level+1 >= 7) != (b.Features.DefensiveTactics != "") ||
			(level+1 >= 9 && len(b.Expertise) != 3) {
			t.Fatalf("level %d: %+v %s %+v", level+1, receipt, sheet.Scope, b.Features)
		}
		if sheet.RangerLevelChoices != nil {
			t.Fatalf("level %d: offered a second level", level+1)
		}
		if level+1 == 2 {
			// The level 2 row's own two choices are still open afterwards.
			for _, choice := range []game.ActionIntent{
				{Kind: srd521.ChooseRangerStyle, EntryID: "ranger-style/defense"},
				{Kind: srd521.ChooseRangerDeft, EntryID: "deft-explorer/athletics/language-elvish/language-sylvan"},
			} {
				f.roll(f.request(f.previewIntent(choice), uuid.Nil))
			}
			if b := f.savedBuild(); b.Casting.SpellCohort.FightingStyle != "defense" || len(b.Expertise) != 1 || len(b.Features.DeftLanguages) != 2 {
				t.Fatalf("level 2 choices: %+v %+v", b.Expertise, b.Casting.SpellCohort)
			}
		}
	}
}

func TestIntegrationRangerLevelThreeSavesItsRow(t *testing.T) {
	f := newCastingRanger(t, 2)
	f.exec(`UPDATE player_characters SET experience=$2 WHERE id=$1`, f.actor, classLevelXP[3])
	advance := func(entry string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: entry}
	}
	spell := f.sheet().RangerLevelChoices[2].Options[0]
	f.refused(advance("fixed+subclass/hunter+spell/"+spell), "choose 1 for Hunter's Prey")
	f.refused(advance("fixed+subclass/hunter+prey/horde-breaker"), "choose 1 for New prepared spell")
	f.refused(advance("fixed+subclass/hunter+prey/horde-breaker+spell/hunters-mark"), "eligible option")
	entry := "fixed+subclass/hunter+prey/horde-breaker+spell/" + spell
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(advance(entry))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Ranger level 3 requires 900 XP") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, choiceStages...)
	request, result := f.races(request)
	f.replays(request, result)
	b := f.savedBuild()
	if b.Features.Subclass != srd521.Hunter || b.Features.HuntersPrey != srd521.FeatureHordeBreaker || !slices.Contains(b.Casting.SpellCohort.Spells, spell) || b.Casting.SpellCohort.FightingStyle != "defense" || b.HitDice != 3 {
		t.Fatalf("saved: %+v %+v", b.Features, b.Casting.SpellCohort)
	}
	if custom := f.number(`SELECT (stats#>>'{custom,keep}')::int FROM player_characters WHERE id=$1`, f.actor); custom != 7 {
		t.Fatal("unknown metadata lost")
	}
}

// #984: one prepared spell is replaced on each completed Long Rest, and the
// same rest restores Favored Enemy.
func TestIntegrationRangerReplacesAPreparedSpellAfterALongRest(t *testing.T) {
	f := newCastingRanger(t, 5)
	held := f.savedBuild().Casting.SpellCohort.Spells
	add := rangerPrepared(5, 30)[len(held)]
	swap := func(old, add string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.ChooseRanger, EntryID: "swap-spell/" + old + "/" + add}
	}
	f.refused(swap(held[0], add), "Long Rest")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort,favored_enemy_spent}','2') WHERE id=$1`, f.actor)
	f.restOnce(game.ActionIntent{Kind: srd521.LongRest})
	if spent := f.savedBuild().Casting.SpellCohort.FavoredEnemySpent; spent != 0 {
		t.Fatalf("Favored Enemy after the rest: %d spent", spent)
	}
	if offer := f.sheet().RangerSwap; offer == nil || !slices.Contains(offer.Replace, held[0]) || !slices.Contains(offer.Options, add) {
		t.Fatalf("offer: %+v", offer)
	}
	f.refused(swap(held[0], "hunters-mark"), "")
	f.refused(swap(held[0], held[1]), "already prepare")
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(swap(held[0], add))
	if !p.Available || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, choiceStages...)
	request, result := f.races(request)
	f.replays(request, result)
	got := f.savedBuild().Casting.SpellCohort
	if !slices.Contains(got.Spells, add) || slices.Contains(got.Spells, held[0]) || got.PreparedRest == nil || len(got.Spells) != len(held) {
		t.Fatalf("saved: %+v", got)
	}
	if f.sheet().RangerSwap != nil {
		t.Fatal("the replacement is still offered")
	}
	f.refused(swap(add, held[0]), "Long Rest")
}

// The options a level up chose swap on a completed rest, one for each rest.
func TestIntegrationCastingRangerSwapsHunterOptionsOnARest(t *testing.T) {
	f := newCastingRanger(t, 7)
	f.refused(game.ActionIntent{Kind: srd521.ShortRest, EntryID: "+hunter=" + srd521.FeatureColossusSlayer}, "")
	f.restOnce(game.ActionIntent{Kind: srd521.ShortRest, EntryID: "+hunter=" + srd521.FeatureHordeBreaker})
	f.restOnce(game.ActionIntent{Kind: srd521.LongRest, EntryID: "+hunter=" + srd521.FeatureMultiattackDefense})
	if got := f.savedBuild().Features; got.HuntersPrey != srd521.FeatureHordeBreaker || got.DefensiveTactics != srd521.FeatureMultiattackDefense {
		t.Fatalf("saved: %+v", got)
	}
}

// Superior Hunter's Prey follows an Unarmed Strike and the Ranger's own spell
// damage to the marked creature, once per turn.
func TestIntegrationSuperiorHuntersPreyFollowsUnarmedStrikesAndSpells(t *testing.T) {
	f, second := preyTable(t, 11, srd521.Hunter, true)
	strike := game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: srd521.UnarmedDamage + "+superior-" + second.String()}
	p := f.previewIntent(strike)
	if !p.Available || len(p.PreyTargets) != 2 {
		t.Fatalf("unarmed preview: %+v", p)
	}
	request := f.request(p, f.target)
	// d20 15 hits; Hunter's Mark's d6 3, then the second Wolf's d6 5.
	result := f.roll(request, 15, 3, 5)
	if other := f.number(`SELECT hp FROM npcs WHERE id=$1`, second); other != 95 || !strings.Contains(result.Narrative, "Superior Hunter's Prey deals 5") || !f.encounter().Budget.SuperiorPreyUsed {
		t.Fatalf("unarmed: %d %s", other, result.Narrative)
	}
	f.replays(request, result)
	f.refused(strike, "")

	f, second = preyTable(t, 11, srd521.Hunter, true)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort}',(stats#>'{srd521,casting,spell_cohort}')||'{"spells":["hunters-mark","starry-wisp","poison-spray"],"druidic_warrior":true,"fighting_style":"druidic-warrior","cantrip_replaced_at":2}') WHERE id=$1`, f.actor)
	f.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_spell_target',$2::jsonb) WHERE id=$1`, f.target, encodeJSON(t, map[string]any{"profile": "spell-target-v1", "actor_ids": []uuid.UUID{f.actor}, "location_id": f.location(), "hidden": false, "distance_feet": 10, "line_of_sight": true, "cover": "none", "willing": false, "max_hp": 100, "dexterity_save_modifier": 0}))
	f.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_spell_defense',$2::jsonb) WHERE id=$1`, f.target, encodeJSON(t, map[string]any{"profile": "spell-defense-v1", "armor_class": 13, "constitution_save_modifier": 2, "wisdom_save_modifier": 0, "plant": false, "sleeps": true, "exhaustion_immune": false}))
	cast := game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.StarryWispSpell + "+superior-" + second.String()}
	p = f.previewIntent(cast)
	if !p.Available || len(p.PreyTargets) != 2 {
		t.Fatalf("spell preview: %+v", p)
	}
	request = f.request(p, f.target)
	// Ranged beside a foe, so two d20s; 15 hits for 3d8, then Hunter's Mark's
	// d6 and the second Wolf's d6.
	result = f.roll(request, 15, 15, 4, 4, 4, 3, 5)
	if first, other := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target), f.number(`SELECT hp FROM npcs WHERE id=$1`, second); first != 85 || other != 95 || !strings.Contains(result.Narrative, "Superior Hunter's Prey deals 5") {
		t.Fatalf("spell: %d %d %s", first, other, result.Narrative)
	}
	f.replays(request, result)
	f.refused(cast, "")
}
