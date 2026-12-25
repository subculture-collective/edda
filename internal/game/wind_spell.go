package game

import (
	"strconv"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func init() {
	cohortRules[srd521.GustOfWindSpell] = "A Line of strong wind 60 feet long and 10 feet wide blasts from you while you concentrate, up to 1 minute. Each creature in it makes a Strength saving throw or is pushed 15 feet away from you. A creature that ends its turn in the Line saves again, and moving closer to you there costs 2 feet of movement for every foot. The wind disperses gas and vapor and puts out candles and other unprotected flames; a protected flame, such as a lantern's, has a 50 percent chance to go out. On your later turns a Bonus Action turns the wind in another direction: gust-of-wind:turn-gust."
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.GustOfWindSpell)
}

const (
	fieldFlames = "protected_flames"
	// mostFlames is the largest number of protected flames that a ruling can state.
	mostFlames = 20
)

// gustFlames adds the question about the protected flames in the Line.
func gustFlames(form *SceneForm, r AreaRuling) {
	f := SceneField{ID: fieldFlames, Label: "Lanterns and other protected flames in the Line (each has a 50 percent chance to go out)", Kind: SceneNumber, Max: mostFlames, Value: []string{"0"}}
	if r.Flames != nil {
		f.Value = []string{strconv.Itoa(*r.Flames)}
	}
	form.Fields = append(form.Fields, f)
}
