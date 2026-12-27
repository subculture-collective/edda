package game

import (
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// prepareLandsAid previews the Circle of the Land Druid's Land's Aid: a Magic
// action and one Wild Shape use, aimed at the creatures the encounter rules
// within 60 feet. Each living creature other than the Druid is offered, friend
// or foe, with its own reason when it is out of reach, as a creature to damage
// (the request's target_ids) and as the creature to heal (the entry
// heal:<creature>); the Druid itself may be the one healed. It rolls and writes
// nothing, and lists no creature's Hit Points.
func prepareLandsAid(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		unavailable("Land's Aid needs a Circle of the Land Druid.")
		return
	}
	if reason := srd521.LandsAidReason(sheet); reason != "" {
		unavailable(reason)
		return
	}
	heal, healing, err := srd521.LandsAidHeal(intent.EntryID)
	if err != nil {
		unavailable(err.Error())
		return
	}
	if encounter == nil || encounter.Status != "active" || !encounter.Active().Player {
		unavailable("Land's Aid needs your active encounter turn.")
		return
	}
	if !encounter.Budget.Action {
		unavailable("Your action is already spent this turn.")
		return
	}
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	for _, a := range encounter.Actors {
		if !a.Player && (a.HP > 0 || encounter.CanHeal(a)) {
			p.Targets = append(p.Targets, channelOffer(encounter, a.ID, encounterActorName(encounter, a.ID), srd521.LandsAidFeet, false))
		}
	}
	if healing && heal != pc.ID {
		i := slices.IndexFunc(p.Targets, func(t ActionTarget) bool { return t.ID == heal })
		switch {
		case i < 0:
			unavailable("The creature to heal is not offered.")
			return
		case p.Targets[i].UnavailableReason != "":
			unavailable("The creature to heal is out of reach: " + p.Targets[i].UnavailableReason)
			return
		}
	}
	p.MaxTargets = offeredTargets(p)
	p.Choices = []srd521.CreationChoice{
		{Kind: intent.Kind, Label: "Heal nobody"},
		{Kind: intent.Kind, EntryID: srd521.LandsAidHealPrefix + pc.ID.String(), Label: "Heal yourself"},
	}
	if encounter.Gathered() {
		p.Choices[0].Label = "Choose whom to heal"
	}
	for _, t := range p.Targets {
		if t.UnavailableReason == "" {
			p.Choices = append(p.Choices, srd521.CreationChoice{Kind: intent.Kind, EntryID: srd521.LandsAidHealPrefix + t.ID.String(), Label: "Heal " + t.Label})
		}
	}
	if encounter.Gathered() {
		// Outside a fight nobody is there to hurt.
		p.Targets, p.MaxTargets = []ActionTarget{}, 0
		if !healing {
			unavailable("Outside a fight Land's Aid only heals. Choose whom.")
			return
		}
	}
	if p.MaxTargets == 0 && !healing {
		unavailable("No creature is ruled within 60 feet.")
		return
	}
	uses, maximum := resourceOf(sheet, srd521.FeatureWildShape)
	level := srd521.DruidLevel(sheet)
	dice := srd521.LandsAidDice(level)
	p.Costs = []ActionCost{{ResourceID: "magic-action", Amount: 1}, {ResourceID: srd521.FeatureWildShape, Amount: 1}}
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{srd521.LandsAidSource}
	p.Options = []string{fmt.Sprintf("Land's Aid: spend your Magic action and 1 of %d Wild Shape uses (%d of %d remain). Choose the creatures within 60 feet (target_ids) that each make a Constitution saving throw (DC %d), taking %dd6 Necrotic damage on a failure and half on a success. One creature of your choice, yourself included (heal:<creature>), regains %dd6 Hit Points. It is not the Aid spell.", uses, uses-1, maximum, srd521.LandsAidDC(sheet), dice, dice)}
	p.Available, p.Reason = true, ""
}
