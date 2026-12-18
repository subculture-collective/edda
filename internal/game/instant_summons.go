package game

import (
	"context"
	"encoding/json"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"slices"
)

type SummonsObjectPlan struct {
	ID            uuid.UUID
	Name          string
	Weight        srd521.Pounds
	LongestInches int
	Marks         []srd521.InstantSummonsMark
	Raw           []byte
}
type InstantSummonsPlan struct {
	Ruling  srd521.SummonsTouchRuling
	Gem     *CohortMaterial
	GemName string
	GemRaw  []byte
	Objects []SummonsObjectPlan
}

func prepareInstantSummons(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, lock bool) (string, error) {
	const reason = "Instant Summons needs a known source-weighed object of at most 10 pounds and 6 feet, and an unused separate sapphire worth 1,000+ GP, with GM-ruled continuous touch."
	if pc.CurrentLocationID == nil {
		return reason, nil
	}
	var ruling srd521.SummonsTouchRuling
	if !readContact(pc.Stats, srd521.InstantSummonsRulingKey, &ruling) || ruling.Validate(*pc.CurrentLocationID) != nil {
		return reason, nil
	}
	gear, err := readGear(ctx, db, campaign.ID, pc.ID, lock)
	if err != nil {
		return "", err
	}
	seconds := 60
	if srd521.IsRitualChoice(plan.Choice) {
		seconds += 600
	}
	planned := &InstantSummonsPlan{Ruling: ruling}
	for _, touch := range ruling.Sapphires {
		if !srd521.SummonsTouchValid(touch, seconds) {
			continue
		}
		i := slices.IndexFunc(gear, func(g gearRecord) bool { return g.ID == touch.ItemID && g.Quantity == 1 })
		if i < 0 {
			continue
		}
		g := gear[i]
		var fields map[string]json.RawMessage
		if json.Unmarshal(g.Properties, &fields) != nil || fields[srd521.InstantSummonsGemKey] != nil {
			continue
		}
		var id string
		var value int
		if json.Unmarshal(fields["srd521_id"], &id) != nil || id != srd521.InstantSummonsSapphireID || json.Unmarshal(fields["value_gp"], &value) != nil || value < srd521.InstantSummonsMinGP {
			continue
		}
		if planned.Gem == nil || value < planned.Gem.ValueGP {
			planned.Gem = &CohortMaterial{ID: g.ID, Quantity: 1, ValueGP: value}
			planned.GemName = g.Name
			planned.GemRaw = g.Properties
		}
	}
	if planned.Gem == nil {
		return reason, nil
	}
	plan.Targets = nil
	for _, touch := range ruling.Objects {
		if !srd521.SummonsTouchValid(touch.Touch, seconds) {
			continue
		}
		i := slices.IndexFunc(gear, func(g gearRecord) bool { return g.ID == touch.Touch.ItemID && g.Quantity == 1 })
		if i < 0 {
			continue
		}
		g := gear[i]
		identity := readItemIdentity(g.Properties)
		if identity.Unreadable || identity.CoinRecord || identity.Barding != "" {
			continue
		}
		weight, e := srd521.CargoWeight(srd521.CargoRecord{Identity: identity.Identity, ListedUnit: identity.Bought, Quantity: g.Quantity})
		if e != nil || !srd521.SummonsObjectEligible(touch, weight, seconds) {
			continue
		}
		marks, e := srd521.DecodeSummonsMarks(g.Properties)
		if e != nil || slices.ContainsFunc(marks, func(m srd521.InstantSummonsMark) bool { return m.Object != g.ID }) {
			continue
		}
		planned.Objects = append(planned.Objects, SummonsObjectPlan{ID: g.ID, Name: g.Name, Weight: weight, LongestInches: *touch.LongestInches, Marks: marks, Raw: g.Properties})
		plan.Targets = append(plan.Targets, CohortTarget{ID: g.ID, Name: g.Name, Kind: "item", Raw: g.Properties, Detail: fmt.Sprintf(" (%s; longest dimension %d inches)", weight.String(), *touch.LongestInches)})
	}
	if len(plan.Targets) == 0 {
		return reason, nil
	}
	plan.InstantSummons = planned
	plan.Material = planned.Gem
	return "", nil
}
