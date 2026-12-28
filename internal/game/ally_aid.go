package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// AidPlayerProfile is the trusted srd521_ally ruling that an NPC is willing
// and able to help this player character at 0 HP: the shared ally facts plus
// its Wisdom (Medicine) modifier. Model tools cannot author it.
const AidPlayerProfile = "aid-player-v1"

// prepareAllyAid previews a trusted ally's turn spent helping the Unconscious
// player outside encounters: the Help action to stabilize (DC 10 Wisdom
// (Medicine)), or administering one of the player's Potions of Healing. The
// player takes no action; the confirmation stands for one 6-second round in
// which the ally acts and, if the player is still dying, the player's next
// turn starts with a Death Saving Throw. Preparation never rolls.
func prepareAllyAid(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	choices := intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0
	result, saves, _, ok, err := prepareZeroHPAction(ctx, database, campaign, pc, intent, choices, zeroHPReasons{
		Choices:     "Ally aid takes only the kind of help: medicine, a Potion of Healing, or a Healer’s Kit.",
		NotZero:     "An ally's aid at 0 HP is for a character at 0 HP.",
		Encounter:   "In a fight your companions tend you on their own turns. End your turn.",
		Unconscious: "This character has 0 HP without the Unconscious condition; that state needs a GM ruling.",
	})
	if err != nil || !ok {
		return result, err
	}
	p := result.Preview
	var item []any
	var purchased []HealingTarget
	var exactPurchase bool
	kitID, kit := healersKitID(intent.EntryID)
	purchasedKitID, purchasedKit := purchasedHealersKitID(intent.EntryID)
	if purchasedKit {
		kitID, kit = purchasedKitID, true
	}
	potion, own := !kit && intent.EntryID != srd521.AllyAidMedicine, intent.EntryID == srd521.AllyAidOwnPotion
	if !potion {
		if saves.Stable {
			p.Reason = "You are already Stable. A Potion of Healing can still bring you back."
			return result, nil
		}
		if kit {
			if intent != (ActionIntent{ActorID: pc.ID, Kind: srd521.AllyAid, EntryID: intent.EntryID}) {
				p.Reason = "Choose one kit and one authorized ally; no other operands apply."
				return result, nil
			}
			result.HealersKit, err = readHealersKit(ctx, database, campaign.ID, pc.ID, kitID, lock)
			if err != nil {
				return nil, err
			}
			if result.HealersKit == nil {
				p.Reason = "Choose an owned, accessible, single Healer’s Kit with uses remaining."
				return result, nil
			}
			item = []any{result.HealersKit}
		}
	} else if !own {
		itemID, err := uuid.Parse(intent.EntryID)
		if err != nil {
			p.Reason = "Choose medicine, one of your Potions of Healing, or an owned Healer’s Kit."
			return result, nil
		}
		locking := ""
		if lock {
			locking = " FOR UPDATE"
		}
		var properties []byte
		var updated time.Time
		err = database.QueryRow(ctx, `SELECT properties,updated_at,quantity FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND item_type='consumable' AND quantity>0`+locking, dbutil.ToPgtype(itemID), dbutil.ToPgtype(campaign.ID), dbutil.ToPgtype(pc.ID)).Scan(&properties, &updated, &result.Quantity)
		if err != nil && err != pgx.ErrNoRows {
			return nil, err
		}
		var props struct {
			ID string `json:"srd521_id"`
		}
		if err == nil && json.Unmarshal(properties, &props) == nil && props.ID == "" {
			if _, shape := readPotionPurchase(properties); shape {
				exactPurchase, err = verifyPotionTrade(ctx, database, campaign.ID, pc.ID, itemID, properties)
				if err != nil {
					return nil, err
				}
			}
		}
		known := exactPurchase
		if exactPurchase {
			result.Potion, err = srd521.HealingPotionFor(srd521.HealingPotionIdentity)
			if err != nil {
				return nil, err
			}
		} else if err == nil {
			result.Potion, known = srd521.ReadHealingPotion(properties)
			known = known && !result.Potion.Poison
		}
		if !known {
			p.Reason = "Only a Potion of Healing you carry can be administered to you."
			return result, nil
		}
		if exactPurchase {
			if intent != (ActionIntent{ActorID: pc.ID, Kind: srd521.AllyAid, EntryID: itemID.String()}) {
				p.Reason = "Choose one purchased basic potion and one authorized helper; no other operands apply."
				return result, nil
			}
			purchased, err = readPurchasedPotionHelpers(ctx, database, campaign, pc, itemID, lock)
			if err != nil {
				return nil, err
			}
		}
		item = []any{itemID, properties, updated, result.Quantity}
	}
	if reason := srd521.NoHealing(pc.Stats); potion && reason != "" {
		p.Reason = reason + " An ally can still make you Stable."
		return result, nil
	}
	if purchasedKit {
		exact, err := verifyKitTrade(ctx, database, campaign.ID, pc.ID, kitID, result.HealersKit.Properties)
		if err != nil {
			return nil, err
		}
		if !exact {
			p.Reason = "Choose a Kit with a verified listed-price purchase."
			return result, nil
		}
		// This entry never borrows authority from legacy helper rulings.
		result.HealingTargets, err = readPurchasedKitHelpers(ctx, database, campaign, pc, kitID, lock)
		if err != nil {
			return nil, err
		}
	} else if exactPurchase {
		result.HealingTargets = purchased
	} else if own {
		// Only a companion of the last fight is known to carry anything.
	} else if result.HealingTargets, err = readAllies(ctx, database, campaign, pc, AidPlayerProfile, lock); err != nil {
		return nil, err
	}

	if intent.EntryID == srd521.AllyAidMedicine {
		public, err := readPublicMedicineHelpers(ctx, database, campaign, pc, lock)
		if err != nil {
			return nil, err
		}
		if len(public) != 0 {
			// Preserve the isolated helper path where no real typed certificate
			// exists; the certified source wins for the same NPC.
			for _, existing := range result.HealingTargets {
				replaced := false
				for _, helper := range public {
					replaced = replaced || helper.ID == existing.ID
				}
				if !replaced {
					public = append(public, existing)
				}
			}
			result.HealingTargets = public
		}
	}
	// Companions who fought at the character's side need no ruling.
	fought, err := readFightHelpers(ctx, database, campaign, pc, lock)
	if err != nil {
		return nil, err
	}
	for _, helper := range fought {
		if own {
			if helper.Carries, err = PotionAtHand(ctx, database, campaign.ID, pc.ID, helper.ID, lock); err != nil {
				return nil, err
			}
			if helper.Carries == nil {
				continue
			}
		}
		if !slices.ContainsFunc(result.HealingTargets, func(t HealingTarget) bool { return t.ID == helper.ID }) {
			result.HealingTargets = append(result.HealingTargets, helper)
		}
	}
	if own && len(result.HealingTargets) == 0 {
		p.Reason = "No companion who fought at your side carries a Potion of Healing."
		return result, nil
	}
	if len(result.HealingTargets) == 0 {
		p.Reason = "No ally here is known to be willing and able to help you. A companion who fought at your side can, or an ally with a trusted aid ruling within 5 feet of you."
		return result, nil
	}
	if result.Clock, err = ReadSpellClock(ctx, database, campaign.ID); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal([]any{p.ExpectedRevision, saves, result.Clock, item, result.HealingTargets})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("ally-aid-v1:%x", sha256.Sum256(encoded))
	round := "Campaign time advances one 6-second round."
	if saves.Stable {
		round = "Campaign time advances one 6-second round. You are Stable, so no Death Saving Throw follows."
	} else {
		round += fmt.Sprintf(" If you are still dying afterwards, your next turn starts with a Death Saving Throw (now %d successes, %d failures).", saves.Successes, saves.Failures)
	}
	for _, ally := range result.HealingTargets {
		where := "within 5 feet"
		if ally.Fought {
			where = "comes to you"
		}
		label := fmt.Sprintf("%s (Wisdom (Medicine) %+d; %s)", ally.Name, ally.Medicine, where)
		if ally.Trained {
			label = fmt.Sprintf("%s (Wisdom (Medicine) %+d with Advantage; %s)", ally.Name, ally.Medicine, where)
		}
		if potion {
			label = ally.Name + " (administers the potion; " + where + ")"
			if own {
				label = fmt.Sprintf("%s (gives you its own %s, %s HP; %s)", ally.Name, ally.Carries.Potion.Name, ally.Carries.Potion.Heals(), where)
			}
		}
		if kit {
			label = ally.Name + " (uses your Healer’s Kit; " + where + ")"
		}
		p.Targets = append(p.Targets, ActionTarget{ID: ally.ID, Label: label, DistanceFeet: ally.Space.DistanceFeet, ReachFeet: 5})
	}
	if kit {
		p.Options = []string{fmt.Sprintf("Authorize the chosen nearby ally to use your Healer’s Kit (one of %d uses) as a Utilize action. You become Stable at 0 HP and remain Unconscious; no Medicine check or Death Saving Throw is rolled. Campaign time advances one 6-second round.", result.HealersKit.Uses)}
		p.Costs = []ActionCost{{ResourceID: "healers-kit-use:" + kitID.String(), Amount: 1}}
		p.SourceIDs = []string{srd521.HealersKitSource, "srd-5.2.1:content/actions/utilize", "srd-5.2.1:content/rules-glossary/stable"}
	} else if own {
		p.Options = []string{"The chosen companion gives you a Potion of Healing that it carries, as a Bonus Action. Unconscious ends, Prone remains and the Death Saving Throw counts reset. " + round}
		p.SourceIDs = []string{"srd-5.2.1:content/items/potion-of-healing", "srd-5.2.1:content/damage/healing", "srd-5.2.1:content/damage/falling-unconscious"}
	} else if potion {
		p.Options = []string{fmt.Sprintf("The chosen ally takes one of your Potions of Healing (quantity %d) and, as a Bonus Action, gives it to you: you regain %s HP, capped at %d. Unconscious ends, Prone remains and the Death Saving Throw counts reset. %s", result.Quantity, result.Potion.Heals(), pc.MaxHP, round)}
		p.Costs = []ActionCost{{ResourceID: "item:" + intent.EntryID, Amount: 1}}
		p.SourceIDs = []string{"srd-5.2.1:content/items/potion-of-healing", "srd-5.2.1:content/damage/healing", "srd-5.2.1:content/damage/falling-unconscious"}
	} else {
		p.Options = []string{"The chosen ally takes the Help action to stabilize you: a Wisdom (Medicine) check against DC 10. On a success you are Stable at 0 HP, still Unconscious. On a failure nothing changes. " + round}
		p.SourceIDs = []string{"srd-5.2.1:content/damage/stabilizing-a-character", "srd-5.2.1:content/actions/help"}
	}
	p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/damage/death-saving-throws")
	p.CostStatus = "fixture-only"
	p.Available = true
	p.Reason = ""
	return result, nil
}
