package game

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// prepareSuperior previews the Monk's Superior Defense at the start of its own
// encounter turn. It spends no action, Bonus Action or movement, and rolls
// nothing.
func prepareSuperior(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || intent.EntryID != "" || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		unavailable("Superior Defense needs a Monk of level 18.")
		return
	}
	switch reason := srd521.SuperiorDefenseReason(sheet); {
	case reason != "":
		unavailable(reason)
		return
	case encounter.Budget.Acted:
		unavailable("Superior Defense is chosen at the start of your turn, before you use an action, Bonus Action or movement.")
		return
	case encounter.SuperiorOf(pc.ID) != nil:
		unavailable("Superior Defense is already active.")
		return
	}
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.Costs = []ActionCost{{ResourceID: srd521.FeatureMonksFocus, Amount: srd521.SuperiorFocus}}
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{"srd-5.2.1:character/feature/monk/superior-defense", "srd-5.2.1:content/rules-glossary/resistance"}
	p.Options = []string{fmt.Sprintf("Superior Defense: at the start of your turn, spend %d Focus Points (you have %d). For 1 minute (%d rounds) or until you have the Incapacitated condition, you have Resistance to every damage type except Force. It takes none of your turn.", srd521.SuperiorFocus, srd521.FocusLeft(sheet), srd521.SuperiorDefenseRounds)}
}

// PalmCreature is a creature that carries the Monk's Quivering Palm outside the
// Monk's fight.
type PalmCreature struct {
	ID   uuid.UUID
	Name string
	// Constitution is its saving throw modifier, and Conditions what it has.
	Constitution int
	Conditions   srd521.Conditions
}

// readPalmCreature reads the creature under the palm wherever it is, or says
// why its vibrations can't be set off: it must live and be on the Monk's plane.
func readPalmCreature(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, palm *srd521.QuiveringPalm, lock bool) (*PalmCreature, string, error) {
	id, err := uuid.Parse(palm.TargetID)
	if err != nil {
		return nil, "No creature is under your Quivering Palm.", nil
	}
	c := &PalmCreature{ID: id}
	locking := ""
	if lock {
		locking = " FOR UPDATE OF n"
	}
	var alive bool
	var location *uuid.UUID
	var plane string
	var save *int
	var properties []byte
	err = database.QueryRow(ctx, `SELECT n.name,n.alive,n.location_id,COALESCE(l.properties->>'`+srd521.PlaneKey+`',''),(n.properties->>'`+srd521.PalmKey+`')::int,COALESCE(n.properties,'{}'::jsonb) FROM npcs n LEFT JOIN locations l ON l.id=n.location_id AND l.campaign_id=n.campaign_id WHERE n.id=$1 AND n.campaign_id=$2`+locking, id, campaign).Scan(&c.Name, &alive, &location, &plane, &save, &properties)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, palm.Target + " is gone, so there is nothing to set off.", nil
	}
	if err != nil {
		return nil, "", fmt.Errorf("read the creature under Quivering Palm: %w", err)
	}
	here, err := planeHere(ctx, database, campaign, pc.CurrentLocationID)
	if err != nil {
		return nil, "", err
	}
	if c.Conditions, err = srd521.DecodeConditions(properties); err != nil {
		return nil, "Clarify the conditions of " + c.Name + ".", nil
	}
	switch {
	case !alive:
		return nil, c.Name + " is dead, so there is nothing to set off.", nil
	case location == nil || !srd521.SamePlane(plane, here):
		return nil, c.Name + " is not on your plane of existence.", nil
	case save == nil:
		return nil, "Edda doesn't know the Constitution saving throw of " + c.Name + ".", nil
	}
	c.Constitution = *save
	return c, "", nil
}

// prepareEndPalm previews ending the Open Hand Monk's Quivering Palm
// vibrations, in a fight or outside one. With no entry it is harmless: no
// action, no damage. With "detonate" it takes the action and with
// "detonate-attack" it forgoes one attack of the Attack action; either way the
// creature makes a Constitution saving throw and takes 10d12 Force damage,
// halved on a success. Only the creature under the vibrations can be chosen,
// and it must be on the Monk's plane of existence, however far away.
func prepareEndPalm(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, intent ActionIntent, result *StoredAction, encounter *combat.Encounter, lock bool) error {
	p, active := result.Preview, encounter != nil && encounter.Status == "active"
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	now := result.Clock
	detonate := intent.EntryID == srd521.PalmDetonateEntry || intent.EntryID == srd521.PalmDetonateAttackEntry
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || (intent.EntryID != "" && !detonate) || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || !srd521.HasFeature(sheet, srd521.FeatureQuiveringPalm) {
		unavailable("Quivering Palm needs a Warrior of the Open Hand of Monk level 17.")
		return nil
	}
	if !sheet.QuiveringPalm.Live(now) {
		unavailable("No creature is under your Quivering Palm.")
		return nil
	}
	p.Modifier = nil
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{"srd-5.2.1:character/feature/monk/warrior-of-the-open-hand/quivering-palm"}
	if !detonate {
		p.Targets = []ActionTarget{}
		p.Costs = []ActionCost{}
		p.Options = []string{fmt.Sprintf("End the vibrations in %s harmlessly. It takes no action and does no damage; no Focus Point is returned.", sheet.QuiveringPalm.Target)}
		return nil
	}
	if reason := srd521.PalmDetonateReason(sheet, now); reason != "" {
		unavailable(reason)
		return nil
	}
	if !active && intent.EntryID == srd521.PalmDetonateAttackEntry {
		unavailable("Only a fight has an Attack action to forgo an attack of. Use your action instead.")
		return nil
	}
	// Only the creature under the vibrations can be chosen.
	var kept []MartialTarget
	for _, target := range result.Targets {
		if active && target.ID.String() == sheet.QuiveringPalm.TargetID && slices.ContainsFunc(encounter.Actors, func(a combat.EncounterActor) bool { return a.ID == target.ID }) {
			kept = append(kept, target)
		}
	}
	result.Targets = kept
	if len(kept) == 1 {
		if _, err := kept[0].ConstitutionSave(); err != nil {
			unavailable("Clarify this creature's saving throws: " + err.Error() + ".")
			return nil
		}
		p.Targets = []ActionTarget{{ID: kept[0].ID, Label: kept[0].Name, DistanceFeet: encounter.Space.DistanceFeet}}
	} else {
		away, reason, err := readPalmCreature(ctx, database, campaign, pc, sheet.QuiveringPalm, lock)
		if err != nil {
			return err
		}
		if reason != "" {
			unavailable(reason)
			return nil
		}
		result.Palm = away
		p.Targets = []ActionTarget{{ID: away.ID, Label: away.Name}}
	}
	how := "your action"
	p.Costs = []ActionCost{{ResourceID: "action", Amount: 1}}
	if !active {
		p.Costs = []ActionCost{}
	}
	if intent.EntryID == srd521.PalmDetonateAttackEntry {
		how, p.Costs = "one attack of your Attack action, which you forgo", []ActionCost{{ResourceID: "attack-action", Amount: 1}}
		if encounter.Budget.Attacks > 0 {
			p.Costs = []ActionCost{{ResourceID: "extra-attack", Amount: 1}}
		}
	}
	p.Options = []string{fmt.Sprintf("Detonate the vibrations in %s with %s. It makes a Constitution saving throw against DC %d: on a failure it takes %dd%d Force damage, on a success half as much, rounded down. No Focus Point is spent; the vibrations end either way.", sheet.QuiveringPalm.Target, how, sheet.FocusSaveDC.Value, srd521.PalmDice, srd521.PalmSides)}
	return nil
}
