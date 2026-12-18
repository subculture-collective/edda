package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// wizardOnlyReason refuses Cleric-only previews for the isolated Wizard.
const wizardOnlyReason = "This is not supported for the isolated Wizard fixture."

// acidArrowEncounterReason explains the only supported turn ownership.
const acidArrowEncounterReason = "Acid Arrow needs your turn in an active encounter: its delayed damage happens at the end of the target's next turn, and no other timing is supported."

// isWizardBuild reports the stored class without validating the build.
func isWizardBuild(stats []byte) bool {
	var envelope struct {
		Build struct {
			Class string `json:"class"`
		} `json:"srd521"`
	}
	return json.Unmarshal(stats, &envelope) == nil && envelope.Build.Class == "wizard"
}

// prepareAcidArrow checks the fixture caster and its slot. The encounter, turn
// and target path are judged afterwards by applyAcidArrowTarget.
func prepareAcidArrow(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	preview, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "intelligence"})
	if err != nil {
		return nil, err
	}
	preview.Intent = intent
	result := &StoredAction{Preview: preview}
	if !preview.Available {
		return result, nil
	}
	preview.Available, preview.Modifier = false, nil
	preview.Reason = wizardOnlyReason
	if intent.Ability != "" || intent.Skill != "" || intent.EntryID != srd521.AcidArrowSpell {
		return result, nil
	}
	if intent.SlotLevel != srd521.AcidArrowSlotLevel {
		preview.Reason = "Acid Arrow is supported with a level 2 slot only; other slot levels are unavailable."
		return result, nil
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || !srd521.IsWizardFixture(sheet) || pc.UserID != campaign.CreatedBy {
		return result, nil
	}
	if result.Targets, err = readMartialTargets(ctx, database, campaign, pc, lock); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal([]any{preview.ExpectedRevision, result.Targets})
	if err != nil {
		return nil, err
	}
	preview.ExpectedRevision = fmt.Sprintf("acid-arrow-v1:%x", sha256.Sum256(encoded))
	modifier := srd521.AcidArrowModifier(sheet)
	preview.Modifier = &modifier
	preview.CostStatus = "fixture-only"
	preview.Options = []string{"Acid Arrow; Magic action; one level 2 slot; verbal, somatic and material components. Ranged spell attack within 90 feet. Hit: 4d4 Acid now (a Critical Hit rolls 8d4) and 2d4 at the end of the target's next turn. Miss: half of 4d4 now and nothing later."}
	preview.Costs = []ActionCost{{ResourceID: "spell-slot-2", Amount: 1}, {ResourceID: "magic-action", Amount: 1}}
	preview.SourceIDs = []string{"srd-5.2.1:content/spells/acid-arrow", "srd-5.2.1:content/wizard/spellcasting", "srd-5.2.1:content/d20-tests/attack-rolls"}
	switch spell := sheet.Spellcasting.Spells[0]; {
	case !spell.Prepared:
		preview.Reason = "This spell is not prepared."
	case !spell.ComponentsAvailable:
		preview.Reason = "This spell requires its listed available components."
	case sheet.Resources[0].Current <= 0:
		preview.Reason = "No level 2 spell slot remains."
	default:
		preview.Available, preview.Reason = true, ""
	}
	return result, nil
}

// AcidArrowDisadvantage names the durable facts that give the ranged attack
// Disadvantage: a Prone caster, or a foe within 5 feet that can see the caster
// and is not Incapacitated.
func AcidArrowDisadvantage(encounter *combat.Encounter) []string {
	reasons := encounter.PlayerAttackDisadvantage()
	space := encounter.Space
	for _, actor := range encounter.Actors {
		if !actor.Player && !actor.Ally && !actor.IsIncapacitated() && space != nil && space.DistanceFeet != nil && *space.DistanceFeet <= 5 && space.LineOfSight != nil && *space.LineOfSight {
			reasons = append(reasons, "ranged attack within 5 feet of a foe")
		}
	}
	return reasons
}

// applyAcidArrowTarget offers only the encounter's foe, with the encounter's
// authoritative distance, sight and cover. Unknown facts fail closed.
func applyAcidArrowTarget(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, result *StoredAction, encounter *combat.Encounter, lock bool) error {
	p := result.Preview
	candidates := result.Targets
	result.Targets, p.Targets = nil, []ActionTarget{}
	unavailable := func(reason string) error { p.Available, p.Reason = false, reason; return nil }
	if encounter == nil || encounter.Status != "active" {
		return unavailable(acidArrowEncounterReason)
	}
	index := slices.IndexFunc(candidates, func(t MartialTarget) bool {
		return slices.ContainsFunc(encounter.Actors, func(a combat.EncounterActor) bool { return !a.Player && !a.Ally && a.ID == t.ID })
	})
	if index < 0 || encounter.Space == nil {
		return unavailable("The encounter target is unavailable; clarify scene membership.")
	}
	target := candidates[index]
	target.Space = *encounter.Space
	option := ActionTarget{ID: target.ID, Label: target.Name, DistanceFeet: target.Space.DistanceFeet, ReachFeet: srd521.AcidArrowRangeFeet}
	spatial := target.Space.Validate()
	if spatial == nil {
		switch {
		case !*target.Space.LineOfSight:
			spatial = fmt.Errorf("No clear line of sight; unseen attacks require adjudication.")
		case target.Space.Cover == "total":
			spatial = fmt.Errorf("Total cover blocks this attack.")
		case *target.Space.DistanceFeet > srd521.AcidArrowRangeFeet:
			spatial = fmt.Errorf("Out of range: Acid Arrow reaches 90 feet.")
		}
	}
	if spatial == nil && encounter.Unseen(target.ID) {
		spatial = fmt.Errorf("You can't see this target; unseen attacks require adjudication.")
	}
	// Declared light must also let the caster see the target.
	if spatial == nil && target.Space.Light != "" {
		emitter, err := ReadCarriedIllumination(ctx, database, campaign.ID, pc, result.Clock, lock)
		if err != nil {
			return err
		}
		lit, _ := illuminate(target.Space, emitter)
		sight, err := lit.Sight(ReadSenses(pc.Stats))
		if err != nil {
			spatial = err
		} else if !sight.Seen {
			spatial = fmt.Errorf("You can't see this target; unseen attacks require adjudication.")
		}
	}
	if spatial != nil {
		option.UnavailableReason = spatial.Error()
		p.Targets = []ActionTarget{option}
		return unavailable(spatial.Error())
	}
	p.Targets, result.Targets = []ActionTarget{option}, []MartialTarget{target}
	if reasons := AcidArrowDisadvantage(encounter); len(reasons) > 0 {
		p.Options, p.SourceIDs = disadvantageNote(reasons, p.Options, p.SourceIDs)
	}
	return nil
}
