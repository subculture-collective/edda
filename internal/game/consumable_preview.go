package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func prepareConsumable(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	preview, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "strength"})
	if err != nil {
		return nil, err
	}
	preview.Intent = intent
	result := &StoredAction{Preview: preview}
	if !preview.Available {
		return result, nil
	}
	preview.Available = false
	preview.Modifier = nil
	preview.Reason = "Choose a Potion of Healing that you carry."
	if intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		return result, nil
	}
	itemID, err := uuid.Parse(intent.EntryID)
	if err != nil {
		return result, nil
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	var properties []byte
	var updated time.Time
	var quantity int
	err = database.QueryRow(ctx, `SELECT properties,updated_at,quantity FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND item_type='consumable' AND quantity>0`+locking, dbutil.ToPgtype(itemID), dbutil.ToPgtype(campaign.ID), dbutil.ToPgtype(pc.ID)).Scan(&properties, &updated, &quantity)
	if err == pgx.ErrNoRows {
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	potion, ok := srd521.ReadHealingPotion(properties)
	if !ok {
		return result, nil
	}
	result.Potion = potion
	gear, err := readGear(ctx, database, campaign.ID, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	transports, err := ReadTransports(ctx, database, campaign.ID, lock)
	if err != nil {
		return nil, err
	}
	switch packed, err := BackpackItemReason(gear, itemID); {
	case err != nil:
		return nil, err
	case packed != "":
		preview.Reason = packed
		return result, nil
	case carrierOf(transports, itemID) != nil:
		preview.Reason = "Take the potion off the mount or vehicle that carries it first."
		return result, nil
	}
	encoded, err := json.Marshal([]any{preview.ExpectedRevision, itemID, properties, updated, quantity})
	if err != nil {
		return nil, err
	}
	preview.ExpectedRevision = fmt.Sprintf("consumable-v1:%x", sha256.Sum256(encoded))
	result.Quantity = quantity
	preview.Available = true
	preview.Reason = ""
	preview.Targets = []ActionTarget{{ID: pc.ID, Label: pc.Name + " (self)"}}
	whose := "willing or not and awake or not"
	if potion.Known() {
		whose = "which must be unable to act, because nobody drinks a poison they are shown"
	}
	preview.Options = []string{fmt.Sprintf("With a Bonus Action, drink a %s or give it to a creature within %d feet, %s. %s (you have %d of %d).", potion.Name, srd521.PotionReachFeet, whose, potion.Effect(), pc.HP, pc.MaxHP),
		fmt.Sprintf("You have %d; the potion is used up.", quantity)}
	preview.Costs = []ActionCost{{ResourceID: "item:" + itemID.String(), Amount: 1}, {ResourceID: "bonus-action", Amount: 1}}
	preview.CostStatus = "fixture-only"
	preview.SourceIDs = []string{"srd-5.2.1:content/items/potion-of-healing", "srd-5.2.1:content/damage/healing"}
	if potion.Known() {
		preview.SourceIDs = []string{"srd-5.2.1:content/items/" + srd521.PotionOfPoisonID}
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil || encounter != nil && encounter.Status == "active" {
		// The fight itself says who is near (potionReaches).
		return result, err
	}
	if potion.Known() {
		preview.Options[0] = fmt.Sprintf("With a Bonus Action, drink a %s. %s (you have %d of %d Hit Points). What it does to somebody else outside a fight is for the story.", potion.Name, potion.Effect(), pc.HP, pc.MaxHP)
		return result, nil
	}
	if err := appendHealingTargets(ctx, database, campaign, pc, result, "potion-healing-ally-v1", lock); err != nil {
		return nil, err
	}
	if err := gather(ctx, database, campaign, pc, srd521.PotionReachFeet, false, result, lock); err != nil {
		return nil, err
	}
	for _, t := range result.Company {
		if result.HealingTarget(t.ID) == nil {
			preview.Targets = append(preview.Targets, ActionTarget{ID: t.ID, Label: t.Name, DistanceFeet: &t.Distance, ReachFeet: srd521.PotionReachFeet})
		}
	}
	if len(preview.Targets) > 0 {
		preview.Available, preview.Reason = true, ""
	}
	encoded, err = json.Marshal([]any{preview.ExpectedRevision, result.HealingTargets})
	if err != nil {
		return nil, err
	}
	preview.ExpectedRevision = fmt.Sprintf("potion-ally-v1:%x", sha256.Sum256(encoded))
	return result, nil
}

// potionReaches offers a Potion of Healing in a fight to the character and to every living
// creature within reach.
func potionReaches(pc domain.PlayerCharacter, potion srd521.HealingPotion, encounter *combat.Encounter, p *ActionPreview) {
	if !p.Available {
		return
	}
	p.Targets = []ActionTarget{{ID: pc.ID, Label: pc.Name + " (self)", UnavailableReason: srd521.NoHealing(pc.Stats)}}
	if potion.Known() {
		p.Targets[0].UnavailableReason = ""
	}
	for _, a := range encounter.Actors {
		target := ActionTarget{ID: a.ID, Label: a.Name, ReachFeet: srd521.PotionReachFeet}
		if !a.Player {
			space := encounter.SpaceOf(a.ID)
			if a.HP <= 0 || space == nil || space.DistanceFeet == nil || *space.DistanceFeet > srd521.PotionReachFeet || potion.Known() && !a.IsIncapacitated() {
				continue
			}
			target.DistanceFeet = space.DistanceFeet
			if encounter.IsFoe(a.ID) {
				target.Label += " (enemy)"
			}
			p.Targets = append(p.Targets, target)
		}
		if last := &p.Targets[len(p.Targets)-1]; last.ID == a.ID && last.UnavailableReason == "" && !potion.Known() && encounter.HealingBlocked(a.ID) {
			last.UnavailableReason = a.Name + " can't regain Hit Points."
		}
	}
}
