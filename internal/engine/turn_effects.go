package engine

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// turnEffects resolves the effects on the active creature that act at this
// moment of its turn (combat.TurnEffect), the player's, a foe's or an ally's.
func (r *emanationRun) turnEffects(ctx context.Context, encounter *combat.Encounter, at string) error {
	for _, t := range encounter.TurnEffectsDue(at) {
		if !activeEncounter(encounter) {
			return nil
		}
		switch t.Kind {
		case combat.TurnEffectSearing:
			if err := r.searingBurn(ctx, encounter, t); err != nil {
				return err
			}
		case combat.TurnEffectPhantasmal:
			if err := r.phantasmalRepeat(ctx, encounter, t); err != nil {
				return err
			}
		case combat.TurnEffectHeroism:
			if err := r.heroismTurn(ctx, encounter, t); err != nil {
				return err
			}
		case combat.TurnEffectEnsnaring:
			if err := r.ensnaringBurn(ctx, encounter, t); err != nil {
				return err
			}
		case combat.TurnEffectEnfeebled, combat.TurnEffectLaughter, combat.TurnEffectSlow:
			if err := r.foeRollRepeat(ctx, encounter, t, false); err != nil {
				return err
			}
		case combat.TurnEffectPoison, combat.TurnEffectKnockOut:
			if err := r.cunningRepeat(ctx, encounter, t); err != nil {
				return err
			}
		case combat.TurnEffectBurning:
			if err := r.gearBurn(ctx, encounter, t); err != nil {
				return err
			}
		case combat.TurnEffectWound:
			if err := r.woundRepeat(encounter, t); err != nil {
				return err
			}
		case combat.TurnEffectDaze:
			encounter.EndTurnEffect(t.ID, t.TargetID)
			encounter.Budget.Dazed = true
			r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s is dazed: on this turn it can do only one of moving, taking an action or taking a Bonus Action.", actorName(encounter, t.TargetID)))
		case combat.TurnEffectFear:
			if err := r.fearTurn(ctx, encounter, t, at); err != nil {
				return err
			}
		case combat.TurnEffectWeird:
			if err := r.weirdTurn(ctx, encounter, t); err != nil {
				return err
			}
		case combat.TurnEffectConfusion:
			if err := r.confusionTurn(ctx, encounter, t, at); err != nil {
				return err
			}
		case combat.TurnEffectHeatMetal:
			r.pickUp(encounter, t.TargetID)
		case combat.TurnEffectBestowCurse:
			if err := r.curseDodge(ctx, encounter, t); err != nil {
				return err
			}
		case combat.TurnEffectCommand:
			// The word is followed during the turn itself (commandedTurn).
			encounter.EndTurnEffect(t.ID, t.TargetID)
			encounter.Budget.Commanded = t.Choice
			r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s follows your Command (%s) on this turn.", actorName(encounter, t.TargetID), t.Choice))
		default:
			return ErrActionRefresh
		}
	}
	if at == combat.TurnStart && activeEncounter(encounter) {
		r.dominateOrder(encounter)
	}
	return nil
}

// searingBurn is Searing Smite at the start of the target's turn: the Fire
// damage first, then the Constitution save that ends the spell on a success.
func (r *emanationRun) searingBurn(ctx context.Context, encounter *combat.Encounter, t combat.TurnEffect) error {
	rolls, total, err := srd521.RollCohortDice(t.Dice, t.Sides, r.dice)
	if err != nil {
		return err
	}
	hp, taken, resisted, err := damageCreature(ctx, r.tx, r.campaignID, t.TargetID, srd521.DamagePart{Type: t.DamageType, Amount: total}, encounter)
	if err != nil {
		return err
	}
	encounter.SetHP(t.TargetID, hp)
	name := actorName(encounter, t.TargetID)
	receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: t.ID, Spell: t.Spell, CreatureID: t.TargetID.String(), Creature: name, Trigger: srd521.ZoneTurnStart, Dice: rolls, Damage: taken, SourceIDs: []string{srd521.SourceID(t.Spell)}}
	burn := fmt.Sprintf("Searing Smite burns %s for %d fire damage (%s)%s", name, taken, joinFaces(rolls), srd521.ResistanceNote(resisted))
	if hp <= 0 || !activeEncounter(encounter) {
		encounter.EndTurnEffect(t.ID, t.TargetID)
		receipt.Reason = burn + "; it falls, and the spell ends."
		r.areaSaves = append(r.areaSaves, receipt)
		return nil
	}
	caster, err := r.readAreaCaster(ctx, encounter)
	if err != nil {
		return err
	}
	saver, err := saverFor(ctx, r.tx, r.campaignID, t.CasterID, caster.Location, t.TargetID, t.Ability, "none", t.DC, encounter)
	if err != nil {
		return err
	}
	if receipt.Success, err = saver.Save.Resolve(r.dice); err != nil {
		return err
	}
	if receipt.Success {
		encounter.EndTurnEffect(t.ID, t.TargetID)
		receipt.Reason = burn + ", then it succeeds on the Constitution save: Searing Smite ends."
	} else {
		receipt.Reason = burn + ", then it fails the Constitution save and keeps burning."
	}
	r.areaSaves = append(r.areaSaves, receipt)
	return nil
}

// dominateOrder gives the dominated creature whose turn starts the command it
// waits to follow (#1048).
func (r *emanationRun) dominateOrder(encounter *combat.Encounter) {
	id := encounter.Active().ID
	order, target := encounter.TakeOrder(id)
	if order == "" {
		return
	}
	said := "protects itself"
	switch order {
	case srd521.DominateApproach:
		encounter.Budget.Commanded, said = order, "comes to you as you commanded"
	case srd521.DominateAway:
		encounter.Budget.Commanded, said = srd521.CommandFlee, "moves away as you commanded"
	case srd521.DominateHalt:
		encounter.Budget.Commanded, said = srd521.ConfusionIdle, "stays where it is as you commanded"
	case srd521.SuggestLeave:
		encounter.Budget.Commanded, said = srd521.CommandFlee, "goes away as you suggested"
	case srd521.SuggestWait:
		encounter.Budget.Commanded, said = srd521.ConfusionIdle, "stands down as you suggested"
	case srd521.CompelToward:
		encounter.Budget.Commanded, said = order, "is compelled toward you"
	case srd521.CompelAway:
		encounter.Budget.Commanded, said = order, "is compelled away from you"
	case srd521.CompelAside:
		encounter.Budget.Commanded, said = order, "is compelled to one side of you"
	case srd521.WardAway:
		encounter.Budget.Commanded, said = srd521.CompelAway, "runs away in fear of your ward"
	case srd521.CalmIndifferent:
		encounter.Budget.Commanded, said = srd521.ConfusionIdle, "is Indifferent and stands down"
	case srd521.DominateAttack:
		encounter.Budget.Commanded, encounter.Budget.CommandedAt = order, target
		said = "attacks " + actorName(encounter, target) + " as you commanded"
	default:
		encounter.Budget.Commanded = srd521.BestowCurseDodgeCommand
	}
	r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s %s.", actorName(encounter, id), said))
}

// commandedTurn plays the word an NPC that failed Command's save follows on
// this turn. It reports whether the word ended the turn: an Approach that does
// not bring it within 5 feet of the caster leaves the rest of its turn.
func commandedTurn(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, emanation *emanationRun, command string) (bool, error) {
	npc := encounter.Active()
	switch command {
	case srd521.CommandGrovel:
		npc.Prone = true
	case srd521.ConfusionIdle:
		// No move and no action: the turn is over.
		return true, nil
	case srd521.ConfusionAttack:
		// One melee attack against a creature within reach, where it stands; with
		// no one within reach it takes no action. The attack follows the turn.
		return encounter.Space == nil || encounter.Space.Validate() != nil || encounter.Space.Melee() != nil, nil
	case srd521.BestowCurseDodgeCommand:
		// The Dodge action is the creature's whole action: it attacks no one,
		// and attack rolls against it have Disadvantage until its next turn.
		npc.Dodging = true
		return true, nil
	case srd521.CommandFlee, srd521.FearCommand, srd521.CompelAway:
		// Fear's creature takes the Dash action first, unless there is nowhere
		// to move.
		if command == srd521.FearCommand && encounter.Space != nil {
			if path := *encounter.Space; path.Move(combat.EncounterRetreat) == nil {
				_ = encounter.Spend(npc.ID, combat.EncounterDash)
			}
		}
		// It moves as far away as its movement and the declared path allow.
		// Its first step out of the player's reach waits for the player's
		// Opportunity Attack decision; finishWithdrawal then moves it on.
		emanation.noteSpeed(encounter)
		if offered, err := offerOpportunity(ctx, tx, campaignID, encounter, emanation, true); err != nil || offered {
			return false, err
		}
		for encounter.Status == "active" && encounter.Spend(npc.ID, combat.EncounterRetreat) == nil {
			if err := emanation.stepped(ctx, encounter, srd521.TriggerCreatureEnters); err != nil {
				return true, err
			}
		}
	case srd521.CompelAside:
		return false, emanation.aside(ctx, tx, encounter, false)
	case srd521.CommandApproach, srd521.DominateApproach, srd521.CompelToward:
		if encounter.Space == nil || encounter.Space.Validate() != nil {
			return true, ErrActionRefresh
		}
		emanation.noteSpeed(encounter)
		var stepErr error
		encounter.OnApproachStep(func() error {
			stepErr = emanation.stepped(ctx, encounter, srd521.TriggerCreatureEnters)
			return stepErr
		})
		_, within, err := encounter.Approach(5)
		encounter.OnApproachStep(nil)
		if err != nil {
			return true, cmp.Or(stepErr, ErrActionRefresh)
		}
		// A dominated creature does only what it was told to.
		return within || command == srd521.DominateApproach || encounter.Status != "active", nil
	}
	return true, nil
}

// confirmSearingSmite deals the smite's first Fire damage to the creature the
// player's open window names, closes the window, and leaves the burn on the
// creature's later turns, bound to this cast, slot and save DC.
func confirmSearingSmite(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, target game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
	if !activeEncounter(encounter) {
		return ErrActionRefresh
	}
	window := encounter.SmiteWindowOpen()
	if window == nil || window.TargetID != target.ID || !srd521.SmiteTriggerKind(window.Kind) {
		return ErrActionRefresh
	}
	// Each later turn reads the creature's ruled Constitution save.
	facts, err := game.ReadCreatureFacts(ctx, tx, campaignID, target.ID, pc.ID, pc.CurrentLocationID, true)
	if err != nil {
		return err
	}
	if facts == nil || facts.Defense == nil {
		return ErrActionRefresh
	}
	rolls, total, err := srd521.RollSearingSmite(r.SlotLevel, dice)
	if err != nil {
		return ErrActionRefresh
	}
	r.Dice, r.Total = rolls, total
	hp, taken, resisted, err := damageCreature(ctx, tx, campaignID, target.ID, srd521.DamagePart{Type: "fire", Amount: total}, encounter)
	if err != nil {
		return err
	}
	encounter.SetHP(target.ID, hp)
	encounter.CloseSmite()
	outcome := fmt.Sprintf("takes %d fire damage (%dd6)", taken, len(rolls)) + srd521.ResistanceNote(resisted)
	if hp > 0 && activeEncounter(encounter) {
		encounter.AddTurnEffect(combat.TurnEffect{ID: request.ActionID.String(), Kind: combat.TurnEffectSearing, Spell: srd521.SearingSmiteSpell, CasterID: pc.ID, TargetID: target.ID, At: combat.TurnStart, Ability: "constitution", DC: dc, Dice: srd521.SearingSmiteDice(r.SlotLevel), Sides: srd521.SearingSmiteSides, DamageType: "fire"}, srd521.SearingSmiteSeconds/6)
		outcome += fmt.Sprintf("; at the start of each of its turns for 1 minute it takes %dd6 fire damage, then makes a Constitution saving throw that ends the spell on a success", srd521.SearingSmiteDice(r.SlotLevel))
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: target.ID.String(), Target: target.Name, Outcome: outcome})
	return nil
}

// confirmCommand rolls each chosen creature's Wisdom save. One that fails
// follows the chosen word on its next turn.
func confirmCommand(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, choice string, targets []game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
	line := srd521.CommandLine(choice)
	if !activeEncounter(encounter) || line == "" || len(targets) > srd521.CommandTargets(r.SlotLevel) {
		return ErrActionRefresh
	}
	for _, t := range targets {
		a := encounterActor(encounter, t.ID)
		if t.Kind != "creature" || a == nil || a.Player || a.Ally || t.Defense == nil {
			return ErrActionRefresh
		}
		saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, t.ID, "wisdom", "none", dc, encounter)
		if err != nil || saver.Defense == nil {
			return cmpErr(err)
		}
		ok, err := saver.Save.Resolve(dice)
		if err != nil {
			return err
		}
		outcome := saveWord(ok, "wisdom") + ": no effect"
		if !ok {
			encounter.AddTurnEffect(combat.TurnEffect{ID: request.ActionID.String(), Kind: combat.TurnEffectCommand, Spell: srd521.CommandSpell, CasterID: pc.ID, TargetID: t.ID, At: combat.TurnStart, Choice: choice}, 1)
			outcome = saveWord(false, "wisdom") + ": " + line
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	}
	return nil
}

// confirmShiningSmite deals the smite's Radiant damage to the creature the
// player's open window names and, while the caster's Concentration on this
// cast lasts, gives attack rolls against it Advantage.
func confirmShiningSmite(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, target game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if !activeEncounter(encounter) {
		return ErrActionRefresh
	}
	window := encounter.SmiteWindowOpen()
	if window == nil || window.TargetID != target.ID || !srd521.SmiteTriggerKind(window.Kind) {
		return ErrActionRefresh
	}
	rolls, total, err := srd521.RollShiningSmite(r.SlotLevel, dice)
	if err != nil {
		return ErrActionRefresh
	}
	r.Dice, r.Total = rolls, total
	hp, taken, resisted, err := damageCreature(ctx, tx, campaignID, target.ID, srd521.DamagePart{Type: "radiant", Amount: total}, encounter)
	if err != nil {
		return err
	}
	encounter.SetHP(target.ID, hp)
	encounter.CloseSmite()
	// A new Concentration ends the caster's earlier concentration effects.
	endConcentrationEffects(encounter)
	outcome := fmt.Sprintf("takes %d radiant damage (%dd6)", taken, len(rolls)) + srd521.ResistanceNote(resisted)
	if hp > 0 && activeEncounter(encounter) {
		encounter.AddTurnEffect(combat.TurnEffect{ID: request.ActionID.String(), Kind: combat.TurnEffectShining, Spell: srd521.ShiningSmiteSpell, CasterID: pc.ID, TargetID: target.ID, Concentration: true}, srd521.EncounterRoundsPerMinute)
		outcome += "; while you concentrate, up to 1 minute, it sheds Bright Light in a 5-foot radius, attack rolls against it have Advantage, and it can't benefit from the Invisible condition"
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: target.ID.String(), Target: target.Name, Outcome: outcome})
	return nil
}

// heroismTurn gives Heroism's creature its Temporary Hit Points as its turn
// starts. Pools never add together: this automatic grant keeps the higher and
// asks no keep-or-replace choice.
func (r *emanationRun) heroismTurn(ctx context.Context, encounter *combat.Encounter, t combat.TurnEffect) error {
	name := actorName(encounter, t.TargetID)
	if t.Amount <= 0 {
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("Heroism gives %s no Temporary Hit Points: the caster's spellcasting modifier is not positive.", name))
		return nil
	}
	now, err := r.now(ctx, encounter)
	if err != nil {
		return err
	}
	grant, err := refreshTempHP(ctx, r.tx, r.campaignID, t.TargetID, t.Amount, srd521.SourceID(srd521.HeroismSpell), now)
	if err != nil {
		return err
	}
	r.areaNotes = append(r.areaNotes, fmt.Sprintf("Heroism: %s %s.", name, tempHPOutcome(grant)))
	return nil
}

// confirmHeroism leaves Heroism on each touched creature in the encounter,
// bound to this cast's Concentration.
func confirmHeroism(pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, targets []game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt) error {
	if !activeEncounter(encounter) || sheet.Spellcasting == nil {
		return ErrActionRefresh
	}
	// A new Concentration ends the caster's earlier concentration effects.
	endConcentrationEffects(encounter)
	amount := srd521.HeroismTempHP(sheet.Spellcasting.Modifier.Value)
	for _, t := range targets {
		if a := encounterActor(encounter, t.ID); a == nil || !a.Player || t.ID != pc.ID {
			return ErrActionRefresh
		}
		encounter.AddTurnEffect(combat.TurnEffect{ID: request.ActionID.String(), Kind: combat.TurnEffectHeroism, Spell: srd521.HeroismSpell, CasterID: pc.ID, TargetID: t.ID, At: combat.TurnStart, Amount: amount, Concentration: true}, srd521.EncounterRoundsPerMinute)
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: fmt.Sprintf("is immune to the Frightened condition and gains %d Temporary Hit Points at the start of each of its turns, while you concentrate, up to 1 minute", amount)})
	}
	return nil
}

// phantasmalRepeat is Phantasmal Killer at the end of the target's turn: the
// Wisdom save first; a failure deals the Psychic dice again, a success ends
// the spell.
func (r *emanationRun) phantasmalRepeat(ctx context.Context, encounter *combat.Encounter, t combat.TurnEffect) error {
	caster, err := r.readAreaCaster(ctx, encounter)
	if err != nil {
		return err
	}
	saver, err := saverFor(ctx, r.tx, r.campaignID, t.CasterID, caster.Location, t.TargetID, t.Ability, "none", t.DC, encounter)
	if err != nil {
		return err
	}
	name := actorName(encounter, t.TargetID)
	receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: t.ID, Spell: t.Spell, CreatureID: t.TargetID.String(), Creature: name, Trigger: srd521.ZoneTurnEnd, SourceIDs: []string{srd521.SourceID(t.Spell)}}
	if receipt.Success, err = saver.Save.Resolve(r.dice); err != nil {
		return err
	}
	if receipt.Success {
		encounter.EndTurnEffect(t.ID, t.TargetID)
		receipt.Reason = fmt.Sprintf("%s succeeds on the repeated Wisdom save: Phantasmal Killer ends on it.", name)
		r.areaSaves = append(r.areaSaves, receipt)
		return nil
	}
	rolls, total, err := srd521.RollCohortDice(t.Dice, t.Sides, r.dice)
	if err != nil {
		return err
	}
	hp, taken, resisted, err := damageCreature(ctx, r.tx, r.campaignID, t.TargetID, srd521.DamagePart{Type: t.DamageType, Amount: total}, encounter)
	if err != nil {
		return err
	}
	encounter.SetHP(t.TargetID, hp)
	receipt.Dice, receipt.Damage = rolls, taken
	receipt.Reason = fmt.Sprintf("%s fails the repeated Wisdom save and takes %d psychic damage (%s)%s.", name, taken, joinFaces(rolls), srd521.ResistanceNote(resisted))
	if hp <= 0 {
		encounter.EndTurnEffect(t.ID, t.TargetID)
	}
	r.areaSaves = append(r.areaSaves, receipt)
	return nil
}

// confirmPhantasmal rolls the target's Wisdom save and the Psychic dice: all of
// them on a failure, which leaves the spell on it, half on a success, which
// ends the spell.
func confirmPhantasmal(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, t game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
	if !activeEncounter(encounter) || t.Kind != "creature" || encounterActor(encounter, t.ID) == nil || t.Defense == nil {
		return ErrActionRefresh
	}
	saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, t.ID, "wisdom", "none", dc, encounter)
	if err != nil || saver.Defense == nil {
		return cmpErr(err)
	}
	ok, err := saver.Save.Resolve(dice)
	if err != nil {
		return err
	}
	rolls, total, err := srd521.RollPhantasmal(r.SlotLevel, dice)
	if err != nil {
		return ErrActionRefresh
	}
	r.Dice, r.Total = rolls, total
	amount := total
	if ok {
		amount = total / 2
	}
	hp, taken, resisted, err := damageCreature(ctx, tx, campaignID, t.ID, srd521.DamagePart{Type: "psychic", Amount: amount}, encounter)
	if err != nil {
		return err
	}
	encounter.SetHP(t.ID, hp)
	outcome := fmt.Sprintf("%s: takes %d psychic damage", saveWord(ok, "wisdom"), taken) + srd521.ResistanceNote(resisted)
	switch {
	case ok:
		outcome += ", and the spell ends"
	case hp > 0 && activeEncounter(encounter):
		encounter.AddTurnEffect(combat.TurnEffect{ID: request.ActionID.String(), Kind: combat.TurnEffectPhantasmal, Spell: srd521.PhantasmalKillerSpell, CasterID: pc.ID, TargetID: t.ID, At: combat.TurnEnd, Ability: "wisdom", DC: dc, Dice: len(rolls), Sides: srd521.PhantasmalSides, DamageType: "psychic", Concentration: true}, srd521.EncounterRoundsPerMinute)
		outcome += "; it has Disadvantage on ability checks and attack rolls, and at the end of each of its turns it saves again, taking the damage again on a failure"
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	return nil
}

// ensnaringHolds reports a creature still Restrained by this cast of Ensnaring
// Strike.
func ensnaringHolds(encounter *combat.Encounter, t combat.TurnEffect) bool {
	a := encounterActor(encounter, t.TargetID)
	id := srd521.EnsnaringInstanceID(t.ID)
	return a != nil && slices.ContainsFunc(a.Instances, func(i srd521.ConditionInstance) bool {
		return i.ID == id && i.Source == srd521.EnsnaringStrikeSource
	})
}

// endEnsnaring ends one cast's Ensnaring Strike on its target: the damage
// record and the Restrained instance, and no other condition.
func endEnsnaring(encounter *combat.Encounter, t combat.TurnEffect) {
	encounter.EndTurnEffect(t.ID, t.TargetID)
	encounter.EndAffliction(t.TargetID, t.ID)
}

// ensnaringBurn is Ensnaring Strike at the start of the target's turn: while
// the cast's Restrained instance is on it, it takes the spell's Piercing dice.
func (r *emanationRun) ensnaringBurn(ctx context.Context, encounter *combat.Encounter, t combat.TurnEffect) error {
	if !ensnaringHolds(encounter, t) {
		encounter.EndTurnEffect(t.ID, t.TargetID)
		return nil
	}
	rolls, total, err := srd521.RollCohortDice(t.Dice, t.Sides, r.dice)
	if err != nil {
		return err
	}
	hp, taken, resisted, err := damageCreature(ctx, r.tx, r.campaignID, t.TargetID, srd521.DamagePart{Type: t.DamageType, Amount: total}, encounter)
	if err != nil {
		return err
	}
	encounter.SetHP(t.TargetID, hp)
	name := actorName(encounter, t.TargetID)
	receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: t.ID, Spell: t.Spell, CreatureID: t.TargetID.String(), Creature: name, Trigger: srd521.ZoneTurnStart, Dice: rolls, Damage: taken, Success: false, SourceIDs: []string{srd521.SourceID(t.Spell)}}
	receipt.Reason = fmt.Sprintf("The vines of Ensnaring Strike deal %d piercing damage (%s) to the restrained %s%s.", taken, joinFaces(rolls), name, srd521.ResistanceNote(resisted))
	if hp <= 0 || !activeEncounter(encounter) {
		endEnsnaring(encounter, t)
		receipt.Reason += " It falls, and the spell ends."
	}
	r.areaSaves = append(r.areaSaves, receipt)
	return nil
}

// ensnaredEscape is a Restrained foe's action on its turn: a Strength
// (Athletics) check against the spell save DC, modified by the Strength
// modifier its ruling states. A success ends Ensnaring Strike. It reports
// whether the foe spent its action on the attempt.
func ensnaredEscape(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, emanation *emanationRun) (bool, error) {
	foe := encounter.Active()
	for _, t := range encounter.TurnEffectsOn(foe.ID) {
		if t.Kind != combat.TurnEffectEnsnaring || !ensnaringHolds(encounter, t) {
			continue
		}
		caster, err := emanation.readAreaCaster(ctx, encounter)
		if err != nil {
			return false, err
		}
		saver, err := saverFor(ctx, tx, campaignID, t.CasterID, caster.Location, foe.ID, "strength", "none", t.DC, encounter)
		if errors.Is(err, ErrActionRefresh) {
			// Its Strength modifier is not ruled, so it can't try.
			return false, nil
		}
		if err != nil {
			return false, err
		}
		// It is an ability check, which Bane doesn't reach.
		saver.Save.Bane = ""
		// A Hex that chose Strength gives the foe's Strength check Disadvantage.
		hexNote, byHex := "", false
		if hexed, err := hexedAbility(ctx, tx, campaignID, encounter, foe.ID, "strength"); err != nil {
			return false, err
		} else if hexed {
			saver.Save.Disadvantage, hexNote, byHex = true, " with Disadvantage from Hex", true
		}
		if encounter.SunlightSensitive(foe.ID) {
			saver.Save.Disadvantage = true
			hexNote += " with Disadvantage from sunlight"
		}
		if encounter.Seared(foe.ID) {
			saver.Save.Disadvantage = true
			hexNote += " with Disadvantage from Heat Metal"
		}
		ok, err := saver.Save.Resolve(emanation.dice)
		if err != nil {
			return false, err
		}
		receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: t.ID, Spell: t.Spell, CreatureID: foe.ID.String(), Creature: foe.Name, Trigger: "action", Success: ok, SourceIDs: []string{srd521.SourceID(t.Spell)}}
		if byHex {
			receipt.SourceIDs = append(receipt.SourceIDs, srd521.HexSource)
		}
		if ok {
			endEnsnaring(encounter, t)
			receipt.Reason = fmt.Sprintf("%s takes its action to break free with a Strength (Athletics) check%s: Ensnaring Strike ends on it.", foe.Name, hexNote)
		} else {
			receipt.Reason = fmt.Sprintf("%s takes its action to break free with a Strength (Athletics) check%s and fails.", foe.Name, hexNote)
		}
		emanation.areaSaves = append(emanation.areaSaves, receipt)
		return true, nil
	}
	return false, nil
}

// cunningRepeat is Poison's or Knock Out's Constitution save at the end of the
// target's turn. A success ends the effect and the condition it gave, and no
// other.
func (r *emanationRun) cunningRepeat(ctx context.Context, encounter *combat.Encounter, t combat.TurnEffect) error {
	a := encounterActor(encounter, t.TargetID)
	if a == nil || !slices.ContainsFunc(a.Instances, func(i srd521.ConditionInstance) bool { return i.ID == t.Choice }) {
		encounter.EndTurnEffect(t.ID, t.TargetID)
		encounter.EndAffliction(t.TargetID, t.ID)
		return nil
	}
	save, err := srd521.ResolveTargetSaveOf(t.Ability, t.Amount, a.SaveConditions(), "", t.DC, srd521.SavedBy(r.dice, a.ID.String(), a.Name))
	if err != nil {
		return err
	}
	receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: t.ID, Spell: t.Spell, CreatureID: t.TargetID.String(), Creature: a.Name, Trigger: srd521.ZoneTurnEnd, Success: save.Outcome == "success", SourceIDs: []string{"srd-5.2.1:content/rogue/cunning-strike"}}
	if receipt.Success {
		encounter.EndTurnEffect(t.ID, t.TargetID)
		encounter.EndAffliction(t.TargetID, t.ID)
		receipt.Reason = fmt.Sprintf("%s succeeds on the repeated %s saving throw: %s ends on it.", a.Name, t.Ability, t.Spell)
	} else {
		receipt.Reason = fmt.Sprintf("%s fails the repeated %s saving throw: %s continues.", a.Name, t.Ability, t.Spell)
	}
	r.areaSaves = append(r.areaSaves, receipt)
	return nil
}

// woundRepeat is the save of a creature wounded by a Sword of Wounding at the
// end of its turn: a success lets it regain Hit Points again.
func (r *emanationRun) woundRepeat(encounter *combat.Encounter, t combat.TurnEffect) error {
	a := encounterActor(encounter, t.TargetID)
	if a == nil {
		encounter.EndTurnEffect(t.ID, t.TargetID)
		return nil
	}
	save := srd521.AreaSave{Creature: creatureRoller(a), Ability: t.Ability, DC: t.DC, Modifier: t.Amount, AutoFail: a.AutoFailsSave(t.Ability), Bane: encounter.BaneOn(t.TargetID), Disadvantage: a.TakeStaggered() || encounter.CursedSave(t.TargetID, t.Ability), Advantage: t.Choice == srd521.MagicResistanceAdvantage}
	saved, err := save.Resolve(r.dice)
	if err != nil {
		return err
	}
	receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: t.ID, Spell: t.Spell, CreatureID: t.TargetID.String(), Creature: a.Name, Trigger: srd521.ZoneTurnEnd, Success: saved, SourceIDs: []string{"srd-5.2.1:content/items/" + srd521.SwordOfWoundingID}}
	if saved {
		encounter.EndTurnEffect(t.ID, t.TargetID)
		receipt.Reason = fmt.Sprintf("%s succeeds on the repeated Constitution saving throw: it can regain Hit Points again.", a.Name)
	} else {
		receipt.Reason = fmt.Sprintf("%s fails the repeated Constitution saving throw and still can't regain Hit Points.", a.Name)
	}
	r.areaSaves = append(r.areaSaves, receipt)
	return nil
}

// confirmEnsnaringStrike resolves the cast on the creature the player's open
// window names: its Strength saving throw, with Advantage for a Large or larger
// creature. A failure Restrains it and leaves the spell's Piercing damage on
// its turns until the spell ends; a success ends the spell, which reports
// ended so the caller can clear the Concentration.
func confirmEnsnaringStrike(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, target game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) (ended bool, err error) {
	if !activeEncounter(encounter) {
		return false, ErrActionRefresh
	}
	window := encounter.SmiteWindowOpen()
	if window == nil || window.TargetID != target.ID || !srd521.EnsnaringTriggerKind(window.Kind) || target.Kind != "creature" || target.Defense == nil || encounterActor(encounter, target.ID) == nil {
		return false, ErrActionRefresh
	}
	facts, err := game.ReadCreatureFacts(ctx, tx, campaignID, target.ID, pc.ID, pc.CurrentLocationID, true)
	if err != nil || facts == nil {
		return false, cmpErr(err)
	}
	size, err := game.CreatureSize(facts.Properties, encounter.Bandit, encounter.Beast)
	if err != nil {
		return false, ErrActionRefresh
	}
	saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, target.ID, "strength", "none", dc, encounter)
	if err != nil || saver.Defense == nil {
		return false, cmpErr(err)
	}
	saver.Save.Advantage = saver.Save.Advantage || srd521.EnsnaringAdvantage(encounter.SizeNow(target.ID, size))
	saved, err := saver.Save.Resolve(dice)
	if err != nil {
		return false, err
	}
	encounter.CloseSmite()
	// A new Concentration ends the caster's earlier concentration effects.
	endConcentrationEffects(encounter)
	if saved {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: target.ID.String(), Target: target.Name, Outcome: saveWord(true, "strength") + ": the vines shrivel away and the spell ends"})
		return true, nil
	}
	instance := srd521.ConditionInstance{ID: srd521.EnsnaringInstanceID(request.ActionID.String()), Condition: srd521.ConditionRestrained, Source: srd521.EnsnaringStrikeSource}
	applied, err := ApplyConditionInstance(ctx, tx, campaignID, target.ID, encounter, instance, dice)
	if err != nil {
		return false, err
	}
	outcome := saveWord(false, "strength")
	if !applied.Applied {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: target.ID.String(), Target: target.Name, Outcome: outcome + ": it is immune to the Restrained condition, so the spell ends"})
		return true, nil
	}
	id := request.ActionID.String()
	encounter.StartAffliction(combat.Affliction{CastID: id, Spell: srd521.EnsnaringStrikeSpell, CasterID: pc.ID, TargetID: target.ID, InstanceID: instance.ID, Source: instance.Source, Concentration: true}, srd521.EnsnaringSeconds/6)
	encounter.AddTurnEffect(combat.TurnEffect{ID: id, Kind: combat.TurnEffectEnsnaring, Spell: srd521.EnsnaringStrikeSpell, CasterID: pc.ID, TargetID: target.ID, At: combat.TurnStart, Ability: "strength", DC: dc, Dice: srd521.EnsnaringDice(r.SlotLevel), Sides: srd521.EnsnaringSides, DamageType: "piercing", Concentration: true}, srd521.EnsnaringSeconds/6)
	r.Results = append(r.Results, srd521.CohortResult{TargetID: target.ID.String(), Target: target.Name, Outcome: fmt.Sprintf("%s: it has the Restrained condition while you concentrate, up to 1 minute; at the start of each of its turns it takes %dd6 piercing damage, and it can use an action to try to break free with a Strength (Athletics) check", outcome, srd521.EnsnaringDice(r.SlotLevel))})
	return false, nil
}

// hexedAbility reports that a live Hex curses the creature's checks with
// ability: Hex gives Disadvantage on ability checks made with the chosen
// ability only.
func hexedAbility(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, creature uuid.UUID, ability string) (bool, error) {
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return false, err
	}
	effects, err := game.ReadCohortEffects(ctx, tx, campaignID, creature, srd521.HexSpell, now)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(effects, func(e game.CohortEffect) bool { return e.Concentration.Choice == ability }), nil
}

// curseDodge is the Dodge curse of Bestow Curse at the start of the cursed
// creature's turn: a Wisdom save, and on a failure it takes the Dodge action on
// this turn (commandedTurn).
func (r *emanationRun) curseDodge(ctx context.Context, encounter *combat.Encounter, t combat.TurnEffect) error {
	if t.Choice != srd521.BestowCurseDodge {
		return nil
	}
	caster, err := r.readAreaCaster(ctx, encounter)
	if err != nil {
		return err
	}
	saver, err := saverFor(ctx, r.tx, r.campaignID, t.CasterID, caster.Location, t.TargetID, t.Ability, "none", t.DC, encounter)
	if err != nil {
		return err
	}
	name := actorName(encounter, t.TargetID)
	receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: t.ID, Spell: t.Spell, CreatureID: t.TargetID.String(), Creature: name, Trigger: srd521.ZoneTurnStart, SourceIDs: []string{srd521.BestowCurseSource}}
	if receipt.Success, err = saver.Save.Resolve(r.dice); err != nil {
		return err
	}
	if receipt.Success {
		receipt.Reason = fmt.Sprintf("%s succeeds on the Wisdom save and acts as usual; the curse holds.", name)
	} else {
		encounter.Budget.Commanded = srd521.BestowCurseDodgeCommand
		receipt.Reason = fmt.Sprintf("%s fails the Wisdom save and takes the Dodge action on this turn.", name)
	}
	r.areaSaves = append(r.areaSaves, receipt)
	return nil
}
