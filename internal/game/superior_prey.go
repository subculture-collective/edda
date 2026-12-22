package game

import (
	"slices"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// superiorPreyOffer offers Superior Hunter's Prey's second creature on an
// action that can damage the creature the Hunter's own Hunter's Mark is on,
// and checks the chosen one. marked is that creature, or nil when the feature
// can't act; reason says why the chosen creature is refused, or "".
func superiorPreyOffer(p *ActionPreview, pc domain.PlayerCharacter, encounter *combat.Encounter, clock int, chosen string) (marked uuid.UUID, reason string) {
	active := encounter != nil && encounter.Status == "active"
	if sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience); err == nil && active {
		if i := slices.IndexFunc(encounter.Actors, func(a combat.EncounterActor) bool {
			return encounter.Living(a.ID) && srd521.SuperiorHuntersPreyReason(sheet, a.ID.String(), clock, encounter.Budget.SuperiorPreyUsed) == ""
		}); i >= 0 {
			marked = encounter.Actors[i].ID
			p.PreyTargets = preyTargets(encounter)
		}
	}
	switch {
	case chosen == "":
		return marked, ""
	case !active || !encounter.Multi():
		return marked, "Superior Hunter's Prey needs an encounter with a second foe."
	case encounter.Budget.SuperiorPreyUsed:
		return marked, "Superior Hunter's Prey was already used this turn."
	case !slices.ContainsFunc(p.PreyTargets, func(t ActionTarget) bool { return t.ID.String() == chosen }):
		return marked, "Superior Hunter's Prey needs your live Hunter's Mark and a different creature you can see."
	}
	return marked, ""
}

// offerSpellPrey does the same for a prepared spell cast, whose entry named
// chosen. Only a cast that keeps the Mark and can reach the marked creature is
// offered it.
func offerSpellPrey(p *ActionPreview, pc domain.PlayerCharacter, encounter *combat.Encounter, clock int, entry, chosen string) {
	spell, _, ok := srd521.ParseCohortEntry(entry)
	reason := "Superior Hunter's Prey can't follow that spell: it does not damage the creature your Hunter's Mark is on."
	if ok && (spell.Concentration == 0 || spell.ID == srd521.HuntersMarkSpell) {
		var marked uuid.UUID
		marked, reason = superiorPreyOffer(p, pc, encounter, clock, chosen)
		if !slices.ContainsFunc(p.Targets, func(t ActionTarget) bool { return t.ID == marked }) {
			p.PreyTargets = nil
			if chosen != "" {
				reason = "Superior Hunter's Prey needs a spell that can damage the creature your Hunter's Mark is on."
			}
		}
	}
	if chosen == "" {
		return
	}
	if reason != "" {
		p.Available, p.Reason = false, reason
		return
	}
	p.SourceIDs = append(p.SourceIDs, srd521.SuperiorHuntersPreySource)
}
