package combat

import (
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Notice is what an enemy makes of one of the player's illusions in a fight
// (srd521.FoesNotice). The storyteller decides it, and the enemy acts on it on its turn.
type Notice struct {
	Cast  uuid.UUID `json:"cast_id"`
	Spell string    `json:"spell"`
	Foe   uuid.UUID `json:"creature_id"`
	// DC is the caster's spell save DC, against which the enemy examines the illusion.
	DC int `json:"dc"`
	// Does is what it will do, or "" once it has done it.
	Does string `json:"does,omitempty"`
}

// Notice sets what an enemy makes of an illusion. What it did before about the same one
// no longer counts.
func (e *Encounter) Notice(n Notice) {
	e.Notices = slices.DeleteFunc(slices.Clone(e.Notices), func(o Notice) bool { return o.Cast == n.Cast && o.Foe == n.Foe })
	if n.Does != srd521.NoticeIgnores {
		e.Notices = append(e.Notices, n)
	}
}

// NoticeOf is the illusion that an enemy will act on this turn, or nil.
func (e *Encounter) NoticeOf(foe uuid.UUID) *Notice {
	if i := slices.IndexFunc(e.Notices, func(n Notice) bool { return n.Foe == foe && n.Does != "" }); i >= 0 {
		return &e.Notices[i]
	}
	return nil
}

// Noticed reports an enemy that has acted on an illusion as it is now.
func (e *Encounter) Noticed(cast, foe uuid.UUID) bool {
	return slices.ContainsFunc(e.Notices, func(n Notice) bool { return n.Cast == cast && n.Foe == foe && n.Does == "" })
}

// ForgetNotices drops what enemies make of an illusion that is over, or that has changed.
func (e *Encounter) ForgetNotices(cast uuid.UUID) {
	e.Notices = slices.DeleteFunc(slices.Clone(e.Notices), func(n Notice) bool { return n.Cast == cast })
}
