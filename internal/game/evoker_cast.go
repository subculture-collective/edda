package game

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// EvokerChoices is what an Evoker may add to a previewed cast: the creatures
// Sculpt Spells can protect, and what Overchannel would do. A client previews
// the cast again with the option on its entry (srd521.EvokerEntry).
type EvokerChoices struct {
	Sculpt      *CarefulRecipients `json:"sculpt,omitempty"`
	Overchannel string             `json:"overchannel,omitempty"`
}

// CohortPower is what the Evoker's features do to a cast: the protected
// creatures, and whether its damage is at its maximum.
type CohortPower struct {
	Sculpted    []CarefulRecipient
	Overchannel bool
}

// Protection names the feature that makes a creature succeed on its save
// against the cast and take no damage, or "".
func (p *CohortPlan) Protection(id uuid.UUID) string {
	if p.Metamagic.Names("careful-spell", id) {
		return "Careful Spell"
	}
	if p.Power != nil && slices.ContainsFunc(p.Power.Sculpted, func(c CarefulRecipient) bool { return c.ID == id }) {
		return "Sculpt Spells"
	}
	return ""
}

// prepareEvoker reads the entry's Evoker options into the plan and offers the
// ones the cast can take. It returns why a chosen option can't apply, or "".
func prepareEvoker(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, build *srd521.Build, sheet *srd521.CharacterSheet, intent ActionIntent, preview *ActionPreview, lock bool) (string, error) {
	pick, spell := srd521.EvokerEntry(intent.EntryID), plan.Spell
	// A later beam still spares the creatures the cast was shaped around.
	if area := build.Casting.SpellCohort.Area; plan.Choice == srd521.CohortRepeat && area != nil && plan.Area != nil {
		for _, t := range plan.Area.Creatures {
			if slices.Contains(area.Sculpted, t.ID.String()) {
				plan.sculpt(CarefulRecipient{ID: t.ID, Label: t.Name})
			}
		}
	}
	choices := &EvokerChoices{}
	paid := slices.ContainsFunc(preview.Costs, func(c ActionCost) bool { return strings.HasPrefix(c.ResourceID, "spell-slot-") })
	if reason := srd521.SculptReason(sheet, spell, plan.Choice); reason != "" {
		if pick.Sculpting {
			return reason, nil
		}
	} else if plan.Area != nil {
		seen, err := publicCarefulRecipients(ctx, database, campaign, pc, plan.Area, sheet, lock)
		if err != nil {
			return "", err
		}
		seen.Limit = srd521.SculptLimit(max(spell.Level, intent.SlotLevel))
		if len(seen.Targets) > 0 {
			choices.Sculpt = seen
		}
		if pick.Sculpting {
			for _, id := range pick.Sculpt {
				i := slices.IndexFunc(seen.Targets, func(c CarefulRecipient) bool { return c.ID.String() == id })
				if i < 0 {
					return "Sculpt Spells protects other creatures you can see in the spell's area.", nil
				}
				plan.sculpt(seen.Targets[i])
			}
		}
	}
	if reason := srd521.OverchannelReason(sheet, spell, plan.Choice, intent.SlotLevel, paid); reason != "" {
		if pick.Overchannel {
			return reason, nil
		}
	} else {
		choices.Overchannel = srd521.OverchannelPreview(build, intent.SlotLevel)
		if pick.Overchannel {
			plan.power().Overchannel = true
			preview.Options = append(preview.Options, choices.Overchannel)
			preview.Costs = append(preview.Costs, overchannelCost(build)...)
			preview.SourceIDs = append(preview.SourceIDs, srd521.OverchannelSource())
		}
	}
	if choices.Sculpt != nil || choices.Overchannel != "" {
		preview.Evoker = choices
	}
	if pick.Sculpting {
		switch {
		case choices.Sculpt == nil:
			return "Sculpt Spells needs another creature you can see in the spell's area.", nil
		case len(pick.Sculpt) == 0:
			return "Choose the creatures Sculpt Spells protects.", nil
		case len(pick.Sculpt) > choices.Sculpt.Limit:
			return fmt.Sprintf("Sculpt Spells protects up to %d creatures from this spell.", choices.Sculpt.Limit), nil
		}
	}
	if plan.Power != nil && len(plan.Power.Sculpted) > 0 {
		preview.Options = append(preview.Options, "Sculpt Spells protects "+strings.Join(plan.Power.names(), ", ")+": each succeeds on its save and takes no damage.")
		preview.SourceIDs = append(preview.SourceIDs, srd521.SculptSource())
	}
	if bonus := srd521.EmpoweredEvocationBonus(sheet, spell); bonus > 0 && spell.NeedsComponents(plan.Choice) && srd521.ChoiceDealsDamage(spell.ID, plan.Choice) {
		preview.Options = append(preview.Options, fmt.Sprintf("Empowered Evocation: add %d to the first damage roll.", bonus))
		preview.SourceIDs = append(preview.SourceIDs, srd521.EmpoweredEvocationSource())
	}
	return "", nil
}

// overchannelCost is the free use a cast spends, while one is left.
func overchannelCost(build *srd521.Build) []ActionCost {
	if build.Features.OverchannelUses() > 0 {
		return nil
	}
	return []ActionCost{{ResourceID: srd521.FeatureOverchannel, Amount: 1}}
}

func (p *CohortPlan) power() *CohortPower {
	if p.Power == nil {
		p.Power = &CohortPower{}
	}
	return p.Power
}

func (p *CohortPlan) sculpt(c CarefulRecipient) {
	power := p.power()
	power.Sculpted = append(power.Sculpted, c)
}

func (p *CohortPower) names() []string {
	out := make([]string, 0, len(p.Sculpted))
	for _, c := range p.Sculpted {
		out = append(out, c.Label)
	}
	return out
}

// IDs are the protected creatures' IDs and names.
func (p *CohortPower) IDs() (ids, names []string) {
	if p == nil {
		return nil, nil
	}
	for _, c := range p.Sculpted {
		ids = append(ids, c.ID.String())
	}
	return ids, p.names()
}
