package srd521

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// Source predicate execution (SRD 5.2.1 PDF pp. 64-70; adapted, see
// Attribution). The character catalogue stores each prerequisite as an opaque
// predicate: a key, record operands and integer parameters. Edda executes
// exactly one family, the class-level predicate
// "srd-5.2.1:mechanic/<class>/<subclass>/class-level" with a minimum-level
// parameter, against the class level of an admitted isolated class fixture.
// Any other key, an unknown class record, a minimum outside 1 to 20 or a sheet
// that is not that fixture is an error, never a pass. A catalogue's readiness
// label grants nothing.

//go:embed testdata/character-draconic.json
var draconicCatalogueJSON []byte

// ClassStanding is the authoritative class level a predicate runs against.
type ClassStanding struct {
	Class string
	// Level is the level in Class alone, never the total character level.
	Level int
}

// StandingOf reads the class standing of an isolated class feature fixture
// sheet. It fails for any other sheet, so a forged or catalogue-only
// entitlement has no standing.
func StandingOf(sheet *CharacterSheet, b *Build) (ClassStanding, error) {
	if !IsClassFeatureFixture(sheet) || b == nil || b.Features == nil || !b.Features.Entitled || b.Features.Profile != FeatureFixtureProfile {
		return ClassStanding{}, fmt.Errorf("this character has no class record")
	}
	_, level := hitDiceResource(sheet)
	if level < 1 || level > 20 {
		return ClassStanding{}, fmt.Errorf("class level out of range")
	}
	return ClassStanding{Class: b.Class, Level: level}, nil
}

// ExecuteRequirement runs one class-level predicate. It reports whether the
// standing meets the minimum, and an error for anything it does not execute.
func ExecuteRequirement(req *CharacterRequirement, standing ClassStanding) (bool, error) {
	if req == nil {
		return false, fmt.Errorf("no requirement")
	}
	key, ok := strings.CutPrefix(req.Key, "srd-5.2.1:mechanic/")
	parts := strings.Split(key, "/")
	if !ok || len(parts) != 3 || parts[0] != standing.Class || parts[2] != "class-level" || !isFixtureClass(standing.Class) {
		return false, fmt.Errorf("unknown requirement %q", req.Key)
	}
	if !slices.Equal(req.RecordRefs, []string{"srd-5.2.1:character/class/" + standing.Class}) || len(req.Parameters) != 1 {
		return false, fmt.Errorf("requirement %q has unknown operands", req.Key)
	}
	minimum, ok := req.Parameters["minimum-level"]
	if !ok || minimum < 1 || minimum > 20 || standing.Level < 1 || standing.Level > 20 {
		return false, fmt.Errorf("requirement %q has an invalid level", req.Key)
	}
	return standing.Level >= minimum, nil
}

func isFixtureClass(class string) bool { return featureFixtureLevels[class] != nil }

// draconicFeatures are the Draconic Sorcery features in catalogue order, each
// with the class-level predicates its prerequisites state.
type draconicFeature struct {
	id, name string
	requires []CharacterRequirement
}

var draconicFeatures = sync.OnceValues(func() ([]draconicFeature, error) {
	return catalogueClassLevelFeatures(draconicCatalogueJSON, "srd-5.2.1:character/feature/sorcerer/draconic-sorcery/")
})

// catalogueClassLevelFeatures lists the features of one subclass catalogue, in
// catalogue order, with the class-level predicates their prerequisites state.
func catalogueClassLevelFeatures(raw []byte, base string) ([]draconicFeature, error) {
	catalogue, err := DecodeCharacterCatalogue(strings.NewReader(string(raw)))
	if err != nil {
		return nil, err
	}
	byID := map[string]CharacterRecord{}
	for _, r := range catalogue.Records {
		byID[r.ID] = r
	}
	var out []draconicFeature
	for _, r := range catalogue.Records {
		id, isFeature := strings.CutPrefix(r.ID, base)
		if !isFeature || r.Kind != "feature" {
			continue
		}
		feature := draconicFeature{id: id, name: r.Name}
		for _, ref := range r.PrerequisiteRefs {
			// Only the class-level predicates run here; the others describe
			// effects, which stay unavailable.
			if p := byID[ref]; p.Requirement != nil && strings.HasSuffix(p.Requirement.Key, "/class-level") {
				feature.requires = append(feature.requires, *p.Requirement)
			}
		}
		if len(feature.requires) == 0 {
			return nil, fmt.Errorf("subclass feature %s has no class-level predicate", id)
		}
		out = append(out, feature)
	}
	return out, nil
}

// DraconicGrants returns the Draconic Sorcery features the standing reaches,
// by running the catalogue's class-level predicates. A standing that is not a
// Sorcerer, or whose subclass is not Draconic Sorcery, gets none.
func DraconicGrants(standing ClassStanding, subclass string) ([]SubclassFeature, error) {
	if standing.Class != "sorcerer" || subclass != DraconicSorcery {
		return nil, nil
	}
	features, err := draconicFeatures()
	if err != nil {
		return nil, err
	}
	var granted []SubclassFeature
	for _, f := range features {
		met := true
		for _, req := range f.requires {
			ok, err := ExecuteRequirement(&req, standing)
			if err != nil {
				return nil, err
			}
			met = met && ok
		}
		if met {
			granted = append(granted, SubclassFeature{ID: f.id, Name: f.name, Level: req0(f.requires)})
		}
	}
	return granted, nil
}

func req0(reqs []CharacterRequirement) int { return reqs[0].Parameters["minimum-level"] }
