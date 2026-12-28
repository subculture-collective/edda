package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// ActionIntent identifies a sheet selection, never client-supplied modifiers,
// disclosure flags, dice, or model instructions.
type ActionIntent struct {
	ActorID   uuid.UUID `json:"actor_id"`
	Kind      string    `json:"kind"`
	Ability   string    `json:"ability,omitempty"`
	Skill     string    `json:"skill,omitempty"`
	EntryID   string    `json:"entry_id,omitempty"`
	SlotLevel int       `json:"slot_level,omitempty"`
	// ItemID is the owned item a spell is cast from, such as a Spell Scroll.
	ItemID uuid.UUID `json:"item_id,omitzero"`
	// Into is the owned item that stores spells and takes this one instead of its effect.
	Into uuid.UUID `json:"into_item,omitzero"`
	// FastHands uses the item with the Bonus Action of a Thief's Fast Hands.
	FastHands bool `json:"fast_hands,omitempty"`
	// CastFrom is the linked companion whose space a spell is cast from (Gaze of Two
	// Minds). uuid.Nil is the caster's own space.
	CastFrom uuid.UUID `json:"cast_from,omitzero"`
	// Quantity counts a food, drink or lodging purchase.
	Quantity int `json:"quantity,omitempty"`
	// Coins names the exact coins of a coin action. It states no price: the
	// server takes every price from its own record or table.
	Coins *srd521.CoinTender `json:"coins,omitempty"`
	// Load names the records an animal carries, or the team and cargo of a drawn
	// vehicle. It states no weight: the server takes each from its catalogue.
	Load *LoadSelection `json:"load,omitempty"`
	// Craft names a new project's assistants, or the campaign day and hours of
	// one workday. It states no day count or cost: the procedure sets both.
	Craft *CraftSelection `json:"craft,omitempty"`
}

// CraftSelection is what the player chooses about a crafting action.
type CraftSelection struct {
	Assistants []uuid.UUID `json:"assistants,omitempty"`
	Day        int         `json:"day,omitempty"`
	Hours      int         `json:"hours,omitempty"`
}

// LoadSelection is one whole arrangement. Naming nothing unloads or unhitches.
type LoadSelection struct {
	Items   []uuid.UUID `json:"items"`
	Animals []uuid.UUID `json:"animals"`
}

// ActionTarget is an explicitly player-known target option.
type ActionTarget struct {
	ID                uuid.UUID `json:"id"`
	Label             string    `json:"label"`
	DistanceFeet      *int      `json:"distance_feet,omitempty"`
	ReachFeet         int       `json:"reach_feet,omitempty"`
	UnavailableReason string    `json:"unavailable_reason,omitempty"`
	PrayerHitDice     int       `json:"prayer_hit_dice,omitempty"`
}

// ActionCost describes a known resource cost. Contextual action/time costs need
// adjudication; an empty list is not a promise of a free in-world action.
type ActionCost struct {
	ResourceID string `json:"resource_id"`
	Amount     int    `json:"amount"`
}

// ActionPreview is read-only preparation, not a reservation or confirmation token.
type ActionPreview struct {
	Encounter        *combat.Encounter   `json:"encounter,omitempty"`
	Intent           ActionIntent        `json:"intent"`
	RulesVersion     domain.RulesVersion `json:"rules_version"`
	ExpectedRevision string              `json:"expected_revision"`
	Available        bool                `json:"available"`
	Reason           string              `json:"reason,omitempty"`
	Modifier         *srd521.Value       `json:"modifier,omitempty"`
	Targets          []ActionTarget      `json:"targets"`
	// TargetChoice says whether the confirmation names one of Targets: it must
	// (TargetRequired) or may (TargetOptional). PreviewStoredAction sets it on an
	// available preview.
	TargetChoice string `json:"target_choice,omitempty"`
	// MaxTargets is set when an action takes several of the offered targets.
	MaxTargets int `json:"max_targets,omitempty"`
	// SharePool is the Hit Points Preserve Life divides among Targets.
	SharePool int `json:"share_pool,omitempty"`
	// Origins are the spaces this spell can be cast from, when there is more than the
	// caster's own. Naming one is Intent.CastFrom.
	Origins []CastOrigin `json:"origins,omitempty"`
	// Choices are the other forms of this action, each an entry to preview.
	Choices []srd521.CreationChoice `json:"choices,omitempty"`
	// PreyTargets are the creatures the Hunter can see, offered to Superior
	// Hunter's Prey beside the attack's own targets.
	PreyTargets          []ActionTarget     `json:"prey_targets,omitempty"`
	CarefulRecipients    *CarefulRecipients `json:"careful_recipients,omitempty"`
	HeightenedRecipients *CarefulRecipients `json:"heightened_recipients,omitempty"`
	Evoker               *EvokerChoices     `json:"evoker,omitempty"`
	Options              []string           `json:"options"`
	Costs                []ActionCost       `json:"costs"`
	CostStatus           string             `json:"cost_status"`
	SourceIDs            []string           `json:"source_ids"`
	// SceneForm is what the campaign owner can answer about the scene for this
	// action. PreviewStoredAction sets it.
	SceneForm *SceneForm `json:"scene_form,omitempty"`
}

// PrepareCharacterAction describes the supported sheet checks from one trusted
// actor/campaign snapshot. It cannot roll, persist, call a model or advance time.
// ExpectedRevision fingerprints only these inputs; confirmation must reload them
// and additionally adjudicate scene, costs and targets before committing (#64).
func PrepareCharacterAction(ctx context.Context, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent) (*ActionPreview, error) {
	return prepareCharacterAction(ctx, campaign, pc, intent, false)
}

// prepareCharacterAction is PrepareCharacterAction; zeroHP admits a character
// at 0 HP, for the few choices it still has (ending its turn, declining a
// Reaction, a Death Saving Throw). The caller's condition gate decides those
// choices.
func prepareCharacterAction(ctx context.Context, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, zeroHP bool) (*ActionPreview, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// The hash is opaque: raw stored stats and timestamps never cross this boundary.
	encoded, err := json.Marshal(struct {
		Campaign  domain.Campaign
		Character domain.PlayerCharacter
	}{campaign, pc})
	if err != nil {
		return nil, fmt.Errorf("encode action snapshot: %w", err)
	}
	revision := fmt.Sprintf("actor-v1:%x", sha256.Sum256(encoded))
	preview := &ActionPreview{Intent: intent, RulesVersion: campaign.RulesVersion, ExpectedRevision: revision, Targets: []ActionTarget{}, Options: []string{}, Costs: []ActionCost{}, SourceIDs: []string{}, CostStatus: "requires-adjudication"}
	unavailable := func(reason string) (*ActionPreview, error) { preview.Reason = reason; return preview, nil }
	if pc.ID == uuid.Nil || intent.ActorID != pc.ID || pc.CampaignID != campaign.ID {
		return unavailable("This character action is unavailable.")
	}
	if campaign.RulesVersion != domain.RulesVersionSRD521 {
		return unavailable("Action previews require an SRD 5.2.1 character.")
	}
	if campaign.Status != domain.CampaignStatusActive || pc.Status != "active" || pc.HP < 0 || (pc.HP == 0 && !zeroHP) {
		return unavailable("This character cannot prepare actions in its current state.")
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return unavailable("Action previews are unavailable for this character build.")
	}
	if intent.EntryID != "" || intent.SlotLevel != 0 {
		return unavailable("This sheet entry does not support action previews yet.")
	}
	if intent.Kind == srd521.AbilityCheck && intent.Skill != "" && intent.Ability == "" {
		intent.Ability, _ = srd521.AbilityForSkill(intent.Skill)
		preview.Intent = intent
	}
	modifier, sources, err := srd521.CheckModifier(sheet, srd521.Check{Kind: intent.Kind, Ability: intent.Ability, Skill: intent.Skill})
	if err != nil {
		return unavailable("Choose a supported ability check, skill check or saving throw.")
	}
	preview.Available = true
	preview.Modifier = &modifier
	preview.SourceIDs = sources
	preview.Options = []string{"ordinary"}
	if intent.Kind == srd521.SavingThrow {
		preview.Targets = []ActionTarget{{ID: pc.ID, Label: pc.Name}}
	}
	if srd521.RemarkableAthletics(sheet, srd521.Check{Kind: intent.Kind, Ability: intent.Ability, Skill: intent.Skill}) {
		preview.Options = []string{"Remarkable Athlete grants Advantage on this Strength (Athletics) check. Disadvantage cancels it."}
		preview.SourceIDs = append(preview.SourceIDs, srd521.RemarkableAthleteSource)
	}
	// Unreadable conditions are unknown, so Danger Sense gives nothing.
	if conditions, err := srd521.DecodeConditions(pc.Stats); err == nil && srd521.DangerSenseApplies(sheet, srd521.Check{Kind: intent.Kind, Ability: intent.Ability, Conditions: &conditions}) {
		preview.Options = []string{"Advantage from Danger Sense (two d20s, keep the higher)"}
		preview.SourceIDs = append(preview.SourceIDs, "srd-5.2.1:content/barbarian/danger-sense")
	}
	auraNote := ""
	if intent.Kind == srd521.SavingThrow {
		if name, source := srd521.SpeciesSaveAdvantage(sheet, intent.Ability, ""); name != "" {
			preview.Options = []string{"Advantage from " + name + " (two d20s, keep the higher)"}
			preview.SourceIDs = append(preview.SourceIDs, source)
		}
		if conditions, err := srd521.DecodeConditions(pc.Stats); err == nil {
			// An active Aura of Protection adds to a Paladin's own saving throw.
			withAura := *sheet
			if srd521.ApplyAuraOfProtection(&withAura, &conditions) {
				boosted, boostedSources, err := srd521.CheckModifier(&withAura, srd521.Check{Kind: intent.Kind, Ability: intent.Ability})
				if err == nil {
					preview.Modifier, preview.SourceIDs = &boosted, append(boostedSources, "srd-5.2.1:character/feature/paladin/aura-of-protection")
					auraNote = "Aura of Protection: your Charisma modifier (at least +1) is added while you are not Incapacitated."
				}
			}
			if notes, noteSources := saveConditionNotes(intent.Ability, conditions); len(notes) > 0 {
				if preview.Options[0] == "ordinary" {
					preview.Options = []string{}
				}
				preview.Options = append(preview.Options, notes...)
				preview.SourceIDs = append(preview.SourceIDs, noteSources...)
			}
			if auraNote != "" {
				if preview.Options[0] == "ordinary" {
					preview.Options = []string{}
				}
				preview.Options = append(preview.Options, auraNote)
			}
		}
	}
	return preview, nil
}
