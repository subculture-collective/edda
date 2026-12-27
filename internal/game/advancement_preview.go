package game

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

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
	p.SourceIDs, p.Options = []string{}, []string{}
	p.Reason = "A new level needs the next level's XP and every choice that level asks for. Level 20 is the last. Choose fixed or rolled HP."
	// A first Fighter or Cleric record moves onto the class record here.
	upgraded, _, err := srd521.UpgradeLegacyRecord(pc.Stats, pc.Level)
	if err != nil {
		p.Reason = err.Error()
		return result, nil
	}
	pc.Stats = upgraded
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || intent.Quantity != 0 || intent.Coins != nil || intent.Load != nil || intent.Craft != nil {
		return result, nil
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(pc.Stats, &envelope) != nil {
		return result, nil
	}
	lowered := "Your Constitution is lowered, and a new level's Hit Points read it. Restore the score before you advance."
	if class, _ := srd521.AdvancementClass(intent.EntryID); class != "" {
		options, sources, err := srd521.ClassLevelText(&envelope.Build, sheet, pc.Level, intent.EntryID)
		switch {
		case err != nil:
			p.Reason = err.Error()
		case srd521.ConstitutionReduced(pc.Stats):
			p.Reason = lowered
		default:
			p.Available, p.Reason, p.Options, p.SourceIDs, p.CostStatus = true, "", options, sources, "fixture-only"
		}
		return result, nil
	}
	hp, err := srd521.BindAdvancementChoice(&envelope.Build, pc.Level, intent.EntryID)
	if err != nil {
		p.Reason = err.Error()
		return result, nil
	}
	if srd521.ConstitutionReduced(pc.Stats) {
		p.Reason = lowered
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
	if t.Class == "monk" && !t.Entry {
		level := t.ClassLevel
		step := fmt.Sprintf("Monk %d to %d", t.From, level)
		if t.Raise {
			step = fmt.Sprintf("Raise Monk from class level %d to %d, character level %d to %d", level-1, level, t.From, t.From+1)
		}
		summary := fmt.Sprintf("%s. Proficiency Bonus +%d to +%d. Gain one d8 Hit Die. Keep current HP and spent uses. Monk level %d requires %d total XP. Martial Arts d%d, maximum %d Focus Points, Unarmored Movement +%d feet without armor or a Shield.", step, srd521.ProficiencyBonus(t.From), srd521.ProficiencyBonus(t.From+1), level, t.XP(), srd521.MartialArtsDie(level), srd521.FocusPoints(level), srd521.UnarmoredMovementFeet(level))
		var labels []string
		for _, gain := range t.MonkGains(&envelope.Build) {
			labels = append(labels, gain.Label)
		}
		if len(labels) > 0 {
			summary += " This level adds " + strings.Join(labels, ", ") + "."
		}
		switch {
		case t.Raise:
			summary += " Multiclass characters only list these grants."
		case level == 3:
			summary += " Confirm your subclass separately after advancing."
		case level == 4 || level == 8 || level == 12 || level == 16 || level == 19:
			summary += " Choose a feat after advancing."
		}
		p.Options = []string{summary}
	} else if t.Class == "wizard" && t.Raise {
		p.Options = []string{fmt.Sprintf("Wizard level %d. Character level %d to %d, Proficiency Bonus +%d to +%d, %d total XP required. Gain one d6 Hit Die. Keep current HP, equipment and proficiencies. %s", t.ClassLevel, t.From, t.From+1, srd521.ProficiencyBonus(t.From), srd521.ProficiencyBonus(t.From+1), t.XP(), t.WizardMulticlassSummary(&envelope.Build))}
	} else if t.Class == "sorcerer" && t.Raise {
		p.Options = []string{fmt.Sprintf("Sorcerer level %d. Character level %d to %d, Proficiency Bonus +%d to +%d, %d total XP required. Gain one d6 Hit Die. Keep current HP, equipment and proficiencies. %s", t.ClassLevel, t.From, t.From+1, srd521.ProficiencyBonus(t.From), srd521.ProficiencyBonus(t.From+1), t.XP(), t.SorcererMulticlassSummary(&envelope.Build))}
	} else if t.Entry {
		grants := srd521.MulticlassEntryGrants(&envelope.Build)
		p.Options = []string{fmt.Sprintf("Enter %s at class level 1; character level %d to %d, Proficiency Bonus +%d to +%d. Gain one d%d Hit Die; keep current HP. Later-class proficiencies: %s. %s level 1 features only; no saving throws, other skills, tools, starting equipment or healing.", t.Label, t.From, t.From+1, srd521.ProficiencyBonus(t.From), srd521.ProficiencyBonus(t.From+1), t.Die, grants, t.Label)}
		if t.Class == "wizard" {
			p.Options[0] += fmt.Sprintf(" %d total XP required. %s", t.XP(), t.WizardMulticlassSummary(&envelope.Build))
		}
		if t.Class == "sorcerer" {
			p.Options[0] += fmt.Sprintf(" %d total XP required. %s", t.XP(), t.SorcererMulticlassSummary(&envelope.Build))
		}
		if t.Class == "bard" {
			p.Options[0] += " " + t.BardEntrySummary(&envelope.Build)
		}
		if t.Class == "fighter" {
			p.Options[0] += " " + t.FighterSummary(&envelope.Build)
		}
		if t.Class == "ranger" || t.Class == "druid" {
			p.Options[0] += " " + t.ClassEntrySummary(&envelope.Build)
		}
		if t.Class == "barbarian" {
			p.Options[0] += " " + t.BarbarianSummary(&envelope.Build)
		}
	} else if t.Raise {
		p.Options = []string{fmt.Sprintf("Raise %s from class level %d to %d; character level %d to %d, Proficiency Bonus +%d to +%d. Gain one d%d Hit Die; keep current HP. %s level %d features only; no new proficiency, subclass, spell, other choice or healing.", t.Label, t.ClassLevel-1, t.ClassLevel, t.From, t.From+1, srd521.ProficiencyBonus(t.From), srd521.ProficiencyBonus(t.From+1), t.Die, t.Label, t.ClassLevel)}
	} else if t.Legacy {
		p.Options = []string{"Fighter 1 to 2; retain Defense and three weapon mastery choices. Gain one d10 Hit Die; keep current HP and spent Second Wind uses. Action Surge (one use; extra Action except Magic on your encounter turn) is available. Tactical Mind supports a saved failed check of Easy Strength (Athletics), DC 10."}
	} else if envelope.Build.CasterSummary() != "" {
		p.Options = []string{fmt.Sprintf("%s %d to %d. Proficiency Bonus +%d to +%d. Gain one d%d Hit Die. Keep current HP and spent uses and slots. %s", t.Label, t.From, t.ClassLevel, srd521.ProficiencyBonus(t.From), srd521.ProficiencyBonus(t.ClassLevel), t.Die, envelope.Build.CasterSummary())}
	} else if t.Class == "fighter" && t.ClassLevel > 0 {
		p.Options = []string{fmt.Sprintf("Fighter %d to %d. Proficiency Bonus +%d to +%d. Gain one d10 Hit Die. Keep current HP and spent feature uses. %s", t.From, t.ClassLevel, srd521.ProficiencyBonus(t.From), srd521.ProficiencyBonus(t.ClassLevel), t.FighterSummary(&envelope.Build))}
	} else if t.Class == "barbarian" && t.ClassLevel > 0 {
		p.Options = []string{fmt.Sprintf("Barbarian %d to %d. Proficiency Bonus +%d to +%d. Gain one d12 Hit Die. Keep current HP and spent Rage uses. Barbarian level %d requires %d total XP. %s", t.From, t.ClassLevel, srd521.ProficiencyBonus(t.From), srd521.ProficiencyBonus(t.ClassLevel), t.ClassLevel, t.XP(), t.BarbarianSummary(&envelope.Build))}
	} else if t.Class == "barbarian" {
		p.Options = []string{"Barbarian 4 to 5; Proficiency Bonus +2 to +3. Gain one d12 Hit Die; keep current HP. Fast Movement is derived from the new level; no other feature, eligibility or healing is granted."}
	} else {
		p.Options = []string{fmt.Sprintf("%s %d to %d. Proficiency Bonus +%d to +%d. Gain one d%d Hit Die. Keep current HP and spent feature uses. Features and resources follow the new level. Choose this level's subclass, spells, skills or feat after advancing.", t.Label, t.From, t.From+1, srd521.ProficiencyBonus(t.From), srd521.ProficiencyBonus(t.From+1), t.Die)}
	}
	p.SourceIDs = t.SourceIDs()
	if hp == "fixed" {
		p.Options = append(p.Options, fmt.Sprintf("Fixed HP: %d + Constitution (minimum 1) added to maximum HP.", t.Fixed))
	} else {
		p.Options = append(p.Options, fmt.Sprintf("Rolled HP: d%d + Constitution (minimum 1); roll only on confirmation and save the result.", t.Die))
	}
	p.CostStatus = "fixture-only"
	return result, nil
}
