package srd521

import (
	"fmt"
	"slices"
	"strings"
)

const (
	HeroicRally       = "heroic-rally"
	heroicRallyBase   = 5
	heroicRallySource = subclassCatalogue + "feature/fighter/champion/survivor"
)

type HeroicRallyReceipt struct {
	RulesVersion string       `json:"rules_version"`
	Kind         string       `json:"kind"`
	Turn         TurnIdentity `json:"turn"`
	HPBefore     int          `json:"hp_before"`
	HPAfter      int          `json:"hp_after"`
	Constitution int          `json:"constitution_modifier"`
	MaxHP        int          `json:"max_hp"`
	Reason       string       `json:"reason"`
	SourceIDs    []string     `json:"source_ids"`
}

func HasHeroicRally(sheet *CharacterSheet) bool {
	return IsCreationChoiceFixture(sheet) && strings.HasPrefix(sheet.Scope, "fighter-") &&
		slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool {
			return c.ID == HeroicRally && c.SourceID == heroicRallySource && c.Playable
		})
}

// ResolveHeroicRally is passive on the supplied authoritative own-turn start.
// At zero HP it does not replace or follow a Death Saving Throw.
func ResolveHeroicRally(sheet *CharacterSheet, turn TurnIdentity) *HeroicRallyReceipt {
	if !HasHeroicRally(sheet) || !turn.Valid() {
		return nil
	}
	hp, maxHP := sheet.HP.Value, sheet.MaxHP.Value
	if hp <= 0 || hp > maxHP/2 {
		return nil
	}
	con := sheet.Abilities["constitution"].Modifier.Value
	after := min(maxHP, hp+max(0, heroicRallyBase+con))
	if after <= hp {
		return nil
	}
	return &HeroicRallyReceipt{RulesVersion: sheet.RulesVersion, Kind: HeroicRally, Turn: turn, HPBefore: hp, HPAfter: after, Constitution: con, MaxHP: maxHP,
		Reason: fmt.Sprintf("Heroic Rally restores %d Hit Points at the start of your turn (%d to %d).", after-hp, hp, after), SourceIDs: []string{heroicRallySource, prefix + "rules-glossary/bloodied"}}
}
