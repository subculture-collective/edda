package engine

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Allies and foes fighting each other (docs/multi-creature-encounters.md).
// An ally attacks a foe ruled within 5 feet of it; a foe that is not within 5
// feet of the player attacks an ally ruled within 5 feet of it. Each uses its
// declared stat block's action against the other's Armor Class. Edda keeps no
// ruling of cover or Pack Tactics between two NPCs, so neither applies.

// creatureArmorClass is a stat block's Armor Class; the unarmored fixture
// creature has 10.
func creatureArmorClass(bandit *srd521.BanditProfile, beast *srd521.BeastProfile) (int, error) {
	switch {
	case bandit != nil:
		m, _, err := bandit.Record()
		return m.AC, err
	case beast != nil:
		m, err := beast.Pinned()
		return m.AC, err
	}
	return 10, nil
}

// npcStrike makes attacker's whole action against target, a creature ruled
// within 5 feet of it, with the stat block in facts. Each hit damages the
// target at once; the sequence stops when it drops. A Sundering Blow on the
// target adds to the first roll.
func npcStrike(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, attacker uuid.UUID, facts combat.FoeFacts, target uuid.UUID, dice srd521.Dice) ([]*srd521.AttackReceipt, error) {
	receipts := []*srd521.AttackReceipt{}
	var targetBandit *srd521.BanditProfile
	var targetBeast *srd521.BeastProfile
	if f := encounter.AllyFacts(target); f != nil {
		targetBandit, targetBeast = f.Bandit, f.Beast
	} else {
		targetBandit, targetBeast = encounter.FoeProfile(target)
	}
	ac, err := creatureArmorClass(targetBandit, targetBeast)
	if err != nil {
		return nil, ErrActionRefresh
	}
	attacks := []string{""}
	if facts.Beast != nil {
		_, actions, err := facts.Beast.Record()
		if err != nil {
			return nil, ErrActionRefresh
		}
		attacks = attacks[:0]
		for _, a := range actions {
			attacks = append(attacks, a.ID)
		}
	}
	for _, id := range attacks {
		a, t := encounterActor(encounter, attacker), encounterActor(encounter, target)
		if a == nil || t == nil || t.HP <= 0 || encounter.Status != "active" {
			break
		}
		conditions, err := srd521.ConditionAttack(srd521.Combatant{ID: attacker.String(), Conditions: a.Conditions}, srd521.Combatant{ID: target.String(), Conditions: t.Conditions}, true, nil)
		if err != nil {
			return nil, ErrActionRefresh
		}
		incoming := srd521.IncomingAttack{Advantage: conditions.Advantage, Disadvantage: conditions.Disadvantage, CriticalOnHit: conditions.CriticalOnHit, Sundering: encounter.TakeSundering(target, attacker)}
		if encounter.Shining(target) {
			incoming.Advantage = append(incoming.Advantage, combat.ShiningAdvantage)
		}
		if encounter.Haunted(attacker) {
			incoming.Disadvantage = append(incoming.Disadvantage, srd521.PhantasmalDisadvantage)
		}
		var attack *srd521.AttackReceipt
		switch {
		case facts.Bandit != nil:
			if facts.Bandit.ActionID == "light-crossbow" {
				incoming.Disadvantage = append(incoming.Disadvantage, "ranged attack within 5 feet of a foe")
			}
			attack, err = srd521.ResolveBanditAttackAgainst(*facts.Bandit, ac, incoming, dice)
		case facts.Beast != nil:
			attack, err = srd521.ResolveBeastAttack(*facts.Beast, srd521.BeastAttack{ActionID: id, ArmorClass: ac, Advantage: incoming.Advantage, Disadvantage: incoming.Disadvantage, TargetProne: t.Prone, CriticalOnHit: incoming.CriticalOnHit, Sundering: incoming.Sundering}, dice)
		default:
			attack, err = srd521.ResolveFixtureUnarmedAgainst(ac, incoming, dice)
		}
		if err != nil {
			return nil, err
		}
		attack.SourceIDs = append(attack.SourceIDs, conditions.SourceIDs...)
		attack.TargetID, attack.Target = target.String(), t.Name
		if attack.Condition == "prone-applied" {
			t.Prone = true
		}
		if attack.Outcome != "miss" {
			hp, taken, resisted, err := damageCreature(ctx, tx, campaignID, target, srd521.DamagePart{Type: attack.DamageType, Amount: attack.Damage}, encounter)
			if err != nil {
				return nil, err
			}
			attack.Damage, attack.Resistance = taken, resisted
			encounter.SetHP(target, hp)
		} else {
			attack.Damage = 0
		}
		receipts = append(receipts, attack)
	}
	return receipts, nil
}

// resolveAllyTurn runs the active ally's turn: it attacks the first living foe
// ruled within 5 feet of it, or holds. It returns the attacks and a note for
// a turn without one.
func resolveAllyTurn(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, dice srd521.Dice, emanation *emanationRun) ([]*srd521.AttackReceipt, string, error) {
	ally := encounter.Active()
	receipts := []*srd521.AttackReceipt{}
	note := ""
	switch foe := encounter.EngagedFoe(ally.ID); {
	case ally.IsIncapacitated() || ally.CantTakeActions():
		note = " " + ally.Name + " can't act and holds its turn."
	case foe == nil:
		note = " " + ally.Name + " holds its turn: no foe is ruled within 5 feet of it."
	case ally.Foe == nil:
		return nil, "", ErrActionRefresh
	default:
		var err error
		if receipts, err = npcStrike(ctx, tx, campaignID, encounter, ally.ID, *ally.Foe, foe.ID, dice); err != nil {
			return nil, "", err
		}
	}
	return receipts, note, emanation.endTurn(ctx, encounter)
}

// foeAttacksAlly runs the active foe's turn against an ally when the player is
// not within 5 feet of it and an ally is. It reports false, doing nothing,
// otherwise.
func foeAttacksAlly(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, dice srd521.Dice) ([]*srd521.AttackReceipt, bool, error) {
	foe := encounter.Active()
	if encounter.DistanceTo(foe.ID) <= 5 {
		return nil, false, nil
	}
	ally := encounter.EngagedAlly(foe.ID)
	if ally == nil {
		return nil, false, nil
	}
	if err := encounter.Spend(foe.ID, srd521.MartialAttack); err != nil {
		return nil, false, err
	}
	facts := combat.FoeFacts{Space: encounter.Space, Bandit: encounter.Bandit, Beast: encounter.Beast}
	receipts, err := npcStrike(ctx, tx, campaignID, encounter, foe.ID, facts, ally.ID, dice)
	return receipts, true, err
}
