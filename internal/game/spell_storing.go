package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// storedCast stands in for the ID of a spell that goes into an item, so that nothing of
// the spell's own effect answers to it.
const storedCast = "stored-spell"

// StoringPlan is a spell that its caster casts into an item, such as a Ring of Spell
// Storing.
type StoringPlan struct {
	Item  *ItemCast
	Spell srd521.CohortSpell
	// Copper is what Gentle Repose uses up of the caster's coins.
	Copper bool
}

// prepareStoring prepares a casting of one of the character's own spells into an item that
// stores spells. It costs what the spell costs and does nothing else.
func prepareStoring(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	preview, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if err != nil {
		return nil, err
	}
	preview.Intent = intent
	result := &StoredAction{Preview: preview, SelfName: pc.Name}
	if !preview.Available {
		return result, nil
	}
	refuse := func(reason string) (*StoredAction, error) {
		preview.Available, preview.Reason = false, reason
		return result, nil
	}
	preview.Modifier = nil
	if intent.Kind != srd521.SpellCast || intent.ItemID != uuid.Nil || intent.CastFrom != uuid.Nil || intent.Ability != "" || intent.Skill != "" {
		return refuse("Choose one of your own spells to cast into the item, from your own space.")
	}
	spell, reason := srd521.StorableSpell(intent.EntryID)
	if reason != "" {
		return refuse(reason)
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || pc.UserID != campaign.CreatedBy {
		return refuse(spell.Label + " is not available to this caster.")
	}
	build := &envelope.Build
	srd521.BindClassCasting(build, sheet, intent.EntryID)
	if reason := srd521.StoreAccess(build, sheet, intent.EntryID, intent.SlotLevel); reason != "" {
		return refuse(reason)
	}
	item, err := readOwnItem(ctx, database, campaign.ID, pc.ID, intent.Into, lock)
	if err != nil {
		return nil, err
	}
	if item == nil || item.Quantity != 1 {
		return refuse("That is not one of your items.")
	}
	facts := item.Record.ItemFacts
	if reason, err = stowedReason(ctx, database, campaign.ID, pc.ID, item.ID, srd521.SpellStoreLabel(facts.ID), lock); err != nil {
		return nil, err
	}
	if reason == "" {
		reason = srd521.StoreReason(facts, spell, intent.SlotLevel)
	}
	if reason != "" {
		return refuse(reason)
	}
	now, err := ReadSpellClock(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	srd521.InitiateCastSheet(sheet, build, intent.EntryID)
	srd521.ApplyInnateSorcery(build, sheet, now)
	plan := &CohortPlan{Spell: spell, MaxTargets: 1, Into: &StoringPlan{Item: item, Spell: spell}, Targets: []CohortTarget{{ID: pc.ID, Kind: "self", Name: pc.Name, HP: pc.HP, MaxHP: pc.MaxHP, Raw: pc.Stats}}}
	costs, reason, err := plan.storedMaterials(ctx, database, campaign.ID, pc, build, lock)
	if err != nil {
		return nil, err
	}
	if reason != "" {
		return refuse(reason)
	}
	preview.Costs = []ActionCost{{ResourceID: "magic-action", Amount: 1}}
	switch spell.Casting {
	case srd521.CastingBonusAction:
		preview.Costs[0].ResourceID = "bonus-action"
	case srd521.CastingReaction:
		preview.Costs[0].ResourceID = "reaction"
	}
	preview.Options = []string{plan.Into.option(sheet, intent.SlotLevel)}
	timing, err := spell.CastTiming("", intent.SlotLevel)
	if err != nil {
		return nil, err
	}
	switch held := build.Casting.Concentration; {
	case timing.MagicActionTurns > 0:
		preview.Costs = []ActionCost{{ResourceID: "campaign-minute", Amount: timing.Seconds / 60}}
		preview.Options = append(preview.Options, "Confirm the whole casting time, uninterrupted; it ends current concentration.")
	case spell.Concentrates(intent.SlotLevel) && held != nil && held.ExpiresAt > now:
		preview.Options = append(preview.Options, "The spell needs Concentration, so casting it ends your current one. Nobody concentrates on it while it is stored.")
	}
	preview.Costs = append(preview.Costs, ActionCost{ResourceID: srd521.SlotResource(sheet, intent.SlotLevel), Amount: 1})
	preview.Costs = append(preview.Costs, costs...)
	if plan.Into.Copper {
		preview.Options = append(preview.Options, fmt.Sprintf("Gentle Repose uses up %d of your Copper Pieces.", srd521.GentleReposeCopper))
	}
	if plan.Focus.ID != uuid.Nil && spell.ID != srd521.BlessSpell {
		preview.Options = append(preview.Options, plan.Focus.option())
	}
	if srd521.SpellRecallApplies(sheet, intent.SlotLevel) {
		preview.Options = append(preview.Options, fmt.Sprintf("Boon of Spell Recall: confirming rolls a d4; if it shows %d, the slot is not expended.", intent.SlotLevel))
	}
	preview.SourceIDs = []string{srd521.SourceID(spell.ID), srd521.SpellStoreSource(facts.ID)}
	preview.CostStatus = "fixture-only"
	preview.Targets = []ActionTarget{{ID: pc.ID, Label: "The " + srd521.SpellStoreLabel(facts.ID)}}
	encoded, err := json.Marshal([]any{preview.ExpectedRevision, intent, item, plan.Material, plan.IvoryStrips, plan.Focus, plan.Holding, srd521.SpellSaveDC(sheet), srd521.SpellAttackModifier(sheet).Value})
	if err != nil {
		return nil, err
	}
	preview.ExpectedRevision = fmt.Sprintf("spell-storing-v1:%x", sha256.Sum256(encoded))
	plan.Spell.ID, plan.Spell.Concentration = storedCast, 0
	result.Cohort = plan
	if note := strainNote(pc.Stats, result.CastLevels(intent)); note != "" {
		preview.Options = append(preview.Options, note)
	}
	return result, nil
}

// storedMaterials finds the Material component of a spell that goes into an item. It
// returns what the casting uses up and what is missing, or "".
func (p *CohortPlan) storedMaterials(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, build *srd521.Build, lock bool) ([]ActionCost, string, error) {
	spell := p.Into.Spell
	need := spell.ComponentNeed()
	switch spell.ID {
	case srd521.BlessSpell:
		symbol, err := readHolySymbol(ctx, database, campaign, pc.ID, lock)
		if err != nil || symbol == nil {
			return nil, fmt.Sprintf("Bless needs a Holy Symbol worth %d GP or more that you carry; the cast doesn't use it up.", srd521.HolySymbolMinGP), err
		}
		p.Focus = HeldFocus{ID: symbol.ID, Name: "Holy Symbol", Source: srd521.SourceID(spell.ID), Carried: true}
	case srd521.DetectThoughtsSpell:
		reason, err := p.readCopper(ctx, database, campaign, pc.ID, lock)
		return nil, reason, err
	case srd521.GentleReposeSpell:
		holding, reason, err := ReadCoinHolding(ctx, database, campaign, pc.ID, lock)
		if err != nil {
			return nil, "", err
		}
		if reason != "" || holding == nil || holding.Coins.CP < srd521.GentleReposeCopper {
			return nil, "Gentle Repose consumes 2 Copper Pieces from your recorded coins; they are not there.", nil
		}
		p.Holding, p.Into.Copper = holding, true
		return nil, "", nil
	case srd521.IllusoryScriptSpell:
		reason, err := p.readInk(ctx, database, campaign, pc.ID, lock)
		return []ActionCost{{ResourceID: "ink", Amount: 1}}, reason, err
	}
	pieces, either := srd521.SpellPieces(spell.ID)
	missing := make([]string, 0, len(pieces))
	for i, piece := range pieces {
		owned, err := readCostlyItems(ctx, database, campaign, pc.ID, piece.ID, piece.GP, lock)
		if err != nil {
			return nil, "", err
		}
		total := 0
		for _, m := range owned {
			total += m.Quantity
		}
		switch {
		case total < piece.Count:
			missing = append(missing, fmt.Sprintf("%d × %s worth %d GP or more", piece.Count, piece.Name, piece.GP))
		case i == 0 || either:
			p.Material = &owned[0]
		default:
			p.IvoryStrips = append(p.IvoryStrips, owned...)
		}
	}
	if len(missing) > 0 && (!either || p.Material == nil) {
		how := " and "
		if either {
			how = " or "
		}
		return nil, spell.Label + " needs this from your recorded items: " + strings.Join(missing, how) + ".", nil
	}
	if len(pieces) > 0 {
		if need.Consumed {
			return []ActionCost{{ResourceID: pieces[0].ID, Amount: 1}}, "", nil
		}
		return nil, "", nil
	}
	missingPart := srd521.CohortBuildComponentsFor(build, spell, "")
	if missingPart == "" || !materialReplaced(build, spell, "") {
		return nil, missingPart, nil
	}
	if srd521.SpeciesMaterial(build, pc.Level, spell.ID) {
		p.SpeciesMaterial = true
	} else {
		var err error
		if p.Focus, err = materialOnHand(ctx, database, campaign, pc, build, spell, "", lock); err != nil {
			return nil, "", err
		}
		if p.Focus.ID == uuid.Nil {
			return nil, materialReason(build, spell, ""), nil
		}
	}
	had := build.Casting.Focus
	build.Casting.Focus = true
	missingPart = srd521.CohortBuildComponentsFor(build, spell, "")
	build.Casting.Focus = had
	return nil, missingPart, nil
}

// option tells the caster what the item will hold.
func (p *StoringPlan) option(sheet *srd521.CharacterSheet, slot int) string {
	stored, err := srd521.Store(p.Item.Record.ItemFacts, p.Spell, slot, sheet)
	if err != nil {
		return ""
	}
	name := srd521.SpellStoreLabel(p.Item.Record.ID)
	return fmt.Sprintf("You cast %s into the %s. It has no other effect now. Afterwards %s. Whoever is attuned to the %s can cast the spell from it, with your spell save DC %d and spell attack bonus %+d.",
		p.Spell.Label, name, srd521.StoredText(p.Item.Record.ID, stored), name, srd521.SpellSaveDC(sheet), srd521.SpellAttackModifier(sheet).Value)
}
