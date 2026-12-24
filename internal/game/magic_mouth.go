package game

import (
	"context"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

type MagicMouthPlan struct {
	Declaration srd521.MagicMouthDeclaration
	Marks       []srd521.MagicMouthMark
	Trigger     *MagicMouthTriggered
}

func prepareMagicMouth(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, lock bool) (string, error) {
	if plan.Choice == srd521.MagicMouthTrigger {
		return prepareMagicMouthTrigger(ctx, db, campaign, pc, plan, lock)
	}
	const reason = "Magic Mouth needs your GM-attested spoken declaration for a single known visible object within 30 feet, not worn or carried by another creature."
	if pc.CurrentLocationID == nil {
		return reason, nil
	}
	var d srd521.MagicMouthDeclaration
	if !readContact(pc.Stats, srd521.MagicMouthRulingKey, &d) || d.Validate(*pc.CurrentLocationID) != nil || !d.Eligible() {
		return reason, nil
	}
	gear, err := readGear(ctx, db, campaign.ID, pc.ID, lock)
	if err != nil {
		return "", err
	}
	for _, g := range gear {
		if g.ID != d.Object || g.Quantity != 1 {
			continue
		}
		identity := readItemIdentity(g.Properties)
		if identity.Unreadable || identity.CoinRecord || identity.Barding != "" {
			continue
		}
		marks, e := srd521.DecodeMagicMouthMarks(g.Properties)
		if e != nil {
			continue
		}
		for _, m := range marks {
			if m.Declaration.Object != g.ID {
				return reason, nil
			}
		}
		material, e := plan.costly(ctx, db, campaign.ID, pc.ID, srd521.MagicMouthJadeID, srd521.MagicMouthJadeGP, lock)
		if e != nil {
			return "", e
		}
		if material == nil || material.ID == g.ID {
			return "Magic Mouth needs separate jade dust worth 10+ GP, consumed.", nil
		}
		plan.Targets = []CohortTarget{{ID: g.ID, Name: g.Name, Kind: "item", Raw: g.Properties}}
		plan.Material = material
		plan.MagicMouth = &MagicMouthPlan{Declaration: d, Marks: marks}
		return "", nil
	}
	return reason, nil
}
