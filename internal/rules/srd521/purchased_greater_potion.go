package srd521

import "fmt"

const GreaterPotionIdentity = "srd-5.2.1:content/items/potion-of-healing/variant/greater"
const GreaterPotionName = "Potion of Healing (greater)"

type GreaterPotionReceipt struct {
	Dice    [4]int `json:"dice"`
	Bonus   int    `json:"bonus"`
	Rolled  int    `json:"rolled_healing"`
	Healing int    `json:"healing"`
	Before  int    `json:"hp_before"`
	After   int    `json:"hp_after"`
}

func ResolveGreaterPotionSelf(hp, maxHP int, dice Dice) (*GreaterPotionReceipt, error) {
	if hp <= 0 || hp >= maxHP || dice == nil {
		return nil, fmt.Errorf("a conscious injured drinker and dice are required")
	}
	r := &GreaterPotionReceipt{Bonus: 4, Rolled: 4, Before: hp}
	for i := range r.Dice {
		face := dice.Intn(4)
		if face < 0 || face >= 4 {
			return nil, fmt.Errorf("invalid d4")
		}
		r.Dice[i] = face + 1
		r.Rolled += face + 1
	}
	r.Healing = min(r.Rolled, maxHP-hp)
	r.After = hp + r.Healing
	return r, nil
}
