package game

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// ShieldSlot is the lowest slot level at which the caster could cast Shield
// now, or 0 with the reason it can't. slot 0 asks for any level; another value
// checks that level only.
func ShieldSlot(stats []byte, sheet *srd521.CharacterSheet, slot int) (int, string) {
	return reactionSpellSlot(stats, sheet, srd521.ShieldSpell, "", slot)
}

// goesOn is what follows the player's answer to a creature's hit.
func goesOn(encounter *combat.Encounter) string {
	if encounter.LeavingPending() {
		return "your turn goes on, before your step."
	}
	return "the creature's turn resumes."
}

// applyShield previews the caster's decision on a hit waiting for it: cast
// Shield with a slot or a scroll, or decline. Nothing is rolled or spent by the
// preview.
func applyShield(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, result *StoredAction, encounter *combat.Encounter, intent ActionIntent, lock bool) error {
	p := result.Preview
	refuse := func(reason string) error { p.Available, p.Reason = false, reason; return nil }
	trigger := encounter.Reaction.Pending
	if intent.Kind != combat.EncounterShield && intent.Kind != combat.EncounterDecline {
		return refuse("Choose or decline the pending reaction before continuing.")
	}
	hit := trigger.Shield
	if hit == nil || hit.Attack == nil || intent.Ability != "" || intent.Skill != "" || intent.EntryID != "" || (intent.Kind == combat.EncounterDecline && intent.SlotLevel != 0) || encounter.Striker() == nil {
		return refuse("This reaction trigger is unavailable.")
	}
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.Costs = []ActionCost{}
	p.CostStatus = "encounter"
	p.SourceIDs = []string{srd521.SourceID(srd521.ShieldSpell), "srd-5.2.1:content/combat/reactions"}
	attack := hit.Attack
	waiting := fmt.Sprintf("%s's %s %s (total %d against your Armor Class %d) for %d %s damage, which is waiting.", encounter.Striker().Name, attack.Weapon, attack.Outcome, attack.Total, hit.ArmorClass, attack.Damage, attack.DamageType)
	if intent.Kind == combat.EncounterDecline {
		p.Options = []string{waiting + " Declining spends no Reaction or spell slot; you take it and " + goesOn(encounter)}
		return nil
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return refuse("Action previews are unavailable for this character build.")
	}
	if reason, err := readReactionSpell(ctx, database, campaign, pc, result, sheet, intent, lock); err != nil || reason != "" {
		p.Available, p.Reason = false, reason
		return err
	}
	copy := *encounter
	state := *encounter.Reaction
	copy.Reaction = &state
	if err := copy.SpendShield(); err != nil {
		return refuse(err.Error())
	}
	if reason := encounter.ReactionCastReason(result.Scroll == nil); reason != "" {
		return refuse(reason)
	}
	trial := *attack
	srd521.ApplyShield(&trial, hit.ArmorClass)
	outcome := "the hit still lands (a natural 20, or a total of " + fmt.Sprint(trial.Total) + " that meets it)"
	if trial.Outcome == "miss" {
		outcome = "the hit becomes a miss"
	}
	casting, costs := result.reactionCasting(sheet)
	p.Costs = costs
	p.Options = append(result.scrollOption(sheet), fmt.Sprintf("%s Shield (%s, Reaction): +%d Armor Class until the start of your next turn, so %d to %d against this attack; %s.", waiting, casting, srd521.ShieldArmorBonus, hit.ArmorClass, hit.ArmorClass+srd521.ShieldArmorBonus, outcome))
	return nil
}
