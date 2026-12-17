package srd521

import "slices"

// CreationGrant records a fixed proficiency, not a selectable skill. SourceID
// identifies the isolated source instance, not a playable catalogue entry.
// The ordinary ClassOrigin choice rules still apply to all selections.
type CreationGrant struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Source   string `json:"source"`
	SourceID string `json:"source_id"`
}

// Only these synthetic facts are admitted on the isolated first-level build.
// In particular no real background is asserted to grant Perception.
func (g CreationGrant) supported() bool {
	switch g.Source {
	case SkillFromSpecies, SkillFromBackground, SkillFromFeat, SkillFromClass, "language":
	default:
		return false
	}
	if g.SourceID != "isolated/"+g.Source+"/1" {
		return false
	}
	switch g.Kind {
	case "skill":
		return g.ID == "perception" && g.Source != "language"
	case "tool":
		return g.ID == "calligraphers-supplies" && g.Source != "language"
	case "language":
		return g.ID == "elvish" && (g.Source == "language" || g.Source == SkillFromClass)
	}
	return false
}

// projectGrants validates both sides of the one-time creation checkpoint.
// Pending facts are inert. Derive the trained set afresh so removing a source
// never erases a legacy skill or another source's contribution.
func (f *CreationChoiceFixture) projectGrants(b *Build, level int) bool {
	if len(f.PendingGrants)+len(f.Grants) == 0 {
		return true
	}
	if level != 1 || b.Class != "barbarian" {
		return false
	}
	facts := f.Grants
	if f.EquipmentPackage == "" {
		if len(f.Grants) != 0 {
			return false
		}
		facts = f.PendingGrants
	} else if len(f.PendingGrants) != 0 {
		return false
	}
	seen := map[CreationGrant]bool{}
	for _, g := range facts {
		if !g.supported() || seen[g] {
			return false
		}
		seen[g] = true
	}
	b.Skills = slices.Clone(b.Skills)
	for _, g := range f.Grants {
		if g.Kind == "skill" && !slices.Contains(b.Skills, g.ID) {
			b.Skills = append(b.Skills, g.ID)
		}
	}
	return true
}

// WithoutSource returns the surviving facts without mutating saved state.
func (f *CreationChoiceFixture) WithoutSource(instance string) []CreationGrant {
	return slices.DeleteFunc(slices.Clone(f.Grants), func(g CreationGrant) bool { return g.SourceID == instance })
}
