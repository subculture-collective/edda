package engine

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// playerArmorClass derives the player character's current Armor Class from what
// the transaction has saved, including Shield of Faith.
func playerArmorClass(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID) (int, error) {
	sheet, err := defendingSheet(ctx, tx, campaignID, actorID)
	if err != nil {
		return 0, err
	}
	return sheet.Defenses["armor-class"].Value, nil
}

// defendingSheet is the player's sheet as an attack meets it: its Wild Shape
// form's Armor Class, without what merged into the form, and its live wards.
func defendingSheet(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID) (*srd521.CharacterSheet, error) {
	sheet, err := playerSheet(ctx, tx, campaignID, actorID)
	if err != nil {
		return nil, err
	}
	now, err := game.ReadSpellClock(ctx, tx, campaignID)
	if err != nil {
		return nil, err
	}
	return sheet, game.ApplyFaithAC(ctx, tx, campaignID, actorID, now, sheet)
}

// wornImmunity names the worn item or the shape that makes a player character immune
// to a damage type or a condition, and its source, or "".
func wornImmunity(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, to string) (name, source string, err error) {
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, actorID, campaignID).Scan(&stats); err != nil {
		return "", "", err
	}
	now, err := game.ReadSpellClock(ctx, tx, campaignID)
	if err != nil {
		return "", "", err
	}
	name, source = srd521.WornImmunity(stats, to, now)
	return name, source, nil
}

// playerSheet projects the player character from what the transaction has saved.
func playerSheet(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID) (*srd521.CharacterSheet, error) {
	var level, hp, maxHP, xp int
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats,level,hp,max_hp,experience FROM player_characters WHERE id=$1 AND campaign_id=$2`, actorID, campaignID).Scan(&stats, &level, &hp, &maxHP, &xp); err != nil {
		return nil, err
	}
	return srd521.Project(stats, level, hp, maxHP, xp)
}

// npcResume is the pending hit an NPC's action continues from, after the
// player's Deflect Attacks decision. With no attack, the action continues
// from attack index, after the player's Reaction to an applied hit.
type npcResume struct {
	attack *srd521.AttackReceipt
	index  int
	// cast says the foe's spell at the start of its turn is settled: the turn
	// goes on from its movement, with its action unspent.
	cast bool
	// fated says Improve Fate's decision on attack is settled: a Reaction
	// window may still open on it, against Armor Class ac.
	fated bool
	ac    int
	// over says that the last thing the foe does this turn is settled: an effect that
	// waited for Countercharm.
	over bool
	// ward is a hit on the invested familiar that waited for the player;
	// resist says the Reaction gave it Resistance.
	ward   *combat.FamiliarWardTrigger
	resist bool
}

// resolveEncounterNPC runs the fixture's NPC turn under the confirmation
// transaction. Both HP effects and dice receipts commit with the turn cursor.
// It appends to effectsAfter, for each effect it returns, the number (from 1)
// of the attack that caused it. A hit the player can deflect suspends the
// action before its damage; resume continues it from that hit.
func resolveEncounterNPC(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, dice srd521.Dice, effectsAfter *[]int, emanation *emanationRun, resume *npcResume) ([]*srd521.AttackReceipt, []*srd521.EffectReceipt, error) {
	receipts := []*srd521.AttackReceipt{}
	effects := []*srd521.EffectReceipt{}
	if encounter.Status != "active" || encounter.Active().Player || encounter.Active().Ally || encounter.Reaction == nil || encounter.Reaction.Pending != nil {
		return receipts, effects, nil
	}
	// A hit on the familiar settles first; the foe's action goes on against it.
	if resume != nil && resume.ward != nil {
		attacks, err := resumeFoeOnAlly(ctx, tx, campaignID, encounter, emanation, resume.ward, resume.resist, dice)
		if err != nil || encounter.Reaction.Pending != nil {
			return attacks, effects, err
		}
		return attacks, effects, emanation.endTurn(ctx, encounter)
	}
	// An effect that waited for Countercharm was the last thing the foe did.
	if resume != nil && resume.over {
		return receipts, effects, emanation.leavesOrEnds(ctx, encounter)
	}
	// A settled spell leaves the rest of the turn to run as usual.
	cast := resume != nil && (resume.cast || resume.index == spellSettled)
	if cast {
		resume = nil
	}
	// Damage since the last turn may have broken a foe's Invisibility.
	if err := emanation.settleFoeInvisibility(ctx, encounter); err != nil {
		return nil, nil, err
	}
	// A foe that fell as its turn started, to Searing Smite's burn, takes no
	// turn.
	if encounter.Multi() && encounter.Active().HP <= 0 {
		return receipts, effects, emanation.endTurn(ctx, encounter)
	}
	// One in a fissure has to climb out before it can do anything else.
	if encounter.Swallowed(encounter.Active().ID) {
		if over, err := emanation.climbsOut(ctx, encounter); err != nil {
			return nil, nil, err
		} else if over {
			return receipts, effects, emanation.endTurn(ctx, encounter)
		}
	}
	// A creature on another plane takes no part in the fight.
	if encounter.Away(encounter.Active().ID) {
		if err := emanation.mazeEscape(ctx, encounter); err != nil {
			return nil, nil, err
		}
		return receipts, effects, emanation.endTurn(ctx, encounter)
	}
	// An Undead that failed Turn Undead's save tries to move as far from the
	// Cleric as it can; the Incapacitated condition it also has leaves it no
	// action, so its turn ends after the move.
	if encounter.Budget.Turned {
		if _, err := commandedTurn(ctx, tx, campaignID, encounter, emanation, srd521.CommandFlee); err != nil {
			return nil, nil, err
		}
		if encounter.Reaction.Pending != nil {
			return receipts, effects, nil
		}
		return receipts, effects, emanation.endTurn(ctx, encounter)
	}
	// An Incapacitated creature takes no action and holds its position. A
	// Prone one that can acts first by standing up.
	if encounter.Active().IsIncapacitated() {
		return receipts, effects, emanation.endTurn(ctx, encounter)
	}
	// Stinking Cloud's poison leaves it no action to take; it holds position.
	if encounter.Active().CantTakeActions() {
		return receipts, effects, emanation.endTurn(ctx, encounter)
	}
	if panicked, err := emanation.eyebiteFlight(ctx, encounter, false); err != nil || panicked {
		if err != nil || (encounter.Reaction != nil && encounter.Reaction.Pending != nil) {
			return receipts, effects, err
		}
		return receipts, effects, emanation.endTurn(ctx, encounter)
	}
	// A dominated creature strikes the creature its charmer named, if it can.
	if encounter.Budget.Commanded == srd521.DominateAttack {
		attacks, err := commandedStrike(ctx, tx, campaignID, encounter, emanation, encounter.Active().ID, encounter.Budget.CommandedAt, dice)
		if err != nil {
			return nil, nil, err
		}
		return attacks, effects, emanation.endTurn(ctx, encounter)
	}
	// A creature that failed Command's save follows the word first.
	if command := encounter.Budget.Commanded; command != "" {
		done, err := commandedTurn(ctx, tx, campaignID, encounter, emanation, command)
		if err != nil {
			return nil, nil, err
		}
		// A Flee waits, before its first step out of reach, for the player's
		// Opportunity Attack decision.
		if encounter.Reaction.Pending != nil {
			return receipts, effects, nil
		}
		// Compulsion moves the creature; the rest of its turn is its own.
		if srd521.Compels(command) {
			if err := emanation.compulsionRepeat(ctx, encounter); err != nil {
				return nil, nil, err
			}
			done = false
		}
		if done || encounter.Status != "active" {
			return receipts, effects, emanation.endTurn(ctx, encounter)
		}
	}
	// One that rubble or ice holds tries to get free.
	if resume == nil && !cast {
		if dug, err := emanation.digsOut(ctx, encounter); err != nil {
			return nil, nil, err
		} else if dug {
			return receipts, effects, emanation.endTurn(ctx, encounter)
		}
	}
	// A foe held by Ensnaring Strike spends its action trying to break free.
	if resume == nil {
		spent, err := collectDance(ctx, tx, campaignID, encounter, emanation)
		if err != nil {
			return nil, nil, err
		}
		if spent {
			return receipts, effects, emanation.endTurn(ctx, encounter)
		}
	}
	if resume == nil {
		spent, err := ensnaredEscape(ctx, tx, campaignID, encounter, emanation)
		if err != nil {
			return nil, nil, err
		}
		if spent {
			return receipts, effects, emanation.endTurn(ctx, encounter)
		}
	}
	// A probed creature may use its actual action to resist the thought spell.
	if resume == nil && !cast {
		spent, err := thoughtArcana(ctx, tx, campaignID, encounter, emanation)
		if err != nil {
			return nil, nil, err
		}
		if spent {
			return receipts, effects, emanation.endTurn(ctx, encounter)
		}
	}
	// One that perceives a phantasm may spend its action on examining it.
	if resume == nil && !cast {
		if spent, err := emanation.phantasmStudied(ctx, encounter); err != nil {
			return nil, nil, err
		} else if spent {
			return receipts, effects, emanation.endTurn(ctx, encounter)
		}
	}
	// One that the storyteller says acts on an illusion of the player's does so now.
	if resume == nil && !cast {
		if spent, err := emanation.noticed(ctx, encounter); err != nil {
			return nil, nil, err
		} else if spent {
			return receipts, effects, emanation.endTurn(ctx, encounter)
		}
	}
	// Nothing of a caster merged with stone or gone to the Ethereal Plane can be
	// detected: a foe turns on an ally in reach or holds.
	if encounter.Merged != uuid.Nil || encounter.Blinked {
		if encounter.Space != nil && encounter.Space.Validate() == nil {
			attacks, struck, err := foeAttacksAlly(ctx, tx, campaignID, encounter, emanation, dice)
			if err != nil {
				return nil, nil, err
			}
			if struck && encounter.Reaction.Pending != nil {
				return attacks, effects, nil
			}
			if struck {
				return attacks, effects, emanation.endTurn(ctx, encounter)
			}
		}
		return receipts, effects, emanation.endTurn(ctx, encounter)
	}
	mummy := encounter.Foe != nil && encounter.Foe.Slug == srd521.FoeMummy
	// Among several creatures Dreadful Glare has no supported target, so a
	// Mummy there takes no action.
	if resume == nil && mummy && encounter.Multi() {
		emanation.areaNotes = append(emanation.areaNotes, mummyGroupNote)
		return receipts, effects, emanation.endTurn(ctx, encounter)
	}
	// A Priest Acolyte missing Hit Points casts Healing Word on itself first,
	// a Cultist Fanatic casts Hold Person on the player and a Night Hag Magic
	// Missile; the player may answer the casting with Counterspell or Shield.
	if resume == nil && !cast {
		emanation.globed(encounter)
		if offered, err := emanation.foeCasts(ctx, encounter); err != nil || offered {
			return receipts, effects, err
		}
	}
	// A foe whose Action went on a spell makes no attack.
	if resume == nil && encounter.Foe != nil && !encounter.Budget.Action {
		return receipts, effects, emanation.endTurn(ctx, encounter)
	}
	if encounter.Active().Prone {
		_ = encounter.Spend(encounter.Active().ID, combat.EncounterStand)
	}
	// An out-of-reach NPC holds position. Unknown facts pause resolution rather
	// than manufacturing a hit or a path through an obstacle.
	if encounter.Space == nil {
		return nil, nil, ErrActionRefresh
	}
	if err := encounter.Space.Validate(); err != nil {
		return nil, nil, ErrActionRefresh
	}
	// One whose weapon was pulled out of its hands goes after it first.
	if resume == nil {
		waits, err := emanation.fetchWeapon(ctx, encounter)
		if err != nil {
			return nil, nil, err
		}
		if waits || !activeEncounter(encounter) {
			return receipts, effects, nil
		}
	}
	// A foe engaged with an ally while the player is out of its reach attacks
	// the ally where it stands.
	if resume == nil {
		attacks, struck, err := foeAttacksAlly(ctx, tx, campaignID, encounter, emanation, dice)
		if err != nil {
			return nil, nil, err
		}
		if struck && encounter.Reaction.Pending != nil {
			return attacks, effects, nil
		}
		if struck {
			return attacks, effects, emanation.endTurn(ctx, encounter)
		}
	}
	// One that the player hides from looks for them.
	if resume == nil {
		searched, err := emanation.seeksHidden(ctx, encounter)
		if err != nil {
			return nil, nil, err
		}
		if encounter.Status != "active" {
			return receipts, effects, nil
		}
		if searched {
			return receipts, effects, emanation.endTurn(ctx, encounter)
		}
	}
	// One that a wall keeps from the player strikes the wall, or waits.
	if resume == nil {
		attacks, walled, err := emanation.walledTurn(ctx, encounter)
		if err != nil {
			return nil, nil, err
		}
		if walled {
			return append(receipts, attacks...), effects, emanation.endTurn(ctx, encounter)
		}
	}
	// One that an Arcane Hand holds out of reach tries to escape. Free, it still has its
	// movement.
	freed := false
	if resume == nil && encounter.HandStops() {
		attacks, free, err := emanation.heldByHand(ctx, encounter)
		if err != nil {
			return nil, nil, err
		}
		receipts = append(receipts, attacks...)
		if !free || encounter.Budget.Dazed {
			return receipts, effects, emanation.endTurn(ctx, encounter)
		}
		freed = true
	}
	// A foe that failed Cunning Strike's Daze save does one thing this turn: out
	// of reach it moves toward the player and takes no action; in reach it
	// attacks from where it stands, without moving. A Mummy out of reach uses
	// Dreadful Glare if it can, rather than move.
	if freed || encounter.Budget.Dazed && resume == nil && encounter.Space.Melee() != nil {
		if !freed && encounter.MummyGlareTarget() != uuid.Nil {
			if err := emanation.mummyGlare(ctx, encounter, false); err != nil || encounter.Reaction.Pending != nil {
				return receipts, effects, err
			}
			return receipts, effects, emanation.endTurn(ctx, encounter)
		}
		// Breaking free of what holds it is the one thing it does.
		if !freed && encounter.Budget.Action {
			if _, err := emanation.struggles(ctx, encounter); err != nil {
				return nil, nil, err
			}
			if !encounter.Budget.Action {
				return receipts, effects, emanation.endTurn(ctx, encounter)
			}
		}
		emanation.noteSpeed(encounter)
		var stepErr error
		encounter.OnApproachStep(func() error {
			stepErr = emanation.stepped(ctx, encounter, srd521.TriggerCreatureEnters)
			return stepErr
		})
		_, _, err := encounter.Approach(5)
		encounter.OnApproachStep(nil)
		if err != nil {
			return nil, nil, cmp.Or(stepErr, ErrActionRefresh)
		}
		return receipts, effects, emanation.endTurn(ctx, encounter)
	}
	// Each approach step resolves a Spirit Guardians entry where it happens,
	// before the next step is paid.
	emanation.noteSpeed(encounter)
	// A failed save write is reported as itself, not as a stale preview.
	var stepErr error
	encounter.OnApproachStep(func() error {
		stepErr = emanation.stepped(ctx, encounter, srd521.TriggerCreatureEnters)
		return stepErr
	})
	defer encounter.OnApproachStep(nil)
	// One that can't attack tries to break free of what holds it. Free, it still has its
	// movement.
	waits := func() error {
		free, err := emanation.struggles(ctx, encounter)
		if err != nil {
			return err
		}
		if free {
			switch {
			case encounter.Foe != nil:
				_, _, err = encounter.FoeTurn()
			case encounter.Bandit != nil:
				_, _, err = encounter.BanditTurn()
			default:
				_, _, err = encounter.Approach(5)
			}
			if err != nil {
				return cmp.Or(stepErr, ErrActionRefresh)
			}
			if encounter.Status != "active" {
				return nil
			}
		}
		return emanation.endTurn(ctx, encounter)
	}
	// One with no attack on the player shoots at an ally it sees, or waits.
	idles := func() ([]*srd521.AttackReceipt, []*srd521.EffectReceipt, error) {
		shots, shot, err := foeShootsAlly(ctx, tx, campaignID, encounter, emanation, dice)
		switch {
		case err != nil:
			return nil, nil, err
		case !shot:
			return receipts, effects, waits()
		case encounter.Reaction.Pending != nil:
			return append(receipts, shots...), effects, nil
		}
		return append(receipts, shots...), effects, emanation.endTurn(ctx, encounter)
	}
	// A familiar creature's special action takes the place of its attack.
	if resume == nil && encounter.Foe != nil {
		acted, err := emanation.foeSpecial(ctx, encounter)
		if err != nil {
			return nil, nil, cmp.Or(stepErr, err)
		}
		// A save on the way can defeat the foe and end the encounter.
		if encounter.Status != "active" {
			return receipts, effects, nil
		}
		if acted {
			if encounter.Reaction.Pending != nil {
				return receipts, effects, nil
			}
			return receipts, effects, emanation.endTurn(ctx, encounter)
		}
	}
	var bandit *srd521.BanditProfile
	foeAttack := ""
	// A resumed action has already moved and spent its Action.
	if resume != nil {
		if encounter.Foe != nil {
			if foeAttack = encounter.Budget.FoeAttack; foeAttack == "" {
				foeAttack = encounter.FoeAttackNow()
			}
		}
	} else if encounter.Foe != nil {
		// Beyond its reach or range the foe walks first; it then makes the
		// attack legal at the distance, or takes its turn without attacking.
		var err error
		if _, foeAttack, err = encounter.FoeTurn(); err != nil {
			return nil, nil, cmp.Or(stepErr, ErrActionRefresh)
		} else if encounter.Status != "active" {
			return receipts, effects, nil
		} else if foeAttack == "" {
			// Beyond its Fists' reach, a Mummy's Action is the Glare alone.
			if mummy {
				if err := emanation.mummyGlare(ctx, encounter, false); err != nil || encounter.Reaction.Pending != nil {
					return receipts, effects, err
				}
			}
			return idles()
		}
		encounter.Budget.FoeAttack = foeAttack
	} else if encounter.Bandit != nil {
		// Beyond Light Crossbow range the Bandit walks first; it then uses the
		// weapon legal at the distance, or takes its turn without attacking.
		var err error
		if _, bandit, err = encounter.BanditTurn(); err != nil {
			return nil, nil, cmp.Or(stepErr, ErrActionRefresh)
		} else if encounter.Status != "active" {
			return receipts, effects, nil
		} else if bandit == nil {
			return idles()
		}
	} else if encounter.Beast != nil {
		// Out of reach, the Beast first uses its movement to approach. If it
		// still cannot reach, or declared sight or cover rules out the attack,
		// it takes its turn without attacking.
		if _, _, err := encounter.Beast.Record(); err != nil {
			return nil, nil, ErrActionRefresh
		}
		if _, _, err := encounter.Approach(5); err != nil {
			return nil, nil, cmp.Or(stepErr, ErrActionRefresh)
		}
		// A save on the way can defeat the Beast.
		if encounter.Status != "active" {
			return receipts, effects, nil
		}
		if encounter.Space.Melee() != nil {
			return receipts, effects, waits()
		}
		if err := encounter.BeastAttackNow(); err != nil {
			return nil, nil, ErrActionRefresh
		}
	} else if err := encounter.Space.Melee(); err != nil {
		return receipts, effects, emanation.endTurn(ctx, encounter)
	}
	npc := encounter.Active()
	if resume == nil {
		// An Incapacitated creature takes no Action.
		if npc.IsIncapacitated() {
			return receipts, effects, emanation.endTurn(ctx, encounter)
		}
		// One Action covers the whole configured action, including Multiattack.
		if err := encounter.Spend(npc.ID, srd521.MartialAttack); err != nil {
			return nil, nil, err
		}
	}
	var player *combat.EncounterActor
	for i := range encounter.Actors {
		if encounter.Actors[i].Player {
			player = &encounter.Actors[i]
		}
	}
	if player == nil {
		return nil, nil, ErrActionRefresh
	}
	attacks := []string{""}
	if encounter.Foe != nil {
		drain, err := wightDrains(ctx, tx, campaignID, encounter, foeAttack, player.ID)
		if err != nil {
			return nil, nil, err
		}
		attacks = encounter.Foe.ActionSequence(foeAttack, drain)
	}
	if encounter.Beast != nil {
		_, actions, err := encounter.Beast.Record()
		if err != nil {
			return nil, nil, ErrActionRefresh
		}
		attacks = attacks[:0]
		for _, a := range actions {
			attacks = append(attacks, a.ID)
		}
	}
	// A slowed creature can make only one attack with its Attack action.
	if (encounter.Slowed(npc.ID) || encounter.Budget.OneAttack) && len(attacks) > 1 {
		attacks = attacks[:1]
	}
	// What a hit added to its action comes last.
	attacks = encounter.WithFollow(attacks)
	// A creature Charmed by the player can't attack it.
	if encounter.NPCCharmed() {
		return receipts, effects, emanation.endTurn(ctx, encounter)
	}
	first := 0
	if resume != nil {
		first = resume.index
	}
	for i := first; i < len(attacks); i++ {
		id := attacks[i]
		// A defeated target ends the sequence; later attacks are not rolled.
		if encounter.Status != "active" || encounter.Budget.Reshaped {
			break
		}
		// Life Drain is a saving throw, not an attack roll.
		if id == srd521.WightLifeDrain && encounter.Foe.Slug == srd521.FoeWight {
			if err := emanation.lifeDrain(ctx, encounter, npc, player, fmt.Sprintf("npc-attack-%d", i)); err != nil {
				return nil, nil, err
			}
			continue
		}
		var attack *srd521.AttackReceipt
		var ac int
		resumed := resume != nil && i == resume.index && resume.attack != nil
		if resumed {
			attack, ac = resume.attack, resume.ac
		} else if formSkips(encounter, encounter.Foe, npc.ID, player.ID, id, *encounter.Space.DistanceFeet) {
			continue
		} else {
			// The player's conditions and AC are read again for each attack: an
			// earlier Multiattack hit may have dropped it to 0 HP and Unconscious,
			// with its Shield, or ended Shield of Faith.
			note, lost, err := sanctuaryHolds(ctx, tx, campaignID, encounter, dice, npc, player)
			if err != nil {
				return nil, nil, err
			}
			if note != "" {
				emanation.areaNotes = append(emanation.areaNotes, note)
			}
			if lost {
				continue
			}
			if attack, ac, err = rollFoeAttack(ctx, tx, campaignID, encounter, dice, npc, player, bandit, id, false); err != nil {
				return nil, nil, err
			}
		}
		// The player's answer to the hit comes before its damage.
		if !resumed || resume.fated {
			waits, err := offerHit(ctx, tx, campaignID, encounter, npc, player, attack, ac, i, resumed)
			if err != nil {
				return nil, nil, err
			}
			if waits {
				emanation.recordSpeed(encounter)
				return receipts, effects, nil
			}
		}
		// Each NPC attack is one damage source, so Multiattack saves per attack
		// and each hit at 0 HP is its own Death Saving Throw failure.
		// A hit that went to a duplicate does the player no damage.
		if attackRedirected(attack) {
			receipts = append(receipts, attack)
			continue
		}
		needs, err := armorNow(ctx, tx, campaignID, encounter, npc.ID, player.ID, attack.Missile)
		if err != nil {
			return nil, nil, err
		}
		watch := watchHit(encounter, player.ID, attack)
		damage, err := damageFoeAttack(ctx, tx, campaignID, player.ID, id, attack, fmt.Sprintf("npc-attack-%d", i), encounter, dice)
		if err != nil {
			return nil, nil, err
		}
		effects = append(effects, damage.Concentration...)
		for range damage.Concentration {
			*effectsAfter = append(*effectsAfter, len(receipts)+1)
		}
		attack.Damage, attack.Resistance = damage.Taken, damage.Resistance
		attack.ZeroHP = damage.ZeroHP
		// Multiattack Defense counts each attack roll that hit the player.
		if attack.Outcome != "miss" {
			encounter.NoteHitYou(npc.ID)
		}
		// A hit with a save rider (the Ghoul's Claw) forces the save after its
		// damage.
		if attack.SaveRider != nil && encounter.Foe != nil {
			if err := foeRider(ctx, tx, campaignID, encounter, npc.ID, *encounter.Foe, id, player, attack, damage.HP, dice); err != nil {
				return nil, nil, err
			}
		}
		if err := applyQuasitRend(ctx, tx, campaignID, encounter, npc.ID, player.ID, id, attack, dice); err != nil {
			return nil, nil, err
		}
		if err := applySpriteBow(ctx, tx, campaignID, encounter, npc.ID, player.ID, id, attack, dice); err != nil {
			return nil, nil, err
		}
		follow, err := applyFormHit(ctx, tx, campaignID, encounter, npc.ID, player.ID, id, attack, dice)
		if err != nil {
			return nil, nil, err
		}
		attacks = append(attacks, follow...)
		if err := applyRottingFist(ctx, tx, campaignID, encounter, player.ID, id, attack); err != nil {
			return nil, nil, err
		}
		if damage.Woke {
			emanation.areaNotes = append(emanation.areaNotes, "The damage wakes you.")
		}
		// A Fire Shield erupts against a creature that hit its wearer in melee.
		melee := meleeFoeAttack(bandit) && (encounter.Foe == nil || combat.IsMeleeAttack(encounter.Foe, id))
		if err := fireShieldErupts(ctx, tx, campaignID, encounter, dice, npc, player, attack, melee); err != nil {
			return nil, nil, err
		}
		if err := holyAuraRebuke(ctx, tx, campaignID, encounter, dice, npc, player, attack, melee); err != nil {
			return nil, nil, err
		}
		if err := watch.noteHit(ctx, tx, campaignID, encounter, npc.ID, attack, needs); err != nil {
			return nil, nil, err
		}
		receipts = append(receipts, attack)
		// Damage can end the caster's concentration, and with it the Emanation.
		if encounter.Emanation != nil {
			if err := emanation.refresh(ctx, encounter); err != nil {
				return nil, nil, err
			}
		}
		// A hit that damaged the player may open its Reaction to the damage;
		// the action resumes from the next attack.
		if offered, err := offerDamaged(ctx, tx, campaignID, encounter, player, npc, attack, damage, i+1); err != nil || offered {
			if offered {
				emanation.recordSpeed(encounter)
			}
			return receipts, effects, err
		}
	}
	// The Mummy's Multiattack also uses Dreadful Glare, after both Fists. One
	// attack alone, which Slow and Confusion leave it, isn't a Multiattack.
	if mummy && len(attacks) > 1 && encounter.Status == "active" && !encounter.Budget.Reshaped {
		if err := emanation.mummyGlare(ctx, encounter, true); err != nil || encounter.Reaction.Pending != nil {
			return receipts, effects, err
		}
	}
	return receipts, effects, emanation.leavesOrEnds(ctx, encounter)
}

// leavesOrEnds is the end of a foe's turn, once it has acted: one that withdraws steps
// back first.
func (r *emanationRun) leavesOrEnds(ctx context.Context, encounter *combat.Encounter) error {
	if encounter.Status == "active" && encounter.NPCTactic == "withdraw" && !encounter.Budget.Dazed && !encounter.Active().Effects().SpeedZero && encounter.Space.Cover == "none" && *encounter.Space.DistanceFeet == 5 {
		// A voluntary step from five to ten feet is this fixture's one supported
		// opportunity trigger. Suspend BEFORE movement, after the NPC's attack.
		offered, err := offerOpportunity(ctx, r.tx, r.campaignID, encounter, r, false)
		if err != nil || offered {
			return err
		}
		return r.finishWithdrawal(ctx, encounter)
	}
	return r.endTurn(ctx, encounter)
}

// npcTurnNarrative describes each NPC attack, then the Concentration saves it
// caused. after holds, for each effect, the number (from 1) of that attack.
func npcTurnNarrative(attacks []*srd521.AttackReceipt, effects []*srd521.EffectReceipt, after []int) string {
	narrative := ""
	saved := 0
	for i, attack := range attacks {
		narrative += fmt.Sprintf(" %s: %s (d20 %d + %d = %d), %s.", attack.Weapon, attack.Outcome, attack.Die, attack.Modifier.Value, attack.Total, npcDamageNote(attack))
		if note := attack.RollNote(); note != "" {
			narrative += " " + note
		}
		if attack.AutoCritical != "" {
			narrative += " Automatic Critical Hit: " + attack.AutoCritical + "."
		}
		switch attack.Condition {
		case "prone-applied":
			narrative += " " + attack.Target + " has the Prone condition."
		case "already-prone":
			narrative += " " + attack.Target + " is already Prone."
		case "size-exempt":
			narrative += " " + attack.Target + " is too large to be knocked Prone."
		case "prone-immune":
			narrative += " " + attack.Target + " is immune to Prone."
		case srd521.QuasitRendPoisoned:
			narrative += " " + attack.Target + " is Poisoned until the start of the Quasit's next turn."
		case srd521.QuasitRendImmune:
			narrative += " " + attack.Target + " is immune to Poisoned."
		case srd521.SpriteBowCharmed:
			narrative += " " + cmp.Or(attack.Target, "You") + " is Charmed until the start of the Sprite's next turn."
		case srd521.SpriteBowImmune:
			narrative += " " + cmp.Or(attack.Target, "You") + " is immune to Charmed."
		case srd521.RottingFistCursed:
			narrative += " " + cmp.Or(attack.Target, "You") + " is cursed by Rotting Fist."
		case srd521.RottingFistHeld:
			narrative += " " + cmp.Or(attack.Target, "You") + " is already cursed by a Rotting Fist."
		case srd521.InsectWebbed:
			narrative += " " + attack.Target + " has a Speed of 0 until the start of the spider's next turn."
		case srd521.RottingFistDust:
			narrative += " " + attack.Target + " dies and turns to dust."
		}
		if d := attack.Deflect; d != nil {
			narrative += fmt.Sprintf(" Deflect Attacks reduced %d to %d.", d.DamageBefore, d.DamageAfter)
		}
		narrative += attack.Fate.Note() + attack.Shield.Note() + attack.MirrorImage.Note() + attack.FireShield.Note() + holyAuraNote(attack)
		if u := attack.UncannyDodge; u != nil {
			narrative += fmt.Sprintf(" Uncanny Dodge halved %d to %d.", u.Before, u.After)
		}
		narrative += srd521.ResistanceNote(attack.Resistance)
		if attack.ZeroHP != nil {
			narrative += " " + attack.ZeroHP.Reason
		}
		narrative += riderNote(attack, cmp.Or(attack.Target, "You")) + attack.FormHit.Note()
		for ; saved < len(effects) && saved < len(after) && after[saved] == i+1; saved++ {
			narrative += " " + effects[saved].Reason
		}
	}
	return narrative
}

// rollFoeAttack rolls the focus foe npc's attack id (a Beast's action ID, or
// "" for the Bandit's chosen weapon or the fixture's Unarmed Strike) against
// the player, without damage. It returns the attack and the Armor Class it
// was rolled against. A live Invisibility is read again first, since the
// player's last action or an earlier hit's lost Concentration may have ended
// it.
func rollFoeAttack(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, dice srd521.Dice, npc, player *combat.EncounterActor, bandit *srd521.BanditProfile, id string, opportunity bool) (*srd521.AttackReceipt, int, error) {
	if err := game.MarkSpellInvisible(ctx, tx, campaignID, encounter); err != nil {
		return nil, 0, err
	}
	target, err := encounter.IncomingAttack()
	if err != nil {
		return nil, 0, ErrActionRefresh
	}
	sheet, err := defendingSheet(ctx, tx, campaignID, player.ID)
	if err != nil {
		return nil, 0, err
	}
	ac := armorAgainst(encounter, sheet, npc.ID, player.ID)
	missile := foeMissile(encounter, bandit, id)
	if missile != "" {
		ac += sheet.RangedArmor().Value
	}
	target.NoCritical = sheet.NoCriticalHits()
	if target.AttackerBless, err = rollBlessCast(ctx, tx, campaignID, npc.ID, encounter); err != nil {
		return nil, 0, err
	}
	// Bane and Ray of Enfeeblement on the foe change its own roll. Its
	// fixture Unarmed Strike uses Strength; a stat block attack does when
	// Strength explains its bonus.
	strength := true
	switch {
	case encounter.Bandit != nil && bandit != nil:
		strength = srd521.BanditStrengthAttack(*bandit)
	case encounter.Beast != nil:
		strength = srd521.BeastStrengthAttack(*encounter.Beast, id)
	case encounter.Foe != nil:
		strength = srd521.FoeStrengthAttack(*encounter.Foe, id)
	}
	foeRollEffects(encounter, npc.ID, strength, &target)
	waterHinders(encounter, npc.ID, bandit, encounter.Foe, id, &target)
	if encounter.SunlightSensitive(npc.ID) {
		target.Disadvantage = append(target.Disadvantage, srd521.SunlightSensitivityDisadvantage)
	}
	// An Advantage rider that lasts for one attack roll is spent by this one.
	encounter.SpendAdvantageAgainst(player.ID, npc.ID)
	// A Sap hit gives only the NPC's next attack roll Disadvantage.
	if sap := encounter.TakeSap(npc.ID); sap != "" {
		target.Disadvantage = append(target.Disadvantage, sap)
	}
	// A failed Vicious Mockery save does too, until the end of its turn.
	if mock := encounter.TakeMock(npc.ID); mock != "" {
		target.Disadvantage = append(target.Disadvantage, mock)
	}
	if encounter.Haunted(npc.ID) {
		target.Disadvantage = append(target.Disadvantage, srd521.PhantasmalDisadvantage)
	}
	if encounter.Seared(npc.ID) {
		target.Disadvantage = append(target.Disadvantage, srd521.HeatMetalDisadvantage)
	}
	// A Bestow Curse on the foe gives its attack rolls against the player,
	// the caster, Disadvantage.
	if encounter.Cursed(npc.ID) == srd521.BestowCurseAttack {
		target.Disadvantage = append(target.Disadvantage, srd521.BestowCurseAttackDisadvantage)
	}
	// Blur does too, unless the NPC perceives the player another way.
	blurred, err := blurredAgainst(ctx, tx, campaignID, encounter, player, npc)
	if err != nil {
		return nil, 0, err
	}
	if blurred {
		target.Disadvantage = append(target.Disadvantage, srd521.BlurDisadvantage)
	}
	// Protection from Evil and Good and Dispel Evil and Good do too, against the
	// creature types they name.
	wardSources, err := evilWardSources(ctx, tx, campaignID, encounter, player)
	if err != nil {
		return nil, 0, err
	}
	if len(wardSources) > 0 {
		target.Disadvantage = append(target.Disadvantage, srd521.EvilWardDisadvantage)
	}
	if encounter.CircleAgainst(npc.ID, player.ID) {
		target.Disadvantage = append(target.Disadvantage, srd521.MagicCircleDisadvantage)
	}
	// The Hunter's chosen Defensive Tactics option may give the roll Disadvantage.
	tactics, err := playerSheet(ctx, tx, campaignID, player.ID)
	if err != nil {
		return nil, 0, err
	}
	if srd521.EscapeTheHordeApplies(tactics, opportunity) {
		target.Disadvantage = append(target.Disadvantage, srd521.EscapeTheHordeDisadvantage)
	}
	if opportunity && player.Worn.Quick {
		target.Disadvantage = append(target.Disadvantage, srd521.SpeedBootsDisadvantage)
	}
	if srd521.MultiattackDefenseApplies(tactics, encounter.HitYouThisTurn(npc.ID)) {
		target.Disadvantage = append(target.Disadvantage, srd521.MultiattackDefenseDisadvantage)
	}
	// A foe's ordinary missile across Wind Wall misses.
	if slices.Contains(encounter.Walled, npc.ID) {
		switch {
		case bandit != nil:
			target.WindWall = bandit.ActionID == "light-crossbow"
		case encounter.Foe != nil:
			if _, a, err := encounter.Foe.FoeAttack(id); err == nil {
				target.WindWall = a.Attack.Kind != "melee" && *encounter.Space.DistanceFeet > 5 && srd521.WindDeflects(a.Name, a.Attack.DamageType)
			}
		}
	}
	var attack *srd521.AttackReceipt
	switch {
	case encounter.Bandit != nil:
		attack, err = srd521.ResolveBanditAttackAgainst(*bandit, ac, target, dice)
	case encounter.Beast != nil:
		var advantage []string
		advantage, err = encounter.BeastAdvantage()
		if err != nil {
			return nil, 0, ErrActionRefresh
		}
		beast := *encounter.Beast
		if player.Size != "" {
			beast.TargetSize = player.Size // a spell or a trait gave the player another
		}
		beast.TargetSize = encounter.SizeNow(player.ID, beast.TargetSize)
		attack, err = srd521.ResolveBeastAttack(beast, srd521.BeastAttack{ActionID: id, ArmorClass: ac, Advantage: advantage, Disadvantage: target.Disadvantage, TargetProne: player.IsProne(), CriticalOnHit: target.CriticalOnHit, AttackerBless: target.AttackerBless, AttackerBane: target.AttackerBane, NoCritical: target.NoCritical}, dice)
	case encounter.Foe != nil:
		if encounter.Foe.Body() != nil {
			if target.Struck, err = struck(ctx, tx, campaignID, encounter, npc.ID, player.ID); err != nil {
				return nil, 0, err
			}
		}
		attack, err = srd521.ResolveFoeAttack(*encounter.Foe, id, ac, *encounter.Space.DistanceFeet, target, dice)
	default:
		attack, err = srd521.ResolveFixtureUnarmedAgainst(ac, target, dice)
	}
	if err != nil {
		return nil, 0, err
	}
	// Its attack roll ends the attacker's Invisibility.
	encounter.RevealFoe(npc.ID)
	if !opportunity {
		encounter.EndRun()
	}
	if err := alterDamage(encounter, npc.ID, attack, dice); err != nil {
		return nil, 0, err
	}
	attack.TargetID = player.ID.String()
	attack.Target = player.Name
	if attack.Missile = missile; missile != "" && sheet.RangedArmor().Value > 0 {
		attack.SourceIDs = append(attack.SourceIDs, sheet.RangedArmor().SourceID)
	}
	attack.CiteWater()
	for _, reason := range attack.Disadvantage {
		switch reason {
		case srd521.SapDisadvantage:
			attack.SourceIDs = append(attack.SourceIDs, srd521.SapSource)
		case srd521.ViciousMockeryDisadvantage:
			attack.SourceIDs = append(attack.SourceIDs, srd521.ViciousMockerySource)
		case combat.DodgeDisadvantage:
			attack.SourceIDs = append(attack.SourceIDs, combat.DodgeSource)
		case srd521.BestowCurseAttackDisadvantage:
			attack.SourceIDs = append(attack.SourceIDs, srd521.BestowCurseSource)
		case srd521.BlurDisadvantage:
			attack.SourceIDs = append(attack.SourceIDs, srd521.BlurSource)
		case srd521.EvilWardDisadvantage:
			attack.SourceIDs = append(attack.SourceIDs, wardSources...)
		case srd521.MagicCircleDisadvantage:
			attack.SourceIDs = append(attack.SourceIDs, srd521.SourceID(srd521.MagicCircleSpell))
		case srd521.EscapeTheHordeDisadvantage, srd521.MultiattackDefenseDisadvantage:
			attack.SourceIDs = append(attack.SourceIDs, srd521.DefensiveTacticsSources(reason)...)
		case srd521.DisplacementDisadvantage, srd521.SpeedBootsDisadvantage, srd521.ShimmerDisadvantage:
			attack.SourceIDs = append(attack.SourceIDs, srd521.WornAttackSource(reason))
		case srd521.ForesightDisadvantage, srd521.HolyAuraDisadvantage:
			attack.SourceIDs = append(attack.SourceIDs, srd521.WardSource(reason))
		}
	}
	// Mirror Image's duplicates can take the hit instead of the player.
	if err := mirrorImageHit(ctx, tx, campaignID, encounter, dice, npc, player, attack); err != nil {
		return nil, 0, err
	}
	if attack.Condition == "prone-applied" && !attackRedirected(attack) && !player.FallProne() {
		attack.Condition = "prone-immune"
	}
	return attack, ac, nil
}

// foeMissile is the kind of missile that the focus foe's attack id throws or shoots at
// the player from where it stands, or "" for a melee attack.
func foeMissile(encounter *combat.Encounter, bandit *srd521.BanditProfile, id string) string {
	switch {
	case bandit != nil:
		if bandit.ActionID == "light-crossbow" {
			return srd521.MissileWeapon
		}
	case encounter.Foe != nil:
		if _, a, err := encounter.Foe.FoeAttack(id); err == nil && (a.Attack.Kind == "ranged" || a.Attack.Kind != "melee" && *encounter.Space.DistanceFeet > max(5, a.Attack.Reach)) {
			return srd521.MissileOf(a.Name)
		}
	}
	return ""
}

// offerHit suspends a foe's hit, before its damage, for the player's answer:
// Boon of Fate's Improve Fate first, which fated says is settled, then one
// Reaction that changes the hit. index is the hit's place in the foe's action. On
// the player's own turn the hit is the Opportunity Attack its step provoked. It
// reports whether the hit waits; nothing is spent until the player answers.
func offerHit(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, npc, player *combat.EncounterActor, attack *srd521.AttackReceipt, ac, index int, fated bool) (bool, error) {
	if attackRedirected(attack) || encounter.Reaction == nil {
		return false, nil
	}
	snare := false
	// Shield is another answer in every window about the hit. shield is nil while the player
	// can't cast it.
	var shield *combat.ShieldTrigger
	wait := func(trigger combat.ReactionTrigger) (bool, error) {
		trigger.ID, trigger.TargetID, trigger.SpaceRevision, trigger.Leaving = uuid.New(), npc.ID, encounter.Space.Revision, encounter.Active().Player
		trigger.Snare = snare && trigger.Fate == nil
		if trigger.Fate == nil {
			trigger.Shield = shield
		}
		encounter.Reaction.Pending = &trigger
		return true, nil
	}
	sheet, err := playerSheet(ctx, tx, campaignID, player.ID)
	if err != nil {
		return false, err
	}
	if !fated && srd521.CanFateAttack(sheet, attack, encounter.Space.DistanceFeet) {
		return wait(combat.ReactionTrigger{Fate: &combat.FateTrigger{Attack: attack, Index: index, ArmorClass: ac}})
	}
	// Wind Walk leaves a cloud no Reaction.
	if !encounter.Reaction.Available || player.IsIncapacitated() || player.Wards.Cloud != "" {
		return false, nil
	}
	// A cloud of mist has no hands to deflect with and no voice.
	mist := player.Wards.Mist != ""
	if !mist {
		if snare, err = snareReady(ctx, tx, campaignID, encounter, player.ID, attack); err != nil {
			return false, err
		}
	}
	// A Sorcerer, a Wizard or the bearer of an item that casts it may cast Shield against any
	// hit while it has no Shield.
	if attack.Outcome != "miss" && !encounter.Shielded(player.ID) {
		if ready, err := shieldReady(ctx, tx, campaignID, encounter, player.ID); err != nil {
			return false, err
		} else if ready {
			shield = &combat.ShieldTrigger{Attack: attack, Index: index, ArmorClass: ac}
		}
	}
	if !mist && srd521.CanDeflect(sheet, attack) {
		return wait(combat.ReactionTrigger{Deflect: &combat.DeflectTrigger{Attack: attack, Index: index}})
	}
	// The Rogue must see the attacker.
	if srd521.CanUncannyDodge(sheet, attack, encounter.PlayerSeesFoe()) {
		return wait(combat.ReactionTrigger{Deflect: &combat.DeflectTrigger{Attack: attack, Index: index, Feature: srd521.FeatureUncannyDodge}})
	}
	// The Bard must see the attacker within 60 feet.
	if !mist && srd521.CanCuttingWords(sheet, attack) && encounter.Space.SeenWithin(srd521.CuttingWordsRangeFeet) {
		return wait(combat.ReactionTrigger{CuttingWords: &combat.CuttingWordsTrigger{Attack: attack, Index: index, ArmorClass: ac}})
	}
	if shield != nil {
		return wait(combat.ReactionTrigger{})
	}
	// A Goliath's Stone's Endurance lowers any hit's damage. The windows above
	// take it as another answer.
	ready, err := stonesEnduranceReady(ctx, tx, campaignID, player.ID, sheet, attack)
	if err != nil {
		return false, err
	}
	if !ready {
		if !snare {
			return false, nil
		}
		return wait(combat.ReactionTrigger{Deflect: &combat.DeflectTrigger{Attack: attack, Index: index, Feature: srd521.GlovesOfSnaringID}})
	}
	return wait(combat.ReactionTrigger{Deflect: &combat.DeflectTrigger{Attack: attack, Index: index, Feature: srd521.TraitStonesEndurance}})
}

// opportunityAttack makes the Opportunity Attack the player's retreat provokes
// from the focus foe, before the step: the foe spends its Reaction and makes one
// melee attack from its stat block (the Bandit's Scimitar, a Beast's first listed
// attack, the fixture's Unarmed Strike). It returns the attack and the
// Concentration saves its damage caused, or no attack while the hit waits for the
// player's answer.
func opportunityAttack(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, dice srd521.Dice, foe *combat.EncounterActor) (*srd521.AttackReceipt, []*srd521.EffectReceipt, error) {
	player := playerActor(encounter)
	if player == nil {
		return nil, nil, ErrActionRefresh
	}
	bandit, id, err := opportunityStrike(encounter)
	if err != nil {
		return nil, nil, err
	}
	encounter.SpendFoeReaction(foe.ID)
	attack, ac, err := rollFoeAttack(ctx, tx, campaignID, encounter, dice, foe, player, bandit, id, true)
	if err != nil {
		return nil, nil, err
	}
	attack.SourceIDs = append(attack.SourceIDs, combat.OpportunitySource)
	return opportunityHit(ctx, tx, campaignID, encounter, dice, foe, &npcResume{attack: attack, ac: ac}, true)
}

// opportunityStrike is the melee attack of the focus foe's Opportunity Attack:
// its action, and the Bandit's profile with that action.
func opportunityStrike(encounter *combat.Encounter) (*srd521.BanditProfile, string, error) {
	switch {
	case encounter.Bandit != nil:
		melee := *encounter.Bandit
		melee.ActionID = "scimitar"
		if combat.BanditAttack(&melee, encounter.Space) != nil {
			return nil, "", ErrActionRefresh
		}
		return &melee, "", nil
	case encounter.Beast != nil:
		_, actions, err := encounter.Beast.Record()
		if err != nil || len(actions) == 0 {
			return nil, "", ErrActionRefresh
		}
		return nil, actions[0].ID, nil
	case encounter.Foe != nil:
		id := combat.MeleeAttack(encounter.Foe)
		if id == "" {
			return nil, "", ErrActionRefresh
		}
		return nil, id, nil
	}
	return nil, "", nil
}

// opportunityHit goes on with the foe's rolled Opportunity Attack: while rolled
// or fated, the player may still answer the hit; else its damage is applied. It
// returns the settled attack and the Concentration saves the damage caused, or no
// attack while the hit waits.
func opportunityHit(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, dice srd521.Dice, foe *combat.EncounterActor, hit *npcResume, rolled bool) (*srd521.AttackReceipt, []*srd521.EffectReceipt, error) {
	attack, player := hit.attack, playerActor(encounter)
	if foe == nil || player == nil {
		return nil, nil, ErrActionRefresh
	}
	_, id, err := opportunityStrike(encounter)
	if err != nil {
		return nil, nil, err
	}
	if rolled || hit.fated {
		if waits, err := offerHit(ctx, tx, campaignID, encounter, foe, player, attack, hit.ac, 0, hit.fated); err != nil || waits {
			return nil, nil, err
		}
	}
	if attackRedirected(attack) {
		return attack, nil, nil
	}
	// One Opportunity hit settles all its rolled parts together, just like
	// a normal NPC hit. Each type meets resistance, then a single
	// Concentration save and zero-HP event use the combined damage.
	needs, err := armorNow(ctx, tx, campaignID, encounter, foe.ID, player.ID, attack.Missile)
	if err != nil {
		return nil, nil, err
	}
	watch := watchHit(encounter, player.ID, attack)
	damage, err := damageFoeAttack(ctx, tx, campaignID, player.ID, id, attack, "npc-opportunity-attack", encounter, dice)
	if err != nil {
		return nil, nil, err
	}
	attack.Damage, attack.Resistance = damage.Taken, damage.Resistance
	attack.ZeroHP = damage.ZeroHP
	if attack.Outcome != "miss" {
		encounter.NoteHitYou(foe.ID)
	}
	// A Claw on a retreating player forces its save too.
	if attack.SaveRider != nil && encounter.Foe != nil {
		if err := foeRider(ctx, tx, campaignID, encounter, foe.ID, *encounter.Foe, id, player, attack, damage.HP, dice); err != nil {
			return nil, nil, err
		}
	}
	if err := applyQuasitRend(ctx, tx, campaignID, encounter, foe.ID, player.ID, id, attack, dice); err != nil {
		return nil, nil, err
	}
	if err := applyRottingFist(ctx, tx, campaignID, encounter, player.ID, id, attack); err != nil {
		return nil, nil, err
	}
	if _, err := applyFormHit(ctx, tx, campaignID, encounter, foe.ID, player.ID, id, attack, dice); err != nil {
		return nil, nil, err
	}
	if err := fireShieldErupts(ctx, tx, campaignID, encounter, dice, foe, player, attack, true); err != nil {
		return nil, nil, err
	}
	if err := holyAuraRebuke(ctx, tx, campaignID, encounter, dice, foe, player, attack, true); err != nil {
		return nil, nil, err
	}
	if err := watch.noteHit(ctx, tx, campaignID, encounter, foe.ID, attack, needs); err != nil {
		return nil, nil, err
	}
	_, err = offerDamaged(ctx, tx, campaignID, encounter, player, foe, attack, damage, 0)
	return attack, damage.Concentration, err
}

// offerOpportunity suspends the active NPC before a voluntary step from 5 to
// 10 feet for the player's Opportunity Attack decision, and reports whether it
// did. flee marks a Command Flee, which keeps moving away after the decision.
// The player needs a melee weapon in hand, or a Beast's melee attack, its Reaction and
// no Incapacitated condition, and nothing may stop its Opportunity Attacks.
func offerOpportunity(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, emanation *emanationRun, flee bool) (bool, error) {
	if encounter.Status != "active" || encounter.Active().Player || encounter.Active().Effects().SpeedZero || encounter.Space == nil || encounter.Space.Validate() != nil || encounter.Space.Cover != "none" || *encounter.Space.DistanceFeet != 5 {
		return false, nil
	}
	return openOpportunity(ctx, tx, campaignID, encounter, emanation, &combat.ReactionTrigger{TargetID: encounter.Active().ID, Flee: flee})
}

// openOpportunity suspends the focus's step out of the player's reach, as
// trigger describes it, when the player can answer it with an Opportunity Attack.
func openOpportunity(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, emanation *emanationRun, trigger *combat.ReactionTrigger) (bool, error) {
	var player *combat.EncounterActor
	for i := range encounter.Actors {
		if encounter.Actors[i].Player {
			player = &encounter.Actors[i]
		}
	}
	if player == nil {
		return false, ErrActionRefresh
	}
	weapon, form := uuid.Nil, ""
	if player.Shape != nil {
		// A creature in another shape answers with that shape's attack.
		var stats []byte
		if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, player.ID, campaignID).Scan(&stats); err != nil {
			return false, err
		}
		now, err := damageClock(ctx, tx, campaignID, encounter)
		if err != nil {
			return false, err
		}
		form = game.FormOpportunity(stats, now)
	} else {
		var err error
		if weapon, err = game.OpportunityWeapon(ctx, tx, campaignID, player.ID); err != nil {
			return false, err
		}
	}
	// An Incapacitated player has no Reaction to take.
	if weapon == uuid.Nil && form == "" || !encounter.Reaction.Available || player.IsIncapacitated() || !encounter.CanOpportunityAttack(player.ID) {
		return false, nil
	}
	trigger.ID, trigger.WeaponID, trigger.Form, trigger.SpaceRevision = uuid.New(), weapon, form, encounter.Space.Revision
	encounter.Reaction.Pending = trigger
	if emanation != nil {
		emanation.recordSpeed(encounter)
	}
	return true, nil
}

// foeRollEffects adds to an attack roll the creature attacker makes what a
// spell on it does: Bane's d4, and Ray of Enfeeblement's Disadvantage on a
// Strength attack or, after a successful save, on its next attack roll.
func foeRollEffects(encounter *combat.Encounter, attacker uuid.UUID, strength bool, incoming *srd521.IncomingAttack) {
	incoming.AttackerBane = encounter.BaneOn(attacker)
	if strength && encounter.Enfeebled(attacker) {
		incoming.Disadvantage = append(incoming.Disadvantage, srd521.EnfeebledDisadvantage)
	}
	if encounter.TakeEnfeebledNext(attacker) {
		incoming.Disadvantage = append(incoming.Disadvantage, srd521.EnfeebledNextDisadvantage)
	}
}

// waterHinders gives a creature's attack with a weapon the Disadvantage it has
// underwater. id is the attack of a roster foe; a Bandit's profile names its own.
func waterHinders(encounter *combat.Encounter, attacker uuid.UUID, bandit *srd521.BanditProfile, foe *srd521.FoeStatBlock, id string, incoming *srd521.IncomingAttack) {
	var attack srd521.MonsterAction
	var err error
	switch {
	case bandit != nil:
		_, attack, err = bandit.Record()
	case foe != nil:
		_, attack, err = foe.FoeAttack(id)
	}
	if err != nil {
		return
	}
	if reason := encounter.WaterHinders(attacker, attack); reason != "" {
		incoming.Disadvantage = append(incoming.Disadvantage, reason)
	}
}

// alterDamage changes the damage of a creature's hit as spells on the creature do:
// Enlarge adds a d4, Reduce takes one off, and Ray of Enfeeblement takes off a d8.
func alterDamage(encounter *combat.Encounter, attacker uuid.UUID, attack *srd521.AttackReceipt, dice srd521.Dice) error {
	if err := srd521.ApplyResize(attack, encounter.ResizedBy(attacker), dice); err != nil {
		return err
	}
	if !encounter.Enfeebled(attacker) {
		return nil
	}
	return srd521.ApplyEnfeeblement(attack, dice)
}

// offerDamaged opens the player's Reaction to a foe's hit that damaged it, and
// reports whether it did: Hellish Rebuke against a creature it sees within 60
// feet, Berserker Retaliation against one within 5 feet, or Superior Hunter's
// Defense against a hit it can halve, or a Goliath's Storm's Thunder. Nothing is spent
// until the player answers.
func offerDamaged(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, player, attacker *combat.EncounterActor, attack *srd521.AttackReceipt, damage *playerDamage, next int) (bool, error) {
	taken := damage.Taken
	if taken <= 0 || encounter.Status != "active" || encounter.Reaction == nil || !encounter.Reaction.Available || encounter.Reaction.Pending != nil || player.IsIncapacitated() || encounter.Space == nil {
		return false, nil
	}
	// A creature in another shape has none of these Reactions, nor has a wisp of cloud.
	if player.Shape != nil && !player.Shape.Wild || player.Wards.Cloud != "" {
		return false, nil
	}
	pc := domain.PlayerCharacter{ID: player.ID, CampaignID: campaignID}
	if err := tx.QueryRow(ctx, `SELECT name,stats,level,hp,max_hp,experience,current_location_id FROM player_characters WHERE id=$1 AND campaign_id=$2`, player.ID, campaignID).Scan(&pc.Name, &pc.Stats, &pc.Level, &pc.HP, &pc.MaxHP, &pc.Experience, &pc.CurrentLocationID); err != nil {
		return false, err
	}
	if pc.HP <= 0 {
		return false, nil
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return false, nil
	}
	trigger := &combat.DamagedTrigger{Attack: attack, Index: next, Taken: taken}
	// A Wild Shape form casts no Hellish Rebuke, not even from a scroll that merged into it.
	rebuke := player.Shape == nil && game.RebukeReady(pc.Stats, sheet, encounter.ReactionCastReason(true) == "")
	if !rebuke && player.Shape == nil {
		if rebuke, err = game.ItemReacts(ctx, tx, pc, srd521.HellishRebukeSpell); err != nil {
			return false, err
		}
	}
	if rebuke && encounter.ReactionCastReason(false) == "" {
		reason, err := game.RebukeTargetReason(ctx, tx, campaignID, pc, encounter, attacker.ID, true)
		if err != nil {
			return false, err
		}
		trigger.Rebuke = reason == ""
	}
	// In another shape a character has only the shape's own attacks.
	trigger.Retaliate = player.Shape == nil && game.RetaliationReady(sheet, encounter, attacker.ID)
	// A cloud of mist neither casts nor attacks.
	if player.Wards.Mist != "" {
		trigger.Rebuke, trigger.Retaliate = false, false
	}
	// Superior Hunter's Defense answers any single-type hit that damaged a
	// Hunter of Ranger level 15 or more.
	if trigger.Defense = srd521.HuntersDefenseReason(sheet, attack, taken) == ""; trigger.Defense {
		trigger.HPLost, trigger.Absorbed = max(0, damage.HPBefore-damage.HP), damage.TempHPAbsorbed
	}
	if trigger.Thunder, err = stormsThunderReady(ctx, tx, campaignID, encounter, attacker.ID, pc.Stats, sheet); err != nil {
		return false, err
	}
	if !trigger.Rebuke && !trigger.Retaliate && !trigger.Defense && !trigger.Thunder {
		return false, nil
	}
	encounter.Reaction.Pending = &combat.ReactionTrigger{ID: uuid.New(), TargetID: attacker.ID, SpaceRevision: encounter.Space.Revision, Leaving: encounter.Active().Player, Damaged: trigger}
	return true, nil
}
