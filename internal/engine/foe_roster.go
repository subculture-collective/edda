package engine

import (
	"context"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Roster foes (docs/foe-roster.md): the spells they cast, and the player's
// Counterspell or Shield against them.

// foeCasts starts the active roster foe's spell at the start of its turn: a
// Priest Acolyte missing Hit Points casts Healing Word on itself with its
// Bonus Action and spends Divine Aid; a Cultist Fanatic casts Hold Person on
// the player with its Action, and a Night Hag Magic Missile. When the player could
// answer with Counterspell or Shield, the spell waits for that decision; otherwise it
// resolves at once. It reports a decision that waits.
func (e *emanationRun) foeCasts(ctx context.Context, encounter *combat.Encounter) (bool, error) {
	tx, campaignID, dice := e.tx, e.campaignID, e.dice
	foe := encounter.Active()
	if encounter.Foe == nil || foe.ID != encounter.FocusFoe().ID {
		return false, nil
	}
	if err := game.SyncBefuddlement(ctx, tx, campaignID, encounter, true); err != nil {
		return false, err
	}
	if foe.BefuddlementCast != "" {
		return false, nil
	}
	var spell string
	switch {
	case encounter.Budget.BonusAction && !encounter.Silenced(foe.ID) && !foe.Quelled && srd521.FoeCastsHealingWord(*encounter.Foe, foe.HP, foe.MaxHP, foe.UseSpent(srd521.FoeHealingWord)):
		spell = srd521.HealingWordSpell
		encounter.Budget.BonusAction = false
		foe.SpentUses = append(foe.SpentUses, srd521.FoeHealingWord)
		now, err := e.now(ctx, encounter)
		if err != nil {
			return false, err
		}
		if err := e.spendDaily(ctx, foe.ID, srd521.DivineAidKey, now); err != nil {
			return false, err
		}
	case encounter.FoeHoldPersonNow():
		spell = srd521.HoldPersonSpell
		encounter.Budget.Action = false
		foe.SpentUses = append(foe.SpentUses, srd521.FoeHoldPerson)
	case encounter.FoeMissilesNow():
		spell = srd521.MagicMissileSpell
		encounter.Budget.Action = false
	default:
		return false, nil
	}
	// Sanctuary guards against a damaging spell: a creature that fails its save loses it.
	if spell == srd521.MagicMissileSpell {
		note, lost, err := sanctuaryHolds(ctx, tx, campaignID, encounter, dice, foe, encounterPlayer(encounter))
		if err != nil {
			return false, err
		}
		if note != "" {
			contract, _ := srd521.CohortSpellByID(spell)
			e.areaNotes = append(e.areaNotes, fmt.Sprintf("%s casts %s at you. %s", foe.Name, contract.Label, strings.NewReplacer("its attack", "the spell", "attack you", "target you").Replace(note)))
		}
		if lost {
			return false, nil
		}
	}
	trigger := combat.FoeSpellTrigger{Spell: spell}
	counters, err := counterspellReady(ctx, tx, campaignID, encounter)
	if err != nil {
		return false, err
	}
	trigger.Uncountered = !counters
	if spell == srd521.MagicMissileSpell {
		if trigger.Shield, err = shieldAnswers(ctx, tx, campaignID, encounter); err != nil {
			return false, err
		}
	}
	if counters || trigger.Shield {
		encounter.Reaction.Pending = &combat.ReactionTrigger{ID: uuid.New(), TargetID: foe.ID, SpaceRevision: encounter.Space.Revision, FoeSpell: &trigger}
		return true, nil
	}
	_, err = e.settleFoeSpell(ctx, encounter, spell, 0)
	return encounter.Reaction != nil && encounter.Reaction.Pending != nil, err
}

// shieldAnswers reports a player that could cast Shield now, on another creature's
// turn: it has its Reaction and a slot or a scroll, and can act.
func shieldAnswers(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter) (bool, error) {
	player := encounterPlayer(encounter)
	if player == nil || encounter.Reaction == nil || !encounter.Reaction.Available || player.IsIncapacitated() {
		return false, nil
	}
	return shieldReady(ctx, tx, campaignID, encounter, player.ID)
}

// counterspellReady reports a player that could cast Counterspell at the
// active foe now: its Reaction, a qualifying slot and the components or a
// scroll of it, above 0 Hit Points and not Incapacitated, seeing the caster within 60 feet.
func counterspellReady(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter) (bool, error) {
	var player *combat.EncounterActor
	for i := range encounter.Actors {
		if encounter.Actors[i].Player {
			player = &encounter.Actors[i]
		}
	}
	if player == nil || encounter.Reaction == nil || !encounter.Reaction.Available || player.IsIncapacitated() || !encounter.Space.SeenWithin(srd521.CounterspellRangeFeet) || encounter.Unseen(encounter.Active().ID) || !encounter.PlayerSeesFoe() {
		return false, nil
	}
	return reactionSpellReady(ctx, tx, campaignID, player.ID, srd521.CounterspellSpell, game.CounterspellSlot)
}

// settleFoeSpell resolves the active foe's spell once, against a Counterspell
// with save DC dc (0 for none): Healing Word saves its healing, Hold Person
// rolls the player's save and Magic Missile damages the player, who may then have a
// Reaction to that damage.
func (e *emanationRun) settleFoeSpell(ctx context.Context, encounter *combat.Encounter, spell string, dc int) (*srd521.FoeSpellReceipt, error) {
	tx, campaignID, dice := e.tx, e.campaignID, e.dice
	foe := encounter.Active()
	if encounter.Foe == nil {
		return nil, ErrActionRefresh
	}
	if err := game.SyncBefuddlement(ctx, tx, campaignID, encounter, true); err != nil {
		return nil, err
	}
	if foe.BefuddlementCast != "" {
		return nil, ErrActionRefresh
	}
	if spell == srd521.MagicMissileSpell {
		return e.missiles(ctx, encounter, foe, dc)
	}
	if spell == srd521.HoldPersonSpell {
		r, err := srd521.ResolveFoeHoldPerson(*encounter.Foe, foe.Name, foe.ID.String(), dc, dice)
		if err != nil {
			return nil, ErrActionRefresh
		}
		if !r.Countered {
			if err := holdPlayer(ctx, tx, campaignID, encounter, foe, r, dice); err != nil {
				return nil, err
			}
		}
		encounter.NoteFoeSpell(r)
		return r, nil
	}
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return nil, err
	}
	healDice, err := beaconDice(ctx, tx, campaignID, foe.ID, now, dice)
	if err != nil {
		return nil, err
	}
	r, err := srd521.ResolveFoeHealingWord(*encounter.Foe, foe.Name, foe.ID.String(), foe.HP, foe.MaxHP, dc, healDice)
	if err != nil {
		return nil, ErrActionRefresh
	}
	if r.Healing > 0 {
		if encounter.HealingBlocked(foe.ID) {
			r.HPAfter, r.Healing = r.HPBefore, 0
		} else {
			tag, err := tx.Exec(ctx, `UPDATE npcs SET hp=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND alive AND hp=$4`, r.HPAfter, foe.ID, campaignID, r.HPBefore)
			if err != nil {
				return nil, err
			}
			if tag.RowsAffected() != 1 {
				return nil, ErrActionRefresh
			}
			encounter.SetHP(foe.ID, r.HPAfter)
		}
	}
	encounter.NoteFoeSpell(r)
	return r, nil
}

// missiles settles the Magic Missile that the active foe casts at the player. The darts
// strike at the same time, so their damage is one instance of damage. A player under
// Shield, or with an item that makes it immune to them, takes none.
func (e *emanationRun) missiles(ctx context.Context, encounter *combat.Encounter, foe *combat.EncounterActor, dc int) (*srd521.FoeSpellReceipt, error) {
	player := encounterPlayer(encounter)
	if player == nil {
		return nil, ErrActionRefresh
	}
	shielded, _, err := wornImmunity(ctx, e.tx, e.campaignID, player.ID, srd521.MagicMissileSpell)
	if err != nil {
		return nil, err
	}
	if encounter.Shielded(player.ID) {
		shielded = "Shield"
	}
	if encounter.Shuts(player.ID, srd521.MagicMissileSpell) {
		shielded = "Spell Immunity"
	}
	spell, err := srd521.ResolveFoeMissiles(*encounter.Foe, foe.Name, foe.ID.String(), player.Name, player.ID.String(), shielded, dc, e.dice)
	if err != nil {
		return nil, ErrActionRefresh
	}
	encounter.NoteFoeSpell(spell)
	if spell.Shielded != "" && spell.Shielded != "Shield" {
		foe.SpentUses = append(foe.SpentUses, srd521.FoeMissiles)
	}
	if spell.Damage == 0 {
		return spell, nil
	}
	damage, err := damagePlayer(ctx, e.tx, e.campaignID, player.ID, srd521.DamagePart{Type: spell.DamageType, Amount: spell.Damage}, false, srd521.FoeMissiles, encounter, e.dice)
	if err != nil {
		return nil, err
	}
	spell.Hurt(damage.Taken, damage.Resistance, damage.ZeroHP, damage.Concentration)
	if damage.Woke {
		e.areaNotes = append(e.areaNotes, "The damage wakes you.")
	}
	// Damage can end the player's concentration, and with it the Emanation.
	if encounter.Emanation != nil {
		if err := e.refresh(ctx, encounter); err != nil {
			return nil, err
		}
	}
	// What answers the damage reads it as a hit that settled. The foe has taken its
	// Action, so its turn has no attack to go on with.
	struck := &srd521.AttackReceipt{Weapon: "Magic Missile", Outcome: "hit", Target: player.Name, TargetID: player.ID.String(), Damage: damage.Taken, DamageType: spell.DamageType, Resistance: damage.Resistance}
	_, err = offerDamaged(ctx, e.tx, e.campaignID, encounter, player, foe, struck, damage, spellSettled)
	return spell, err
}

// spellSettled takes the place of the next attack's index where a foe's turn goes on
// after its spell.
const spellSettled = -1

// confirmCounterspell casts Counterspell as the player's Reaction to the
// pending foe spell: the slot through the shared cohort cast, then the
// caster's Constitution save against the player's spell save DC. It returns
// the receipt, the narrative and the resume that runs the rest of the foe's
// turn.
func (e *emanationRun) confirmCounterspell(ctx context.Context, pc domain.PlayerCharacter, scroll *game.ItemCast, sheet *srd521.CharacterSheet, encounter *combat.Encounter, request PreparedAction, now int) (*srd521.CohortCastReceipt, string, *npcResume, error) {
	if !activeEncounter(encounter) || !encounter.FoeSpellPending() || sheet == nil || sheet.Spellcasting == nil {
		return nil, "", nil, ErrActionRefresh
	}
	if !encounter.Space.SeenWithin(srd521.CounterspellRangeFeet) || encounter.Unseen(encounter.Active().ID) || encounter.SpendCounterspell() != nil {
		return nil, "", nil, ErrActionRefresh
	}
	r, with, cast, err := castReaction(ctx, e.tx, e.campaignID, pc, sheet, encounter, request, scroll, srd521.CounterspellSpell, now, e.dice)
	if err != nil {
		return nil, "", nil, err
	}
	r.SourceIDs = append(r.SourceIDs, "srd-5.2.1:content/combat/reactions")
	// A scroll that failed its check answers with nothing.
	dc := 0
	if cast {
		dc = srd521.SpellSaveDC(sheet)
	}
	waiting := encounter.Reaction.Pending.FoeSpell.Spell
	encounter.Reaction.Pending = nil
	spell, err := e.settleFoeSpell(ctx, encounter, waiting, dc)
	if err != nil {
		return nil, "", nil, err
	}
	if !cast {
		return r, r.Reason + " Your Reaction is spent." + spell.Note(), &npcResume{cast: true}, nil
	}
	outcome := "the spell takes effect"
	if spell.Countered {
		outcome = "the spell dissipates with no effect"
	}
	r.Reason = fmt.Sprintf("Counterspell (Reaction; one %s).%s", with, reactionNote(r))
	r.Results = append(r.Results, srd521.CohortResult{TargetID: spell.CasterID, Target: spell.Caster, Outcome: outcome})
	text := fmt.Sprintf("Counterspell (%s, Reaction):%s", with, reactionNote(r)) + spell.Note()
	return r, text, &npcResume{cast: true}, nil
}

// confirmSpellShield casts Shield as the player's Reaction to a foe's Magic Missile,
// which then does it no harm, and resumes the foe's turn.
func (e *emanationRun) confirmSpellShield(ctx context.Context, pc domain.PlayerCharacter, scroll *game.ItemCast, sheet *srd521.CharacterSheet, encounter *combat.Encounter, request PreparedAction, now int) (*srd521.CohortCastReceipt, string, *npcResume, error) {
	if !activeEncounter(encounter) || sheet == nil || encounter.SpendShield() != nil {
		return nil, "", nil, ErrActionRefresh
	}
	r, with, cast, err := castReaction(ctx, e.tx, e.campaignID, pc, sheet, encounter, request, scroll, srd521.ShieldSpell, now, e.dice)
	if err != nil {
		return nil, "", nil, err
	}
	r.SourceIDs = append(r.SourceIDs, "srd-5.2.1:content/combat/reactions")
	if cast {
		encounter.AddShield(pc.ID, request.ActionID.String())
	}
	waiting := encounter.Reaction.Pending.FoeSpell.Spell
	encounter.Reaction.Pending = nil
	spell, err := e.settleFoeSpell(ctx, encounter, waiting, 0)
	if err != nil {
		return nil, "", nil, err
	}
	if !cast {
		return r, r.Reason + " Your Reaction is spent." + spell.Note(), &npcResume{cast: true}, nil
	}
	outcome := fmt.Sprintf("no damage from Magic Missile and +%d Armor Class until the start of your next turn", srd521.ShieldArmorBonus)
	r.Reason = fmt.Sprintf("Shield (Reaction; one %s).%s", with, reactionNote(r))
	r.Results = append(r.Results, srd521.CohortResult{TargetID: pc.ID.String(), Target: pc.Name, Outcome: outcome})
	return r, fmt.Sprintf("Shield (%s, Reaction):%s %s.", with, reactionNote(r), outcome) + spell.Note(), &npcResume{cast: true}, nil
}

// declineFoeSpell lets the pending foe spell take effect and resumes the
// foe's turn.
func (e *emanationRun) declineFoeSpell(ctx context.Context, encounter *combat.Encounter) (string, *npcResume, error) {
	waiting := *encounter.Reaction.Pending.FoeSpell
	encounter.Reaction.Pending = nil
	spell, err := e.settleFoeSpell(ctx, encounter, waiting.Spell, 0)
	if err != nil {
		return "", nil, err
	}
	return waiting.Answers() + " declined. No reaction or spell slot spent." + spell.Note(), &npcResume{cast: true}, nil
}
