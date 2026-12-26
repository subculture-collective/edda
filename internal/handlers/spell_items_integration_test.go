//go:build integration

package handlers_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// spellItem gives the character an item it wears or holds, and is attuned to when
// the item needs that.
func (f *featureTable) spellItem(id string) uuid.UUID {
	f.t.Helper()
	return f.item(srd521.ItemLabel(id), fmt.Sprintf(`{"srd521_id":%q,"srd521_attuned":%v}`, id, srd521.Attunable(id)), id != srd521.ChimeOfOpeningID && !strings.HasPrefix(id, srd521.CrystalBallID))
}

func (f *featureTable) casts(item uuid.UUID) []string {
	f.t.Helper()
	records, err := game.LoadPlayerRecords(f.t.Context(), statedb.New(testPool), testPool, f.campaign)
	f.must(err)
	var out []string
	for _, c := range records.Inventory[slices.IndexFunc(records.Inventory, func(i domain.Item) bool { return i.ID == item })].Casts {
		out = append(out, c.ID)
	}
	return out
}

// #2357: a Fighter with no spells of its own casts from each worn, carried and
// held item. The item's record alone changes, and only by what the cast costs.
func TestIntegrationSpellItems(t *testing.T) {
	staged := stagedSpells()
	alone := func(entry string) spellStage {
		return spellStage{entry: entry, rule: func(*featureTable) {}}
	}
	minds := spellStage{entry: srd521.DetectThoughtsSpell, rule: func(f *featureTable) {
		s := sceneTable{ruledTable: ruledTable{f}}
		f.must(s.answer(s.form(game.SceneSubject{Spell: srd521.DetectThoughtsSpell, SlotLevel: 2}), game.SceneAnswers{"tells": {"Two minds upstairs."}}))
	}}
	lock := spellStage{entry: "knock", rule: func(f *featureTable) { knockObject(f.t, f, []string{"locked"}, false) }}
	for name, tc := range map[string]struct {
		item  string
		spell string
		stage spellStage
		// after is the item's charges, and again why a second cast is refused.
		after       int
		again, note string
	}{
		"Cape of the Mountebank":       {srd521.CapeOfTheMountebankID, srd521.DimensionDoorSpell, staged[srd521.DimensionDoorSpell], -1, "again until the next dawn", "Lightly Obscured until the end of your next turn"},
		"Chime of Opening":             {srd521.ChimeOfOpeningID, srd521.KnockSpell, lock, 9, "", "spends 1 use. The chime's clear tone"},
		"Crystal Ball":                 {srd521.CrystalBallID, srd521.ScryingSpell, staged[srd521.ScryingSpell], -1, "", ""},
		"Crystal Ball of Mind Reading": {srd521.CrystalBallOfMindsID, srd521.ScryingSpell, staged[srd521.ScryingSpell], -1, "", ""},
		"Hat of Disguise":              {srd521.HatOfDisguiseID, srd521.DisguiseSelfSpell, staged[srd521.DisguiseSelfSpell], -1, "", "ends if you take off the hat"},
		"Helm of Comprehending":        {srd521.HelmOfLanguagesID, srd521.ComprehendLanguagesSpell, alone("comprehend-languages"), -1, "", ""},
		"Helm of Telepathy":            {srd521.HelmOfTelepathyID, srd521.DetectThoughtsSpell, minds, -1, "again until the next dawn", ""},
		"Medallion of Thoughts":        {srd521.MedallionOfThoughtsID, srd521.DetectThoughtsSpell, minds, 4, "", "spends 1 charge and has 4 left"},
		"Ring of Animal Influence":     {srd521.RingOfAnimalsID, srd521.SpeakWithAnimalsSpell, alone("speak-with-animals"), 2, "", "spends 1 charge"},
		"Ring of Water Walking":        {srd521.RingOfWaterWalkingID, srd521.WaterWalkSpell, alone("water-walk"), -1, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			f := newResourceTable(t, "fighter", 5, 10)
			f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
			f.openFoe()
			item := f.spellItem(tc.item)
			if !slices.Contains(f.casts(item), tc.spell) {
				t.Fatalf("the inventory offers %v", f.casts(item))
			}
			tc.stage.rule(f)
			intent := game.ActionIntent{Kind: srd521.SpellCast, EntryID: tc.stage.entry, ItemID: item}
			before := campaignSnapshot(t, f.campaign)
			p := f.previewIntent(intent)
			if !p.Available || len(p.Targets) == 0 || campaignSnapshot(t, f.campaign) != before || slices.ContainsFunc(p.Costs, func(c game.ActionCost) bool {
				return strings.HasPrefix(c.ResourceID, "spell-slot") || strings.HasPrefix(c.ResourceID, "item:")
			}) {
				t.Fatalf("preview: %s %+v", p.Reason, p)
			}
			if tc.item == srd521.RingOfWaterWalkingID && (len(p.Targets) != 1 || p.Targets[0].ID != f.actor || p.MaxTargets > 1) {
				t.Errorf("the ring reaches %+v", p.Targets)
			}
			e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(maxDice{}))
			f.must(err)
			result, err := e.ConfirmAction(t.Context(), f.campaign, f.request(p, p.Targets[0].ID))
			f.must(err)
			r := receiptAs[srd521.CohortCastReceipt](t, result)
			if r.Spell != tc.spell || r.Charges == nil || r.SlotsAfter != r.SlotsBefore || !strings.Contains(r.Reason, tc.note) || f.charges(item) != max(tc.after, 0) && tc.after >= 0 || !slices.Contains(r.SourceIDs, srd521.SpellsFromItemsSource) {
				t.Fatalf("receipt: %+v, %d charges", r, f.charges(item))
			}
			if tc.again != "" {
				f.refused(intent, tc.again)
				if slices.Contains(f.casts(item), tc.spell) {
					t.Errorf("the inventory still offers %v", f.casts(item))
				}
			}
			f.sheet()
		})
	}
}

// #2357 I42: the circlet's three rays hit with its own +5, once until a dawn
// passes.
func TestIntegrationCircletOfBlasting(t *testing.T) {
	f := newResourceTable(t, "fighter", 5, 10)
	f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
	f.exec(`UPDATE campaign_time SET day=1,hour=23,minute=0,second=0 WHERE campaign_id=$1`, f.campaign)
	f.openFoe()
	f.spellRuled(f.target)
	circlet := f.magic("Circlet of Blasting", "misc", "uncommon", boughtMagic(srd521.CircletOfBlastingID, "standard", ""))
	blast := game.ActionIntent{Kind: srd521.SpellCast, EntryID: "scorching-ray", ItemID: circlet}
	f.refused(blast, "You must wear the Circlet of Blasting")
	f.roll(f.request(f.previewIntent(f.wear(circlet)), uuid.Nil))
	hat := f.item("Hat of Disguise", `{"srd521_id":"hat-of-disguise"}`, false)
	f.refused(f.wear(hat), "headwear")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	p := f.previewIntent(blast)
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "+5 to hit") {
		t.Fatalf("preview: %+v", p)
	}
	before := f.foeHP()
	rays := f.request(p, uuid.Nil)
	rays.TargetIDs = []uuid.UUID{f.target, f.target, f.target}
	// Each ray rolls twice: the foe stands beside the Fighter. The first two meet
	// its Armor Class with the +5, and the third misses it by one.
	hit := 14 - 5
	faces := []int{hit, hit, 1, 1, hit, 20, 2, 2, hit - 1, 20}
	f.rollsBack(rays, faces, append(slices.Clone(itemStages), [2]string{"npcs", "UPDATE"})...)
	rays, result := f.races(rays, faces...)
	f.replays(rays, result)
	if f.foeHP() != before-6 {
		t.Fatalf("the rays took %d", before-f.foeHP())
	}
	f.passTurn(1)
	f.refused(blast, "can't cast Scorching Ray again until the next dawn")
}

// #2051: a disguise from the hat uses the wearer's own save DC and ends for good
// when the hat comes off.
func TestIntegrationHatOfDisguiseEnds(t *testing.T) {
	f := newResourceTable(t, "fighter", 5, 10)
	hat := f.spellItem(srd521.HatOfDisguiseID)
	stagedSpells()[srd521.DisguiseSelfSpell].rule(f)
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.SpellCast, EntryID: "disguise-self", ItemID: hat}), f.actor))
	mark := func() (m srd521.DisguiseMark, shown bool) {
		var raw []byte
		f.must(testPool.QueryRow(t.Context(), `SELECT COALESCE(stats->'srd521_disguise_mark','{}') FROM player_characters WHERE id=$1`, f.actor).Scan(&raw))
		f.must(json.Unmarshal(raw, &m))
		return m, m.Cast != uuid.Nil && game.VerifiedDisguise(t.Context(), testPool, f.campaign, m)
	}
	worn, shown := mark()
	// 8, a Proficiency Bonus of 3 and no spellcasting modifier.
	if !shown || worn.DC != 11 {
		t.Fatalf("disguise %+v, shown %v", worn, shown)
	}
	off := f.request(f.previewIntent(f.takeOff(hat)), uuid.Nil)
	f.rollsBack(off, nil, [2]string{"items", "UPDATE"}, [2]string{"player_characters", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	off, result := f.races(off)
	f.replays(off, result)
	if !strings.Contains(result.Narrative, "Its disguise ends.") {
		t.Errorf("taking it off says %q", result.Narrative)
	}
	f.roll(f.request(f.previewIntent(f.wear(hat)), uuid.Nil))
	if m, shown := mark(); shown || m.Cast != uuid.Nil || game.VerifiedDisguise(t.Context(), testPool, f.campaign, worn) != true {
		t.Errorf("after wearing it again: %+v, shown %v", m, shown)
	}
}

// #2357 I27, I29, I45: the rod's healing and last charge, the lenses' levels, and
// the ring's Fear, which only Beasts feel.
func TestIntegrationChargedSpellItems(t *testing.T) {
	t.Run("Rod of Resurrection", func(t *testing.T) {
		f := newResourceTable(t, "fighter", 5, 10)
		f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
		f.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, f.actor)
		rod := f.item("Rod of Resurrection", `{"srd521_id":"rod-of-resurrection","srd521_attuned":true,"srd521_charges":1}`, true)
		if got := f.casts(rod); !slices.Equal(got, []string{srd521.HealSpell}) {
			t.Errorf("1 charge offers %v", got)
		}
		f.refused(chargeIntent("resurrection", rod, 0), "has 1 charge left, and this takes 5")
		r := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(chargeIntent("heal", rod, 0)), f.actor), 1))
		if f.hp() != f.number(`SELECT max_hp FROM player_characters WHERE id=$1`, f.actor) || f.charges(rod) != -1 || !strings.Contains(r.Reason, "disappears in a harmless burst of radiance") {
			t.Fatalf("%d HP, %d charges: %s", f.hp(), f.charges(rod), r.Reason)
		}
	})
	t.Run("Eyes of Charming", func(t *testing.T) {
		f := newWizardCastTable(t)
		eyes := f.spellItem(srd521.EyesOfCharmingID)
		f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target_facts}','{"humanoid":true}') WHERE id=$1`, f.target)
		p := f.previewIntent(chargeIntent("charm-person", eyes, 3))
		if options := strings.Join(p.Options, " "); !strings.Contains(options, "It takes 3 charges of the 3 left") || !strings.Contains(options, "save DC 13") || p.MaxTargets != 3 {
			t.Fatalf("preview: %+v", p)
		}
		f.refused(chargeIntent("charm-person", eyes, 4), "at that level")
	})
	t.Run("Ring of Animal Influence", func(t *testing.T) {
		s := newSceneTable(t, "wizard", 6, true, map[string]int{"Bones": 20})
		wolf := s.creature("Fang")
		s.names["Fang"] = wolf
		s.disclose("Fang")
		s.admit("wolf", wolf, 20, "none")
		s.fight(s.names["Bones"])
		ring := s.spellItem(srd521.RingOfAnimalsID)
		intent := chargeIntent("fear", ring, 0)
		s.must(s.answer(s.form(game.SceneFormSubject(s.previewIntent(intent).Intent)), game.SceneAnswers{"inside": {"Bones", "Fang"}}))
		// Only the wolf rolls: its 12 and +1 meet DC 13, so 11 misses it.
		r := receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(s.previewIntent(intent), s.actor), 11))
		frightened := map[uuid.UUID]bool{}
		for _, a := range s.encounter().Actors {
			frightened[a.ID] = a.Has(srd521.ConditionFrightened)
		}
		if !frightened[wolf] || frightened[s.names["Bones"]] || s.charges(ring) != 2 || !strings.Contains(fmt.Sprint(r.Results), "is no Beast: no effect") {
			t.Fatalf("frightened %v, %d charges: %+v", frightened, s.charges(ring), r.Results)
		}
	})
}

// A dawn gives each item back what its description says: a daily spell, all or
// some charges, and nothing to a chime.
func TestIntegrationSpellItemsAtDawn(t *testing.T) {
	f := newWizardCastTable(t)
	f.exec(`UPDATE campaign_time SET day=1,hour=23,minute=0,second=0 WHERE campaign_id=$1`, f.campaign)
	give := func(id, state string) uuid.UUID {
		return f.item(srd521.ItemLabel(id), fmt.Sprintf(`{"srd521_id":%q,"srd521_attuned":%v,%s}`, id, srd521.Attunable(id), state), true)
	}
	circlet, eyes := give(srd521.CircletOfBlastingID, `"srd521_spent":["scorching-ray"]`), give(srd521.EyesOfCharmingID, `"srd521_charges":0`)
	medallion, rod := give(srd521.MedallionOfThoughtsID, `"srd521_charges":1`), give(srd521.RodOfResurrectionID, `"srd521_charges":2`)
	chime := give(srd521.ChimeOfOpeningID, `"srd521_charges":3`)
	request := f.request(f.previewIntent(game.ActionIntent{Kind: srd521.LongRest}), uuid.Nil)
	request, result := f.races(request, 3)
	f.replays(request, result)
	if a, b, c, d := f.charges(eyes), f.charges(medallion), f.charges(rod), f.charges(chime); a != 3 || b != 4 || c != 3 || d != 3 || !slices.Contains(f.casts(circlet), srd521.ScorchingRaySpell) {
		t.Fatalf("eyes %d, medallion %d, rod %d, chime %d, circlet %v", a, b, c, d, f.casts(circlet))
	}
}
