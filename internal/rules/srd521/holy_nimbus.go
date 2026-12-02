package srd521

import "fmt"

// Holy Nimbus (SRD 5.2.1 PDF p. 57; adapted, see Attribution) on the isolated
// Oath of Devotion Paladin of level 20. As a Bonus Action the Paladin imbues
// its Aura of Protection with holy power for 10 minutes, or until it ends the
// nimbus with no action. It has one use between Long Rests; expending one
// level 5 spell slot, with no action, restores it. While the nimbus lasts and
// the aura is active, an enemy that starts its turn in the aura takes Radiant
// damage equal to the Paladin's Charisma modifier plus Proficiency Bonus, and
// the aura's Bright Light is sunlight (not played). Holy Ward gives the
// Paladin Advantage on saving throws forced by a Fiend or an Undead (#882).
const (
	FeatureHolyNimbus = "holy-nimbus"

	HolyNimbusLevel   = 20
	HolyNimbusSeconds = 600
	// HolyNimbusSlotLevel is the spell slot level that restores the use.
	HolyNimbusSlotLevel = 5

	HolyNimbusDismissEntry = "dismiss"
	HolyNimbusRestoreEntry = "restore"

	holyNimbusSource = subclassCatalogue + "feature/paladin/oath-of-devotion/holy-nimbus"
)

// HolyNimbusReceipt records one manifestation, ending or restoration.
type HolyNimbusReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	// Entry is "", "dismiss" or "restore".
	Entry string `json:"entry"`
	// StartedAt and EndsAt are campaign seconds; EndsAt is 0 once dismissed.
	StartedAt int `json:"started_at,omitempty"`
	EndsAt    int `json:"ends_at,omitempty"`
	// SlotSpent is the level of the slot a restoration expended.
	SlotSpent int      `json:"slot_spent,omitempty"`
	SourceIDs []string `json:"source_ids"`
}

// hasHolyNimbus reports an entitled Oath of Devotion Paladin of level 20.
func hasHolyNimbus(b *Build, sheet *CharacterSheet) bool {
	return b != nil && b.Features != nil && b.Class == "paladin" && b.Features.Subclass == OathOfDevotion && HasFeature(sheet, FeatureHolyNimbus) && PaladinLevel(sheet) >= HolyNimbusLevel
}

// HolyNimbusActiveUntil is the campaign second the nimbus ends, while it still
// shines at now.
func HolyNimbusActiveUntil(b *Build, now int) (int, bool) {
	if b == nil || b.Features == nil || b.Features.HolyNimbusUntil == nil || *b.Features.HolyNimbusUntil <= now {
		return 0, false
	}
	return *b.Features.HolyNimbusUntil, true
}

// HolyNimbusDamage is the Radiant damage an enemy takes as its turn starts in
// the aura: Charisma modifier plus Proficiency Bonus, never below 0.
func HolyNimbusDamage(sheet *CharacterSheet) int {
	return max(0, sheet.Abilities["charisma"].Modifier.Value+sheet.Proficiency.Value)
}

// HolyNimbusReason names why the entry cannot be used at campaign second now,
// or "". The caller checks the Bonus Action a manifestation takes.
func HolyNimbusReason(b *Build, sheet *CharacterSheet, now int, entry string) string {
	if !hasHolyNimbus(b, sheet) {
		return "Holy Nimbus needs an Oath of Devotion Paladin of level 20."
	}
	_, active := HolyNimbusActiveUntil(b, now)
	left, _ := resourceUses(sheet, FeatureHolyNimbus)
	switch entry {
	case "":
		switch {
		case active:
			return "Your Holy Nimbus already shines."
		case left < 1:
			return "No Holy Nimbus use remains; a Long Rest or a level 5 spell slot restores it."
		}
	case HolyNimbusDismissEntry:
		if !active {
			return "You have no Holy Nimbus to end."
		}
	case HolyNimbusRestoreEntry:
		slots, _ := resourceUses(sheet, fmt.Sprintf("spell-slot-%d", HolyNimbusSlotLevel))
		switch {
		case b.Features.HolyNimbusSpent != 1:
			return "Your Holy Nimbus use is not spent."
		case slots < 1:
			return "Restoring Holy Nimbus expends a level 5 spell slot and you have none."
		}
	default:
		return "Choose to manifest, end or restore Holy Nimbus."
	}
	return ""
}

// UseHolyNimbus manifests, ends or restores the nimbus. A manifestation spends
// the use and the Bonus Action the caller spent; ending takes no action and
// keeps the use spent; restoring expends one level 5 slot, takes no action and
// gives the use back. It changes only b.
func UseHolyNimbus(b *Build, sheet *CharacterSheet, now int, entry string) (*HolyNimbusReceipt, error) {
	if reason := HolyNimbusReason(b, sheet, now, entry); reason != "" {
		return nil, fmt.Errorf("Holy Nimbus unavailable: %s", reason)
	}
	r := &HolyNimbusReceipt{RulesVersion: "srd-5.2.1", Kind: FeatureHolyNimbus, Entry: entry, SourceIDs: []string{holyNimbusSource}}
	f := b.Features
	switch entry {
	case "":
		end := now + HolyNimbusSeconds
		f.HolyNimbusSpent, f.HolyNimbusUntil = 1, &end
		r.StartedAt, r.EndsAt = now, end
	case HolyNimbusDismissEntry:
		f.HolyNimbusUntil = nil
	case HolyNimbusRestoreEntry:
		for len(f.SlotsSpent) < 9 {
			f.SlotsSpent = append(f.SlotsSpent, 0)
		}
		f.SlotsSpent[HolyNimbusSlotLevel-1]++
		f.HolyNimbusSpent = 0
		r.SlotSpent = HolyNimbusSlotLevel
	}
	return r, nil
}

// validateHolyNimbus rejects saved state only the level 20 Oath of Devotion
// Paladin can have.
func validateHolyNimbus(class string, level int, f *FeatureFixture) error {
	if (f.HolyNimbusSpent != 0 || f.HolyNimbusUntil != nil) && (class != "paladin" || f.Subclass != OathOfDevotion || level < HolyNimbusLevel) {
		return fmt.Errorf("Holy Nimbus needs an Oath of Devotion Paladin of level %d", HolyNimbusLevel)
	}
	return nil
}

// ProjectHolyNimbus lists a shining nimbus on the sheet.
func ProjectHolyNimbus(sheet *CharacterSheet, b *Build, now int) {
	if end, active := HolyNimbusActiveUntil(b, now); active && hasHolyNimbus(b, sheet) {
		sheet.Capabilities = append(sheet.Capabilities, Capability{"holy-nimbus-active", fmt.Sprintf("Holy Nimbus shines until campaign second %d (%d seconds left)", end, end-now), holyNimbusSource, false})
	}
}
