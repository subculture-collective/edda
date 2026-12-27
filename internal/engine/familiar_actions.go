package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// What the player's familiar does in a fight besides the Dodge action and a commanded attack
// (docs/summons.md): the actions of its stat block that its caster orders (#1535), and the
// one attack of Pact of the Chain's exchange (#1536).

// familiarObeys has the active familiar take the action that its caster told it to. It goes
// to its target first. It returns how it got there, how the turn tells the action, and
// whether it took one: without an order, or when what it was told to do has become
// impossible, it still has its action.
func (r *emanationRun) familiarObeys(ctx context.Context, e *combat.Encounter, familiar *combat.EncounterActor) (way, note string, acted bool, err error) {
	order := familiar.Foe.Summon.Order()
	if order == nil {
		return "", "", false, nil
	}
	if reason := e.OrderReason(familiar.ID, order.ID); reason != "" {
		return "", " " + reason, false, nil
	}
	var target *combat.EncounterActor
	switch order.ID {
	case srd521.FamiliarHelp:
		way, note, acted, err = r.familiarHelps(ctx, e, familiar)
		return way, note, acted, err
	case srd521.FamiliarStay:
		if e.Distracted(familiar.ID) == nil {
			_, way, _, err = allyClosesIn(ctx, e, familiar, r)
		}
		return way, "", false, err
	case srd521.FoeSting, srd521.FoeTacticHeartSight:
		if target = e.Faced(familiar.ID); target == nil {
			if target, way, _, err = allyClosesIn(ctx, e, familiar, r); err != nil || target == nil {
				return way, "", false, err
			}
		}
	case srd521.FoeTacticScare:
		if target = e.InSight(familiar.ID, srd521.ScareRangeFeet); target == nil {
			if way, err = r.familiarNears(ctx, e, familiar, srd521.ScareRangeFeet); err != nil {
				return "", "", false, err
			}
			if target = e.InSight(familiar.ID, srd521.ScareRangeFeet); target == nil || !canStillAct(e, familiar) {
				return way, "", false, nil
			}
		}
	}
	if err := e.SpendFamiliarAction(); err != nil {
		return "", "", false, ErrActionRefresh
	}
	receipt := creatureActionReceipt{Actor: familiar.Name, Action: order.ID}
	if target != nil {
		receipt.Target = target.Name
	}
	switch order.ID {
	case srd521.FoeSting:
		note, err = r.familiarSting(ctx, e, familiar, target, &receipt)
	case srd521.FoeTacticScare:
		note, err = r.familiarScare(ctx, e, familiar, target, &receipt)
	case srd521.FoeTacticHeartSight:
		note, err = r.familiarHeartSight(ctx, e, familiar, target, &receipt)
	case srd521.FoeTacticInvisibility:
		note, err = r.familiarInvisibility(ctx, e, familiar, &receipt)
	default:
		note, err = r.familiarShapeShift(ctx, e, familiar, srd521.ShapeShiftForm(order.ID), &receipt)
	}
	if err != nil {
		return "", "", false, err
	}
	r.creatureActions = append(r.creatureActions, receipt)
	return way, note, true, nil
}

// familiarHelps has the active familiar go to the foe it helps against and take the Help
// action. One with Flyby then flies back toward its caster.
func (r *emanationRun) familiarHelps(ctx context.Context, e *combat.Encounter, familiar *combat.EncounterActor) (way, note string, acted bool, err error) {
	foe := e.Distracted(familiar.ID)
	if foe == nil {
		if foe, way, _, err = allyClosesIn(ctx, e, familiar, r); err != nil || foe == nil {
			return way, "", false, err
		}
	}
	name := foe.Name
	back, err := e.FamiliarHelps(foe.ID)
	if err != nil {
		return "", "", false, ErrActionRefresh
	}
	r.creatureActions = append(r.creatureActions, creatureActionReceipt{Actor: familiar.Name, Action: srd521.FamiliarHelp, Target: name, Source: combat.HelpSource, Outcome: "distracted"})
	note = fmt.Sprintf(" %s distracts %s: the next attack roll against it by you or an ally has Advantage.", familiar.Name, name)
	if back > 0 {
		note += fmt.Sprintf(" It flies back %d feet.", back)
		err = r.thorns(ctx, e)
	}
	return way, note, true, err
}

// canStillAct reports an ally that came through its own movement able to act.
func canStillAct(e *combat.Encounter, ally *combat.EncounterActor) bool {
	return activeEncounter(e) && ally.HP > 0 && !ally.IsIncapacitated()
}

// familiarNears moves the active familiar until its quarry is within feet of it, and tells
// the way. One that is Dazed moves or acts.
func (r *emanationRun) familiarNears(ctx context.Context, e *combat.Encounter, familiar *combat.EncounterActor, feet int) (string, error) {
	if e.Budget.Dazed {
		return "", nil
	}
	if familiar.IsProne() {
		_ = e.Spend(familiar.ID, combat.EncounterStand)
	}
	went := e.ComeWithin(feet, false)
	if went.Foe == nil || went.Feet == 0 {
		return "", nil
	}
	return fmt.Sprintf(" %s moves %d feet toward %s.", familiar.Name, went.Feet, went.Foe.Name), r.thorns(ctx, e)
}

// familiarSave rolls a creature's saving throw against a familiar's action, or says that the
// creature has no supported one. With Investment of the Chain Master the DC is its caster's
// (#1549).
func (r *emanationRun) familiarSave(ctx context.Context, e *combat.Encounter, familiar, target *combat.EncounterActor, ability string, printed int, receipt *creatureActionReceipt) (*areaSaver, int, error) {
	dc := printed
	if summon := *familiar.Foe.Summon; summon.Investment != "" {
		caster, err := uuid.Parse(summon.CasterID)
		if err != nil {
			return nil, 0, ErrActionRefresh
		}
		sheet, err := defendingSheet(ctx, r.tx, r.campaignID, caster)
		if err != nil {
			return nil, 0, err
		}
		dc = srd521.FamiliarSaveDC(summon, printed, srd521.SpellSaveDC(sheet.Caster(srd521.FindFamiliarSpell)))
	}
	saver, err := statBlockSaver(ctx, r.tx, r.campaignID, familiar.ID, target, ability, dc, e)
	if err != nil || saver == nil {
		receipt.Outcome = "unresolved"
		return nil, dc, err
	}
	return saver, dc, nil
}

func (r *emanationRun) familiarSting(ctx context.Context, e *combat.Encounter, familiar, target *combat.EncounterActor, receipt *creatureActionReceipt) (string, error) {
	receipt.Source = srd521.PseudodragonStingSource
	now, err := r.now(ctx, e)
	if err != nil {
		return "", err
	}
	saver, _, err := r.familiarSave(ctx, e, familiar, target, "constitution", srd521.StingDC, receipt)
	if err != nil {
		return "", err
	}
	if saver == nil {
		return fmt.Sprintf(" %s stings %s, which has no supported Constitution save.", familiar.Name, target.Name), nil
	}
	watch := watchRoll(e, target.ID)
	save, err := saver.Save.Roll(r.dice)
	if err != nil {
		return "", err
	}
	receipt.Save = &save
	poisoned, unconscious := srd521.StingOutcome(save)
	note := fmt.Sprintf(" %s stings %s. Constitution saving throw %d against DC %d%s", familiar.Name, target.Name, save.Total, save.DC, saver.from())
	if !poisoned {
		receipt.Outcome = "success"
		return note + " succeeds.", nil
	}
	amount, rolled, err := srd521.StingDamage(*familiar.Foe.Foe, r.dice)
	if err != nil {
		return "", ErrActionRefresh
	}
	hp, taken, resisted, err := damageCreature(withoutKillTracking(ctx), r.tx, r.campaignID, target.ID, srd521.DamagePart{Type: "poison", Amount: amount}, e)
	if err != nil {
		return "", err
	}
	// Dealing damage ends the stinger's own Invisibility.
	e.RevealFoe(familiar.ID)
	e.SetHP(target.ID, hp)
	receipt.Outcome, receipt.Damage, receipt.DamageDice, receipt.Resistance = "damage", taken, rolled, resisted
	note += fmt.Sprintf(" fails: %d Poison damage.%s", taken, srd521.ResistanceNote(resisted))
	if hp > 0 {
		poison, sleep := srd521.StingInstances(uuid.NewString(), now+srd521.StingPoisonSeconds)
		applied, err := ApplyConditionInstance(ctx, r.tx, r.campaignID, target.ID, e, poison, r.dice)
		if err != nil {
			return "", err
		}
		// Unconscious lasts only while the Sting's Poisoned does.
		if !applied.Applied {
			receipt.Outcome, unconscious = "immune-to-condition", false
			note += " " + target.Name + " is immune to Poisoned."
		} else {
			receipt.Outcome = "poisoned"
			note += " " + target.Name + " is Poisoned for 1 hour."
		}
		if unconscious {
			// An Unconscious creature is Prone, and stays so when the condition ends.
			wasProne := target.Prone
			target.Prone = true
			if applied, err = ApplyConditionInstance(ctx, r.tx, r.campaignID, target.ID, e, sleep, r.dice); err != nil {
				return "", err
			}
			if !applied.Applied {
				target.Prone = wasProne
			} else {
				receipt.Outcome = "unconscious"
				note += " The failure by 5 or more also leaves it Unconscious until it takes damage."
			}
		}
	}
	return note, watch.noteSave(ctx, r.tx, r.campaignID, e, familiar.ID, "Sting", "constitution", save)
}

func (r *emanationRun) familiarScare(ctx context.Context, e *combat.Encounter, familiar, target *combat.EncounterActor, receipt *creatureActionReceipt) (string, error) {
	receipt.Source = srd521.QuasitScareSource
	now, err := r.now(ctx, e)
	if err != nil {
		return "", err
	}
	familiar.SpentUses = append(familiar.SpentUses, srd521.FoeTacticScare)
	if err := r.spendDaily(ctx, familiar.ID, srd521.ScareKey, now); err != nil {
		return "", err
	}
	saver, dc, err := r.familiarSave(ctx, e, familiar, target, "wisdom", srd521.ScareDC, receipt)
	if err != nil {
		return "", err
	}
	if saver == nil {
		return fmt.Sprintf(" %s uses Scare on %s, which has no supported Wisdom save.", familiar.Name, target.Name), nil
	}
	watch := watchRoll(e, target.ID)
	save, err := saver.Save.Roll(r.dice)
	if err != nil {
		return "", err
	}
	receipt.Save = &save
	note := fmt.Sprintf(" %s uses Scare on %s. Wisdom saving throw %d against DC %d%s", familiar.Name, target.Name, save.Total, save.DC, saver.from())
	if save.Success {
		receipt.Outcome = "success"
		return note + " succeeds.", nil
	}
	cast := "scare:" + uuid.NewString()
	instance := srd521.ConditionInstance{ID: cast, Condition: srd521.ConditionFrightened, Source: srd521.QuasitScareSource, Creator: familiar.ID.String()}
	applied, err := ApplyConditionInstance(ctx, r.tx, r.campaignID, target.ID, e, instance, r.dice)
	if err != nil {
		return "", err
	}
	if !applied.Applied {
		receipt.Outcome = "immune-to-condition"
		return note + " fails, but it is immune to Frightened.", nil
	}
	e.StartAffliction(combat.Affliction{CastID: cast, Spell: scareAction, CasterID: familiar.ID, TargetID: target.ID, InstanceID: instance.ID, Source: instance.Source, Ability: "wisdom", DC: dc}, srd521.EncounterRoundsPerMinute)
	receipt.Outcome = "frightened"
	return note + " fails: it is Frightened. It repeats the save at the end of each of its turns, and it ends after 1 minute.",
		watch.noteSave(ctx, r.tx, r.campaignID, e, familiar.ID, scareAction, "wisdom", save)
}

// familiarHeartSight reads a creature's heart. The Sprite and its caster communicate
// telepathically, so the turn tells what it learns: the alignment of the creature's stat
// block. Edda records no emotions; the story tells those.
func (r *emanationRun) familiarHeartSight(ctx context.Context, e *combat.Encounter, familiar, target *combat.EncounterActor, receipt *creatureActionReceipt) (string, error) {
	receipt.Source = srd521.SpriteHeartSightSource
	familiar.SpentUses = append(familiar.SpentUses, srd521.FoeTacticHeartSight)
	saver, _, err := r.familiarSave(ctx, e, familiar, target, "charisma", srd521.HeartSightDC, receipt)
	if err != nil {
		return "", err
	}
	note := fmt.Sprintf(" %s looks into the heart of %s", familiar.Name, target.Name)
	if saver == nil {
		return note + ", which has no supported Charisma save.", nil
	}
	save, err := srd521.HeartSightSave(saver.Save, npcType(e, target.ID)).Roll(r.dice)
	if err != nil {
		return "", err
	}
	receipt.Save = &save
	switch {
	case save.Success:
		receipt.Outcome = "success"
		return fmt.Sprintf("%s. Charisma saving throw %d against DC %d%s succeeds.", note, save.Total, save.DC, saver.from()), nil
	case save.Auto:
		note += ", which fails the Charisma saving throw automatically"
	default:
		note += fmt.Sprintf(". Charisma saving throw %d against DC %d%s fails", save.Total, save.DC, saver.from())
	}
	alignment := srd521.AlignmentUnknown
	if facts, ok := e.FactsOf(target.ID); ok {
		m, err := npcRecord(facts)
		if err != nil {
			return "", err
		}
		if m != nil && m.Alignment != "" {
			alignment = m.Alignment
		}
	}
	raw, err := json.Marshal(srd521.HeartSightKnowledge{TargetID: target.ID.String(), Alignment: alignment, Emotion: srd521.AlignmentUnknown})
	if err != nil {
		return "", err
	}
	if _, err := r.tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(properties,ARRAY[$1::text],$2::jsonb),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, srd521.HeartSightKey, raw, familiar.ID, r.campaignID); err != nil {
		return "", err
	}
	receipt.Outcome = "failure"
	return fmt.Sprintf("%s: it reads the emotions and alignment (%s) and tells you.", note, alignment), nil
}

func (r *emanationRun) familiarInvisibility(ctx context.Context, e *combat.Encounter, familiar *combat.EncounterActor, receipt *creatureActionReceipt) (string, error) {
	receipt.Source = srd521.SourceID(srd521.InvisibilitySpell)
	now, err := r.now(ctx, e)
	if err != nil {
		return "", err
	}
	cast, err := srd521.FoeInvisibility(*familiar.Foe.Foe, uuid.NewString(), familiar.ID.String(), familiar.ID.String(), now)
	if err != nil {
		return "", ErrActionRefresh
	}
	familiar.FoeInvisibility, familiar.FoeInvisibilityHits = cast, nil
	receipt.Outcome = "invisible"
	return " " + familiar.Name + " casts Invisibility on itself.", nil
}

func (r *emanationRun) familiarShapeShift(ctx context.Context, e *combat.Encounter, familiar *combat.EncounterActor, form string, receipt *creatureActionReceipt) (string, error) {
	slug := familiar.Foe.Foe.Slug
	receipt.Source, receipt.Outcome = srd521.ShapeShiftSource(slug), form
	if err := e.ShapeShiftFamiliar(familiar.ID, form); err != nil {
		return "", ErrActionRefresh
	}
	if err := saveForm(ctx, r.tx, r.campaignID, familiar.ID, form); err != nil {
		return "", err
	}
	if form == srd521.FoeTrueForm {
		return " " + familiar.Name + " returns to its true form.", nil
	}
	_, speed, _ := srd521.ShiftFormSpeed(slug, form)
	return fmt.Sprintf(" %s takes the form of a %s (%s).", familiar.Name, form, speed), nil
}

// familiarExchange is Pact of the Chain's exchange: the familiar makes one attack with its
// Reaction in place of one attack of the player's Attack action, which was spent before.
func familiarExchange(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, request PreparedAction, dice srd521.Dice) ([]*srd521.AttackReceipt, string, error) {
	familiar := game.PlayersFamiliar(encounter, pc.ID)
	if familiar == nil || familiar.ReactionSpent || !slices.Contains(encounter.FamiliarStrikes(familiar.ID), request.TargetID) {
		return nil, "", ErrActionRefresh
	}
	if _, err := game.FamiliarExchange(encounter, familiar, request.Intent.EntryID, request.TargetID); err != nil {
		return nil, "", ErrActionRefresh
	}
	// Thirsting Blade's other attack stays the bonded pact weapon's.
	if srd521.ThirstingOnly(sheet) {
		encounter.Budget.PactExtra = encounter.Budget.Attacks > 0
	}
	encounterActor(encounter, familiar.ID).ReactionSpent = true
	facts, told := *familiar.Foe, *familiar.Foe.Summon
	told.Command, facts.Summon = request.Intent.EntryID, &told
	attacks, err := npcSequence(ctx, tx, campaign, encounter, familiar.ID, facts, request.TargetID, true, npcAlly{}, dice)
	if err != nil {
		return nil, "", err
	}
	if len(attacks) != 1 {
		return nil, "", ErrActionRefresh
	}
	return attacks, fmt.Sprintf("Pact of the Chain: you forgo one attack, and %s attacks %s with its Reaction:%s", familiar.Name, attacks[0].Target, npcTurnNarrative(attacks, nil, nil)), nil
}
