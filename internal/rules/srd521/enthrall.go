package srd521

import "github.com/google/uuid"

const EnthrallSource = prefix + "spells/enthrall"

func EnthrallTerm() Term { return Term{Label: "Enthrall", Value: -10, SourceID: EnthrallSource} }
func ApplyEnthrall(sheet *CharacterSheet) {
	if sheet == nil {
		return
	}
	v, ok := sheet.Skills["perception"]
	if !ok {
		return
	}
	for _, term := range v.Derivation {
		if term.SourceID == EnthrallSource {
			return
		}
	}
	v.Value -= 10
	v.Derivation = append(v.Derivation, EnthrallTerm())
	sheet.Skills["perception"] = v
	sheet.PassivePerception.Value.Value -= 10
	sheet.PassivePerception.Value.Derivation = append(sheet.PassivePerception.Value.Derivation, EnthrallTerm())
}

type EnthrallSaveReceipt struct {
	TargetID  string `json:"target_id"`
	Dice      []int  `json:"dice,omitempty"`
	Success   bool   `json:"success"`
	Automatic bool   `json:"automatic,omitempty"`
}

func validEnthrallRecipients(c *Concentration) bool {
	if c.Choice != "" || len(c.RecipientIDs) > 16 {
		return false
	}
	seen := map[uuid.UUID]bool{}
	for _, raw := range c.RecipientIDs {
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}
