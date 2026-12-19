//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func admittedDruid(t *testing.T, order string) *classTable {
	return admittedDruidWithDex(t, order, false)
}

func admittedDruidWithDex(t *testing.T, order string, lowDex bool) *classTable {
	t.Helper()
	history := []srd521.LanguageStep{{Language: "Dwarvish"}, {Language: "Elvish"}}
	languages, complete, err := srd521.CreationLanguages(history)
	if err != nil || !complete {
		t.Fatal(err, complete)
	}
	origin := srd521.OriginRecord{Version: "5.2.1", Background: "soldier", Alignment: "Neutral", Method: "standard", Assigned: []int{15, 14, 13, 12, 10, 8}, Adjustment: map[string]int{"strength": 2, "dexterity": 1}, History: history, Languages: languages}
	if lowDex {
		origin.Assigned = []int{15, 8, 12, 13, 14, 10}
		origin.Adjustment = map[string]int{"strength": 2, "constitution": 1}
	}
	scores, err := origin.FinalScores()
	if err != nil {
		t.Fatal(err)
	}
	admission := srd521.DruidAdmission{Origin: srd521.ClassOrigin{Class: "druid", Species: "human", Background: "soldier", SpeciesSkill: "insight", ClassSkills: []string{"arcana", "nature"}, Order: order}, Spells: []string{"guidance", "mending", "cure-wounds", "detect-magic", "faerie-fire", "healing-word"}}
	if order == srd521.PrimalOrderMagician {
		admission.Spells = append(admission.Spells, "resistance")
	}
	provenance, err := srd521.PreviewClassOrigin(admission.Origin)
	if err != nil {
		t.Fatal(err)
	}
	skills := make([]string, 0, len(provenance.Skills))
	for _, skill := range provenance.Skills {
		skills = append(skills, skill.Skill)
	}
	c := newClassTable(t, "creation_choice.json", 1, 9, 0, func(b map[string]any) {
		b["class"], b["abilities"], b["skills"], b["armor"], b["shield"], b["hit_dice"] = "druid", scores, skills, "none", false, 1
		f := b["creation_choices"].(map[string]any)
		f["origin"] = origin
		f["druid_admission"] = admission
	})
	if sheet := c.sheet(); len(sheet.CreationChoices) == 0 {
		t.Fatal("Druid admission has no starting-equipment choices")
	}
	return c
}

func TestIntegrationDruidLevelOneAdmission701(t *testing.T) {
	for _, tc := range []struct {
		pack, order    string
		gold, cantrips int
	}{{"a", srd521.PrimalOrderMagician, 9, 3}, {"b", srd521.PrimalOrderWarden, 50, 2}} {
		t.Run(tc.order, func(t *testing.T) {
			c := admittedDruid(t, tc.order)
			intent := game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: tc.pack}
			preview := c.prepare(intent)
			terminal, err := c.engine().PreviewCreationChoice(engine.WithActor(t.Context(), c.actor), c.campaign, tc.pack)
			c.must(err)
			if !preview.Available || !terminal.Available || terminal.ExpectedRevision != preview.ExpectedRevision || !slices.Contains(preview.SourceIDs, srd521.DruidLevelOneSource) || !strings.Contains(strings.Join(preview.Options, " "), tc.order) {
				t.Fatalf("preview %+v; terminal %+v", preview, terminal)
			}
			receipt := confirmChoiceOnce(t, c, intent, [2]string{"items", "INSERT"})
			if receipt.GoldPieces != tc.gold || !strings.Contains(receipt.Reason, tc.order) || (tc.pack == "b" && len(receipt.Items) != 0) {
				t.Fatalf("receipt %+v", receipt)
			}
			sheet := c.sheet()
			if srd521.DruidLevel(sheet) != 1 || sheet.Proficiency.Value != 2 || sheet.MaxHP.Value != 9 || sheet.Spellcasting == nil || sheet.Spellcasting.Ability != "wisdom" {
				t.Fatalf("sheet %+v", sheet)
			}
			cantrips, regular, always := 0, 0, 0
			for _, spell := range sheet.Spellcasting.Spells {
				if spell.ID == srd521.SpeakWithAnimalsSpell && spell.SourceID == srd521.DruidicSource {
					always++
					continue
				}
				if len(spell.SlotLevels) == 0 {
					cantrips++
				} else {
					regular++
				}
			}
			if cantrips != tc.cantrips || regular != 4 || always != 1 {
				t.Fatalf("spell projection %d/%d/%d", cantrips, regular, always)
			}
			var made struct {
				Class  srd521.ClassOrigin
				Spells []string
			}
			c.must(testPool.QueryRow(t.Context(), `SELECT stats->'srd521_druid_admission' FROM player_characters WHERE id=$1`, c.actor).Scan(&made))
			if made.Class.Order != tc.order || made.Class.Class != "druid" || len(made.Spells) != tc.cantrips+4 {
				t.Fatalf("source record %+v", made)
			}
			c.exec("UPDATE player_characters SET hp=1 WHERE id=$1", c.actor)
			heal := game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.CureWoundsSpell, SlotLevel: 1}
			healed := receiptAs[srd521.CohortCastReceipt](t, c.confirm(c.request(heal, c.actor), 2, 2))
			if healed.Spell != srd521.CureWoundsSpell || healed.SlotsBefore-healed.SlotsAfter != 1 {
				t.Fatalf("cast %+v", healed)
			}
		})
	}
}

func TestIntegrationDruidLevelOneAdmissionStale701(t *testing.T) {
	c := admittedDruid(t, srd521.PrimalOrderMagician)
	intent := game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}
	req := c.request(intent, uuid.Nil)
	c.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,creation_choices,druid_admission,spells}','["guidance","guidance","resistance","cure-wounds","detect-magic","faerie-fire","healing-word"]') WHERE id=$1`, c.actor)
	c.refused(req, engine.ErrActionRefresh)
	if c.prepare(intent).Available {
		t.Fatal("duplicate spells admitted")
	}
	d := admittedDruid(t, srd521.PrimalOrderWarden)
	f := &featureTable{spatialFixture: &spatialFixture{t: t, campaign: d.campaign, actor: d.actor}, faces: &fallFaces{}}
	win, saved := f.races(d.request(intent, uuid.Nil))
	f.replays(win, saved)
}

func TestIntegrationDruidLevelOneAdmissionLowDex701(t *testing.T) {
	for _, pack := range []string{"a", "b"} {
		t.Run(pack, func(t *testing.T) {
			c := admittedDruidWithDex(t, srd521.PrimalOrderWarden, true)
			intent := game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: pack}
			receipt := confirmChoiceOnce(t, c, intent, [2]string{"items", "INSERT"})
			sheet := c.sheet()
			ac := sheet.Defenses["armor-class"]
			if sheet.Abilities["dexterity"].Score != 8 || ac.Value != 9 || len(ac.Derivation) != 2 || ac.Derivation[0].Value != 10 || ac.Derivation[1].Value != -1 {
				t.Fatalf("unarmored AC %+v, DEX %+v", ac, sheet.Abilities["dexterity"])
			}
			var owned, equipped int
			c.must(testPool.QueryRow(t.Context(), `SELECT count(*), count(*) FILTER (WHERE equipped) FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties->>'srd521_id' IN ('leather-armor','shield')`, c.campaign, c.actor).Scan(&owned, &equipped))
			if equipped != 0 || pack == "a" && (owned != 2 || receipt.GoldPieces != 9) || pack == "b" && (owned != 0 || receipt.GoldPieces != 50) {
				t.Fatalf("pack %s owned %d equipped %d; receipt %+v", pack, owned, equipped, receipt)
			}
		})
	}
}
