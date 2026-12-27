package game

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

const startingCoinRecordReason = "This character already has a coin record; starting equipment is taken once, before any other coins."

// prepareCreationChoice previews one open starting equipment or subclass option
// of an isolated creation choice fixture. It writes nothing.
func prepareCreationChoice(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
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
	p.Reason = "This character has no open creation choice of that kind. Each starting equipment package or subclass is chosen once."
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || intent.Quantity != 0 || intent.Coins != nil || intent.Load != nil || intent.Craft != nil {
		return result, nil
	}
	if intent.Kind == srd521.SelectFeat {
		var envelope struct {
			Build *srd521.Build `json:"srd521"`
		}
		if json.Unmarshal(pc.Stats, &envelope) != nil {
			return result, nil
		}
		p.Reason = "This character has no open feat grant for that feat and choice."
		receipt, chosen, err := srd521.ResolveFeatSelection(envelope.Build, sheet, pc.Level, intent.EntryID)
		if err != nil {
			// A composed entry's rules say what is wrong with it.
			if srd521.ComposedFeatEntry(intent.EntryID) {
				p.Reason = err.Error()
			}
			return result, nil
		}
		result.CreationChoice, result.FeatChoice = receipt, chosen
		p.Available, p.Reason = true, ""
		p.Options = []string{receipt.Reason}
		p.SourceIDs = receipt.SourceIDs
		p.CostStatus = "fixture-only"
		return result, nil
	}
	if intent.Kind == srd521.ChoosePaladinStyle {
		var envelope struct {
			Build *srd521.Build `json:"srd521"`
		}
		if json.Unmarshal(pc.Stats, &envelope) != nil {
			return result, nil
		}
		receipt, _, err := srd521.ResolvePaladinStyle(envelope.Build, sheet, intent.EntryID)
		if err != nil {
			p.Reason = err.Error()
			return result, nil
		}
		result.CreationChoice = receipt
		p.Available, p.Reason, p.Options, p.SourceIDs, p.CostStatus = true, "", []string{receipt.Reason}, receipt.SourceIDs, "fixture-only"
		return result, nil
	}
	if intent.Kind == srd521.ChooseRangerStyle {
		var envelope struct {
			Build *srd521.Build `json:"srd521"`
		}
		if json.Unmarshal(pc.Stats, &envelope) != nil {
			return result, nil
		}
		receipt, _, err := srd521.ResolveRangerStyle(envelope.Build, sheet, intent.EntryID)
		if err != nil {
			p.Reason = err.Error()
			return result, nil
		}
		result.CreationChoice = receipt
		p.Available, p.Reason, p.Options, p.SourceIDs, p.CostStatus = true, "", []string{receipt.Reason}, receipt.SourceIDs, "fixture-only"
		return result, nil
	}
	if intent.Kind == srd521.ChooseRogueExpert {
		var envelope struct {
			Build *srd521.Build `json:"srd521"`
		}
		if json.Unmarshal(pc.Stats, &envelope) != nil {
			return result, nil
		}
		receipt, _, err := srd521.ResolveRogueExpertise(envelope.Build, sheet, intent.EntryID)
		if err != nil {
			p.Reason = err.Error()
			return result, nil
		}
		result.CreationChoice = receipt
		p.Available, p.Reason, p.Options, p.SourceIDs, p.CostStatus = true, "", []string{receipt.Reason}, receipt.SourceIDs, "fixture-only"
		return result, nil
	}
	if intent.Kind == srd521.ChooseRangerDeft {
		var envelope struct {
			Build *srd521.Build `json:"srd521"`
		}
		if json.Unmarshal(pc.Stats, &envelope) != nil {
			return result, nil
		}
		if intent.EntryID == "" {
			p.Options = append([]string{}, srd521.DeftChoiceOptions(envelope.Build, sheet)...)
			p.Reason = "Select one proficient skill and two languages with Deft Explorer."
			if len(p.Options) == 0 {
				p.Reason = "No Deft Explorer choice is open."
			}
			return result, nil
		}
		receipt, _, err := srd521.ResolveRangerDeftChoice(envelope.Build, sheet, intent.EntryID)
		if err != nil {
			p.Reason = err.Error()
			return result, nil
		}
		result.CreationChoice = receipt
		p.Available, p.Reason = true, ""
		p.Options = []string{receipt.Reason}
		p.SourceIDs = receipt.SourceIDs
		p.CostStatus = "fixture-only"
		return result, nil
	}
	if intent.Kind == srd521.ChooseRanger {
		var envelope struct {
			Build *srd521.Build `json:"srd521"`
		}
		if json.Unmarshal(pc.Stats, &envelope) != nil || envelope.Build == nil {
			return result, nil
		}
		receipt, _, err := srd521.ResolveRangerChoice(envelope.Build, sheet, intent.EntryID)
		if err != nil {
			p.Reason = err.Error()
			return result, nil
		}
		result.CreationChoice = receipt
		p.Available, p.Reason = true, ""
		p.Options = []string{receipt.Reason}
		p.SourceIDs = receipt.SourceIDs
		p.CostStatus = "fixture-only"
		return result, nil
	}
	if intent.Kind == srd521.ChooseCleric {
		var envelope struct {
			Build *srd521.Build `json:"srd521"`
		}
		if json.Unmarshal(pc.Stats, &envelope) != nil || envelope.Build == nil {
			return result, nil
		}
		receipt, _, err := srd521.ResolveClericChoice(envelope.Build, sheet, intent.EntryID)
		if err != nil {
			p.Reason = err.Error()
			return result, nil
		}
		result.CreationChoice = receipt
		p.Available, p.Reason = true, ""
		p.Options = []string{receipt.Reason}
		p.SourceIDs = receipt.SourceIDs
		p.CostStatus = "fixture-only"
		return result, nil
	}
	if intent.Kind == srd521.ChoosePaladinSpells {
		var envelope struct {
			Build *srd521.Build `json:"srd521"`
		}
		if json.Unmarshal(pc.Stats, &envelope) != nil || envelope.Build == nil {
			return result, nil
		}
		receipt, _, err := srd521.ResolvePaladinSpellChoice(envelope.Build, sheet, intent.EntryID)
		if err != nil {
			p.Reason = err.Error()
			return result, nil
		}
		result.CreationChoice = receipt
		p.Available, p.Reason, p.Options, p.SourceIDs, p.CostStatus = true, "", []string{receipt.Reason}, receipt.SourceIDs, "fixture-only"
		return result, nil
	}
	if intent.Kind == srd521.ChooseDruid {
		var envelope struct {
			Build *srd521.Build `json:"srd521"`
		}
		if json.Unmarshal(pc.Stats, &envelope) != nil || envelope.Build == nil {
			return result, nil
		}
		receipt, _, err := srd521.ResolveDruidChoice(envelope.Build, sheet, intent.EntryID)
		if err != nil {
			p.Reason = err.Error()
			return result, nil
		}
		result.CreationChoice = receipt
		p.Available, p.Reason = true, ""
		p.Options = []string{receipt.Reason}
		p.SourceIDs = receipt.SourceIDs
		p.CostStatus = "fixture-only"
		return result, nil
	}
	if intent.Kind == srd521.ChooseSorcerer {
		var envelope struct {
			Build *srd521.Build `json:"srd521"`
		}
		if json.Unmarshal(pc.Stats, &envelope) != nil || envelope.Build == nil {
			return result, nil
		}
		receipt, _, err := srd521.ResolveSorcererChoice(envelope.Build, sheet, intent.EntryID)
		if err != nil {
			p.Reason = err.Error()
			return result, nil
		}
		result.CreationChoice = receipt
		p.Available, p.Reason = true, ""
		p.Options = []string{receipt.Reason}
		p.SourceIDs = receipt.SourceIDs
		p.CostStatus = "fixture-only"
		return result, nil
	}
	if intent.Kind == srd521.ChooseBard {
		var envelope struct {
			Build *srd521.Build `json:"srd521"`
		}
		if json.Unmarshal(pc.Stats, &envelope) != nil || envelope.Build == nil {
			return result, nil
		}
		receipt, _, err := srd521.ResolveBardChoice(envelope.Build, sheet, intent.EntryID)
		if err != nil {
			p.Reason = err.Error()
			return result, nil
		}
		result.CreationChoice = receipt
		p.Available, p.Reason = true, ""
		p.Options = []string{receipt.Reason}
		p.SourceIDs = receipt.SourceIDs
		p.CostStatus = "fixture-only"
		return result, nil
	}
	if intent.Kind == srd521.ChooseWarlock {
		var envelope struct {
			Build *srd521.Build `json:"srd521"`
		}
		if json.Unmarshal(pc.Stats, &envelope) != nil || envelope.Build == nil {
			return result, nil
		}
		receipt, _, err := srd521.ResolveWarlockChoice(envelope.Build, sheet, intent.EntryID)
		if err != nil {
			p.Reason = err.Error()
			return result, nil
		}
		result.CreationChoice = receipt
		p.Available, p.Reason = true, ""
		p.Options = []string{receipt.Reason}
		p.SourceIDs = receipt.SourceIDs
		p.CostStatus = "fixture-only"
		return result, nil
	}
	if intent.Kind == srd521.ChooseOrigin && strings.HasPrefix(intent.EntryID, "background/gm/") {
		if pc.Level != 1 || pc.HP != pc.MaxHP || pc.Experience != 0 {
			return result, nil
		}
		result.CampaignBackground, err = CampaignBackgroundChoices(ctx, database, campaign.ID, pc.Stats, sheet, intent.EntryID)
		if err != nil {
			return nil, err
		}
		if result.CampaignBackground == nil {
			return result, nil
		}
	}
	receipt, err := srd521.ResolveCreationChoice(sheet, strings.SplitN(sheet.Scope, "-", 2)[0], pc.Level, intent.Kind, intent.EntryID)
	if err != nil {
		return result, nil
	}
	if intent.Kind == srd521.ChooseStartingEquipment {
		var envelope struct {
			Build srd521.Build `json:"srd521"`
		}
		if json.Unmarshal(pc.Stats, &envelope) != nil {
			return result, nil
		}
		if f := envelope.Build.CreationChoices; f != nil && f.BarbarianAdmission != nil {
			receipt.Reason += " Confirm Barbarian level 1 with a d12 Hit Die, two Rage uses, Unarmored Defense and Weapon Mastery for " + strings.Join(f.BarbarianAdmission.Masteries, " and ") + "."
			receipt.SourceIDs = append(receipt.SourceIDs, "srd-5.2.1:character/level/barbarian/1")
		}
		if f := envelope.Build.CreationChoices; f != nil && f.FighterAdmission != nil {
			receipt.Reason += " Confirm Fighter level 1 with a d10 Hit Die, " + f.FighterAdmission.Style + ", Second Wind and Weapon Mastery for " + strings.Join(f.FighterAdmission.Masteries, " and ") + "."
			receipt.SourceIDs = append(receipt.SourceIDs, "srd-5.2.1:character/level/fighter/1")
		}
		if f := envelope.Build.CreationChoices; f != nil && f.RangerAdmission != nil {
			receipt.Reason += " Confirm Ranger level 1 with a d10 Hit Die, Wisdom Spellcasting, Favored Enemy and Weapon Mastery. " + srd521.RangerAdmissionSummary(f.RangerAdmission) + "."
			receipt.SourceIDs = append(receipt.SourceIDs, "srd-5.2.1:character/level/ranger/1")
		}
		if f := envelope.Build.CreationChoices; f != nil && f.BardAdmission != nil {
			a := f.BardAdmission
			receipt.Reason += " Confirm Bard level 1 with a d8 Hit Die, Bardic Inspiration and Spellcasting. Class skills include " + strings.Join(a.Origin.ClassSkills, ", ") + ". Instrument proficiencies include " + strings.Join(a.Instruments, ", ") + ". Starting spells include " + strings.Join(a.Spells, ", ") + "."
			receipt.SourceIDs = append(receipt.SourceIDs, "srd-5.2.1:character/level/bard/1")
		}
		if f := envelope.Build.CreationChoices; f != nil && f.SorcererAdmission != nil {
			a := f.SorcererAdmission
			receipt.Reason += " Confirm Sorcerer level 1 with a d6 Hit Die, Innate Sorcery and Spellcasting. Class skills include " + strings.Join(a.Origin.ClassSkills, ", ") + ". Starting spells include " + strings.Join(a.Spells, ", ") + "."
			receipt.SourceIDs = append(receipt.SourceIDs, "srd-5.2.1:character/level/sorcerer/1")
		}
		if f := envelope.Build.CreationChoices; f != nil && f.WarlockAdmission != nil {
			receipt.Reason += " " + srd521.WarlockAdmissionSummary(f.WarlockAdmission) + ". Confirm d8 Hit Die and Charisma Pact Magic."
			previewPack := srd521.WarlockExpandedStartingEquipment(srd521.EquipmentPackage{ID: receipt.Choice, Items: receipt.Items, Gold: receipt.GoldPieces})
			if previewPack.ID == "" {
				return result, nil
			}
			if receipt.Choice == srd521.EquipmentPackageA {
				receipt.SourceIDs = append(receipt.SourceIDs, srd521.WarlockScholarsPackSource)
			}
			receipt.Items = previewPack.Items
		}
		if f := envelope.Build.CreationChoices; f != nil && f.DruidAdmission != nil {
			a := f.DruidAdmission
			receipt.Reason += " Confirm Druid level 1 with a d8 Hit Die, Wisdom Spellcasting, Druidic and " + a.Origin.Order + ". Class skills: " + strings.Join(a.Origin.ClassSkills, ", ") + "; spells: " + strings.Join(a.Spells, ", ") + "."
			receipt.SourceIDs = append(receipt.SourceIDs, srd521.DruidLevelOneSource)
		}
		if f := envelope.Build.CreationChoices; f != nil && f.WizardAdmission != nil {
			a := f.WizardAdmission
			receipt.Reason += fmt.Sprintf(" Confirm Wizard level 1 with a d6 Hit Die, Intelligence Spellcasting, Ritual Adept and Arcane Recovery. Class skills include %s. You learn %d cantrips, a six-spell initial book and %d prepared spells.", strings.Join(a.Origin.ClassSkills, ", "), len(a.Cantrips), len(a.Prepared))
			receipt.SourceIDs = append(receipt.SourceIDs, "srd-5.2.1:character/level/wizard/1")
		}
		if summary := envelope.Build.CreationChoices.AdmissionSummary(); summary != "" {
			receipt.Reason += " " + summary + "."
			receipt.SourceIDs = append(receipt.SourceIDs, "srd-5.2.1:character/level/"+receipt.Class+"/1")
		}
	}
	if intent.Kind == srd521.ChooseOrigin {
		if name := srd521.AlignmentChoice(intent.EntryID); name != "" && !srd521.AlignmentAllowed(name, false) {
			query := `SELECT EXISTS(SELECT 1 FROM srd521_alignment_approval WHERE campaign_id=$1 AND actor_id=$2 AND alignment=$3`
			if lock {
				query += " FOR SHARE"
			}
			var approved bool
			if err := database.QueryRow(ctx, query+")", campaign.ID, pc.ID, name).Scan(&approved); err != nil {
				return nil, err
			}
			if !approved {
				p.Reason = "This alignment is unavailable for this character."
				return result, nil
			}
			result.AlignmentApproved = approved
		}
	}
	if intent.Kind == srd521.ChooseStartingEquipment || (intent.Kind == srd521.ChooseOrigin && strings.HasPrefix(intent.EntryID, "background/")) {
		// A second coin record would make the character's coins unreadable.
		var coins bool
		if err := database.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND jsonb_exists(properties,'srd521_gold'))`, campaign.ID, pc.ID).Scan(&coins); err != nil {
			return nil, err
		}
		if coins {
			p.Reason = startingCoinRecordReason
			return result, nil
		}
	}
	result.CreationChoice = receipt
	p.Available, p.Reason = true, ""
	p.Options = []string{receipt.Reason}
	p.SourceIDs = receipt.SourceIDs
	p.CostStatus = "fixture-only"
	return result, nil
}
