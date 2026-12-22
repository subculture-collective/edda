package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// prepareBreathWeapon previews a Dragonborn's Breath Weapon on its encounter
// turn: the entry is the shape, and the area is the GM's ruling or the one foe
// the fight's distances put in reach. It rolls nothing.
func prepareBreathWeapon(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, result *StoredAction, lock bool) error {
	p := result.Preview
	unavailable := func(reason string) error { p.Available, p.Reason = false, reason; return nil }
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.SourceIDs = []string{srd521.DragonbornSource}
	spell, area, ok := srd521.BreathArea(intent.EntryID)
	if !ok || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		return unavailable("Choose a 15-foot Cone or a 30-foot Line for Breath Weapon.")
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err != nil || json.Unmarshal(pc.Stats, &envelope) != nil {
		return unavailable("Breath Weapon needs a Dragonborn.")
	}
	if reason := srd521.BreathWeaponReason(envelope.Build, sheet, result.Clock); reason != "" {
		return unavailable(reason)
	}
	ruled, reason, err := readCohortArea(ctx, database, campaign, pc, spell, 0, false, lock)
	if err != nil {
		return err
	}
	if reason != "" {
		return unavailable(reason)
	}
	if len(ruled.Creatures) == 0 {
		return unavailable("No creature stands in the ruled area of your Breath Weapon.")
	}
	contents := []any{p.ExpectedRevision}
	for _, c := range ruled.Creatures {
		contents = append(contents, c.ID, c.Cover)
	}
	encoded, err := json.Marshal(contents)
	if err != nil {
		return err
	}
	p.ExpectedRevision = fmt.Sprintf("breath-v1:%x", sha256.Sum256(encoded))
	result.Breath = ruled
	left := srd521.SpeciesUsesLeft(sheet, srd521.TraitDragonbornBreath)
	shape := "15-foot Cone"
	if area.Shape == srd521.BreathWeaponLine {
		shape = "30-foot Line, 5 feet wide"
	}
	p.CostStatus = "encounter"
	p.Costs = []ActionCost{{ResourceID: "attack-action", Amount: 1}, {ResourceID: srd521.TraitDragonbornBreath, Amount: 1}}
	p.Options = []string{
		fmt.Sprintf("Breath Weapon (%s) in place of one attack of your Attack action: each creature in it makes a Dexterity saving throw against DC %d, taking %dd10 %s damage on a failure or half as much on a success. %d of %d uses remain after it.", shape, srd521.BreathWeaponDC(sheet), srd521.BreathWeaponDice(pc.Level), srd521.BreathWeaponType(sheet), left-1, left),
		"In the area: " + ruled.Names() + ".",
	}
	return nil
}

// prepareDraconicFlight previews a Dragonborn's Draconic Flight: bring the
// wings out (a Bonus Action in an encounter, and the use) or retract them (no
// action). It works outside encounters too, where nobody counts actions.
func prepareDraconicFlight(pc domain.PlayerCharacter, intent ActionIntent, now int, active bool, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.CostStatus = "encounter"
	p.SourceIDs = []string{srd521.DragonbornSource}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err != nil || json.Unmarshal(pc.Stats, &envelope) != nil || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		unavailable("Draconic Flight needs a Dragonborn of level 5 or more.")
		return
	}
	switch intent.EntryID {
	case "":
		if reason := srd521.DraconicFlightReason(envelope.Build, sheet, now); reason != "" {
			unavailable(reason)
			return
		}
		if held, err := srd521.DecodeConditions(pc.Stats); !active && (err != nil || held.IsIncapacitated()) {
			unavailable("You can't bring out your wings while Incapacitated.")
			return
		}
		p.Costs = []ActionCost{{ResourceID: srd521.TraitDraconicFlight, Amount: 1}}
		if active {
			p.Costs = append([]ActionCost{{ResourceID: "bonus-action", Amount: 1}}, p.Costs...)
		}
		p.Options = []string{fmt.Sprintf("Draconic Flight: spectral wings give you a Fly Speed of %d feet, equal to your Speed, for 10 minutes, until campaign second %d. They vanish when you retract them (no action) or are Incapacitated; if you are in the air then, you fall. You can use it again after a Long Rest.", sheet.WalkingSpeed(), now+srd521.DraconicFlightSeconds)}
	case srd521.DraconicFlightDismissEntry:
		if _, out := srd521.DraconicFlightUntil(envelope.Build, now); !out {
			unavailable("You have no spectral wings out.")
			return
		}
		p.Costs = []ActionCost{}
		p.Options = []string{"Retract your spectral wings with no action. The use stays spent. If you are in the air and nothing else holds you up, you fall."}
	default:
		unavailable("Choose to bring out or retract your spectral wings.")
	}
}
