package game

import (
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// prepareHolyNimbus previews the Oath of Devotion Paladin's Holy Nimbus on its
// encounter turn: manifest it (Bonus Action, the use), end it (no action) or
// restore the spent use with a level 5 spell slot (no action). It rolls
// nothing.
func prepareHolyNimbus(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, now int, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err != nil || json.Unmarshal(pc.Stats, &envelope) != nil || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		unavailable("Holy Nimbus needs an Oath of Devotion Paladin.")
		return
	}
	if reason := srd521.HolyNimbusReason(envelope.Build, sheet, now, intent.EntryID); reason != "" {
		unavailable(reason)
		return
	}
	if encounter == nil || encounter.Status != "active" || !encounter.Active().Player {
		unavailable("Holy Nimbus needs your active encounter turn.")
		return
	}
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{"srd-5.2.1:character/feature/paladin/oath-of-devotion/holy-nimbus"}
	switch intent.EntryID {
	case "":
		if !encounter.Budget.BonusAction {
			unavailable("Your Bonus Action is already spent this turn.")
			return
		}
		p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}, {ResourceID: srd521.FeatureHolyNimbus, Amount: 1}}
		p.Options = []string{
			fmt.Sprintf("Holy Nimbus: with a Bonus Action, spend the use and imbue your aura with holy power for 10 minutes, until campaign second %d, or until you end it with no action.", now+srd521.HolyNimbusSeconds),
			fmt.Sprintf("While it shines and your aura is active, an enemy that starts its turn in the aura takes %d Radiant damage (Charisma modifier plus Proficiency Bonus). A Long Rest or a level 5 spell slot (no action) restores the use.", srd521.HolyNimbusDamage(sheet)),
		}
	case srd521.HolyNimbusDismissEntry:
		p.Costs = []ActionCost{}
		p.Options = []string{"End your Holy Nimbus with no action. The use stays spent."}
	case srd521.HolyNimbusRestoreEntry:
		p.Costs = []ActionCost{{ResourceID: srd521.SlotResource(sheet, srd521.HolyNimbusSlotLevel), Amount: 1}}
		p.Options = []string{"Restore your Holy Nimbus use with no action by expending one level 5 spell slot. Manifesting it again is a separate Bonus Action."}
	}
	p.Available, p.Reason = true, ""
}
