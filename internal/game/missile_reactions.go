package game

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// applySnare previews Gloves of Missile Snaring against the hit that waits, in its own
// window or in another Reaction's.
func applySnare(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, result *StoredAction, encounter *combat.Encounter, intent ActionIntent, lock bool) error {
	p := result.Preview
	refuse := func(reason string) error { p.Available, p.Reason = false, reason; return nil }
	if intent.Kind != combat.EncounterSnare && intent.Kind != combat.EncounterDecline {
		return refuse("Choose or decline the pending reaction before continuing.")
	}
	attack, _ := encounter.WaitingHit()
	if attack == nil || !encounter.Reaction.Pending.Snare || !plainIntent(intent) || encounter.Striker() == nil {
		return refuse("No hit is waiting for your gloves.")
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return refuse("Action previews are unavailable for this character build.")
	}
	p.Modifier, p.Targets, p.Costs, p.CostStatus = nil, []ActionTarget{}, []ActionCost{}, "encounter"
	p.SourceIDs = []string{"srd-5.2.1:content/items/" + srd521.GlovesOfSnaringID, "srd-5.2.1:content/combat/reactions"}
	hit := fmt.Sprintf("%s's %s hit you for %d %s damage, which is waiting.", encounter.Striker().Name, attack.Weapon, attack.Damage, attack.DamageType)
	if intent.Kind == combat.EncounterDecline {
		p.Options = []string{hit + " Declining spends no Reaction; you take it and " + goesOn(encounter)}
		return nil
	}
	held, err := ReadHeldObjects(ctx, database, campaign.ID, pc.ID, lock)
	if err != nil {
		return err
	}
	if _, busy := FreeHand(held, GrapplingHands(encounter, pc.ID)); busy != nil || !srd521.CanSnare(pc.Stats, attack, result.Clock) {
		return refuse("You need to wear your Gloves of Missile Snaring and have a free hand.")
	}
	copy := *encounter
	state := *encounter.Reaction
	copy.Reaction = &state
	if err := copy.SpendSnare(); err != nil {
		return refuse("No eligible reaction is pending.")
	}
	p.Costs = []ActionCost{{ResourceID: "reaction", Amount: 1}}
	p.Options = []string{fmt.Sprintf("%s Your Gloves of Missile Snaring lower it by 1d10 %+d (Dexterity), before any Resistance, and you catch the missile if that takes it to 0.", hit, sheet.Abilities["dexterity"].Modifier.Value)}
	return nil
}
