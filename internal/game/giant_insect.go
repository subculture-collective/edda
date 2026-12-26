package game

import (
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func init() {
	cohortRules[srd521.GiantInsectSpell] = "A giant centipede, spider or wasp appears within 60 feet while you concentrate, up to 10 minutes. It has AC 11 + the spell's level and 30 Hit Points, with 10 more for each slot level above 4, and it acts right after you. It takes the Dodge action until you order it to attack, which costs no action: giant-insect:attack or giant-insect:dodge. It makes half as many attacks as the spell's level with your spell attack. Poison Jab, reach 10 feet: 1d6 + 3 + the spell's level Piercing damage and 1d4 Poison damage. Web Bolt (spider), at a foe out of its reach within 60 feet: 1d10 + 3 + the spell's level Bludgeoning damage, and the target's Speed is 0 until the spider's next turn. Venomous Spew (centipede), as a Bonus Action after its attacks: a Constitution save, or a foe within 10 feet is Poisoned until the centipede's next turn. The wasp flies. The insect disappears at 0 Hit Points or when the spell ends."
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.GiantInsectSpell)
}

const (
	// insectSpaceKey, in the caster's stats, says where its next giant insect appears.
	insectSpaceKey     = "srd521_insect_space"
	insectSpaceProfile = "srd521-insect-space-v1"
)

// summonSpaceRuling is a ruling on where a summoned creature appears.
type summonSpaceRuling struct {
	Profile    string    `json:"profile"`
	Location   uuid.UUID `json:"location_id"`
	Distance   *int      `json:"distance_feet"`
	Sight      *bool     `json:"line_of_sight"`
	Unoccupied *bool     `json:"unoccupied"`
}

// ReadInsectSpace reads the ruled space at the caster's location, or nil.
func ReadInsectSpace(stats []byte, location *uuid.UUID) *srd521.FamiliarSpace {
	return readSummonSpace(stats, location, insectSpaceKey, insectSpaceProfile)
}

func readSummonSpace(stats []byte, location *uuid.UUID, key, profile string) *srd521.FamiliarSpace {
	var stored map[string]json.RawMessage
	var r summonSpaceRuling
	if location == nil || json.Unmarshal(stats, &stored) != nil || json.Unmarshal(stored[key], &r) != nil ||
		r.Profile != profile || r.Location != *location || r.Distance == nil || r.Sight == nil || r.Unoccupied == nil {
		return nil
	}
	return &srd521.FamiliarSpace{DistanceFeet: *r.Distance, Sight: *r.Sight, Unoccupied: *r.Unoccupied}
}

// insectSpace asks where a giant insect appears.
func (b *sceneBuilder) insectSpace() *SceneForm {
	return b.summonSpace("giant insect", insectSpaceKey, insectSpaceProfile, srd521.GiantInsectRangeFeet, srd521.GiantInsectRangeFeet)
}

// summonSpace asks where a Large summoned creature appears: within feet, or as far as reach
// with Distant Spell.
func (b *sceneBuilder) summonSpace(what, key, profile string, feet, reach int) *SceneForm {
	distance := -1
	if now := readSummonSpace(b.pc.Stats, b.pc.CurrentLocationID, key, profile); now != nil {
		distance = now.DistanceFeet
	}
	form := &SceneForm{Title: "Where your " + what + " appears", Help: fmt.Sprintf("It appears in a Large unoccupied space you can see within %d feet.", feet),
		Fields: []SceneField{feetField(fieldDistance, "Distance to the space, in feet", 0, reach, distance)}}
	if reach > feet {
		form.Help += fmt.Sprintf(" With Distant Spell the space can be up to %d feet away.", reach)
	}
	return b.settle(form, key, "The GM ruled on where the "+what+" can appear.", func(stats []byte) bool {
		s := readSummonSpace(stats, b.pc.CurrentLocationID, key, profile)
		return s == nil || !s.CanAppear(reach)
	}, func(v SceneAnswers) (any, error) {
		return b.fact(profile, space(v.number(fieldDistance))), nil
	})
}

// prepareGiantInsect offers a casting at the ruled space, and returns what blocks it.
func prepareGiantInsect(pc domain.PlayerCharacter, plan *CohortPlan) string {
	return appearsAt(pc, plan, ReadInsectSpace(pc.Stats, pc.CurrentLocationID), srd521.GiantInsectRangeFeet)
}

// appearsAt offers a casting whose Large creature appears at the ruled space within feet, and
// returns what blocks it.
func appearsAt(pc domain.PlayerCharacter, plan *CohortPlan, where *srd521.FamiliarSpace, feet int) string {
	if where == nil || !where.CanAppear(feet) {
		return fmt.Sprintf("%s needs a Large unoccupied space within %d feet that you can see, ruled by the GM.", plan.Spell.Label, feet)
	}
	raw, err := json.Marshal(where)
	if err != nil {
		return err.Error()
	}
	plan.Targets = []CohortTarget{{ID: pc.ID, Kind: "space", Name: "an unoccupied space", Distance: where.DistanceFeet, Raw: raw}}
	return ""
}
