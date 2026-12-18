package srd521

const OilSquareSource = "srd-5.2.1:content/items/oil/variant/standard"
const OilSquarePour = ":oil-space-pour"
const OilSquareIgnite = ":oil-space-ignite"
const OilSquareBurnRounds = 2
const OilSquareFire = 5
const OilSquareFeet = 5

type OilSquareReceipt struct {
	Poured         bool `json:"poured,omitempty"`
	Ignited        bool `json:"ignited,omitempty"`
	EndsRound      int  `json:"ends_round,omitempty"`
	QuantityBefore int  `json:"quantity_before,omitempty"`
	QuantityAfter  int  `json:"quantity_after,omitempty"`
}
type OilSquareDamageReceipt struct {
	Target    string   `json:"target"`
	Trigger   string   `json:"trigger"`
	Fire      int      `json:"fire"`
	Taken     int      `json:"taken"`
	Reason    string   `json:"reason"`
	SourceIDs []string `json:"source_ids"`
}
