package game

import (
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// prepareIntimidatingPresence previews the Berserker's Intimidating Presence:
// a Bonus Action and the one use, aimed at creatures it chooses within the
// 30-foot Emanation from itself, or the entry "restore" (no action, one Rage
// use). It rolls and writes nothing. Each creature the encounter rules within
// 30 feet is offered with its own reason when it is out of reach, friend or
// foe; nothing is filtered for the player, and no creature's Hit Points are
// listed.
func prepareIntimidatingPresence(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		unavailable("Intimidating Presence needs the isolated Berserker.")
		return
	}
	if reason := srd521.PresenceReason(sheet, intent.EntryID); reason != "" {
		unavailable(reason)
		return
	}
	if encounter == nil || encounter.Status != "active" || !encounter.Active().Player {
		unavailable("Intimidating Presence needs your active encounter turn.")
		return
	}
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{srd521.IntimidatingPresenceSource}
	if intent.EntryID == srd521.PresenceRestoreEntry {
		rage, maximum := srd521.RageUses(sheet)
		p.Costs = []ActionCost{{ResourceID: srd521.FeatureRage, Amount: 1}}
		p.Options = []string{fmt.Sprintf("Restore your Intimidating Presence use with no action by expending one Rage use (%d of %d remain, %d after). Using it again is a separate Bonus Action.", rage, maximum, rage-1)}
		p.Available, p.Reason = true, ""
		return
	}
	if !encounter.Budget.BonusAction {
		unavailable("Your Bonus Action is already spent this turn.")
		return
	}
	for _, a := range encounter.Actors {
		if !a.Player && a.HP > 0 {
			p.Targets = append(p.Targets, channelOffer(encounter, a.ID, encounterActorName(encounter, a.ID), srd521.IntimidatingPresenceFeet, false))
		}
	}
	if !slices.ContainsFunc(p.Targets, func(t ActionTarget) bool { return t.UnavailableReason == "" }) {
		unavailable("No creature is ruled within 30 feet of you.")
		return
	}
	p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}, {ResourceID: srd521.ResourceIntimidatingPresence, Amount: 1}}
	p.Options = []string{fmt.Sprintf("Intimidating Presence: with a Bonus Action, spend the one use. Each creature you choose in a %d-foot Emanation from you makes a Wisdom saving throw (DC %d), and on a failure it has the Frightened condition for 1 minute. It repeats the save at the end of each of its turns, and a success ends the effect on it. A Long Rest, or an expended Rage use with no action, restores the use.", srd521.IntimidatingPresenceFeet, srd521.IntimidatingPresenceDC(sheet))}
	p.Available, p.Reason = true, ""
}
