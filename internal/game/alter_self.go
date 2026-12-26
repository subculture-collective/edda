package game

import (
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func prepareAlterSelf(pc domain.PlayerCharacter, plan *CohortPlan, now int, self CohortTarget) string {
	form := plan.Choice
	if next, changing := srd521.AlterSelfChange(form); changing {
		if ActiveAlterSelf(pc.Stats, pc.ID, now) == nil {
			return "Changing form requires your own active Alter Self."
		}
		form = next
	}
	if form == srd521.AlterSelfAppearance {
		var ruling srd521.AlterSelfAppearanceRuling
		if !readContact(pc.Stats, srd521.AlterSelfAppearanceRulingKey, &ruling) || ruling.Description == "" {
			return "Say what you make yourself look like first."
		}
		if !ruling.Valid() {
			return "Alter Self can't change your size or your basic shape. Describe another look."
		}
		plan.AlterSelfAppearance = &ruling
	}
	plan.Targets = []CohortTarget{self}
	return ""
}

// changedLook asks what Change Appearance makes the caster look like. The next change
// asks again.
func (b *sceneBuilder) changedLook() *SceneForm {
	var now srd521.AlterSelfAppearanceRuling
	look := SceneField{ID: "look", Player: true, Label: "What you look and sound like now", Kind: SceneText, Max: srd521.AlterSelfLookMax}
	same := SceneField{ID: "same", about: look.ID, Label: "Does the caster keep their size and their basic shape? Somebody on two legs can't become four-legged, for example.", Kind: SceneOne, Options: yesNo()}
	if readContact(b.pc.Stats, srd521.AlterSelfAppearanceRulingKey, &now) && now.Description != "" {
		look.Value, same.Value = []string{now.Description}, []string{yesOr(now.Valid())}
	}
	form := &SceneForm{Title: "Your new look", Help: "Choose your height, weight, face, voice, hair, coloring and other features. You can look like another species, but your game statistics, your size and your basic shape stay the same.", Fields: []SceneField{look, same}}
	return b.settle(form, srd521.AlterSelfAppearanceRulingKey, "The GM ruled on the look Alter Self gives.", func(stats []byte) bool {
		var r srd521.AlterSelfAppearanceRuling
		return !readContact(stats, srd521.AlterSelfAppearanceRulingKey, &r) || r.Description == ""
	}, func(v SceneAnswers) (any, error) {
		keeps := v.one(same.ID) == yes
		return srd521.AlterSelfAppearanceRuling{Description: v.one(look.ID), SameSize: keeps, SameBasicShape: keeps}, nil
	})
}

// alterSelfLine tells the storyteller how Alter Self has changed the character, or is "".
func alterSelfLine(stats []byte, actor uuid.UUID, now int) string {
	active := ActiveAlterSelf(stats, actor, now)
	if active == nil {
		return ""
	}
	does := ""
	switch active.Choice {
	case srd521.AlterSelfAppearance:
		var look srd521.AlterSelfAppearanceState
		if !readContact(stats, srd521.AlterSelfAppearanceStateKey, &look) || look.Cast.String() != active.ID || look.Description == "" {
			return ""
		}
		does = "looks and sounds different: \u201c" + look.Description + "\u201d"
	case srd521.AlterSelfAquatic:
		does = "has gills and webbed fingers, breathes underwater and swims as fast as it walks"
	default:
		does = "has grown " + active.Choice
	}
	return does + " (Alter Self), for another " + srd521.TimeLeft(active.ExpiresAt-now) + " at most"
}
