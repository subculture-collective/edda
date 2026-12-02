package game

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func prepareAdvancement(ctx context.Context, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent) (*StoredAction, error) {
	p, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "strength"})
	if err != nil {
		return nil, err
	}
	p.Intent = intent
	result := &StoredAction{Preview: p}
	if !p.Available {
		return result, nil
	}
	p.Available = false
	p.Modifier = nil
	p.Reason = "Advance only a level 1 Fighter with 300 earned XP, the isolated level 4 Barbarian fixture with 6,500, or an isolated Fighter, Bard, Cleric, Druid, Monk, Paladin, Warlock or Rogue fixture below level 20 with the next level's XP, once; choose fixed or rolled HP."
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || (intent.EntryID != "fixed" && intent.EntryID != "roll") {
		return result, nil
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(pc.Stats, &envelope) != nil {
		return result, nil
	}
	if reason := srd521.MulticlassEntryReason(&envelope.Build, sheet, pc.Level); reason != "" {
		p.Reason = reason
		return result, nil
	}
	t, ok := srd521.SupportedTransition(&envelope.Build, sheet, pc.Level)
	if !ok || pc.Experience < t.XP() {
		return result, nil
	}
	p.Available, p.Reason = true, ""
	if t.Entry {
		grants := srd521.MulticlassEntryGrants(&envelope.Build)
		p.Options = []string{fmt.Sprintf("Enter %s at class level 1 (isolated multiclass fixture); character level %d to %d, Proficiency Bonus +%d to +%d. Gain one d%d Hit Die; keep current HP. Later-class proficiencies: %s. %s level 1 features only; no saving throws, other skills, tools, starting equipment or healing.", t.Label, t.From, t.From+1, srd521.ProficiencyBonus(t.From), srd521.ProficiencyBonus(t.From+1), t.Die, grants, t.Label)}
		p.SourceIDs = []string{"srd-5.2.1:content/character/level-advancement", "srd-5.2.1:content/character/multiclassing", "srd-5.2.1:content/" + t.Class + "/core-traits"}
	} else if t.Raise {
		p.Options = []string{fmt.Sprintf("Raise %s from class level %d to %d (isolated multiclass fixture); character level %d to %d, Proficiency Bonus +%d to +%d. Gain one d%d Hit Die; keep current HP. %s level %d features only; no new proficiency, subclass, spell, other choice or healing.", t.Label, t.ClassLevel-1, t.ClassLevel, t.From, t.From+1, srd521.ProficiencyBonus(t.From), srd521.ProficiencyBonus(t.From+1), t.Die, t.Label, t.ClassLevel)}
		p.SourceIDs = []string{"srd-5.2.1:content/character/level-advancement", "srd-5.2.1:content/character/multiclassing", "srd-5.2.1:content/" + t.Class + "/core-traits"}
	} else if t.Legacy {
		p.Options = []string{"Fighter 1 to 2; retain Defense and three weapon mastery choices. Gain one d10 Hit Die; keep current HP and spent Second Wind uses. Action Surge (one use; extra Action except Magic on your encounter turn) is available. Tactical Mind supports a saved failed check from the selected Edda Easy Strength (Athletics) DC 10 fixture."}
		p.SourceIDs = []string{"srd-5.2.1:content/character/level-advancement", "srd-5.2.1:content/fighter/action-surge", "srd-5.2.1:content/fighter/tactical-mind"}
	} else if t.Class == "barbarian" {
		p.Options = []string{"Barbarian 4 to 5 (isolated fixture); Proficiency Bonus +2 to +3. Gain one d12 Hit Die; keep current HP. Fast Movement is derived from the new level; no other feature, eligibility or healing is granted."}
		p.SourceIDs = []string{"srd-5.2.1:content/character/level-advancement", "srd-5.2.1:content/barbarian/core-traits", "srd-5.2.1:content/barbarian/fast-movement"}
	} else {
		p.Options = []string{fmt.Sprintf("%s %d to %d (isolated fixture); Proficiency Bonus +%d to +%d. Gain one d%d Hit Die; keep current HP and spent feature uses. Features and resources are derived from the new level; no subclass, spell, other choice, eligibility or healing is granted.", t.Label, t.From, t.From+1, srd521.ProficiencyBonus(t.From), srd521.ProficiencyBonus(t.From+1), t.Die)}
		p.SourceIDs = []string{"srd-5.2.1:content/character/level-advancement", "srd-5.2.1:content/" + t.Class + "/core-traits"}
	}
	if intent.EntryID == "fixed" {
		p.Options = append(p.Options, fmt.Sprintf("Fixed HP: %d + Constitution (minimum 1) added to maximum HP.", t.Fixed))
	} else {
		p.Options = append(p.Options, fmt.Sprintf("Rolled HP: d%d + Constitution (minimum 1); roll only on confirmation and save the result.", t.Die))
	}
	p.CostStatus = "fixture-only"
	return result, nil
}
