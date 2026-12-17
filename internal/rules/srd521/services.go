package srd521

import "errors"

// SRD 5.2.1 p.102. Rates are copper pieces; no rounding or exchange.
const ServicesSource = "srd-5.2.1:equipment/services"

func HirelingPrice(kind string, proficient bool, units, rate int64) (int64, error) {
	var minimum int64
	switch {
	case kind == "skilled" && proficient:
		minimum = 2 * GoldValueCP
	case kind == "untrained" && !proficient:
		minimum = 2 * SilverValueCP
	case kind == "messenger" && !proficient:
		minimum = 2 * CopperValueCP
	default:
		return 0, errors.New("choose a hireling row matching the work")
	}
	if units < 1 || rate < minimum || units > MaxCoinPriceCP/rate {
		return 0, errors.New("invalid whole units or hireling rate")
	}
	return units * rate, nil
}

// SpellServicePrice is a quote only. Even an unconsumed costly component
// is added once. A higher slot is not a listed service.
func SpellServicePrice(settlement string, level, slot int, componentCP int64) (int64, error) {
	prices := [...]int64{30, 50, 200, 300, 2000, 2000, 20000, 20000, 20000, 100000}
	limit, ok := map[string]int{"village": 2, "town": 5, "city": 9}[settlement]
	if !ok || level < 0 || level > limit || slot != level {
		return 0, errors.New("no listed service in this settlement at this level")
	}
	base := prices[level] * GoldValueCP
	if componentCP < 0 || componentCP > MaxCoinPriceCP-base {
		return 0, errors.New("invalid component value")
	}
	return base + componentCP, nil
}
