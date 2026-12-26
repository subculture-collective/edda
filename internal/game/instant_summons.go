package game

import (
	"context"
	"encoding/json"
	"errors"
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
	if pc.CurrentLocationID == nil {
		return "Instant Summons needs a current location.", nil
	}
	gear, err := readGear(ctx, db, campaign.ID, pc.ID, lock)
	if err != nil {
		return "", err
	}
	if !slices.ContainsFunc(gear, func(g gearRecord) bool { return unusedSapphire(g) > 0 }) {
		return "Instant Summons needs a sapphire worth 1,000+ GP that isn't linked to an object yet.", nil
	}
	var ruling srd521.SummonsTouchRuling
	if !readContact(pc.Stats, srd521.InstantSummonsRulingKey, &ruling) || ruling.Validate(*pc.CurrentLocationID) != nil {
		return "Choose which object of yours to mark, at most 10 pounds, and ask the storyteller how long it is.", nil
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
		value := unusedSapphire(g)
		if value == 0 {
			continue
		}
		if planned.Gem == nil || value < planned.Gem.ValueGP {
			planned.Gem = &CohortMaterial{ID: g.ID, Quantity: 1, ValueGP: value}
			planned.GemName = g.Name
			planned.GemRaw = g.Properties
		}
	}
	if planned.Gem == nil {
		return "Instant Summons needs an unused sapphire worth 1,000+ GP that you touch for the whole casting.", nil
	}
	plan.Targets = nil
	reason := "Instant Summons needs an object of yours of a known weight, at most 10 pounds, that you touch for the whole casting."
	for _, touch := range ruling.Objects {
		if !srd521.SummonsTouchValid(touch.Touch, seconds) {
			continue
		}
		i := slices.IndexFunc(gear, func(g gearRecord) bool { return g.ID == touch.Touch.ItemID && g.Quantity == 1 })
		if i < 0 {
			continue
		}
		g := gear[i]
		weight, marks, ok := markable(g)
		if !ok {
			continue
		}
		if !srd521.SummonsObjectEligible(touch, weight, seconds) {
			reason = fmt.Sprintf("The %s is %d inches long. Instant Summons marks only an object whose longest dimension is 6 feet or less.", g.Name, *touch.LongestInches)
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

// unusedSapphire is what a sapphire that Instant Summons can link to an object is worth,
// or 0 for anything else.
func unusedSapphire(g gearRecord) int {
	var fields map[string]json.RawMessage
	var id string
	var value int
	if g.Quantity != 1 || json.Unmarshal(g.Properties, &fields) != nil || fields[srd521.InstantSummonsGemKey] != nil ||
		json.Unmarshal(fields["srd521_id"], &id) != nil || id != srd521.InstantSummonsSapphireID || json.Unmarshal(fields["value_gp"], &value) != nil || value < srd521.InstantSummonsMinGP {
		return 0
	}
	return value
}

// markable is the weight of an object that Instant Summons can mark, with the marks it has.
func markable(g gearRecord) (srd521.Pounds, []srd521.InstantSummonsMark, bool) {
	identity := readItemIdentity(g.Properties)
	if g.Quantity != 1 || identity.Unreadable || identity.CoinRecord || identity.Barding != "" {
		return srd521.Pounds{}, nil, false
	}
	weight, err := srd521.CargoWeight(srd521.CargoRecord{Identity: identity.Identity, ListedUnit: identity.Bought, Quantity: g.Quantity})
	if err != nil || weight.Numerator <= 0 || weight.Over(srd521.InstantSummonsMaxPounds) {
		return weight, nil, false
	}
	marks, err := srd521.DecodeSummonsMarks(g.Properties)
	return weight, marks, err == nil && !slices.ContainsFunc(marks, func(m srd521.InstantSummonsMark) bool { return m.Object != g.ID })
}

// marking asks which object Instant Summons marks and how long it is. The character touches
// it and the sapphire while casting.
func (b *sceneBuilder) marking() (*SceneForm, error) {
	gear, err := readGear(b.ctx, b.db, b.campaign.ID, b.pc.ID, b.lock)
	if err != nil {
		return nil, err
	}
	var gems []uuid.UUID
	object := SceneField{ID: "object", Player: true, Label: "The object your character marks", Kind: SceneOne}
	for _, g := range gear {
		if unusedSapphire(g) > 0 {
			gems = append(gems, g.ID)
		}
		weight, marks, ok := markable(g)
		if !ok {
			continue
		}
		detail := weight.String()
		if len(marks) > 0 {
			detail += ", linked to a sapphire already"
		}
		object.Options = append(object.Options, SceneOption{ID: g.ID.String(), Label: g.Name, Detail: detail})
	}
	if len(gems) == 0 || len(object.Options) == 0 || b.fighting() {
		return nil, nil
	}
	inches := SceneField{ID: "inches", Label: "The longest dimension of that object, in inches", Kind: SceneNumber, Min: 1, Max: 1200}
	var now srd521.SummonsTouchRuling
	if readContact(b.pc.Stats, srd521.InstantSummonsRulingKey, &now) && now.Validate(*b.pc.CurrentLocationID) == nil && len(now.Objects) == 1 {
		object.Value, inches.Value = []string{now.Objects[0].Touch.ItemID.String()}, []string{fmt.Sprint(*now.Objects[0].LongestInches)}
	}
	form := &SceneForm{Title: "The object that Instant Summons marks", Fields: []SceneField{object, inches},
		Help: "The character touches one of their objects and a sapphire for the whole casting. The object weighs at most 10 pounds, and its longest dimension is at most 6 feet."}
	b.settle(form, srd521.InstantSummonsRulingKey, "", func(stats []byte) bool {
		var r srd521.SummonsTouchRuling
		return !readContact(stats, srd521.InstantSummonsRulingKey, &r) || r.Validate(*b.pc.CurrentLocationID) != nil
	}, func(v SceneAnswers) (any, error) {
		id, long, always, seconds := uuid.MustParse(v.one("object")), v.number("inches"), true, 660
		touch := func(item uuid.UUID) srd521.SummonsItemTouch {
			return srd521.SummonsItemTouch{ItemID: item, Continuous: &always, Seconds: &seconds}
		}
		r := srd521.SummonsTouchRuling{Profile: "instant-summons-touch-v1", Location: *b.pc.CurrentLocationID, Objects: []srd521.SummonsObjectTouch{{Touch: touch(id), LongestInches: &long}}}
		for _, gem := range gems {
			if gem != id && len(r.Sapphires) < 20 {
				r.Sapphires = append(r.Sapphires, touch(gem))
			}
		}
		if len(r.Sapphires) == 0 {
			return nil, errors.New("The spell needs a sapphire besides the object that it marks.")
		}
		return r, nil
	})
	fact := form.answer
	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		ruling, err := fact(v)
		if err == nil {
			ruling.Text = fmt.Sprintf("The GM ruled that the longest dimension of the %s is %d inches.", labelOf(object.Options, uuid.MustParse(v.one("object"))), v.number("inches"))
		}
		return ruling, err
	}
	return form, nil
}
