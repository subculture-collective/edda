package game

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// DeclaredSaveDamage is one server-owned effect in stats.srd521_save_damage:
// a saving throw for half damage of one type. Every field is required. No API
// writes it, and the model cannot: the player-stat tool edits only existing
// integer stats.
type DeclaredSaveDamage struct {
	ID      string `json:"id"`
	Ability string `json:"ability"`
	DC      *int   `json:"dc"`
	// DCKnown reports whether the player knows the DC. An unknown DC stays out
	// of the sheet, the preview and the receipt.
	DCKnown *bool `json:"dc_known"`
	// OnSuccess is "half": the only supported result of a success.
	OnSuccess  string `json:"on_success"`
	DamageType string `json:"damage_type"`
	DiceCount  int    `json:"dice_count"`
	DieSides   int    `json:"die_sides"`
}

// readDeclaredSaveDamage decodes stats.srd521_save_damage strictly: a
// declaration with any fact this slice does not know is unsupported rather
// than ignored.
func readDeclaredSaveDamage(stats []byte) (*DeclaredSaveDamage, bool, error) {
	var envelope struct {
		Effect json.RawMessage `json:"srd521_save_damage"`
	}
	if err := json.Unmarshal(stats, &envelope); err != nil || len(envelope.Effect) == 0 || string(envelope.Effect) == "null" {
		return nil, false, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(envelope.Effect))
	decoder.DisallowUnknownFields()
	var effect DeclaredSaveDamage
	if err := decoder.Decode(&effect); err != nil {
		return nil, true, fmt.Errorf("This effect declares facts the supported rules do not cover; it needs a GM ruling.")
	}
	return &effect, true, nil
}

// Effect returns the rules input of a declaration without the saver's facts.
func (d *DeclaredSaveDamage) Effect() (srd521.SaveDamage, error) {
	if d.ID == "" || d.DC == nil || d.DCKnown == nil || d.OnSuccess != "half" {
		return srd521.SaveDamage{}, fmt.Errorf("Clarify the saving throw's DC, whether you know it, and that a success halves the damage.")
	}
	effect := srd521.SaveDamage{Ability: d.Ability, DC: *d.DC, DCKnown: *d.DCKnown, DamageType: d.DamageType, DiceCount: d.DiceCount, DieSides: d.DieSides}
	if err := effect.Validate(); err != nil {
		return srd521.SaveDamage{}, fmt.Errorf("This effect needs a supported ability, a DC from 1 to 30 and 1 to %d damage dice of one type; it needs a GM ruling.", srd521.SaveDamageMaxDice)
	}
	return effect, nil
}

// PendingSaveDamage names the actor's declared effect for a client, or returns
// nil when no declaration has an ID. It copies no fact from a declaration the
// supported rules refuse; the preview gives the reason.
func PendingSaveDamage(stats []byte) *srd521.PendingSaveDamage {
	var envelope struct {
		Effect struct {
			ID string `json:"id"`
		} `json:"srd521_save_damage"`
	}
	if err := json.Unmarshal(stats, &envelope); err != nil || envelope.Effect.ID == "" {
		return nil
	}
	pending := &srd521.PendingSaveDamage{ID: envelope.Effect.ID}
	declared, found, err := readDeclaredSaveDamage(stats)
	if !found || err != nil {
		return pending
	}
	effect, err := declared.Effect()
	if err != nil {
		return pending
	}
	pending.Ability, pending.DamageType, pending.DiceCount, pending.DieSides = effect.Ability, effect.DamageType, effect.DiceCount, effect.DieSides
	if effect.DCKnown {
		pending.DC = declared.DC
	}
	return pending
}

func titled(word string) string {
	if word == "" {
		return ""
	}
	return strings.ToUpper(word[:1]) + word[1:]
}

// saveConditionNotes says how the saver's conditions change a saving throw.
func saveConditionNotes(ability string, conditions srd521.Conditions) (notes, sources []string) {
	if name := conditions.AutoFailCondition(ability); name != "" {
		return []string{"You are " + name + ": this saving throw fails without a roll."}, []string{"srd-5.2.1:content/rules-glossary/" + strings.ToLower(name)}
	}
	if conditions.SaveDisadvantage(ability) != "" {
		return []string{"Disadvantage from Restrained: two d20s, keep the lower."}, []string{"srd-5.2.1:content/rules-glossary/restrained"}
	}
	return nil, nil
}

// saveDamageNotes tells the saver which of its own facts change the effect.
func saveDamageNotes(sheet *srd521.CharacterSheet, effect srd521.SaveDamage, conditions srd521.Conditions) (notes, sources []string) {
	conditionNotes, conditionSources := saveConditionNotes(effect.Ability, conditions)
	notes, sources = append(notes, conditionNotes...), append(sources, conditionSources...)
	if name, source := srd521.SpeciesSaveAdvantage(sheet, effect.Ability, ""); name != "" {
		notes = append(notes, "Advantage from "+name+": two d20s, keep the higher.")
		sources = append(sources, source)
	}
	if effect.Ability == "dexterity" && srd521.HasFeature(sheet, srd521.FeatureDangerSense) {
		switch {
		case conditions.IsIncapacitated():
			notes = append(notes, "Danger Sense gives no Advantage while you are Incapacitated.")
		default:
			notes = append(notes, "Advantage from Danger Sense: two d20s, keep the higher.")
		}
		sources = append(sources, "srd-5.2.1:content/barbarian/danger-sense")
	}
	if effect.Ability == "dexterity" && srd521.HasFeature(sheet, srd521.FeatureEvasion) {
		if srd521.EvasionApplies(sheet, effect.Ability, conditions) {
			notes = append(notes, "Evasion: a success takes no damage and a failure half, rounded down.")
		} else {
			notes = append(notes, "Evasion is unavailable while you are Incapacitated.")
		}
		sources = append(sources, srd521.EvasionSource(sheet))
	}
	for _, source := range sheet.Resistances {
		if source.DamageType == effect.DamageType {
			notes = append(notes, fmt.Sprintf("Your Resistance to %s damage (%s) halves what you take, once, after the save.", titled(effect.DamageType), source.Name))
			sources = append(sources, "srd-5.2.1:content/damage/resistance-and-vulnerability")
			break
		}
	}
	return notes, sources
}

// prepareSaveDamage previews one declared effect. EntryID names the
// declaration, so a replaced declaration never matches an open preview. A
// saving throw is not an action, so no condition forbids it. Preparation never
// rolls.
func prepareSaveDamage(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent) (*StoredAction, error) {
	declared, found, declErr := readDeclaredSaveDamage(pc.Stats)
	// An entry ending in ":survivor" or ":stroke-of-luck" is the
	// declaration's ID plus a standing choice to act on a known failure.
	// Indomitable is chosen after the failure instead (failed_save.go).
	id, burst := strings.CutSuffix(intent.EntryID, srd521.BurstSuffix)
	survivor, luck := false, false
	if !burst {
		id, survivor = strings.CutSuffix(intent.EntryID, srd521.SurvivorEntry)
	}
	if !burst && !survivor {
		// The Rogue's standing choice to turn a failure's d20 into a 20.
		id, luck = strings.CutSuffix(id, srd521.StrokeOfLuckEntry)
	}
	var effect srd521.SaveDamage
	if found && declErr == nil {
		effect, declErr = declared.Effect()
	}
	base := ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "strength"}
	if found && declErr == nil {
		base = ActionIntent{ActorID: intent.ActorID, Kind: srd521.SavingThrow, Ability: effect.Ability}
	}
	p, err := PrepareCharacterAction(ctx, campaign, pc, base)
	if err != nil {
		return nil, err
	}
	result := &StoredAction{Preview: p}
	p.Intent = intent
	p.Targets, p.Options, p.SourceIDs = []ActionTarget{}, []string{}, []string{}
	if !p.Available {
		return result, nil
	}
	p.Available, p.Modifier = false, nil
	if !found || id == "" || (declared != nil && declared.ID != id) {
		p.Reason = "No declared effect to save against."
		return result, nil
	}
	if declErr != nil {
		p.Reason = declErr.Error()
		return result, nil
	}
	if intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		p.Reason = "The declared effect takes no choices."
		return result, nil
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	if encounter != nil && encounter.Status == "active" {
		p.Reason = "Declared effects during an encounter are not supported."
		return result, nil
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return nil, err
	}
	// The save is a D20 Test, so untrained armor closes it like any other.
	if reason := sheet.UntrainedArmorBlocks(effect.Ability); reason != "" {
		p.Reason = reason
		return result, nil
	}
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err != nil {
		p.Reason = err.Error()
		return result, nil
	}
	if survivor {
		if reason := srd521.SurvivorReason(sheet, effect.DCKnown); reason != "" {
			p.Reason = reason
			return result, nil
		}
	}
	if luck {
		if reason := srd521.StrokeOfLuckReason(sheet, effect.DCKnown); reason != "" {
			p.Reason = reason
			return result, nil
		}
	}
	// An active Aura of Protection adds to a Paladin's own saving throw.
	withAura := *sheet
	aura := srd521.ApplyAuraOfProtection(&withAura, &conditions)
	modifier := withAura.Saves[effect.Ability]
	p.Modifier = &modifier
	pack := ""
	if effect.Ability == "strength" {
		now, err := ReadSpellClock(ctx, database, campaign.ID)
		if err != nil {
			return nil, err
		}
		pack, err = PackStrengthCast(ctx, database, campaign.ID, pc.ID, now, encounter)
		if err != nil {
			return nil, err
		}
	}
	encoded, err := json.Marshal([]any{p.ExpectedRevision, declared, conditions, intent, pack})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("save-damage-v1:%x", sha256.Sum256(encoded))
	against := "against a DC you don't know"
	if effect.DCKnown {
		against = fmt.Sprintf("against DC %d", effect.DC)
	}
	notes, sources := saveDamageNotes(sheet, effect, conditions)
	if pack != "" {
		notes = append(notes, "Conjure Animals: Advantage on this Strength saving throw.")
		sources = append(sources, srd521.ConjureAnimalsSource)
	}
	p.Options = append([]string{fmt.Sprintf("%s saving throw %s for half of %dd%d %s damage. Current HP %d.", titled(effect.Ability), against, effect.DiceCount, effect.DieSides, titled(effect.DamageType), pc.HP)}, notes...)
	if aura {
		p.Options = append(p.Options, "Aura of Protection: your Charisma modifier (at least +1) is added to this saving throw while you are not Incapacitated.")
		sources = append(sources, "srd-5.2.1:character/feature/paladin/aura-of-protection")
	}
	p.SourceIDs = append([]string{"srd-5.2.1:content/d20-tests/saving-throws", "srd-5.2.1:content/damage/saving-throws-and-damage"}, sources...)
	// Features that act on a known failure wait for it: the save's damage
	// then waits for the player's choice.
	if effect.DCKnown && !survivor && !luck {
		held, err := srd521.DecodeHeldInspiration(pc.Stats)
		if err != nil {
			p.Reason = err.Error()
			return result, nil
		}
		now, err := ReadSpellClock(ctx, database, campaign.ID)
		if err != nil {
			return nil, err
		}
		if options := srd521.FailedSaveOptions(sheet, held, now); options != nil {
			labels := []string{}
			for _, o := range options[:len(options)-1] {
				labels = append(labels, srd521.FailedSaveLabel(o))
			}
			p.Options = append(p.Options, fmt.Sprintf("If this save fails, no damage applies until you choose %s, or accept the failure.", strings.Join(labels, " or ")))
		}
	}
	if survivor {
		p.Options = append(p.Options, fmt.Sprintf("Disciplined Survivor: if this save fails, you spend 1 Focus Point (you have %d) and reroll it, and you must use the new roll, even if it is worse. A success, or a save that fails without a roll, spends none.", srd521.FocusLeft(sheet)))
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/monk/disciplined-survivor")
	}
	if luck {
		p.Options = append(p.Options, "Stroke of Luck: if this save fails, its d20 counts as a 20 and your modifiers are added again; the save succeeds only if that total meets the DC. That spends the use until you finish a Short or Long Rest. A success, or a save that fails without a roll, spends nothing.")
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/rogue/stroke-of-luck")
	}
	p.Available, p.Reason = true, ""
	result.SaveDamage = declared
	if burst {
		return result, addBurst(ctx, database, campaign, pc, result)
	}
	return result, nil
}
