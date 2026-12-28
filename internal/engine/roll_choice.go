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

// openCheckWindow holds the player's failed Hide, Escape or landing check when a
// feature can act on it. It reports whether the window opened; the failure
// then has no effect until the player chooses.
func openCheckWindow(pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, window combat.RollWindow, check srd521.CheckReceipt, now int) (bool, error) {
	roll, ok := srd521.FailedCheckRoll(sheet, check)
	if !ok || encounter == nil || encounter.Status != "active" || encounter.Active().ID != pc.ID {
		return false, nil
	}
	facts, err := game.RollFacts(pc.Stats, now, encounter)
	if err != nil {
		return false, ErrActionRefresh
	}
	window.Options, window.Check = srd521.RollOptions(sheet, roll, facts), &check
	if window.Options == nil {
		return false, nil
	}
	return encounter.OpenRoll(window), nil
}

// resolveRollChoice settles the player's failed roll window with the chosen
// feature, saves what it spent, and then applies the roll's outcome: the rest
// of the weapon attack, Hide's Invisible condition or the escape. It returns
// the receipt, its tool and label, and the narration.
func resolveRollChoice(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, sheet *srd521.CharacterSheet, encounter *combat.Encounter, request PreparedAction, dice srd521.Dice) (any, string, string, string, error) {
	if encounter == nil || sheet == nil {
		return nil, "", "", "", ErrActionRefresh
	}
	window := encounter.RollWindowOpen()
	if window == nil || request.TargetID != uuid.Nil {
		return nil, "", "", "", ErrActionRefresh
	}
	if window.Action == combat.RollSpellDamage {
		return resolveEmpoweredDecision(ctx, tx, campaignID, pc, prepared, sheet, encounter, request, window, dice)
	}
	if window.Action == combat.RollSpellAttack {
		return resolveSeekingDecision(ctx, tx, campaignID, pc, prepared, sheet, encounter, request, window, dice)
	}
	facts, err := game.RollFacts(pc.Stats, prepared.Clock, encounter)
	if err != nil || !slices.Contains(game.RollChoiceOptions(sheet, window, facts), request.Intent.EntryID) {
		return nil, "", "", "", ErrActionRefresh
	}
	// The target number is read again on the server and never stored.
	var target int
	var weapon srd521.Weapon
	var options srd521.WeaponOptions
	var creature *game.MartialTarget
	var grapple *srd521.ConditionInstance
	var glossary string
	var sleight *game.Sleight
	switch window.Action {
	case combat.RollWeaponAttack:
		var known, ok bool
		weapon, known = srd521.LookupWeapon(window.Weapon)
		_, options, ok = srd521.ParseWeaponEntry(window.Entry)
		weapon = srd521.AttackWeapon(weapon, options)
		creature = preparedTarget(prepared, window.TargetID)
		if !known || !ok || creature == nil {
			return nil, "", "", "", ErrActionRefresh
		}
		if window.MartialArts {
			weapon = srd521.MonkAttack(sheet, weapon)
		}
		if window.Shillelagh {
			weapon = srd521.ShillelaghAttack(weapon, pc.Level, options.Force)
		}
		if options.Pact != "" {
			weapon.Damage.Type = options.Pact
		}
		if options.Sacred {
			weapon.Damage.Type = "radiant"
		}
		if target, err = targetArmorClass(ctx, tx, campaignID, creature, prepared.Clock); err != nil {
			return nil, "", "", "", err
		}
		target -= encounter.ArmorPenalty(creature.ID)
	case combat.RollHide:
		target = srd521.HideDC
	case combat.RollLanding:
		target = srd521.JumpLandingDC
	case combat.RollSleight:
		if sleight = game.WaitingSleight(pc, encounter, window.Entry); sleight == nil {
			return nil, "", "", "", ErrActionRefresh
		}
		target = sleight.DC
	case combat.RollEscape:
		var ok bool
		if grapple, target, glossary, ok = escapeDifficulty(encounter, window.Check.Skill); !ok || grapple.ID != window.Grapple {
			return nil, "", "", "", ErrActionRefresh
		}
	default:
		return nil, "", "", "", ErrActionRefresh
	}
	r, err := srd521.ResolveRollChoice(sheet, window.Roll(sheet), target, request.Intent.EntryID, facts, dice)
	if err != nil {
		return nil, "", "", "", ErrActionRefresh
	}
	if err := spendRollChoice(ctx, tx, campaignID, pc.ID, encounter, r); err != nil {
		return nil, "", "", "", err
	}
	encounter.CloseRoll()
	note := r.Note()
	switch window.Action {
	case combat.RollWeaponAttack:
		attack := window.Attack
		attack.RollChoice = r
		prepared.MartialArts = window.MartialArts
		prepared.Weapon, prepared.Shillelagh, prepared.PoisonersKit, prepared.PactWeapon, prepared.MagicWeapon, prepared.MagicItem = window.Weapon, window.Shillelagh, window.PoisonersKit, window.PactWeapon, window.MagicWeapon, magicFamily(window)
		var text string
		if r.Success {
			modifier := srd521.WeaponDamageModifier(sheet, weapon, srd521.IncomingAttack{SpellAbility: window.SpellAbility, PactWeapon: window.PactWeapon, MagicWeapon: window.MagicWeapon, MagicItem: prepared.MagicItem, Shot: attack.Shot}, options.Extra())
			if err := srd521.HitAfterRollChoice(attack, r, weapon, modifier, window.CriticalOnHit, dice); err != nil {
				return nil, "", "", "", ErrActionRefresh
			}
			attack, text, err = holdOrFinishHit(ctx, tx, campaignID, pc, prepared, sheet, encounter, request, creature, weapon, options, window.Entry, window.Kind, attack, dice)
		} else {
			if r.NewDie != 0 {
				attack.Die = r.NewDie
			}
			attack.Total = r.After
			attack.SourceIDs = append(attack.SourceIDs, r.SourceIDs...)
			// The miss stands, so it opens Studied Attacks now.
			if srd521.StudiedAttacksOpens(sheet, attack.Outcome) {
				encounter.StudyMiss(creature.ID)
			}
			attack, text, err = finishWeaponAttack(ctx, tx, campaignID, pc, prepared, sheet, encounter, request, creature, window.Entry, weapon, options, attack, dice)
		}
		if err != nil {
			return nil, "", "", "", err
		}
		return attack, "srd_attack", strings.TrimSuffix(attack.Weapon, " (one hand)"), note + " " + text, nil
	case combat.RollHide:
		check := srd521.ApplyRollChoiceToCheck(*window.Check, r)
		receipt := &HideReceipt{RulesVersion: "srd-5.2.1", Kind: "hide", Check: check, RollChoice: r, SourceIDs: []string{srd521.HideSource}}
		if r.Success && srd521.HideSucceeds(check.Total) {
			if !encounter.StartHide(check.Total) {
				return nil, "", "", "", ErrActionRefresh
			}
			receipt.Hidden, receipt.DiscoveryDC = true, check.Total
		}
		return receipt, "srd_encounter", "Hide", note + " " + receipt.narrative(), nil
	case combat.RollLanding:
		check := srd521.ApplyRollChoiceToCheck(*window.Check, r)
		receipt := &LongJumpReceipt{RulesVersion: "srd-5.2.1", Check: &check, RollChoice: r, SourceIDs: []string{srd521.LongJumpSource}}
		return receipt, "srd_encounter", "Long Jump", note + " " + receipt.land(encounter.Active(), check, r.Success), nil
	case combat.RollSleight:
		check := srd521.ApplyRollChoiceToCheck(*window.Check, r)
		receipt := &SleightReceipt{RulesVersion: "srd-5.2.1", Kind: "sleight-of-hand", Task: sleight.Task.ID, FastHands: sleight.FastHands, What: sleight.What, From: sleight.From, Check: check, RollChoice: r, SourceIDs: check.SourceIDs}
		text, err := settleSleight(ctx, tx, campaignID, pc.ID, sleight, check, r.Success)
		if err != nil {
			return nil, "", "", "", err
		}
		return receipt, "srd_encounter", sleight.Task.Label, note + " " + text, nil
	}
	check := srd521.ApplyRollChoiceToCheck(*window.Check, r)
	receipt := &EscapeReceipt{RulesVersion: "srd-5.2.1", Grapple: grapple.ID, Check: check, Escaped: r.Success, RollChoice: r, SourceIDs: []string{"srd-5.2.1:content/rules-glossary/" + glossary, grapple.Source}}
	text := escapeNarrative(grapple.ID, r.Success)
	if r.Success {
		encounter.Escape(grapple.ID)
	}
	gear, err := settleGearEscape(ctx, tx, campaignID, pc.ID, grapple.ID, r.Success, encounter, dice)
	if err != nil {
		return nil, "", "", "", err
	}
	return receipt, "srd_encounter", "Escape grapple", note + " " + text + gear, nil
}

// spendFate and regainFate write Improve Fate's use (Boon of Fate) on the
// record that owns the character's feats: the feat fixture, the class features
// or, for a character with that class alone, the Monk.
const (
	spendFate = `CASE
		WHEN stats#>'{srd521,feat_selection}' IS NOT NULL THEN jsonb_set(stats,'{srd521,feat_selection,fate_spent}','true')
		WHEN stats#>'{srd521,monk}' IS NOT NULL AND stats#>'{srd521,classes}' IS NULL THEN jsonb_set(stats,'{srd521,monk,fate_spent}','true')
		ELSE jsonb_set(stats,'{srd521,features,fate_spent}','true') END`
	regainFate = `stats#-'{srd521,feat_selection,fate_spent}'#-'{srd521,monk,fate_spent}'#-'{srd521,features,fate_spent}'`
)

// spendRollChoice saves what the chosen feature spent.
func spendRollChoice(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, encounter *combat.Encounter, r *srd521.RollChoiceReceipt) error {
	if !r.Spent {
		return nil
	}
	if r.Choice == srd521.RollProwess {
		// The fight counts it, because it comes back with the next turn.
		encounter.PeerlessSpent = true
		return nil
	}
	var update string
	switch r.Choice {
	case srd521.RollInspiration:
		update = `stats-'` + srd521.HeldInspirationKey + `'`
	case srd521.RollPeerless:
		update = `jsonb_set(stats,'{srd521,features,inspiration_spent}',to_jsonb(COALESCE((stats#>>'{srd521,features,inspiration_spent}')::int,0)+1))`
	case srd521.RollTactical:
		// The first Fighter record counts what is left instead.
		update = `CASE WHEN stats#>'{srd521,features}' IS NULL THEN jsonb_set(stats,'{srd521,second_wind}',to_jsonb((stats#>>'{srd521,second_wind}')::int-1))
			ELSE jsonb_set(stats,'{srd521,features,second_wind_spent}',to_jsonb(COALESCE((stats#>>'{srd521,features,second_wind_spent}')::int,0)+1)) END`
	case srd521.RollOwnLuck:
		update = `jsonb_set(stats,'{srd521,features,own_luck_spent}',to_jsonb(COALESCE((stats#>>'{srd521,features,own_luck_spent}')::int,0)+1))`
	case srd521.RollFate:
		update = spendFate
	case srd521.RollLuck:
		update = `jsonb_set(stats,'{srd521,features,luck_spent}','1'::jsonb)`
	case srd521.RollHeroic:
		update = `stats||jsonb_build_object('srd521_heroic_inspiration',false)`
	default:
		return fmt.Errorf("unsupported roll choice")
	}
	_, err := tx.Exec(ctx, `UPDATE player_characters SET stats=`+update+`,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, actorID, campaignID)
	return err
}

// magicFamily is the family of the magic item a waiting attack was made with, or
// "" for none.
func magicFamily(w *combat.RollWindow) string {
	switch {
	case !w.MagicItem:
		return ""
	case w.Attack != nil && w.Attack.WeaponItem != nil:
		return w.Attack.WeaponItem.Family
	}
	return srd521.MagicWeaponFamily
}
