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
	return FailedSaveWaits(stats)
}

// FailedSaveWaits says why nothing else happens while a failed saving throw
// waits for its choice, or "".
func FailedSaveWaits(stats []byte) string {
	if w, err := srd521.DecodeFailedSave(stats); err != nil || w != nil {
		return "Your failed saving throw waits for your choice; its damage has not applied yet."
	}
	if h, err := srd521.DecodeHeldSave(stats); err != nil || h != nil {
		return HeldSaveReason
	}
	return ""
}

// HeldSaveReason refuses everything else while a failed save, or another roll the
// character can answer, holds an action.
const HeldSaveReason = "A roll waits for your choice; nothing it belongs to has applied yet."

// SaveFacts reads what the character has for a failed save of one ability at
// campaign second now.
func SaveFacts(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, stats []byte, ability string, now int) (srd521.SaveFacts, error) {
	roll, err := RollFacts(stats, now, nil)
	if err != nil {
		return srd521.SaveFacts{}, err
	}
	facts := srd521.SaveFacts{RollFacts: roll}
	if ability == "dexterity" {
		if facts.Ring, err = saveItem(ctx, database, campaign, actor, stats, srd521.RingOfEvasionID, now); err != nil {
			return srd521.SaveFacts{}, err
		}
	}
	facts.Scarab, err = saveItem(ctx, database, campaign, actor, stats, srd521.ScarabOfProtectionID, now)
	return facts, err
}

// failedSaveAnswers lists what the character can do now about its declared save
// that failed, or nil without one.
func failedSaveAnswers(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, stats []byte, sheet *srd521.CharacterSheet, now int) (*srd521.FailedSave, []srd521.ClassAction, error) {
	w, err := srd521.DecodeFailedSave(stats)
	if err != nil || w == nil {
		return nil, nil, nil
	}
	facts, err := SaveFacts(ctx, database, campaign, actor, stats, w.Receipt.Ability, now)
	if err != nil {
		return nil, nil, err
	}
	facts.Single = w.Single()
	// Nobody says what the declared damage comes from.
	facts.Scarab = nil
	ring := ""
	if facts.Ring != nil {
		ring = facts.Ring.Name
	}
	options := srd521.FailedSaveOptions(sheet, facts)
	if options == nil {
		options = []string{srd521.FailedSaveAccept}
	}
	return w, srd521.FailedSaveAnswers(options, ring), nil
}

// projectFailedSave puts those answers on the sheet. A save that holds a whole
// action has its own there already.
func projectFailedSave(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, stats []byte, sheet *srd521.CharacterSheet, now int) error {
	if h, err := srd521.DecodeHeldSave(stats); err != nil || h != nil || sheet.FailedSave == nil {
		return nil
	}
	_, answers, err := failedSaveAnswers(ctx, database, campaign, actor, stats, sheet, now)
	if err != nil || answers == nil {
		return err
	}
	sheet.FailedSave.Choices = answers
	return nil
}

// saveItem is the worn item of a family, a Ring of Evasion or a Scarab of Protection,
// that can answer the character's failed save now: with a charge left, for a character
// who can take a Reaction. Otherwise it is nil.
func saveItem(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, stats []byte, family string, now int) (*srd521.EvasionRing, error) {
	id, name := srd521.WornRing(stats, family, now)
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
	if h, err := srd521.DecodeHeldSave(pc.Stats); err != nil || h != nil {
		if err != nil {
			p.Reason = err.Error()
			return result, nil
		}
		return result, prepareHeldSave(h, intent, p)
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
	if result.Clock, err = ReadSpellClock(ctx, database, campaign.ID); err != nil {
		return nil, err
	}
	facts, err := SaveFacts(ctx, database, campaign.ID, pc.ID, pc.Stats, w.Receipt.Ability, result.Clock)
	if err != nil {
		return nil, err
	}
	facts.Single = w.Single()
	facts.Scarab = nil
	held, ring := facts.Held, facts.Ring
	// Accepting stays open when the features are gone, such as an expired die.
	if intent.EntryID != srd521.FailedSaveAccept && !slices.Contains(srd521.FailedSaveOptions(sheet, facts), intent.EntryID) {
		p.Reason = "That choice is not available for this failed saving throw."
		return result, nil
	}
	encoded, err := json.Marshal([]any{p.ExpectedRevision, w, held, intent, ring, facts.Heroic})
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
	case srd521.FailedSaveSurvivor:
		p.Costs = []ActionCost{{ResourceID: srd521.FeatureMonksFocus, Amount: srd521.SurvivorFocus}}
		p.Options = []string{failed + fmt.Sprintf(" Disciplined Survivor rerolls it, and the new roll stands even if it is worse. It spends 1 Focus Point (you have %d).", srd521.FocusLeft(sheet))}
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/monk/disciplined-survivor")
	case srd521.FailedSaveLuck:
		p.Costs = []ActionCost{{ResourceID: srd521.FeatureStrokeOfLuck, Amount: 1}}
		p.Options = []string{failed + " Stroke of Luck turns its d20 into a 20 and your modifiers are added again; the save succeeds if that total meets the DC. It is spent until you finish a Short or Long Rest."}
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/rogue/stroke-of-luck")
	case srd521.FailedSaveHeroic:
		p.Costs = []ActionCost{{ResourceID: srd521.HeroicInspiration, Amount: 1}}
		p.Options = []string{failed + " Heroic Inspiration rerolls its d20, and the new number counts even if it is lower."}
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/rules-glossary/heroic-inspiration")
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

// prepareHeldSave previews one choice on a failed save, a missed attack or
// another creature's roll that holds an action. The action goes on when it is
// confirmed.
func prepareHeldSave(h *srd521.HeldSave, intent ActionIntent, p *ActionPreview) error {
	if !slices.Contains(h.Options, intent.EntryID) {
		p.Reason = "That choice is not available for this roll."
		return nil
	}
	encoded, err := json.Marshal([]any{p.ExpectedRevision, h, intent})
	if err != nil {
		return err
	}
	p.ExpectedRevision = fmt.Sprintf("held-save-v1:%x", sha256.Sum256(encoded))
	p.SourceIDs = []string{"srd-5.2.1:content/d20-tests/saving-throws"}
	if h.Roll != "" {
		p.SourceIDs = []string{"srd-5.2.1:content/d20-tests"}
	}
	p.Costs, p.CostStatus = []ActionCost{}, "once"
	if intent.EntryID == srd521.RollPeerless || intent.EntryID == srd521.RollTactical {
		p.CostStatus = "conditional-on-success"
	}
	cuts := intent.EntryID == srd521.NearbyCut || intent.EntryID == srd521.NearbyCutDamage
	if cuts {
		p.Costs = append(p.Costs, ActionCost{ResourceID: "reaction", Amount: 1})
	}
	if intent.EntryID == srd521.FailedSaveRing || intent.EntryID == srd521.FailedSaveScarab {
		p.Costs = append(p.Costs, ActionCost{ResourceID: "reaction", Amount: 1})
	}
	if cost := srd521.FailedSaveCost(intent.EntryID); cost != "" {
		p.Costs = append(p.Costs, ActionCost{ResourceID: cost, Amount: 1})
	}
	does := map[string]string{
		srd521.FailedSaveIndomitable: "Indomitable rerolls it with a bonus equal to your Fighter level, and the new roll stands even if it is worse.",
		srd521.FailedSaveSurvivor:    "Disciplined Survivor rerolls it for 1 Focus Point, and the new roll stands even if it is worse.",
		srd521.FailedSaveLuck:        "Stroke of Luck turns its d20 into a 20 and your modifiers are added again.",
		srd521.FailedSaveInspiration: "You roll your Bardic Inspiration die and add it. The die is expended when rolled.",
		srd521.FailedSaveOwnLuck:     "Dark One's Own Luck adds 1d10 and spends one use.",
		srd521.FailedSaveFate:        "Improve Fate adds 2d4. It is spent until you roll Initiative or finish a Short or Long Rest.",
		srd521.FailedSaveHeroic:      "Heroic Inspiration rerolls its d20, and the new number counts even if it is lower.",
		srd521.FailedSaveRing:        "You take a Reaction and spend 1 charge of your " + h.Ring + ": the save succeeds instead.",
		srd521.FailedSaveScarab:      "You take a Reaction and spend 1 charge of your Scarab of Protection: the save succeeds instead. With its last charge the scarab crumbles into powder.",
		srd521.FailedSaveAccept:      "You accept the failure. Nothing is spent.",
		srd521.RollPeerless:          "Peerless Skill rolls your Bardic Inspiration die and adds it. A use is spent only if the attack then hits.",
		srd521.RollTactical:          "Tactical Mind adds 1d10. Second Wind is spent only if the check then succeeds.",
		srd521.RollProwess:           "Peerless Aim: the attack hits instead. You can't use it again until the start of your next turn.",
		srd521.NearbyCut:             "You take a Reaction: Cutting Words rolls your Bardic Inspiration die and subtracts it from the roll. One use is spent.",
		srd521.NearbyCutDamage:       "You take a Reaction: Cutting Words rolls your Bardic Inspiration die and subtracts it from the damage roll. One use is spent.",
		srd521.FateIgnore:            "You leave it as it is, and every later roll of other creatures that belongs to the same action. Nothing is spent.",
	}[intent.EntryID]
	switch {
	case h.Roll == srd521.RollCheck && intent.EntryID == srd521.RollPeerless:
		does = "Peerless Skill rolls your Bardic Inspiration die and adds it. A use is spent only if the check then succeeds."
	case h.Roll == srd521.RollAttack && intent.EntryID == srd521.RollLuck:
		does = "Stroke of Luck turns its d20 into a 20: the attack is a Critical Hit."
	case h.Roll == srd521.HeldNearby && intent.EntryID == srd521.RollAccept:
		does = "You leave it as it is. Nothing is spent."
	case h.Lowers && intent.EntryID == srd521.RollFate:
		does = "Improve Fate subtracts 2d4 from it. It is spent until you roll Initiative or finish a Short or Long Rest."
	}
	p.Options = []string{h.Failed() + " " + does, "Then everything else that was happening goes on."}
	p.Available, p.Reason = true, ""
	return nil
}
