package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// givePotion drinks one of the character's Potions of Healing or gives it to a creature
// within reach: in a fight, outside one, or to an ally the owner ruled willing.
func givePotion(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, encounter *combat.Encounter, request PreparedAction, dice srd521.Dice) (*srd521.HealingReceipt, string, error) {
	itemID, err := uuid.Parse(request.Intent.EntryID)
	if err != nil {
		return nil, "", ErrActionRefresh
	}
	hp, maxHP, name := pc.HP, pc.MaxHP, pc.Name
	self, ruled, near := request.TargetID == pc.ID, prepared.HealingTarget(request.TargetID), prepared.Companion(request.TargetID)
	var actor *combat.EncounterActor
	switch {
	case self:
	case activeEncounter(encounter):
		if actor = encounterActor(encounter, request.TargetID); actor == nil {
			return nil, "", ErrActionRefresh
		}
		hp, maxHP, name = actor.HP, actor.MaxHP, actor.Name
	case ruled != nil:
		hp, maxHP, name = ruled.HP, ruled.MaxHP, ruled.Name
	case near != nil:
		hp, maxHP, name = near.HP, near.MaxHP, near.Name
	default:
		return nil, "", ErrActionRefresh
	}
	if prepared.Potion.Poison {
		drinker := poisoned{id: request.TargetID, name: name, hp: hp, character: self || near != nil && near.Kind == "character"}
		return givePoison(ctx, tx, campaign, pc, prepared, encounter, itemID, drinker, dice)
	}
	healDice, err := beaconDice(ctx, tx, campaign, request.TargetID, prepared.Clock, dice)
	if err != nil {
		return nil, "", err
	}
	healing, err := srd521.ResolveAdministeredPotion(prepared.Potion, hp, maxHP, healDice)
	if err != nil {
		return nil, "", err
	}
	if err := guarded(ctx, tx, `UPDATE items SET quantity=quantity-1,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=$4 AND quantity>0`,
		db.ToPgUUID(itemID), db.ToPgUUID(campaign), db.ToPgUUID(pc.ID), prepared.Quantity); err != nil {
		return nil, "", err
	}
	outcome := fmt.Sprintf("regains %d HP (%d to %d)", healing.Healing, healing.HPBefore, healing.HPAfter)
	switch {
	case self:
		if err := guarded(ctx, tx, `UPDATE player_characters SET hp=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, healing.HPAfter, db.ToPgUUID(pc.ID), db.ToPgUUID(campaign)); err != nil {
			return nil, "", err
		}
		if activeEncounter(encounter) {
			encounter.SetHP(pc.ID, healing.HPAfter)
		}
	case actor != nil:
		if err := mendInFight(ctx, tx, campaign, encounter, actor, healing.RolledHealing); err != nil {
			return nil, "", err
		}
	case ruled != nil:
		if err := guarded(ctx, tx, `UPDATE npcs SET hp=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, healing.HPAfter, ruled.ID, campaign); err != nil {
			return nil, "", err
		}
	default:
		healed, err := healCohortTarget(ctx, tx, campaign, *near, healing.RolledHealing, nil, dice)
		if err != nil {
			return nil, "", err
		}
		outcome = healed.Outcome
	}
	healing.ItemID, healing.TargetID, healing.Target = itemID.String(), request.TargetID.String(), name
	healing.QuantityBefore, healing.QuantityAfter = prepared.Quantity, prepared.Quantity-1
	left := fmt.Sprintf("The potion is used up; %d left. This was a Bonus Action.", healing.QuantityAfter)
	if self {
		return healing, fmt.Sprintf("%s drinks a %s and %s. %s", pc.Name, healing.Item, outcome, left), nil
	}
	return healing, fmt.Sprintf("%s gives %s a %s: it %s. %s", pc.Name, name, healing.Item, outcome, left), nil
}

// poisoned is who drinks a Potion of Poison.
type poisoned struct {
	id        uuid.UUID
	name      string
	hp        int
	character bool
}

// givePoison is a Potion of Poison drunk: its damage, and a saving throw against an hour of the
// Poisoned condition. Whoever saw it work knows what the rest of the stack is.
func givePoison(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, encounter *combat.Encounter, itemID uuid.UUID, drinker poisoned, dice srd521.Dice) (*srd521.HealingReceipt, string, error) {
	r, err := srd521.ResolvePoisonPotion(prepared.Potion, drinker.hp, dice)
	if err != nil {
		return nil, "", ErrActionRefresh
	}
	if err := consumeSome(ctx, tx, campaign, pc.ID, itemID, prepared.Quantity, 1); err != nil {
		return nil, "", err
	}
	if prepared.Potion.Disguised && prepared.Quantity > 1 {
		if err := game.RevealPoison(ctx, tx, campaign, itemID); err != nil {
			return nil, "", err
		}
	}
	name := drinker.name
	r.ItemID, r.TargetID, r.Target = itemID.String(), drinker.id.String(), name
	r.QuantityBefore, r.QuantityAfter = prepared.Quantity, prepared.Quantity-1
	self := drinker.id == pc.ID
	verb := fmt.Sprintf("%s gives %s a %s", pc.Name, name, prepared.Potion.Name)
	if self {
		verb = fmt.Sprintf("%s drinks a %s", pc.Name, prepared.Potion.Name)
	}
	if prepared.Potion.Disguised {
		verb += ", but it is a Potion of Poison"
	}
	part, dead := srd521.DamagePart{Type: "poison", Amount: r.Poison.Damage}, false
	after := ""
	if drinker.character {
		damage, err := damagePlayer(ctx, tx, campaign, drinker.id, part, false, srd521.PotionOfPoisonID, encounter, dice)
		if err != nil {
			return nil, "", err
		}
		r.Poison.Taken, r.Poison.Resistance, r.HPAfter = damage.Taken, damage.Resistance, damage.HP
		for _, effect := range damage.Concentration {
			after += " " + effect.Reason
		}
		if damage.ZeroHP != nil {
			after, dead = after+" "+damage.ZeroHP.Reason, damage.ZeroHP.After.Dead
		}
	} else {
		if r.HPAfter, r.Poison.Taken, r.Poison.Resistance, err = damageCreature(ctx, tx, campaign, drinker.id, part, encounter); err != nil {
			return nil, "", err
		}
		if activeEncounter(encounter) {
			encounter.SetHP(drinker.id, r.HPAfter)
		}
		dead = r.HPAfter <= 0
	}
	text := fmt.Sprintf("%s: %s takes %d Poison damage (%s).%s%s", verb, name, r.Poison.Taken, joinFaces(r.Poison.Dice), srd521.ResistanceNote(r.Poison.Resistance), after)
	if !dead {
		var facts *game.CreatureFacts
		if !drinker.character {
			if facts, err = game.FightFacts(ctx, tx, campaign, drinker.id, pc.ID, pc.CurrentLocationID, true, encounter); err != nil {
				return nil, "", err
			}
		}
		// Somebody whose record has no saving throws adds nothing to the die.
		saver := &areaSaver{Name: name, Save: srd521.AreaSave{DC: srd521.PoisonPotionDC}}
		if drinker.character || facts != nil {
			if saver, err = saverForFacts(ctx, tx, campaign, pc.ID, drinker.id, "constitution", "none", srd521.PoisonPotionDC, encounter, facts); err != nil {
				return nil, "", err
			}
		}
		saver.notSpell().against(srd521.ConditionPoisoned)
		save, err := saver.Save.Roll(dice)
		if err != nil {
			return nil, "", err
		}
		r.Save = &save
		text += fmt.Sprintf(" Constitution saving throw %d against DC %d%s: ", save.Total, save.DC, saver.from())
		switch {
		case save.Success:
			text += "success."
		case drinker.character || activeEncounter(encounter):
			instance := srd521.ConditionInstance{ID: srd521.PotionOfPoisonID + ":" + uuid.NewString(), Condition: srd521.ConditionPoisoned, Source: r.SourceIDs[0], Until: prepared.Clock + srd521.PoisonPotionSeconds}
			applied, err := ApplyConditionInstance(ctx, tx, campaign, drinker.id, encounter, instance, dice)
			if err != nil {
				return nil, "", err
			}
			if r.Poisoned = applied.Applied; r.Poisoned {
				text += "failure, and " + name + " has the Poisoned condition for 1 hour."
			} else {
				text += "failure, but " + name + " can't be Poisoned."
			}
		default:
			r.Poisoned = true
			text += "failure, and " + name + " is Poisoned for the next hour."
		}
	}
	return r, text + fmt.Sprintf(" The potion is used up; %d left. This was a Bonus Action.", r.QuantityAfter), nil
}
