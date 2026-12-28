package combat

import (
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Aura is the player's Aura of Protection in a fight: how far it reaches, in feet, and
// what it adds to a saving throw.
type Aura struct {
	Feet  int `json:"feet"`
	Bonus int `json:"bonus"`
}

// AuraOn is the player's Aura of Protection when it covers ally id, or nil. The Paladin's
// own saving throws take the aura from its sheet.
func (e *Encounter) AuraOn(id uuid.UUID) *Aura {
	if e == nil || !e.IsAlly(id) {
		return nil
	}
	paladin := e.player()
	if paladin == nil || paladin.Aura == nil || !e.inAura(id, paladin.Aura.Feet) {
		return nil
	}
	return paladin.Aura
}

// GlowOn is the light of the player's planted Rod of Alertness when ally id is in it, or
// nil. The player's own numbers have it from the sheet.
func (e *Encounter) GlowOn(id uuid.UUID) *Aura {
	if e == nil || !e.IsAlly(id) || e.Away(id) {
		return nil
	}
	player := e.player()
	if player == nil || player.Glow == nil {
		return nil
	}
	if distance := e.DistanceTo(id); distance < 0 || distance > player.Glow.Feet {
		return nil
	}
	return player.Glow
}

// Shine puts the player in the light of a planted Rod of Alertness, or takes it away.
func (e *Encounter) Shine(on bool) {
	player := e.player()
	if player == nil {
		return
	}
	player.Glow = nil
	if on {
		player.Glow = &Aura{Feet: srd521.GlowFeet, Bonus: srd521.GlowBonus}
	}
}

// AuraWards reports an ally that the player's Aura of Courage or Aura of Devotion makes
// immune to condition. Both cover whoever is in the Aura of Protection.
func (e *Encounter) AuraWards(id uuid.UUID, condition string) bool {
	if e.AuraOn(id) == nil {
		return false
	}
	paladin := e.player()
	return paladin.Courage && condition == srd521.ConditionFrightened || paladin.Devotion && condition == srd521.ConditionCharmed
}

// inAura reports a creature that an aura of the Paladin covers: the Paladin, or a living
// ally that stands within feet of it with nothing solid between them. A distance nobody
// has ruled on is outside it. The aura covers no one while its Paladin is Incapacitated.
func (e *Encounter) inAura(id uuid.UUID, feet int) bool {
	paladin := e.player()
	if paladin == nil || paladin.IsIncapacitated() || e.Away(paladin.ID) {
		return false
	}
	if id == paladin.ID {
		return true
	}
	if !e.IsAlly(id) || e.Away(id) || e.Parted(paladin.ID, id) || e.SpaceOf(id) != nil && e.SpaceOf(id).Cover == "total" {
		return false
	}
	distance := e.DistanceTo(id)
	return distance >= 0 && distance <= feet
}
