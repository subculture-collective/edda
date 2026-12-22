package srd521

import (
	"encoding/json"
	"fmt"
)

// Burst of Ingenuity is the Sphinx of Wonder's Reaction: twice a day it adds 2
// to an ability check or saving throw made within 30 feet of it. Edda offers
// it for the Warlock's own rolls, chosen before the dice.
const (
	// BurstEntry names the choice on an ability check or saving throw preview,
	// and BurstSuffix follows a declared effect's ID on a declared save.
	BurstEntry  = "burst-of-ingenuity"
	BurstSuffix = ":" + BurstEntry
	BurstBonus  = 2
	BurstUses   = 2
	BurstFeet   = 30
	// BurstKey is the familiar's record of the uses it has spent.
	BurstKey    = "srd521_burst"
	burstSource = "srd-5.2.1:content/monsters/sphinx-of-wonder"
)

type burstRecord struct {
	SpentAt []int `json:"spent_at"`
}

// BurstOutstanding returns the times of the uses that have not come back. A use
// returns only when the sphinx itself completes a Long Rest after it. rest is
// the creature's own Long Rest record. An unreadable record is an error, so no
// use is offered.
func BurstOutstanding(spent, rest []byte, now int) ([]int, error) {
	var record burstRecord
	if len(spent) > 0 {
		if err := json.Unmarshal(spent, &record); err != nil {
			return nil, fmt.Errorf("unreadable Burst of Ingenuity record")
		}
	}
	var long struct {
		CompletedAt int `json:"completed_at"`
	}
	if len(rest) > 0 && json.Unmarshal(rest, &long) != nil {
		return nil, fmt.Errorf("unreadable creature rest record")
	}
	out := []int{}
	for _, at := range record.SpentAt {
		if !CreatureDailyRecovered(at, long.CompletedAt, now) {
			out = append(out, at)
		}
	}
	return out, nil
}

// SpendBurst records one more use at now.
func SpendBurst(outstanding []int, now int) ([]byte, error) {
	if len(outstanding) >= BurstUses {
		return nil, fmt.Errorf("both daily uses of Burst of Ingenuity are spent")
	}
	return json.Marshal(burstRecord{SpentAt: append(append([]int{}, outstanding...), now)})
}
