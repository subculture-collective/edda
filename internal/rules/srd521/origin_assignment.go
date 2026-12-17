package srd521

import (
	"errors"
	"fmt"
	"slices"
)

// Rebuild every available next step from the saved prefix. Only the final
// adjustment changes the sheet. Equal dice totals occupy separate slots.
func (o OriginRecord) assignments() (map[string]OriginRecord, error) {
	next := map[string]OriginRecord{}
	invalid := errors.New("invalid origin assignment")
	var pool []int
	switch o.Method {
	case "":
		if len(o.Assigned) != 0 || len(o.Adjustment) != 0 || len(o.Rolls) != 0 {
			return nil, invalid
		}
		for _, method := range []string{"standard", "point-cost"} {
			n := o
			n.Method = method
			next["method-"+method] = n
		}
		return next, nil
	case "standard":
		pool = []int{15, 14, 13, 12, 10, 8}
	case "point-cost":
	case "random":
		var err error
		pool, err = RolledScores(o.Rolls)
		if err != nil {
			return nil, err
		}
	default:
		return nil, invalid
	}
	if o.Method != "random" && len(o.Rolls) > 0 || len(o.Assigned) > 6 {
		return nil, invalid
	}
	remaining := 27
	for _, score := range o.Assigned {
		if o.Method == "point-cost" {
			if score < 8 || score > 15 {
				return nil, invalid
			}
			remaining -= pointCosts[score-8]
			if remaining < 0 {
				return nil, invalid
			}
		} else {
			i := slices.Index(pool, score)
			if i < 0 {
				return nil, invalid
			}
			pool = slices.Delete(pool, i, i+1)
		}
	}
	if len(o.Assigned) < 6 {
		if len(o.Adjustment) > 0 {
			return nil, invalid
		}
		if o.Method == "point-cost" {
			for i, cost := range pointCosts {
				if cost <= remaining {
					pool = append(pool, i+8)
				}
			}
		}
		for _, score := range pool {
			n := o
			n.Assigned = append(slices.Clone(o.Assigned), score)
			next[fmt.Sprintf("assign-%s-%d", abilityNames[len(o.Assigned)], score)] = n
		}
		return next, nil
	}
	if len(o.Adjustment) > 0 {
		_, err := o.FinalScores()
		return next, err
	}
	names := backgroundAbilities[o.Background]
	for _, a := range names {
		for _, b := range names {
			if a == b {
				continue
			}
			n := o
			n.Adjustment = map[string]int{a: 2, b: 1}
			next["increase-"+a+"-2-"+b+"-1"] = n
		}
	}
	o.Adjustment = map[string]int{names[0]: 1, names[1]: 1, names[2]: 1}
	next["increase-all-three"] = o
	return next, nil
}

func (o OriginRecord) FinalScores() (map[string]int, error) {
	if len(o.Assigned) != 6 {
		return nil, errors.New("incomplete ability assignment")
	}
	a := AbilityRecord{Method: o.Method, Rolls: o.Rolls, Background: o.Background, Base: map[string]int{}, Increases: o.Adjustment}
	for i, name := range abilityNames {
		a.Base[name] = o.Assigned[i]
	}
	return a.Scores()
}
