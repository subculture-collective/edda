package srd521

import (
	"fmt"
	"slices"
	"strings"
)

const (
	DefyDeath       = "defy-death"
	DefyDeathSource = subclassCatalogue + "feature/fighter/champion/survivor"
)

func HasDefyDeath(sheet *CharacterSheet) bool {
	return IsCreationChoiceFixture(sheet) && strings.HasPrefix(sheet.Scope, "fighter-") &&
		slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool {
			return c.ID == DefyDeath && c.SourceID == DefyDeathSource && c.Playable
		})
}

func deathSaveDiceNote(r *ZeroHPReceipt) string {
	switch len(r.DeathSaveDice) {
	case 2:
		return fmt.Sprintf(" Defy Death rolled %d and %d with %s; kept %d.", r.DeathSaveDice[0].Value, r.DeathSaveDice[1].Value, r.DeathSaveMode, r.Die)
	case 1:
		return fmt.Sprintf(" Advantage and Disadvantage cancel; kept %d.", r.Die)
	}
	return ""
}
