package srd521

import "fmt"

// SRD 5.2.1 p.178 Carrying Capacity, exact pounds, not animal Cargo or
// the distinct drag/lift/push threshold.
const PCCarrySource = "srd-5.2.1:content/rules-glossary/carrying-capacity"

func CreatureCarryCapacity(strength int, size string) (Pounds, error) {
	if strength < 1 || strength > 30 {
		return Pounds{}, fmt.Errorf("unknown Strength score")
	}
	twice := map[string]int64{"tiny": 15, "small": 30, "medium": 30, "large": 60, "huge": 120, "gargantuan": 240}[size]
	if twice == 0 {
		return Pounds{}, fmt.Errorf("unknown creature size")
	}
	return reducePounds(int64(strength)*twice, 2), nil
}
func (p Pounds) GreaterThan(q Pounds) bool {
	p, q = p.normal(), q.normal()
	return p.Numerator*q.Denominator > q.Numerator*p.Denominator
}
func CoinWeight(coins Coins) Pounds { n, d := coins.WeightPounds(); return reducePounds(n, d) }

type ForageReceipt struct {
	RationsGranted int `json:"rations_granted"`
}
