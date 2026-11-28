package srd521

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"slices"
)

// The optional creation trinket (SRD 5.2.1 PDF pp. 26-27; adapted, see
// Attribution): when making a character, the player may roll once on the
// Trinkets table to gain one Tiny trinket. A row is an inventory identity with
// its description. No row has a mechanic, price, weight or magic. The GM's use
// of the table for rooms and pockets is not handled here.

//go:embed trinkets.json
var trinketsJSON []byte

const (
	// TrinketSourceID is the table's source.
	TrinketSourceID = prefix + "character/trinkets"
	// TrinketSourcePin is the SHA-256 of the PDF the rows were read from. A
	// saved roll from another source cannot be granted.
	TrinketSourcePin = "8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87"
	// TrinketSize is every trinket's size.
	TrinketSize = "Tiny"

	trinketCatalogueIssue = 2093
	// trinketChoiceRoll is the one row whose player chooses a detail.
	trinketChoiceRoll = 47
)

// Trinket is one row. Roll is the d100 result, with the printed 00 read as 100.
type Trinket struct {
	ID          string   `json:"id"`
	Roll        int      `json:"roll"`
	Printed     string   `json:"printed"`
	Page        int      `json:"page"`
	Description string   `json:"description"`
	Choices     []string `json:"choices,omitempty"`
}

type trinketCatalogue struct {
	Issue  int `json:"catalogue_issue"`
	Source struct {
		Version     string `json:"version"`
		SHA256      string `json:"sha256"`
		Pages       []int  `json:"pages"`
		License     string `json:"license"`
		Attribution string `json:"attribution"`
		Adaptation  string `json:"adaptation"`
	} `json:"source"`
	Rows []Trinket `json:"rows"`
}

// decodeTrinkets refuses any other field, so a row can't carry a price, weight
// or effect, and any table that is not rows 01 to 00 in order.
func decodeTrinkets(data []byte) ([]Trinket, error) {
	var c trinketCatalogue
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&c); err != nil {
		return nil, fmt.Errorf("decode Trinkets table: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("Trinkets table must contain one JSON object")
	}
	if c.Issue != trinketCatalogueIssue || c.Source.Version != "5.2.1" || c.Source.SHA256 != TrinketSourcePin || !slices.Equal(c.Source.Pages, []int{26, 27}) || c.Source.License != "CC-BY-4.0" || c.Source.Attribution != Attribution || c.Source.Adaptation == "" || len(c.Rows) != 100 {
		return nil, fmt.Errorf("Trinkets table source or row count is wrong")
	}
	for i, row := range c.Rows {
		roll := i + 1
		printed := fmt.Sprintf("%02d", roll%100)
		if row.Roll != roll || row.Printed != printed || row.ID != prefix+"trinkets/"+printed || row.Description == "" || (row.Page != 26 && row.Page != 27) {
			return nil, fmt.Errorf("Trinkets row %s is wrong", printed)
		}
		var want []string
		if roll == trinketChoiceRoll {
			want = []string{"liquid", "sand", "spiders", "broken glass"}
		}
		if !slices.Equal(row.Choices, want) {
			return nil, fmt.Errorf("Trinkets row %s has the wrong choices", printed)
		}
	}
	return c.Rows, nil
}

// TrinketForRoll returns the row for a saved d100 result of 1 to 100.
func TrinketForRoll(roll int) (Trinket, error) {
	if roll < 1 || roll > 100 {
		return Trinket{}, fmt.Errorf("a Trinkets roll is 1 to 100")
	}
	rows, err := decodeTrinkets(trinketsJSON)
	if err != nil {
		return Trinket{}, err
	}
	return rows[roll-1], nil
}

// RollTrinket rolls the d100 once.
func RollTrinket(dice Dice) (Trinket, error) {
	if dice == nil {
		return Trinket{}, fmt.Errorf("dice source required")
	}
	return TrinketForRoll(dice.Intn(100) + 1)
}

// ValidateChoice requires one of the row's listed choices where the row has
// them, and none anywhere else.
func (t Trinket) ValidateChoice(choice string) error {
	if len(t.Choices) == 0 {
		if choice != "" {
			return fmt.Errorf("this trinket has no choice")
		}
		return nil
	}
	if !slices.Contains(t.Choices, choice) {
		return fmt.Errorf("choose what the can sounds like it holds: liquid, sand, spiders or broken glass")
	}
	return nil
}

// TrinketReceipt records one saved roll and, once granted, its choice.
type TrinketReceipt struct {
	RulesVersion string   `json:"rules_version"`
	Die          int      `json:"die"`
	Printed      string   `json:"printed"`
	ID           string   `json:"id"`
	Description  string   `json:"description"`
	Size         string   `json:"size"`
	Choices      []string `json:"choices,omitempty"`
	Choice       string   `json:"choice,omitempty"`
	SourceIDs    []string `json:"source_ids"`
}

// Receipt describes the row as saved; choice is empty until the grant.
func (t Trinket) Receipt(choice string) TrinketReceipt {
	return TrinketReceipt{RulesVersion: "srd-5.2.1", Die: t.Roll, Printed: t.Printed, ID: t.ID, Description: t.Description, Size: TrinketSize, Choices: t.Choices, Choice: choice, SourceIDs: []string{TrinketSourceID, t.ID}}
}
