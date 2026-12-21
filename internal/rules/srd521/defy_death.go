package srd521

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

const (
	DefyDeath       = "defy-death"
	DefyDeathSource = subclassCatalogue + "feature/fighter/champion/survivor"
)

func HasDefyDeath(sheet *CharacterSheet) bool {
	return IsChampionFixture(sheet) &&
		slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool {
			return c.ID == DefyDeath && c.SourceID == DefyDeathSource && c.Playable
		})
}

func deathSaveDiceNote(r *ZeroHPReceipt) string {
	switch len(r.DeathSaveDice) {
	case 2:
		return fmt.Sprintf(" %s rolled %d and %d with %s; kept %d.", cmp.Or(strings.Join(r.AdvantageFrom, " and "), "Defy Death"), r.DeathSaveDice[0].Value, r.DeathSaveDice[1].Value, r.DeathSaveMode, r.Die)
	case 1:
		return fmt.Sprintf(" Advantage and Disadvantage cancel; kept %d.", r.Die)
	}
	return ""
}
