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

// #884-#903: each adjacent Paladin level advances through the shared
// transaction, needs the next level's total XP and shows the new row.
func TestIntegrationPaladinEveryLevelAdvances(t *testing.T) {
	added := map[int]string{2: srd521.FeaturePaladinsSmite, 3: srd521.FeaturePaladinOath, 4: "ability-score-improvement-4", 5: srd521.FeatureFaithfulSteed, 6: srd521.FeatureAuraOfProtection, 8: "ability-score-improvement-8", 9: "abjure-foes", 10: srd521.FeatureAuraOfCourage, 11: srd521.FeatureRadiantStrikes, 12: "ability-score-improvement-12", 14: srd521.FeatureRestoringTouch, 16: "ability-score-improvement-16", 18: srd521.FeatureAuraExpansion, 19: "epic-boon"}
	for level := 2; level <= 20; level++ {
		t.Run(fmt.Sprint(level), func(t *testing.T) {
			f := newResourceTable(t, "paladin", level-1, 16)
			intent := game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: "fixed"}
			f.exec(`UPDATE player_characters SET experience=$2 WHERE id=$1`, f.actor, classLevelXP[level]-1)
			if p := f.previewIntent(intent); p.Available {
				t.Fatalf("advanced without the XP: %+v", p)
			}
			f.exec(`UPDATE player_characters SET experience=$2 WHERE id=$1`, f.actor, classLevelXP[level])
			before := campaignSnapshot(t, f.campaign)
			p := f.previewIntent(intent)
			if !p.Available || campaignSnapshot(t, f.campaign) != before {
				t.Fatalf("preview: %+v", p)
			}
			request := f.request(p, uuid.Nil)
			f.rollsBack(request, nil, actionStages[1:]...)
			request, result := f.races(request)
			receipt := receiptAs[srd521.AdvancementReceipt](t, result)
			if receipt.Class != "paladin" || receipt.LevelAfter != level || receipt.HPGain != 8 {
				t.Fatalf("receipt: %+v", receipt)
			}
			f.replays(request, result)
			sheet := f.sheet()
			if want := added[level]; want != "" && !slices.ContainsFunc(sheet.Capabilities, func(c srd521.Capability) bool { return c.ID == want }) {
				t.Fatalf("level %d lacks %s: %+v", level, want, sheet.Capabilities)
			}
			if got := f.resources(sheet)[srd521.FeatureLayOnHands]; got != fmt.Sprintf("%d/%d", 5*level, 5*level) || sheet.Proficiency.Value != srd521.ProficiencyBonus(level) {
				t.Fatalf("level %d: pool %s", level, got)
			}
		})
	}
}

// #884-#886: from level 3 the Paladin swears the Oath of Devotion once.
func TestIntegrationPaladinSwearsTheOathAtLevelThree(t *testing.T) {
	oath := game.ActionIntent{Kind: srd521.ChooseSubclass, EntryID: srd521.OathOfDevotion}
	if p := newResourceTable(t, "paladin", 2, 16).previewIntent(oath); p.Available {
		t.Fatalf("an oath at level 2: %+v", p)
	}
	f := newResourceTable(t, "paladin", 3, 16)
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(oath)
	if !p.Available || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	f.replays(request, result)
	if f.ledger().Subclass != srd521.OathOfDevotion || !slices.ContainsFunc(f.sheet().Capabilities, func(c srd521.Capability) bool { return c.ID == "sacred-weapon" }) {
		t.Fatalf("saved: %+v", f.ledger())
	}
	f.refused(oath, "")
}

// #857: a Paladin prepares up to the table's count and replaces one spell for
// each completed Long Rest.
func TestIntegrationPaladinPreparesAndReplacesSpells(t *testing.T) {
	f := newResourceTable(t, "paladin", 2, 16)
	f.entitlePaladinCasting(srd521.CureWoundsSpell, srd521.DetectMagicID)
	choose := func(entry string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.ChoosePaladinSpells, EntryID: entry}
	}
	before := campaignSnapshot(t, f.campaign)
	learn := f.previewIntent(choose("learn-paladin-spell/" + srd521.BlessSpell))
	if !learn.Available || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", learn)
	}
	request := f.request(learn, uuid.Nil)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	f.replays(request, result)
	spells := func() []string {
		var ids []string
		for _, s := range f.sheet().Spellcasting.Spells {
			ids = append(ids, s.ID)
		}
		return ids
	}
	if !slices.Contains(spells(), srd521.PaladinBlessEntry) {
		t.Fatalf("spells: %v", spells())
	}
	f.refused(choose("learn-paladin-spell/"+srd521.HeroismSpell), "most your level allows")
	swap := choose("swap-paladin-spell/" + srd521.CureWoundsSpell + "/" + srd521.DivineFavorSpell)
	f.refused(swap, "Long Rest")
	if f.sheet().PaladinReplacement != nil {
		t.Fatal("a replacement before any rest")
	}
	f.spend(map[string]any{"last_long_rest": 0})
	if f.sheet().PaladinReplacement == nil {
		t.Fatal("no replacement after a rest")
	}
	request = f.request(f.previewIntent(swap), uuid.Nil)
	f.rollsBack(request, nil, actionStages...)
	request, result = f.races(request)
	f.replays(request, result)
	if got := spells(); slices.Contains(got, srd521.CureWoundsSpell) || !slices.Contains(got, srd521.DivineFavorSpell) {
		t.Fatalf("spells: %v", got)
	}
	f.refused(choose("swap-paladin-spell/"+srd521.DivineFavorSpell+"/"+srd521.CureWoundsSpell), "Long Rest")
}

// #863 and #880: Paladin's Smite casts Divine Smite once without a slot, and
// each Divine Smite of an Oath of Devotion Paladin of level 15 gives Half
// Cover until its next turn.
func TestIntegrationPaladinsSmiteAndSmiteOfProtection(t *testing.T) {
	f := newResourceTable(t, "paladin", 15, 16)
	f.spend(map[string]any{"subclass": srd521.OathOfDevotion})
	f.entitlePaladinCasting()
	f.wolfFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	free := game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.DivineSmiteSpell + ":" + srd521.CohortPaladinSmite, SlotLevel: 1}
	// No hit yet: the free cast waives no trigger.
	f.refused(free, "needs a hit you made")
	f.act(combat.EncounterUnarmed, "damage", f.target, 15, 1)
	cover := func() string { e := f.encounter(); return e.CoverOf(f.actor, "none") }
	if cover() != "none" {
		t.Fatal("an ordinary hit gave cover")
	}
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(free)
	if !p.Available || !containsCost(p.Costs, srd521.ResourcePaladinsSmite, 1) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	f.rollsBack(request, []int{1, 2}, actionStages[1:]...)
	request, result := f.races(request, 1, 2)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if f.ledger().PaladinSmiteSpent != 1 || len(f.ledger().SlotsSpent) != 0 || !slices.Contains(receipt.SourceIDs, srd521.SmiteOfProtectionSource) || cover() != "half" {
		t.Fatalf("receipt: %+v ledger %+v cover %s", receipt, f.ledger(), cover())
	}
	f.replays(request, result)

	// The cover holds through the foe's turn: a roll that would meet Armor
	// Class 14 misses 16. It ends when the Paladin's next turn starts.
	hp := f.hp()
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 10)
	if f.hp() != hp || cover() != "none" {
		t.Fatalf("hp %d was %d, cover %s", f.hp(), hp, cover())
	}

	// A second free cast is refused; a slot still works and gives the cover.
	f.act(combat.EncounterUnarmed, "damage", f.target, 15, 1)
	f.refused(free, "since your last Long Rest")
	slotted := f.previewIntent(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.DivineSmiteSpell, SlotLevel: 1})
	f.roll(f.request(slotted, f.target), 1, 2)
	if cover() != "half" || !slices.Equal(f.ledger().SlotsSpent, []int{1}) {
		t.Fatalf("slotted: %+v %s", f.ledger(), cover())
	}
}

// #880: Smite of Protection covers an ally in the aura too, against a foe's
// attack, until the Paladin's next turn. Another smite gives no cover.
func TestIntegrationSmiteOfProtectionCoversAnAlly(t *testing.T) {
	f := newResourceTable(t, "paladin", 15, 16)
	f.spend(map[string]any{"subclass": srd521.OathOfDevotion})
	f.entitlePaladinCasting(srd521.SearingSmiteSpell)
	ally := f.addNPC("Hound", 60)
	f.wolfFacts(f.target, 90, 5, "foe", ally)
	f.wolfFacts(ally, 60, 10, "ally")
	f.spellRuled(f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1, 1)
	cover := func(id uuid.UUID) string { e := f.encounter(); return e.CoverOf(id, "none") }
	foeAt := func(feet int) {
		f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.Space.DistanceFeet = &feet; return nil })
	}
	// endTurn moves the foe 30 feet away, so it bites the Hound (Armor Class
	// 12) with a total of 12, and the Hound misses it.
	endTurn := func(dice ...int) srd521.AttackReceipt {
		foeAt(30)
		got := npcReceipts(t, f.act(combat.EncounterEndTurn, "", uuid.Nil, dice...))
		foeAt(5)
		if len(got) != 2 || got[0].TargetID != ally.String() || got[0].Total != 12 {
			t.Fatalf("turns: %+v", got)
		}
		return got[0]
	}

	f.act(combat.EncounterUnarmed, "damage", f.target, 15, 1)
	f.roll(f.request(f.cast(srd521.SearingSmiteSpell, 1), f.target), 1)
	if cover(f.actor) != "none" || cover(ally) != "none" {
		t.Fatal("Searing Smite gave cover")
	}
	// The burn's d6, the save that ends it, the bite and the Hound's miss.
	if bite := endTurn(1, 20, 8, 1, 1); bite.Outcome != "hit" {
		t.Fatalf("no cover: %+v", bite)
	}

	f.act(combat.EncounterUnarmed, "damage", f.target, 15, 1)
	slotted := f.previewIntent(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.DivineSmiteSpell, SlotLevel: 1})
	f.roll(f.request(slotted, f.target), 1, 2)
	if cover(f.actor) != "half" || cover(ally) != "half" || cover(f.target) != "none" {
		t.Fatalf("cover: %s %s %s", cover(f.actor), cover(ally), cover(f.target))
	}
	if bite := endTurn(8, 1); bite.Outcome != "miss" {
		t.Fatalf("covered: %+v", bite)
	}
	if cover(ally) != "none" {
		t.Fatal("the cover outlived the Paladin's turn start")
	}
	if bite := endTurn(8, 1, 1); bite.Outcome != "hit" {
		t.Fatalf("after the cover: %+v", bite)
	}
}

// #877: at level 17 the Oath of Devotion Paladin has its oath spells without
// preparing them, and Shield of Faith adds 2 to its Armor Class.
func TestIntegrationDevotionSpellsAreCastWithoutPreparation(t *testing.T) {
	f := newResourceTable(t, "paladin", 17, 16)
	f.spend(map[string]any{"subclass": srd521.OathOfDevotion})
	f.entitlePaladinCasting(srd521.DetectMagicID)
	listed := map[string]bool{}
	for _, s := range f.sheet().Spellcasting.Spells {
		listed[s.ID] = s.Prepared && s.Playable
	}
	for _, id := range srd521.DevotionSpells(17) {
		if !listed[id] {
			t.Errorf("%s is not castable: %v", id, listed)
		}
	}
	ac := f.sheet().Defenses["armor-class"].Value
	p := f.cast(srd521.ShieldOfFaithSpell, 1)
	if !p.Available || !containsCost(p.Costs, "bonus-action", 1) {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.actor)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	f.replays(request, result)
	if got := f.sheet(); got.Defenses["armor-class"].Value != ac+2 || got.Concentration == nil || got.Concentration.Spell != srd521.ShieldOfFaithSpell {
		t.Fatalf("Armor Class %d was %d: %+v", got.Defenses["armor-class"].Value, ac, got.Concentration)
	}
	// Ending Concentration ends the bonus: casting another Concentration spell does it.
	f.roll(f.request(f.cast(srd521.DetectMagicID, 1), f.actor))
	if got := f.sheet().Defenses["armor-class"].Value; got != ac {
		t.Fatalf("Armor Class %d was %d", got, ac)
	}
	// Without the oath none of them is there.
	plain := newResourceTable(t, "paladin", 17, 16)
	plain.entitlePaladinCasting()
	if p := plain.cast(srd521.ShieldOfFaithSpell, 1); p.Available || !strings.Contains(p.Reason, "not available") {
		t.Fatalf("no oath: %+v", p)
	}
}
