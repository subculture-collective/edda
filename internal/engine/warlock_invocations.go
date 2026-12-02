package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// repellingBlast pushes a Large or smaller creature up to 10 feet straight away
// after a hit with the cantrip Repelling Blast chose, and returns what to add to
// the cast's outcome ("" when the invocation doesn't apply). Positions exist
// only in an encounter; elsewhere the push is only named.
func repellingBlast(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, sheet *srd521.CharacterSheet, spell srd521.CohortSpell, creature uuid.UUID, outcome string, encounter *combat.Encounter) (string, error) {
	if !srd521.HasFeature(sheet, srd521.FeatureRepelling+":"+spell.ID) || (outcome != "hit" && outcome != "critical-hit") {
		return "", nil
	}
	if !activeEncounter(encounter) || encounterActor(encounter, creature) == nil {
		return "; Repelling Blast could push it up to 10 feet straight away (no positions are tracked outside encounters)", nil
	}
	var properties []byte
	if err := tx.QueryRow(ctx, `SELECT properties FROM npcs WHERE id=$1 AND campaign_id=$2`, creature, campaignID).Scan(&properties); err != nil {
		return "", err
	}
	size, err := game.CreatureSize(properties, encounter.Bandit, encounter.Beast)
	if err != nil {
		return "; Repelling Blast needs the creature's size, which is not known, so it isn't pushed", nil
	}
	if ok, err := srd521.PushSizeAllows(size); err != nil || !ok {
		return "; Repelling Blast can't push a creature of its size", nil
	}
	moved := encounter.MasteryPush(srd521.RepellingBlastFeet)
	if moved == 0 {
		return "; Repelling Blast pushes it nowhere: the declared path is blocked", nil
	}
	return fmt.Sprintf("; Repelling Blast pushes it %d feet straight away: the distance is now %d feet", moved, *encounter.Space.DistanceFeet), nil
}

// lifedrinkerHeal spends one Hit Die after a Lifedrinker hit and heals the
// Warlock by its roll plus Constitution modifier, at least 1. With no Hit Die
// left nothing is spent and nothing heals. It returns the note for the hit's
// text.
func lifedrinkerHeal(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, attack *srd521.AttackReceipt, encounter *combat.Encounter, dice srd521.Dice) (string, error) {
	if srd521.HitDiceLeft(sheet) < 1 {
		return " Lifedrinker: you have no Hit Die to spend, so nothing heals.", nil
	}
	sides := srd521.FeatureHitDie("warlock")
	roll := dice.Intn(sides)
	if roll < 0 || roll >= sides {
		return "", fmt.Errorf("invalid d%d", sides)
	}
	amount := srd521.LifedrinkerHeal(roll+1, sheet.Abilities["constitution"].Modifier.Value)
	tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,hit_dice}',to_jsonb((stats#>>'{srd521,hit_dice}')::int-1)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND (stats#>>'{srd521,hit_dice}')::int>0`, pc.ID, campaignID)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() != 1 {
		return "", ErrActionRefresh
	}
	healed, err := healCaster(ctx, tx, campaignID, pc, amount, encounter, dice)
	if err != nil {
		return "", err
	}
	if healed.HPBefore != nil && healed.HPAfter != nil {
		attack.LifedrinkerHealed = *healed.HPAfter - *healed.HPBefore
	}
	return fmt.Sprintf(" Lifedrinker spends a Hit Die (d%d: %d) and you %s.", sides, roll+1, healed.Outcome), nil
}

// thirstingGate applies Thirsting Blade's rule to one attack of the Attack
// action: its second attack is for the bonded pact weapon only. A first attack
// with another weapon or an Unarmed Strike leaves no second attack, and a
// second attack with anything but the pact weapon is refused. It changes only
// the encounter's budget.
func thirstingGate(sheet *srd521.CharacterSheet, encounter *combat.Encounter, pactWeapon bool) error {
	if !srd521.ThirstingOnly(sheet) || !activeEncounter(encounter) {
		return nil
	}
	b := &encounter.Budget
	switch {
	case b.PactExtra && !pactWeapon:
		return ErrActionRefresh
	case b.PactExtra:
		// Devouring Blade's third attack is for the pact weapon too.
		b.PactExtra = b.Attacks > 0
	case pactWeapon && b.Attacks > 0:
		b.PactExtra = true
	default:
		b.Attacks = 0
	}
	return nil
}

// eldritchSmite expends one Pact Magic slot after a pact weapon hit and rolls
// Eldritch Smite's Force damage onto the attack. It returns a note for the
// hit's text when the smite doesn't apply.
func eldritchSmite(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, pactWeapon bool, attack *srd521.AttackReceipt, encounter *combat.Encounter, dice srd521.Dice) (string, error) {
	reason := "Eldritch Smite needs your turn in an encounter."
	if activeEncounter(encounter) {
		reason = srd521.EldritchSmiteReason(sheet, pactWeapon, attack, encounter.Active().ID == pc.ID, encounter.Budget.EldritchSmiteUsed)
	}
	if reason != "" {
		return " " + reason, nil
	}
	tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,pact_slots_spent}',to_jsonb(COALESCE((stats#>>'{srd521,features,pact_slots_spent}')::int,0)+1)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND COALESCE((stats#>>'{srd521,features,pact_slots_spent}')::int,0)<$3`, pc.ID, campaignID, srd521.PactSlots(srd521.WarlockLevel(sheet)))
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() != 1 {
		return "", ErrActionRefresh
	}
	if err := srd521.ApplyEldritchSmite(sheet, attack, dice); err != nil {
		return "", err
	}
	encounter.Budget.EldritchSmiteUsed = true
	return "", nil
}

// eldritchSmiteProne knocks a Huge or smaller creature that Eldritch Smite hit
// Prone, and returns the note for the hit's text.
func eldritchSmiteProne(target *game.MartialTarget, encounter *combat.Encounter, attack *srd521.AttackReceipt) string {
	foe := encounterActor(encounter, target.ID)
	size, err := target.TargetSize()
	switch {
	case foe == nil:
		return " Eldritch Smite: the creature is down, so it isn't knocked Prone."
	case err != nil:
		return " Eldritch Smite needs the creature's size, which is not known, so it isn't knocked Prone."
	case !srd521.EldritchSmiteProneSize(size):
		return " Eldritch Smite can't knock a Gargantuan creature Prone."
	case slices.ContainsFunc(target.ConditionImmunities(), func(c string) bool { return strings.EqualFold(c, "prone") }):
		return " Eldritch Smite: the creature can't be knocked Prone."
	case foe.Prone:
		return " Eldritch Smite: the creature is already Prone."
	}
	foe.Prone, attack.EldritchSmiteProne = true, true
	attack.SourceIDs = append(attack.SourceIDs, "srd-5.2.1:content/rules-glossary/prone")
	return fmt.Sprintf(" Eldritch Smite knocks %s Prone.", target.Name)
}
