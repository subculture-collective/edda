package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// resolveDragonStrikes resolves the active Draconic Spirit's commanded action.
// It keeps attack rolls and Breath saving throws as different receipts: Breath
// makes no attack roll, and a save receipt must not disclose private modifiers
// or any creature's hit points.
func resolveDragonStrikes(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, dice srd521.Dice, order *combat.DragonOrder) ([]*srd521.AttackReceipt, []*srd521.DraconicBreathReceipt, string, error) {
	if encounter == nil || order == nil || dice == nil || encounter.Status != "active" {
		return nil, nil, "", ErrActionRefresh
	}
	spirit := encounter.Active()
	if !spirit.IsDragonSpirit() {
		return nil, nil, "", ErrActionRefresh
	}
	dragon := spirit.Foe.Dragon
	if order.Action == uuid.Nil || order.Encounter != encounter.ID || order.Cast != dragon.Cast || order.Caster != dragon.Caster || order.Round != encounter.Round || order.Target == spirit.ID || order.RendFeet < 0 || order.RendFeet > srd521.DraconicSpiritRendReach || !encounter.Living(order.Target) {
		return nil, nil, "", ErrActionRefresh
	}
	if err := encounter.Spend(spirit.ID, srd521.MartialAttack); err != nil {
		return nil, nil, "", ErrActionRefresh
	}

	facts, ok := encounter.FactsOf(order.Target)
	if !ok {
		return nil, nil, "", ErrActionRefresh
	}
	ac, err := creatureArmorClass(facts)
	if err != nil {
		return nil, nil, "", ErrActionRefresh
	}
	change, err := spellArmor(ctx, tx, campaignID, encounter, order.Target)
	if err != nil {
		return nil, nil, "", err
	}
	ac += change
	target := encounterActor(encounter, order.Target)
	if target == nil {
		return nil, nil, "", ErrActionRefresh
	}
	attacks := make([]*srd521.AttackReceipt, 0, srd521.DraconicSpiritRendCount(dragon.Slot))
	for range srd521.DraconicSpiritRendCount(dragon.Slot) {
		if !encounter.Living(order.Target) {
			break
		}
		conditions, err := srd521.ConditionAttack(srd521.Combatant{ID: spirit.ID.String(), Conditions: spirit.Conditions, Blindsight: order.RendFeet <= srd521.DraconicSpiritBlindsight}, srd521.Combatant{ID: target.ID.String(), Conditions: target.Conditions}, order.RendFeet <= 5, encounter.Sees)
		if err != nil {
			return nil, nil, "", ErrActionRefresh
		}
		incoming := srd521.IncomingAttack{Advantage: conditions.Advantage, Disadvantage: conditions.Disadvantage, CriticalOnHit: conditions.CriticalOnHit, Sundering: encounter.TakeSundering(target.ID, spirit.ID)}
		incoming.Advantage = append(incoming.Advantage, encounter.AdvantageAgainst(target.ID, spirit.ID).Labels...)
		encounter.SpendAdvantageAgainst(target.ID, spirit.ID)
		if label := encounter.AllyDodge(target.ID, spirit.ID); label != "" {
			incoming.Disadvantage = append(incoming.Disadvantage, label)
		}
		attack, err := srd521.ResolveDraconicSpiritRend(dragon.Slot, dragon.AttackBonus, ac, incoming, dice)
		if err != nil {
			return nil, nil, "", err
		}
		attack.TargetID, attack.Target = target.ID.String(), target.Name
		attack.SourceIDs = append(attack.SourceIDs, conditions.SourceIDs...)
		if attack.Outcome != "miss" {
			hp, taken, resisted, err := damageCreature(withoutKillTracking(ctx), tx, campaignID, target.ID, srd521.DamagePart{Type: attack.DamageType, Amount: attack.Damage}, encounter)
			if err != nil {
				return nil, nil, "", err
			}
			attack.Damage, attack.Resistance = taken, resisted
			encounter.SetHP(target.ID, hp)
		} else {
			attack.Damage = 0
		}
		attacks = append(attacks, attack)
	}

	breath, err := resolveDragonBreath(ctx, tx, campaignID, encounter, dice, dragon, spirit.ID, order)
	if err != nil {
		return nil, nil, "", err
	}
	note := fmt.Sprintf(" %s uses its %s Breath Weapon.", spirit.Name, dragon.Breath)
	for _, r := range breath {
		note += fmt.Sprintf(" %s takes %d %s damage.", r.Creature, r.Damage, r.DamageType)
	}
	return attacks, breath, note, nil
}

func resolveDragonBreath(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, dice srd521.Dice, dragon *srd521.DraconicManifest, spirit uuid.UUID, order *combat.DragonOrder) ([]*srd521.DraconicBreathReceipt, error) {
	damage, err := srd521.RollDraconicSpiritBreath(dragon.Breath, dice)
	if err != nil {
		return nil, err
	}
	seen := map[uuid.UUID]bool{}
	receipts := make([]*srd521.DraconicBreathReceipt, 0, len(order.Cone))
	for _, victim := range order.Cone {
		actor := encounterActor(encounter, victim.ID)
		if actor == nil || actor.ID == spirit || victim.Feet < 0 || victim.Feet > srd521.DraconicSpiritBreathFeet || seen[victim.ID] {
			return nil, ErrActionRefresh
		}
		seen[victim.ID] = true
		// A preceding Rend can defeat a cone member.
		if actor.HP <= 0 {
			continue
		}
		saver, err := saverFor(ctx, tx, campaignID, order.Caster, &dragon.Placement.Location, victim.ID, "dexterity", "none", dragon.SaveDC, encounter)
		if err != nil {
			return nil, err
		}
		save, err := saver.Save.Roll(dice)
		if err != nil {
			return nil, err
		}
		taken := damage.Total
		if save.Success {
			taken /= 2
		}
		hurt, err := damageAreaTarget(withoutKillTracking(ctx), tx, campaignID, victim.ID, saver.Character, []srd521.DamagePart{{Type: damage.Type, Amount: taken}}, "Draconic Spirit Breath", encounter, dice)
		if err != nil {
			return nil, err
		}
		receipts = append(receipts, &srd521.DraconicBreathReceipt{RulesVersion: "srd-5.2.1", CastID: dragon.Cast.String(), SpiritID: spirit, CreatureID: victim.ID, Creature: saver.Name, Save: save, Dice: damage.Dice, DamageType: damage.Type, Damage: hurt.Taken, SourceIDs: []string{srd521.SourceID(srd521.SummonDragonSpell)}})
	}
	return receipts, nil
}
