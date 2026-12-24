package game

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestFallLandingPreviewKeepsExistingProne(t *testing.T) {
	cases := []struct {
		name            string
		feet            int
		prone           bool
		soft            string
		want, forbidden string
	}{
		{"short while upright", 9, false, "", "no damage (under 10 feet); you do not fall Prone", "land on your feet"},
		{"short while Prone", 9, true, "", "no damage (under 10 feet); you remain Prone", "land on your feet"},
		{"uncertain damage while upright", 20, false, "", "2d6 Bludgeoning damage; you fall Prone unless you take no damage", "remain Prone"},
		{"damage while Prone", 20, true, "", "2d6 Bludgeoning damage; you remain Prone", "unless you take no damage"},
		{"live Feather Fall while upright", 40, false, "Feather Fall", "land without falling damage; the spell ends for you; you do not fall Prone", "4d6"},
		{"live Feather Fall while Prone", 40, true, "Feather Fall", "land without falling damage; the spell ends for you; you remain Prone", "4d6"},
		{"a worn ring", 300, false, "Ring of Feather Falling", "Ring of Feather Falling: descend 60 feet each round and land without falling damage; you do not fall Prone", "the spell ends"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := fallLandingPreview(c.feet, srd521.FallSolid, 12, c.prone, c.soft)
			if !strings.Contains(got, c.want) || strings.Contains(got, c.forbidden) {
				t.Fatalf("preview: %s", got)
			}
		})
	}
}
