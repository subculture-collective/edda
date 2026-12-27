package game

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// ReadSpellClock reads absolute campaign seconds. A pre-clock test/save starts
// at day 1 08:00, the same default used by campaign creation. Reading is inert.
func ReadSpellClock(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID) (int, error) {
	var now int
	err := database.QueryRow(ctx, `SELECT COALESCE((SELECT (day-1)*86400+hour*3600+minute*60+second FROM campaign_time WHERE campaign_id=$1),28800)`, campaignID).Scan(&now)
	return now, err
}

func prepareLifecycle(ctx context.Context, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent) (*StoredAction, error) {
	p, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if err != nil {
		return nil, err
	}
	p.Intent = intent
	r := &StoredAction{Preview: p}
	if !p.Available {
		return r, nil
	}
	p.Available = false
	p.Reason = "Choose a supported caster timing or rest action."
	if intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		return r, nil
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return r, nil
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	// Ending this Concentration makes its bead explode, which needs its own rolls.
	if c := envelope.Build.Casting; intent.Kind == srd521.EndConcentration && c != nil && c.Concentration != nil && liveBead(c, c.Concentration.StartedAt) != nil {
		p.Reason = beadFirst
		return r, nil
	}
	if srd521.IsWeaponMasteryChoice(intent.Kind) {
		choices, err := srd521.MasteryChoices(pc.Stats)
		if err != nil {
			p.Reason = "Saved Weapon Mastery choices are invalid."
			return r, nil
		}
		if intent.EntryID == "list" && intent.Kind == srd521.PaladinMasteryChoice && srd521.PaladinMasteryCount(sheet) > 0 {
			p.Reason = "Select two proficient Paladin weapon kinds, or replace one when a Long Rest completes."
			p.Options = []string{"Available weapon kinds: " + strings.Join(srd521.PaladinMasteryWeapons(), ", ") + ".", "Current mastery: " + strings.Join(choices, ", ") + "."}
			return r, nil
		}
		if intent.EntryID == "list" && intent.Kind == srd521.FighterMasteryChoice && srd521.FighterMasteryCount(sheet) > 0 {
			p.Reason = fmt.Sprintf("Select %d proficient weapon kinds, or replace one when a Long Rest completes.", srd521.FighterMasteryCount(sheet))
			p.Options = []string{"Available weapon kinds: " + strings.Join(srd521.FighterMasteryWeapons(), ", ") + ".", "Current mastery: " + strings.Join(choices, ", ") + "."}
			return r, nil
		}
		if intent.EntryID == "list" && intent.Kind == srd521.RangerMasteryChoice && srd521.IsClassFeatureFixture(sheet) && envelope.Build.Class == "ranger" {
			p.Reason = "Select two proficient weapon kinds, or replace one when a Long Rest completes."
			p.Options = []string{"Available weapon kinds: " + strings.Join(srd521.RangerMasteryWeapons(), ", ") + ".", "Current mastery: " + strings.Join(choices, ", ") + "."}
			return r, nil
		}
		next, source, err := srd521.SelectMastery(sheet, choices, intent.Kind, intent.EntryID, false)
		if err != nil {
			p.Reason = err.Error()
			return r, nil
		}
		p.Available, p.Reason, p.Modifier = true, "", nil
		p.SourceIDs = []string{source}
		p.CostStatus = "fixture-only"
		p.Options = []string{"Master " + strings.Join(next, " and ") + ". No rest or other action is spent."}
		return r, nil
	}
	if intent.Kind == srd521.LongRest || intent.Kind == srd521.ShortRest {
		base, choice, ok := srd521.SplitRangerMasteryRest(intent.EntryID)
		if !ok || choice != "" && (intent.Kind != srd521.LongRest || strings.HasPrefix(base, "stopped-after-")) {
			p.Reason = "Weapon Mastery replacement requires a completed Long Rest."
			return r, nil
		}
		if choice != "" {
			current, err := srd521.MasteryChoices(pc.Stats)
			if err != nil {
				p.Reason = "Saved Weapon Mastery choices are invalid."
				return r, nil
			}
			next, source, err := srd521.SelectMastery(sheet, current, "", choice, true)
			if err != nil {
				p.Reason = err.Error()
				return r, nil
			}
			intent.EntryID = base
			defer func() {
				if p.Available {
					p.Options = append(p.Options, "After the Long Rest, your mastered weapon kinds are "+strings.Join(next, " and ")+".")
					p.SourceIDs = append(p.SourceIDs, source)
				}
			}()
		}
	}
	if intent.Kind == srd521.HunterChoice {
		choice, err := srd521.ApplyHunterChoice(&envelope.Build, sheet, intent.EntryID, false)
		if err != nil {
			p.Reason = err.Error()
			return r, nil
		}
		p.Available, p.Reason, p.Modifier = true, "", nil
		p.CostStatus = "fixture-only"
		p.SourceIDs = []string{choice.Source}
		p.Options = []string{"Choose " + choice.After + " as the initial Hunter option."}
		return r, nil
	}
	if srd521.IsWizardFixture(sheet) {
		p.Reason = wizardOnlyReason
		return r, nil
	}
	if srd521.IsClassFeatureFixture(sheet) && intent.Kind == srd521.EndConcentration && sheet.Concentration != nil && srd521.DepictionSpell(sheet.Concentration.Spell) {
		conditions, e := srd521.DecodeConditions(pc.Stats)
		if intent.EntryID != "" || e != nil || conditions.IsIncapacitated() {
			p.Reason = "You cannot dismiss the image while Incapacitated."
			return r, nil
		}
		p.Available, p.Reason, p.Modifier = true, "", nil
		p.Options = []string{"End the image concentration; no action or slot."}
		p.SourceIDs = []string{srd521.SourceID(sheet.Concentration.Spell), "srd-5.2.1:content/rules-glossary/concentration"}
		p.CostStatus = "fixture-only"
		return r, nil
	}
	if (srd521.IsClassFeatureFixture(sheet) || srd521.IsFeatSelectionFixture(sheet)) && intent.Kind == srd521.EndConcentration {
		if sheet.Concentration == nil {
			p.Reason = "No concentration effect to end."
			return r, nil
		}
		label := srd521.ConcentrationLabel(sheet.Concentration.Spell)
		if sheet.Concentration.Spell == srd521.ClairvoyanceSpell {
			label = "Clairvoyance"
		}
		conditions, e := srd521.DecodeConditions(pc.Stats)
		if intent.EntryID != "" || e != nil || conditions.IsIncapacitated() {
			p.Reason = fmt.Sprintf("You cannot dismiss %s while Incapacitated.", label)
			return r, nil
		}
		p.Available, p.Reason, p.Modifier = true, "", nil
		p.Options = []string{"End " + label + "'s concentration; no action or slot cost."}
		if sheet.Concentration.Spell == srd521.ReverseGravitySpell {
			p.Options = append(p.Options, gravityFalls)
		}
		p.SourceIDs = []string{"srd-5.2.1:content/rules-glossary/concentration", srd521.SourceID(sheet.Concentration.Spell)}
		p.CostStatus = "fixture-only"
		return r, nil
	}
	if srd521.IsClassFeatureFixture(sheet) || srd521.IsFeatSelectionFixture(sheet) {
		prepareFeatureRest(sheet, envelope.Build, intent, p)
		return r, nil
	}
	if sheet.Spellcasting == nil {
		if !srd521.SupportsActionSurge(pc.Stats, pc.Level) || intent.EntryID != "" || (intent.Kind != srd521.ShortRest && intent.Kind != srd521.LongRest) {
			return r, nil
		}
		p.Available, p.Reason, p.Modifier = true, "", nil
		p.Options = []string{"Confirm uninterrupted downtime: Short Rest one hour; Long Rest eight hours including six hours sleep. Recover Action Surge; Short Rest recovers one Second Wind, Long Rest recovers HP, Hit Dice and all Second Wind."}
		p.SourceIDs = []string{"srd-5.2.1:content/fighter/action-surge", "srd-5.2.1:content/rules-glossary/short-rest", "srd-5.2.1:content/rules-glossary/long-rest"}
		p.CostStatus = "fixture-only"
		return r, nil
	}
	if srd521.IsSpiritGuardiansFixture(sheet) && intent.Kind != srd521.EndConcentration && intent.Kind != srd521.WaitMinute {
		p.Reason = guardianOnlyReason
		return r, nil
	}
	if srd521.IsSpellCohortFixture(sheet) && intent.Kind != srd521.EndConcentration && intent.Kind != srd521.WaitMinute {
		p.Reason = "This character can’t rest."
		return r, nil
	}
	switch intent.Kind {
	case srd521.EndConcentration:
		if intent.EntryID != "" || sheet.Concentration == nil {
			p.Reason = "No concentration effect to end."
			return r, nil
		}
		p.Options = []string{"End the current concentration effect; no action required."}
	case srd521.WaitMinute:
		if intent.EntryID != "" {
			return r, nil
		}
		p.Options = []string{"One minute of quiet downtime; no recovery."}
	case srd521.ShortRest:
		if intent.EntryID != "" && intent.EntryID != "hit-die" {
			return r, nil
		}
		if reason := srd521.HitDiceReason(sheet, 1); reason != "" && intent.EntryID == "hit-die" {
			p.Reason = reason
			return r, nil
		}
		if intent.EntryID == "hit-die" && envelope.Build.HitDice < 1 {
			p.Reason = "No d8 Hit Die remains."
			return r, nil
		}
		p.Options = []string{"Confirm one uninterrupted hour of light activity. No spell slots recovered."}
		if intent.EntryID == "hit-die" {
			p.Options = append(p.Options, "Spend one d8 Hit Die: d8 + Constitution healing capped at maximum HP.")
			p.Costs = []ActionCost{{ResourceID: "hit-dice", Amount: 1}}
		}
	case srd521.LongRest:
		if intent.EntryID != "" {
			return r, nil
		}
		p.Options = []string{"Confirm eight uninterrupted hours including six hours of sleep. Recover HP, one Hit Die, level 1 slots and the recorded Magic Initiate use; sleep ends concentration. Wait 16 hours after the previous Long Rest before starting another."}
	default:
		return r, nil
	}
	p.Available = true
	p.Reason = ""
	p.Modifier = nil
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{"srd-5.2.1:content/rules-glossary/concentration", "srd-5.2.1:content/rules-glossary/short-rest", "srd-5.2.1:content/rules-glossary/long-rest"}
	return r, nil
}

// prepareFeatureRest previews a class feature fixture's Short or Long Rest.
// It rolls nothing. The 16-hour wait between Long Rests is checked with the
// campaign clock by the caller.
func prepareFeatureRest(sheet *srd521.CharacterSheet, b srd521.Build, intent ActionIntent, p *ActionPreview) {
	if intent.Kind == srd521.ShortRest || intent.Kind == srd521.LongRest {
		base, option, ok := srd521.SplitHunterRest(intent.EntryID)
		if !ok || (option != "" && strings.HasPrefix(base, "stopped-after-")) {
			p.Reason = "Hunter replacement requires a completed Short Rest or Long Rest and one option."
			return
		}
		if option != "" {
			change, err := srd521.ApplyHunterChoice(&b, sheet, option, true)
			if err != nil {
				p.Reason = err.Error()
				return
			}
			intent.EntryID = base
			defer func() {
				if p.Available {
					p.Options = append(p.Options, fmt.Sprintf("As the rest finishes, replace %s with %s.", change.Before, change.After))
					p.SourceIDs = append(p.SourceIDs, change.Source)
				}
			}()
		}
		if reason := srd521.RestCantripReason(sheet, intent.Kind, intent.EntryID); reason != "" {
			p.Reason = reason
			return
		}
		var cantrip string
		intent.EntryID, cantrip, _ = srd521.SplitRestCantrip(intent.EntryID)
		if cantrip != "" {
			defer func() {
				if p.Available {
					p.Options = append(p.Options, "As the rest finishes, your High Elf cantrip becomes "+srd521.LineageCantripName(cantrip)+". You can change it again after another Long Rest.")
				}
			}()
		}
		if reason := srd521.RestResilienceReason(&b, sheet, intent.EntryID); reason != "" {
			p.Reason = reason
			return
		}
		var resilience string
		intent.EntryID, resilience, _ = srd521.SplitRestResilience(intent.EntryID)
		if reason := srd521.RestBookReason(&b, intent.EntryID); reason != "" {
			p.Reason = reason
			return
		}
		var book string
		intent.EntryID, book, _ = srd521.SplitRestBook(intent.EntryID)
		if book != "" {
			defer func() {
				if p.Available {
					p.Options = append(p.Options, "Book of Shadows: as the rest finishes you conjure a new book in your hand with the cantrips and Ritual spells you named. The old book disappears with its page, so every name on it is gone.")
					p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/warlock/invocations/pact-of-the-tome")
				}
			}()
		}
		if resilience != "" {
			defer func() {
				if p.Available {
					p.Options = append(p.Options, fmt.Sprintf("Fiendish Resilience: as the rest finishes you choose %s; you have Resistance to %s damage until you choose a different type after a Short or Long Rest.", resilience, resilience))
					p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/warlock/fiend-patron/fiendish-resilience")
				}
			}()
		}
	}
	if intent.Kind == srd521.LongRest {
		prepareFeatureLongRest(sheet, b, intent, p)
		return
	}
	if intent.Kind != srd521.ShortRest {
		p.Reason = "This character can take only a Short Rest or a Long Rest."
		return
	}
	entry, arcane, arcaneOK := srd521.ParseShortRestArcaneRecovery(intent.EntryID)
	entry, natural, naturalOK := srd521.ParseShortRestNaturalRecovery(entry)
	base, memorize, parsed := srd521.ParseShortRestMemorize(entry)
	spend, restore, ok := srd521.ParseShortRestEntry(base)
	if !ok || !parsed || !naturalOK || !arcaneOK {
		p.Reason = "Choose how many Hit Dice to spend, then optionally one prepared spell to replace and one spell of your book to memorize, or the expended spell slots a Circle of the Land Druid recovers."
		return
	}
	if reason := srd521.MemorizeReason(&b, sheet, entry); reason != "" {
		p.Reason = reason
		return
	}
	if reason := srd521.ArcaneRecoveryRecoverReason(&b, sheet, arcane); reason != "" {
		p.Reason = reason
		return
	}
	if reason := srd521.NaturalRecoveryRecoverReason(&b, sheet, natural); reason != "" {
		p.Reason = reason
		return
	}
	if restore > 0 {
		if reason := srd521.RestorationReason(&b, sheet, restore); reason != "" {
			p.Reason = reason
			return
		}
	}
	if spend > b.HitDice {
		p.Reason = fmt.Sprintf("Only %d Hit Dice remain.", b.HitDice)
		return
	}
	if reason := srd521.HitDiceReason(sheet, spend); reason != "" {
		p.Reason = reason
		return
	}
	if sheet.HP.Value < 1 {
		p.Reason = "A Short Rest needs at least 1 Hit Point."
		return
	}
	sides := b.HitDieSides()
	p.Available, p.Reason, p.Modifier = true, "", nil
	p.Options = []string{"Confirm one completed hour of downtime no more strenuous than reading, talking or eating. Rolling Initiative, casting a spell other than a cantrip or taking damage would interrupt it, so a rest cannot start during an encounter."}
	p.Costs = []ActionCost{}
	if spend > 0 {
		p.Options = append(p.Options, fmt.Sprintf("Spend up to %d d%d Hit Dice one at a time. Each heals its roll + Constitution (at least 1), capped at maximum HP; dice left once HP is full are kept.", spend, sides))
		p.Costs = []ActionCost{{ResourceID: "hit-dice", Amount: spend}}
	}
	p.Options = append(p.Options, restRecoveryNotes(sheet, b, false)...)
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{"srd-5.2.1:content/rules-glossary/short-rest", "srd-5.2.1:content/character/hit-dice"}
	if restore > 0 {
		p.Options = append(p.Options, fmt.Sprintf("Sorcerous Restoration: when the rest finishes, regain %d expended Sorcery Points. It cannot be used again until a Long Rest.", restore))
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/sorcerer/sorcerous-restoration")
	}
	if len(natural) > 0 {
		p.Options = append(p.Options, fmt.Sprintf("Natural Recovery: when the rest finishes, recover expended spell slots of levels %s. It cannot be used again until a Long Rest, and the rest creates no slot that is not expended.", joinLevels(natural)))
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/druid/circle-of-the-land/natural-recovery")
	}
	if len(arcane) > 0 {
		p.Options = append(p.Options, fmt.Sprintf("Arcane Recovery: study your spellbook as the rest finishes and recover expended slots of levels %s. Once until a Long Rest.", joinLevels(arcane)))
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/wizard/arcane-recovery")
	}
	if memorize != (srd521.MemorizeSwap{}) {
		p.Options = append(p.Options, fmt.Sprintf("Memorize Spell: as the rest finishes, you study your spellbook and replace the prepared spell %s with %s.", memorize.Old, memorize.New))
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/wizard/memorize-spell")
	}
}

// prepareFeatureLongRest previews an uninterrupted, resumed or stopped Long
// Rest.
func prepareFeatureLongRest(sheet *srd521.CharacterSheet, b srd521.Build, intent ActionIntent, p *ActionPreview) {
	base, choices, parsed := srd521.ParseLongRestChoices(intent.EntryID)
	resumed, stopped, ok := srd521.ParseLongRestEntry(base)
	if !parsed || !ok {
		p.Reason = "Choose an uninterrupted, resumed or stopped Long Rest; a Wizard may add spells to prepare, one cantrip to replace and, at level 18, one Spell Mastery spell to replace, and a Druid one known Wild Shape form to replace and, in the Circle of the Land, its land, to a rest that finishes."
		return
	}
	if reason := srd521.LongRestChoiceReason(&b, sheet, intent.EntryID); reason != "" {
		p.Reason = reason
		return
	}
	if sheet.HP.Value < 1 {
		p.Reason = "A Long Rest needs at least 1 Hit Point."
		return
	}
	if reason := srd521.LongRestStopReason(sheet, stopped); reason != "" {
		p.Reason = reason
		return
	}
	p.Available, p.Reason, p.Modifier = true, "", nil
	p.Costs = []ActionCost{}
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{"srd-5.2.1:content/rules-glossary/long-rest"}
	p.Options = []string{"A Long Rest is at least 8 hours, at least 6 of them asleep and no more than 2 of light activity. Rolling Initiative, casting a spell other than a cantrip, taking damage or an hour of strenuous activity interrupts it, so it cannot start during an encounter."}
	if srd521.HasSpeciesTrait(sheet, srd521.TraitTrance) {
		p.Options = []string{"Trance: your Long Rest is 4 hours of meditation, and you stay awake. Rolling Initiative, casting a spell other than a cantrip, taking damage or an hour of strenuous activity interrupts it, so it cannot start during an encounter."}
	}
	switch {
	case stopped > 0:
		p.Options = append(p.Options, fmt.Sprintf("Stopped after %d hours: you gain a Short Rest's benefits instead, spending no Hit Dice, and the 16-hour wait does not start.", stopped))
		p.Options = append(p.Options, restRecoveryNotes(sheet, b, false)...)
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/rules-glossary/short-rest")
	default:
		hours := srd521.LongRestHours(sheet)
		if resumed > 0 {
			hours += resumed
			p.Options = append(p.Options, fmt.Sprintf("Interrupted %d times and resumed each time: each interruption adds 1 hour, so the rest takes %d hours.", resumed, hours))
		}
		regains := "regain all HP and all Hit Dice."
		if reason := sheet.NoHealing(); reason != "" {
			regains = "regain all Hit Dice. " + reason + " Your Hit Point maximum doesn't return to normal either."
		}
		p.Options = append(p.Options, fmt.Sprintf("On finishing after %d hours: %s The next Long Rest can start 16 hours after this one finishes.", hours, regains))
		if note := sheet.RestRestores().Note(); note != "" {
			p.Options = append(p.Options, "On finishing: "+note)
		}
		p.Options = append(p.Options, restRecoveryNotes(sheet, b, true)...)
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/character/hit-dice")
		if len(choices.Prepare) > 0 && sheet.Spellbook != nil {
			p.Options = append(p.Options, fmt.Sprintf("As the rest finishes, your prepared spells change to %s (at most %d, from your spellbook, of a level your slots reach).", strings.Join(choices.Prepare, ", "), sheet.Spellbook.PreparedMax))
		}
		if choices.Drop != "" {
			p.Options = append(p.Options, fmt.Sprintf("As the rest finishes, you replace the cantrip %s with %s.", choices.Drop, choices.Add))
		}
		if choices.FormDrop != "" {
			p.Options = append(p.Options, fmt.Sprintf("As the rest finishes, you replace the known Wild Shape form %s with %s. Only one form is replaced per Long Rest.", choices.FormDrop, choices.FormAdd))
		}
		if choices.Land != "" {
			p.Options = append(p.Options, fmt.Sprintf("As the rest finishes, your current land becomes %s: its spells at your Druid level and below are always prepared, outside the prepared count, and the previous land's spells go. Spells you prepared yourself stay.", choices.Land))
		}
		if choices.MasteryDrop != "" {
			p.Options = append(p.Options, fmt.Sprintf("As the rest finishes, you replace the Spell Mastery spell %s with %s, a spell of the same level and an Action casting time from your spellbook. Only one Spell Mastery spell is replaced per Long Rest.", choices.MasteryDrop, choices.MasteryAdd))
			p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/wizard/spell-mastery")
		}
		if !choices.None() {
			p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/wizard/spellcasting")
		}
	}
}

// restRecoveryNotes says what a completed Short or Long Rest gives back:
// Rage uses, and the Monk's Focus Points and, after a Long Rest only,
// Wholeness of Body, and the class's uses and spell slots.
func restRecoveryNotes(sheet *srd521.CharacterSheet, b srd521.Build, long bool) []string {
	var notes []string
	if current, maximum := srd521.RageUses(sheet); maximum > 0 && long {
		notes = append(notes, fmt.Sprintf("Rage: regain all spent uses (%d of %d remain).", current, maximum))
	} else if maximum > 0 {
		notes = append(notes, fmt.Sprintf("Rage: regain one spent use (%d of %d remain).", current, maximum))
	}
	for _, r := range sheet.Resources {
		switch {
		case r.ID == srd521.FeatureMonksFocus:
			notes = append(notes, fmt.Sprintf("Focus Points: regain all expended points (%d of %d remain).", r.Current, r.Maximum))
		case r.ID == srd521.FeatureWholenessOfBody && long:
			notes = append(notes, fmt.Sprintf("Wholeness of Body: regain all expended uses (%d of %d remain).", r.Current, r.Maximum))
		case r.ID == srd521.FeatureWholenessOfBody:
			notes = append(notes, "Wholeness of Body recovers only on a Long Rest.")
		}
	}
	event := srd521.RestCompleted
	if long {
		event = srd521.LongRestCompleted
	}
	if f := b.Features; f != nil {
		if f.RelentlessUses > 0 {
			notes = append(notes, fmt.Sprintf("Relentless Rage: the DC resets from %d to 10.", srd521.RelentlessRageDC(f.RelentlessUses)))
		}
		if f.PersistentRageUsed && long {
			notes = append(notes, "Persistent Rage: you can regain Rage uses on Initiative again.")
		}
	}
	notes = append(notes, classRecoveryNotes(sheet, b, event)...)
	if len(notes) == 0 {
		return []string{"The rest recovers no feature use."}
	}
	return notes
}

// classRecoveryNotes says what the rest would give back of the class's uses and
// spell slots, or that it gives back nothing.
func classRecoveryNotes(sheet *srd521.CharacterSheet, b srd521.Build, event string) []string {
	changes := srd521.PreviewClassRecovery(&b, sheet, event)
	notes := make([]string, 0, len(changes))
	for _, c := range changes {
		_, maximum := resourceOf(sheet, c.ID)
		notes = append(notes, fmt.Sprintf("%s: regain %d (%d to %d of %d remain).", c.Label, c.After-c.Before, c.Before, c.After, maximum))
	}
	return notes
}

// resourceOf is a sheet resource's remaining and maximum amounts.
func resourceOf(sheet *srd521.CharacterSheet, id string) (current, maximum int) {
	for _, r := range sheet.Resources {
		if r.ID == id {
			return r.Current, r.Maximum
		}
	}
	return 0, 0
}

// joinLevels writes slot levels as "1, 1, 2".
func joinLevels(levels []int) string {
	parts := make([]string, len(levels))
	for i, l := range levels {
		parts[i] = strconv.Itoa(l)
	}
	return strings.Join(parts, ", ")
}
