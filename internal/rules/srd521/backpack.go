package srd521

import "fmt"

const BackpackIdentity = "srd-5.2.1:content/items/backpack/variant/standard"
const BackpackStore = "backpack-store"
const BackpackContentsKey = "srd521_backpack_contents"
const BackpackVolumeKey = "srd521_backpack_volumes"
const BackpackWeightLimit = 30
const BackpackVolumeLimit = 1000

type BackpackContentMeasure struct {
	Weight          Pounds
	VolumeMilliCuFt int64
}

func BackpackCapacity(items []BackpackContentMeasure) (Pounds, int64, error) {
	total := WholePounds(0)
	var volume int64
	for _, item := range items {
		if item.Weight.Denominator <= 0 || item.Weight.Numerator < 0 || item.VolumeMilliCuFt <= 0 || item.VolumeMilliCuFt > 1000000000000 {
			return total, volume, fmt.Errorf("Unknown or excessive contents weight/volume.")
		}
		total = total.Add(item.Weight)
		volume += item.VolumeMilliCuFt
		if total.Over(BackpackWeightLimit) {
			return total, volume, fmt.Errorf("Backpack contents exceed 30 lb.")
		}
		if volume > BackpackVolumeLimit {
			return total, volume, fmt.Errorf("Backpack contents exceed 1 cubic foot.")
		}
	}
	return total, volume, nil
}

type BackpackReceipt struct {
	RulesVersion string   `json:"rules_version"`
	Kind         string   `json:"kind"`
	Reason       string   `json:"reason"`
	Count        int      `json:"count"`
	SourceIDs    []string `json:"source_ids"`
}
