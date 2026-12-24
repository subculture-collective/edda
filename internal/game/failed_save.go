package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// failedSaveGate holds every other action of a character whose failed saving
// throw waits for its choice: the damage has not applied yet.
func failedSaveGate(stats []byte, kind string) string {
	if kind == srd521.FailedSaveChoice {
		return ""
	}
	if w, err := srd521.DecodeFailedSave(stats); err != nil || w != nil {
		return "Your failed saving throw waits for your choice; its damage has not applied yet."
	}
	return ""
}

// EvasionRing is the worn Ring of Evasion that can answer the character's failed
// save now: on a Dexterity save, with a charge left, for a character who can
// take a Reaction. Otherwise it is nil.
func EvasionRing(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, stats []byte, ability string, now int) (*srd521.EvasionRing, error) {
	if ability != "dexterity" {
		return nil, nil
	}
	id, name := srd521.WornRing(stats, srd521.RingOfEvasionID, now)
	conditions, err := srd521.DecodeConditions(stats)
	if id == "" || err != nil || conditions.IsIncapacitated() {
		return nil, nil
	}
	var properties []byte
	if err := database.QueryRow(ctx, `SELECT properties FROM items WHERE id::text=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=1`, id, campaign, actor).Scan(&properties); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	item, ok := srd521.DecodeItemRecord(id, properties, true, true)
	if !ok || item.Charges == nil || *item.Charges < 1 {
		return nil, nil
	}
	return &srd521.EvasionRing{ItemID: id, Name: name, Charges: *item.Charges}, nil
}

// prepareFailedSave previews one choice on the character's failed declared
// saving throw. It rolls and writes nothing.
func prepareFailedSave(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent) (*StoredAction, error) {
	// A saving throw is not an action, so the base is the save itself.
	p, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if err != nil {
		return nil, err
	}
	result := &StoredAction{Preview: p}
	p.Intent = intent
	p.Available, p.Modifier, p.Targets = false, nil, []ActionTarget{}
	p.Reason = "No failed saving throw waits for your choice."
	if pc.UserID == uuid.Nil || pc.UserID != campaign.CreatedBy || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		return result, nil
	}
	w, err := srd521.DecodeFailedSave(pc.Stats)
	if err != nil || w == nil {
		if err != nil {
			p.Reason = err.Error()
		}
		return result, nil
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		p.Reason = err.Error()
		return result, nil
	}
	held, err := srd521.DecodeHeldInspiration(pc.Stats)
	if err != nil {
		p.Reason = err.Error()
		return result, nil
	}
	if result.Clock, err = ReadSpellClock(ctx, database, campaign.ID); err != nil {
		return nil, err
	}
	ring, err := EvasionRing(ctx, database, campaign.ID, pc.ID, pc.Stats, w.Receipt.Ability, result.Clock)
	if err != nil {
		return nil, err
	}
	// Accepting stays open when the features are gone, such as an expired die.
	if intent.EntryID != srd521.FailedSaveAccept && !slices.Contains(srd521.FailedSaveOptions(sheet, held, result.Clock, ring), intent.EntryID) {
		p.Reason = "That choice is not available for this failed saving throw."
		return result, nil
	}
	encoded, err := json.Marshal([]any{p.ExpectedRevision, w, held, intent, ring})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("failed-save-v1:%x", sha256.Sum256(encoded))
	check := w.Receipt.Check
	failed := fmt.Sprintf("Your %s saving throw failed: total %d against DC %d.", w.Receipt.Ability, check.Total, *w.Receipt.DC)
	p.SourceIDs = []string{"srd-5.2.1:content/d20-tests/saving-throws"}
	p.Costs = []ActionCost{}
	switch intent.EntryID {
	case srd521.FailedSaveIndomitable:
		current, maximum := srd521.IndomitableUsesLeft(sheet)
		p.Costs = []ActionCost{{ResourceID: srd521.FeatureIndomitable, Amount: 1}}
		p.Options = []string{failed + fmt.Sprintf(" Indomitable rerolls it with a bonus equal to your Fighter level, and the new roll stands even if it is worse. It spends 1 of %d uses (%d remain).", maximum, current)}
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/fighter/indomitable")
	case srd521.FailedSaveInspiration:
		p.Costs = []ActionCost{{ResourceID: "bardic-inspiration-die", Amount: 1}}
		p.Options = []string{failed + fmt.Sprintf(" Roll your Bardic Inspiration d%d and add it; the save succeeds if the new total meets the DC. The die is expended when rolled.", held.Die)}
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/bard/bardic-inspiration")
	case srd521.FailedSaveOwnLuck:
		current, maximum := srd521.DarkOnesOwnLuckUses(sheet)
		p.Costs = []ActionCost{{ResourceID: srd521.FeatureDarkOnesOwnLuck, Amount: 1}}
		p.Options = []string{failed + fmt.Sprintf(" Dark One's Own Luck adds 1d10; the save succeeds if the new total meets the DC. It spends 1 of %d uses (%d remain).", maximum, current)}
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/warlock/fiend-patron/dark-ones-own-luck")
	case srd521.FailedSaveFate:
		p.Costs = []ActionCost{{ResourceID: srd521.FateResource, Amount: 1}}
		p.Options = []string{failed + " Improve Fate rolls 2d4 and adds the total; the save succeeds if the new total meets the DC. It spends your one use until you roll Initiative or finish a Short or Long Rest."}
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/feats/boon-of-fate")
	case srd521.FailedSaveRing:
		p.Costs = []ActionCost{{ResourceID: "reaction", Amount: 1}, {ResourceID: "item-charge:" + ring.ItemID, Amount: 1}}
		p.Options = []string{failed + fmt.Sprintf(" Take a Reaction and spend 1 of the %d charges your %s has left: the save succeeds instead.", ring.Charges, ring.Name)}
		p.SourceIDs = append(p.SourceIDs, srd521.EquipmentIdentityForSlug(srd521.RingOfEvasionID), "srd-5.2.1:content/combat/reactions")
	default:
		p.Options = []string{failed + " Accept the failure: the damage applies now. Nothing is rolled or spent."}
	}
	p.CostStatus = "once"
	p.Available, p.Reason = true, ""
	result.FailedSave = w
	return result, nil
}
