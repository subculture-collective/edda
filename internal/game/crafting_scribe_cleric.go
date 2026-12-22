package game

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// clericScribe reads the worker's own Cleric preparation from its saved build.
func clericScribe(p craftParticipant, sheet *srd521.CharacterSheet) srd521.ClericScribe {
	var record struct {
		Build *srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(p.Stats, &record) != nil {
		record.Build = nil
	}
	return srd521.ClericScribing(record.Build, sheet, p.Level)
}

// readScribeComponent returns the scribe's least valuable item that is the
// component and is at hand: owned, and neither packed nor loaded on a carrier.
// A pouch, a focus and a name are never the component.
func readScribeComponent(ctx context.Context, database statedb.DBTX, campaignID, characterID uuid.UUID, c srd521.ScribeComponent, lock bool) (*CohortMaterial, error) {
	transports, err := ReadTransports(ctx, database, campaignID, lock)
	if err != nil {
		return nil, err
	}
	gear, err := readGear(ctx, database, campaignID, characterID, lock)
	if err != nil {
		return nil, err
	}
	var best *CohortMaterial
	for _, item := range gear {
		var p struct {
			ID      string `json:"srd521_id"`
			ValueGP int    `json:"value_gp"`
		}
		if json.Unmarshal(item.Properties, &p) != nil || p.ID != c.ItemID || p.ValueGP < c.MinGP || carrierOf(transports, item.ID) != nil {
			continue
		}
		bag, err := packedOwner(gear, item.ID)
		if err != nil {
			return nil, err
		}
		if bag == uuid.Nil && (best == nil || p.ValueGP < best.ValueGP) {
			best = &CohortMaterial{ID: item.ID, Quantity: item.Quantity, ValueGP: p.ValueGP}
		}
	}
	return best, nil
}

// componentRuling returns the GM ruling that lets this project's workday count
// without the component: one already attached to the project, or an open one.
func componentRuling(rulings []CraftRuling, project CraftProject) (*CraftRuling, error) {
	i := slices.IndexFunc(rulings, func(r CraftRuling) bool {
		attached := r.ProjectID != nil && *r.ProjectID == project.ID
		return r.Kind == srd521.RulingWorkdayWithoutComponents && r.CharacterID == project.CharacterID && r.Product == project.Descriptor.Product.Identity && (r.Status == "open" || attached)
	})
	if i < 0 {
		return nil, nil
	}
	value, err := srd521.ParseCraftRuling(rulings[i].Kind, rulings[i].Value)
	if err != nil || !value.Flag {
		return nil, err
	}
	return &rulings[i], nil
}

// scribeDay checks the component of one scribing workday and adds to the plan
// what the confirmation then does with it. The last workday always needs the
// component, and only it uses up a consumed one. reason says why the day cannot
// be recorded.
func scribeDay(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID, plan *CraftWorkPlan, spell srd521.ScribableSpell, worker srd521.CraftWorker, lock bool) (reason string, notes []string, err error) {
	if plan.Completes {
		values, ok := worker.ClericScribe.Spells[spell.Spell]
		if !ok {
			return "This character's preparation cannot be read.", nil, nil
		}
		plan.Scribe = &values
		notes = append(notes, fmt.Sprintf("The scroll keeps your spell save DC %d, spell attack bonus %+d and level %d for good.", values.SaveDC, values.AttackBonus, values.Level))
	}
	c := spell.Component
	if c == nil {
		return "", notes, nil
	}
	material, err := readScribeComponent(ctx, database, campaignID, plan.Project.CharacterID, *c, lock)
	if err != nil {
		return "", nil, err
	}
	switch {
	case material != nil && plan.Completes && c.Consumed:
		plan.Material = material
		return "", append(notes, fmt.Sprintf("Completing the scroll uses up %s.", c.Name)), nil
	case material != nil:
		return "", notes, nil
	case plan.Completes:
		return fmt.Sprintf("Cannot record: completing the scroll needs %s at hand.", c.Text()), nil, nil
	}
	rulings, err := ReadCraftRulings(ctx, database, campaignID, lock)
	if err != nil {
		return "", nil, err
	}
	ruling, err := componentRuling(rulings, plan.Project)
	if err != nil {
		return "", nil, err
	}
	if ruling == nil {
		return fmt.Sprintf("Cannot record: you do not have %s at hand, and the GM has not recorded that a workday without it counts.", c.Text()), nil, nil
	}
	if ruling.Status == "open" {
		plan.Ruling = ruling
	}
	return "", append(notes, "This workday is recorded without the component. The last one needs it."), nil
}
