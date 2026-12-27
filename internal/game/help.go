package game

import (
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"github.com/google/uuid"
)

// prepareHelp previews the Help action in a fight: the player distracts an enemy within 5
// feet, and the next attack roll by one of its allies against that enemy has Advantage
// (docs/help-in-fights.md).
func prepareHelp(p *ActionPreview, intent ActionIntent, encounter *combat.Encounter, pc domain.PlayerCharacter) {
	p.Available, p.Modifier = false, nil
	p.Targets = []ActionTarget{}
	p.CostStatus = "encounter"
	p.SourceIDs = []string{combat.HelpSource}
	if intent.EntryID != "" || intent.ItemID != uuid.Nil || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		p.Reason = "Help names nothing but the enemy you distract."
		return
	}
	reason := "You can only distract an enemy within 5 feet of you."
	for _, foe := range encounter.Foes() {
		if why := encounter.HelpReason(foe.ID); why != "" {
			if encounter.InReach(pc.ID, foe.ID, 5) && encounter.Living(foe.ID) {
				reason = why
			}
			continue
		}
		p.Targets = append(p.Targets, foeTarget(encounter, foe.ID))
	}
	if len(p.Targets) == 0 {
		p.Reason = reason
		return
	}
	var allies []string
	for _, a := range encounter.Allies() {
		if a.HP > 0 && !encounter.Away(a.ID) {
			allies = append(allies, a.Name)
		}
	}
	p.Options = []string{"You distract an enemy within 5 feet of you. The next attack roll against it by one of your allies (" + strings.Join(allies, ", ") + ") has Advantage, until the start of your next turn."}
	p.Costs = []ActionCost{{ResourceID: "action", Amount: 1}}
	p.Available, p.Reason = true, ""
}

// foeTarget offers a creature of the encounter with its distance from the player.
func foeTarget(encounter *combat.Encounter, id uuid.UUID) ActionTarget {
	target := ActionTarget{ID: id, Label: encounterActorName(encounter, id)}
	if feet := encounter.DistanceTo(id); feet >= 0 {
		target.DistanceFeet = &feet
	}
	return target
}
