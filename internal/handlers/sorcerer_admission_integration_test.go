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

func admittedSorcerer(t *testing.T) *classTable {
	t.Helper()
	history := []srd521.LanguageStep{{Language: "Dwarvish"}, {Language: "Elvish"}}
	languages, complete, err := srd521.CreationLanguages(history)
	if err != nil || !complete {
		t.Fatal(err, complete)
	}
	origin := srd521.OriginRecord{Version: "5.2.1", Background: "soldier", Alignment: "Neutral", Method: "standard", Assigned: []int{15, 14, 13, 12, 10, 8}, Adjustment: map[string]int{"strength": 2, "dexterity": 1}, History: history, Languages: languages}
	scores, err := origin.FinalScores()
	if err != nil {
		t.Fatal(err)
	}
	admission := srd521.SorcererAdmission{Origin: srd521.ClassOrigin{Class: "sorcerer", Species: "human", Background: "soldier", SpeciesSkill: "insight", ClassSkills: []string{"arcana", "persuasion"}}, Spells: sorcererAdmissionSpells()}
	provenance, err := srd521.PreviewClassOrigin(admission.Origin)
	if err != nil {
		t.Fatal(err)
	}
	skills := make([]string, 0, len(provenance.Skills))
	for _, skill := range provenance.Skills {
		skills = append(skills, skill.Skill)
	}
	return newClassTable(t, "creation_choice.json", 1, 7, 0, func(b map[string]any) {
		b["class"], b["abilities"], b["skills"], b["armor"], b["shield"], b["hit_dice"] = "sorcerer", scores, skills, "none", false, 1
		f := b["creation_choices"].(map[string]any)
		f["origin"], f["sorcerer_admission"] = origin, admission
	})
}

// trainedOnly checks what the class gives at level 1: proficiency in these saves
// and skills and no others, with simple weapons but not martial ones, and no
// training with any armor.
func (c *classTable) trainedOnly(class string, saves, skills []string) {
	c.t.Helper()
	sheet := c.sheet()
	for ability, save := range sheet.Saves {
		want := sheet.Abilities[ability].Modifier.Value
		if slices.Contains(saves, ability) {
			want += sheet.Proficiency.Value
		}
		if save.Value != want {
			c.t.Fatalf("%s save %d, want %d", ability, save.Value, want)
		}
	}
	for skill, value := range sheet.Skills {
		ability, _ := srd521.AbilityForSkill(skill)
		want := sheet.Abilities[ability].Modifier.Value
		if slices.Contains(skills, skill) {
			want += sheet.Proficiency.Value
		}
		if value.Value != want {
			c.t.Fatalf("%s %d, want %d", skill, value.Value, want)
		}
	}
	for weapon, trained := range map[string]bool{"dagger": true, "light-crossbow": true, "longsword": false, "shortbow": true, "longbow": false} {
		w, ok := srd521.LookupWeapon(weapon)
		if !ok || srd521.WeaponAttackerClass(sheet) != class || srd521.WeaponProficient(class, w.ItemWeapon) != trained {
			c.t.Fatalf("%s with a %s: class %q, want trained %v", class, weapon, srd521.WeaponAttackerClass(sheet), trained)
		}
	}
	for _, worn := range []struct{ name, id, want string }{
		{"Leather Armor", "leather-armor", "You have no training with Leather Armor"},
		{"Shield", "shield", "you have no training with Shields"},
	} {
		var item uuid.UUID
		c.must(testPool.QueryRow(c.t.Context(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties) VALUES($1,$2,$3,'armor','common',false,jsonb_build_object('srd521_id',$4::text)) RETURNING id`, c.campaign, c.actor, worn.name, worn.id).Scan(&item))
		c.confirm(c.request(game.ActionIntent{Kind: srd521.EquipmentEquip, EntryID: item.String()}, uuid.Nil))
		if got := strings.Join(c.sheet().ArmorPenalties, " "); !strings.Contains(got, worn.want) {
			c.t.Fatalf("%s: %q", worn.name, got)
		}
		c.confirm(c.request(game.ActionIntent{Kind: srd521.EquipmentRemove, EntryID: item.String()}, uuid.Nil))
	}
}

func sorcererAdmissionSpells() []string {
	return []string{srd521.FireBoltSpell, srd521.RayOfFrostSpell, srd521.ShockingGraspSpell, srd521.AcidSplashSpell, srd521.CharmPersonSpell, srd521.ShieldSpell}
}

func TestIntegrationSorcererLevelOneAdmission(t *testing.T) {
	for _, entry := range []string{"a", "b"} {
		t.Run("package-"+entry, func(t *testing.T) {
			c := admittedSorcerer(t)
			intent := game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: entry}
			before := campaignSnapshot(t, c.campaign)
			preview := c.prepare(intent)
			if !preview.Available || campaignSnapshot(t, c.campaign) != before || !strings.Contains(strings.Join(preview.Options, " "), "Sorcerer level 1") {
				t.Fatalf("preview=%+v", preview)
			}
			receipt := confirmChoiceOnce(t, c, intent, [2]string{"items", "INSERT"})
			if !strings.Contains(receipt.Reason, "Sorcerer level 1 confirmed") {
				t.Fatalf("receipt=%+v", receipt)
			}
			sheet := c.sheet()
			if srd521.WeaponAttackerClass(sheet) != "sorcerer" || sheet.MaxHP.Value != 7 || !srd521.HasFeature(sheet, srd521.FeatureInnateSorcery) || sheet.Spellcasting == nil || len(sheet.Spellcasting.Spells) != 6 {
				t.Fatalf("sheet=%+v", sheet)
			}
			c.trainedOnly("sorcerer", []string{"constitution", "charisma"}, []string{"arcana", "persuasion", "insight", "athletics", "intimidation"})
			var record struct{ Spells []string }
			c.must(testPool.QueryRow(t.Context(), `SELECT stats->'srd521_sorcerer_admission' FROM player_characters WHERE id=$1`, c.actor).Scan(&record))
			if !slices.Equal(record.Spells, sorcererAdmissionSpells()) {
				t.Fatalf("record=%+v", record)
			}
		})
	}
}

func TestIntegrationSorcererAdmissionRefusesChangedOrReplayedChoice(t *testing.T) {
	c := admittedSorcerer(t)
	concurrentCreation(t, c)
	for name, update := range map[string]string{
		"duplicate spell":   `jsonb_set(stats,'{srd521,creation_choices,sorcerer_admission,spells}','["fire-bolt","fire-bolt","ray-of-frost","shocking-grasp","acid-splash","charm-person"]'::jsonb)`,
		"wrong spell count": `jsonb_set(stats,'{srd521,creation_choices,sorcerer_admission,spells}','["fire-bolt","ray-of-frost","shocking-grasp","acid-splash","charm-person"]'::jsonb)`,
	} {
		t.Run(name, func(t *testing.T) {
			c := admittedSorcerer(t)
			c.exec(`UPDATE player_characters SET stats=`+update+` WHERE id=$1`, c.actor)
			if c.prepare(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}).Available {
				t.Fatal("offered malformed Sorcerer admission")
			}
		})
	}
	c = admittedSorcerer(t)
	request := c.request(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}, uuid.Nil)
	request.Intent.ActorID = uuid.New()
	c.refused(request, engine.ErrActionRefresh)
	confirmChoiceOnce(t, c, game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "b"}, [2]string{"items", "INSERT"})
	if c.prepare(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "b"}).Available {
		t.Fatal("replayed Sorcerer admission")
	}
}
