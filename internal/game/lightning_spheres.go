package game

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// LightningSpheres are the spheres that a character has made with a Ring of Shooting Stars:
// Made is how many there were, which sets their damage, and Left how many haven't discharged.
type LightningSpheres struct {
	Cast       uuid.UUID
	Made, Left int
}

// spheresLeft is how many lightning spheres this still has, or 0 for any other magic.
func (m StoryMagic) spheresLeft() int {
	if m.Spell != srd521.LightningSpheresID || m.Told == nil {
		return 0
	}
	return srd521.SpheresMade(m.Choice) - m.Told.Gone
}

// liveSpheres are the character's spheres now, or nil.
func liveSpheres(pc domain.PlayerCharacter, now int) *LightningSpheres {
	for _, m := range StoryMagicOn(pc.Stats, pc.CurrentLocationID, now) {
		if left := m.spheresLeft(); left > 0 {
			return &LightningSpheres{Cast: m.Cast, Made: srd521.SpheresMade(m.Choice), Left: left}
		}
	}
	return nil
}

// line tells the player how many spheres there are and what each does.
func (s *LightningSpheres) line() string {
	return fmt.Sprintf("You have %s left. Each deals %s damage.", srd521.CountOf("sphere", s.Left), srd521.SphereDamage(s.Made).Words())
}
