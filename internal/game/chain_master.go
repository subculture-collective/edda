package game

import (
	"context"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// A familiar in an encounter (docs/summons.md): the actions of its stat block that its
// caster orders, Pact of the Chain's exchange of one attack, and what Investment of the
// Chain Master adds: the Bonus Action command that makes the familiar attack, and the
// Reaction that gives it Resistance against a hit.

const chainMasterSource = "srd-5.2.1:content/warlock/invocations/investment-of-the-chain-master"

// PlayersFamiliar is the player's living familiar in the encounter, or nil.
func PlayersFamiliar(encounter *combat.Encounter, pc uuid.UUID) *combat.EncounterActor {
	for _, a := range encounter.Allies() {
		if f := a.Foe; f != nil && f.Summon != nil && f.Summon.Familiar() && f.Summon.CasterID == pc.String() && a.HP > 0 && !encounter.Away(a.ID) {
			return &a
		}
	}
	return nil
}

// InvestedFamiliar is the player's living familiar in the encounter that
// Investment of the Chain Master infused, or nil.
func InvestedFamiliar(encounter *combat.Encounter, pc uuid.UUID) *combat.EncounterActor {
	if a := PlayersFamiliar(encounter, pc); a != nil && a.Foe.Summon.Investment != "" {
		return a
	}
	return nil
}

// projectFamiliar puts the familiar at a character's scene on its sheet.
func projectFamiliar(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet) error {
	f, err := ReadFamiliar(ctx, database, campaign, pc, false)
	if err != nil || f == nil || !f.Present {
		// A familiar that can't be read says so when the player uses it.
		return ctx.Err()
	}
	sheet.Familiar = &srd521.SheetFamiliar{Name: f.Target.Name, Orders: f.Summon.FamiliarOrders()}
	if srd521.HasFeature(sheet, srd521.FeaturePactOfTheChain) {
		sheet.Familiar.Strikes = f.Summon.FamiliarStrikes()
	}
	return nil
}

// familiarTurn is what a familiar does on its turns, before a fight starts.
func familiarTurn(s srd521.Summon) string {
	out := "on its turn it takes the Dodge action"
	if len(s.BlockOrders()) > 0 {
		out += ", or the action that you tell it to take: Help, or one of its stat block"
	} else {
		out += ", or the Help action when you tell it to"
	}
	if s.Investment != "" {
		return out + ". It attacks when you command it to with a Bonus Action."
	}
	return out + ". It can't attack."
}

// FamiliarOrderCommand is the command that an order's entry gives a familiar: an action of
// its stat block, or "" for the Dodge action, which it takes without one.
func FamiliarOrderCommand(entry string) string {
	if entry == srd521.SummonCommandDodge {
		return ""
	}
	return entry
}

// prepareFamiliarOrder previews what the player tells its familiar to do on its next turn.
func prepareFamiliarOrder(p *ActionPreview, intent ActionIntent, encounter *combat.Encounter, pc domain.PlayerCharacter) {
	p.Available, p.Modifier = false, nil
	p.Targets = []ActionTarget{}
	p.CostStatus = "encounter"
	p.SourceIDs = []string{srd521.SourceID(srd521.FindFamiliarSpell)}
	familiar := PlayersFamiliar(encounter, pc.ID)
	switch {
	case intent.EntryID == "" || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0:
		p.Reason = "Choose what your familiar does."
		return
	case familiar == nil:
		p.Reason = "Your familiar is not in this encounter."
		return
	case familiar.IsIncapacitated() || familiar.CantTakeActions():
		p.Reason = "Your familiar can't act."
		return
	case familiar.Foe.Summon.Attacks():
		p.Reason = "You already commanded your familiar to attack on its next turn."
		return
	}
	p.Costs = []ActionCost{}
	command := FamiliarOrderCommand(intent.EntryID)
	if command == "" {
		p.Options = []string{familiar.Name + " takes the Dodge action on its next turn."}
		p.Available, p.Reason = true, ""
		return
	}
	if p.Reason = encounter.OrderReason(familiar.ID, command); p.Reason != "" {
		return
	}
	told := *familiar.Foe.Summon
	told.Command = command
	if srd521.FamiliarStands(command) {
		for _, id := range encounter.Distractable(familiar.ID) {
			p.Targets = append(p.Targets, foeTarget(encounter, id))
		}
		p.Available = true
		if command == srd521.FamiliarStay {
			p.SourceIDs = append(p.SourceIDs, srd521.FamiliarTouchSource)
			p.Options = []string{fmt.Sprintf("%s %s on its turns, until you tell it something else. While it is beside a creature and within %d feet of you, it can deliver your touch spells to it with its Reaction. It always obeys: this takes no action of yours.", familiar.Name, told.Order().What, srd521.FamiliarTouchFeet)}
			return
		}
		p.SourceIDs = append(p.SourceIDs, combat.HelpSource)
		p.Options = []string{fmt.Sprintf("%s %s on its next turn, and on each turn after it until you tell it something else. The next attack roll against that foe by you or another ally has Advantage, until the start of %s's next turn. It always obeys: this takes no action of yours.", familiar.Name, told.Order().What, familiar.Name)}
		if told.Flyby() {
			p.Options = append(p.Options, "Flyby: it flies in, helps, and flies back toward you as far as its Speed allows.")
		}
		return
	}
	p.Options = []string{fmt.Sprintf("%s %s on its next turn. It always obeys: this takes no action of yours.", familiar.Name, told.Order().What)}
	p.Available = true
}

// FamiliarExchange is Pact of the Chain's exchange with one foe: the familiar's attack, or
// why it can't make it.
func FamiliarExchange(encounter *combat.Encounter, familiar *combat.EncounterActor, entry string, foe uuid.UUID) (srd521.FamiliarAttackEntry, error) {
	shot, _ := encounter.ShotAt(familiar.ID, foe)
	return srd521.FamiliarAttack(*familiar.Foe.Summon, entry, shot)
}

// prepareFamiliarStrike previews Pact of the Chain's exchange: one attack of the player's
// Attack action for one attack that its familiar makes with its Reaction.
func prepareFamiliarStrike(p *ActionPreview, intent ActionIntent, encounter *combat.Encounter, pc domain.PlayerCharacter) {
	p.Available, p.Modifier = false, nil
	p.Targets = []ActionTarget{}
	p.CostStatus = "encounter"
	p.SourceIDs = []string{srd521.PactOfTheChainSource}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	familiar := PlayersFamiliar(encounter, pc.ID)
	switch {
	case err != nil || !srd521.HasFeature(sheet, srd521.FeaturePactOfTheChain):
		p.Reason = "Only a Warlock with Pact of the Chain lets its familiar attack in place of itself."
		return
	case intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0:
		p.Reason = "Choose the familiar's attack."
		return
	case familiar == nil:
		p.Reason = "Your familiar is not in this encounter."
		return
	case familiar.IsIncapacitated() || encounter.Slowed(familiar.ID):
		p.Reason = "Your familiar can't take a Reaction now."
		return
	case familiar.ReactionSpent:
		p.Reason = "Your familiar has used its Reaction. It gets it back at the start of its turn."
		return
	}
	if _, err := srd521.FamiliarAttack(*familiar.Foe.Summon, intent.EntryID, ""); err != nil {
		p.Reason = err.Error()
		return
	}
	var ways []string
	for _, id := range encounter.FamiliarStrikes(familiar.ID) {
		attack, err := FamiliarExchange(encounter, familiar, intent.EntryID, id)
		if err != nil {
			continue
		}
		foe := encounterActorName(encounter, id)
		target := ActionTarget{ID: id, Label: foe}
		if feet := encounter.DistanceTo(id); feet >= 0 {
			target.DistanceFeet = &feet
		}
		p.Targets = append(p.Targets, target)
		ways = append(ways, fmt.Sprintf("%s: %s at %+d (%s damage)", foe, attack.Name, attack.Bonus, attack.DamageType))
	}
	if len(p.Targets) == 0 {
		p.Reason = "Your familiar has no foe that it can attack from where it is."
		return
	}
	p.Options = []string{
		fmt.Sprintf("Pact of the Chain: you forgo one attack of your Attack action, and %s makes one attack with its Reaction.", familiar.Name),
		strings.Join(ways, ". ") + ".",
	}
	if intent.EntryID != srd521.SummonCommandAttack {
		p.SourceIDs = append(p.SourceIDs, chainMasterSource)
	}
	p.Costs = []ActionCost{{ResourceID: "attack-action", Amount: 1}}
	p.Available, p.Reason = true, ""
}

func prepareFamiliarCommand(p *ActionPreview, intent ActionIntent, encounter *combat.Encounter, pc domain.PlayerCharacter) {
	p.Available, p.Modifier = false, nil
	p.Targets = []ActionTarget{}
	p.CostStatus = "encounter"
	p.SourceIDs = []string{chainMasterSource, srd521.PactOfTheChainSource}
	familiar := InvestedFamiliar(encounter, pc.ID)
	switch {
	case intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0:
		p.Reason = "Choose the familiar's attack."
		return
	case familiar == nil:
		p.Reason = "No familiar infused by Investment of the Chain Master is in this encounter."
		return
	case familiar.IsIncapacitated() || familiar.CantTakeActions():
		p.Reason = "Your familiar can't act."
		return
	}
	attack, shoots, err := CommandedAttack(encounter, familiar, intent.EntryID)
	switch {
	case err != nil:
		p.Reason = err.Error()
	case encounter.EngagedFoe(familiar.ID) == nil && !encounter.CanReach(familiar.ID) && !shoots:
		p.Reason = "Your familiar can't get to a foe in one turn."
	case !encounter.Budget.BonusAction:
		p.Reason = "bonus action already spent"
	default:
		p.Options = []string{fmt.Sprintf("Investment of the Chain Master: %s takes the Attack action on its next turn, making %s at %+d (%s damage).", familiar.Name, AttackCount(attack), attack.Bonus, attack.DamageType)}
		p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}}
		p.Available, p.Reason = true, ""
	}
}

// CommandedAttack is what the familiar attacks with when it is commanded to now, and
// whether it shoots: it goes to a foe that it can get to in one turn, and shoots at one
// from where it is when there is none.
func CommandedAttack(encounter *combat.Encounter, familiar *combat.EncounterActor, entry string) (srd521.FamiliarAttackEntry, bool, error) {
	shot := ""
	if encounter.EngagedFoe(familiar.ID) == nil && !encounter.CanReach(familiar.ID) {
		if foe := encounter.Shot(familiar.ID); foe != nil {
			shot, _ = encounter.ShotAt(familiar.ID, foe.ID)
		}
	}
	attack, err := srd521.FamiliarAttack(*familiar.Foe.Summon, entry, shot)
	if encounter.Slowed(familiar.ID) {
		attack.Count = min(attack.Count, 1)
	}
	return attack, shot != "", err
}

// AttackCount words how often an Attack action makes an attack: "one Bite attack".
func AttackCount(a srd521.FamiliarAttackEntry) string {
	if a.Count == 2 {
		return "two " + a.Name + " attacks"
	}
	return "one " + a.Name + " attack"
}

// applyFamiliarWard previews the decision on a hit that waits against the
// familiar, or against a companion beside an Arrow-Catching Shield.
func applyFamiliarWard(result *StoredAction, encounter *combat.Encounter, intent ActionIntent) {
	p := result.Preview
	trigger := encounter.Reaction.Pending
	p.Available, p.Modifier = false, nil
	p.Targets = []ActionTarget{}
	p.Costs = []ActionCost{}
	p.CostStatus = "encounter"
	p.SourceIDs = []string{chainMasterSource, "srd-5.2.1:content/combat/reactions"}
	kind := combat.EncounterFamiliarWard
	if trigger.FamiliarWard.Shield {
		kind = combat.EncounterCatchArrow
		p.SourceIDs[0] = "srd-5.2.1:content/items/" + srd521.ArrowCatchingShieldID
	}
	switch {
	case intent.Kind != kind && intent.Kind != combat.EncounterDecline:
		p.Reason = "Choose or decline the pending reaction before continuing."
		return
	case intent.EntryID != "" || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || encounter.Active().Player || encounter.Active().ID != trigger.TargetID:
		p.Reason = "This reaction trigger is unavailable."
		return
	}
	hit := trigger.FamiliarWard.Attack
	p.Options = []string{fmt.Sprintf("%s hit your familiar for %d %s damage. Your Reaction gives it Resistance to that hit's damage; declining spends nothing.", hit.Weapon, hit.Damage, hit.DamageType)}
	if trigger.FamiliarWard.Shield {
		p.Options = []string{fmt.Sprintf("%s hit %s for %d %s damage, within 5 feet of you. With your Reaction your Arrow-Catching Shield makes you the target instead: its total of %d then has to meet your own Armor Class. Declining spends nothing.", hit.Weapon, hit.Target, hit.Damage, hit.DamageType, hit.Total)}
	}
	if intent.Kind == kind {
		if !encounter.Reaction.Available {
			p.Reason = "Your Reaction is spent."
			return
		}
		p.Costs = []ActionCost{{ResourceID: "reaction", Amount: 1}}
	}
	p.Available, p.Reason = true, ""
}
