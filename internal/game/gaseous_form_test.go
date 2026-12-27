package game

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// A cloud of mist can't talk, handle objects, attack or cast, and it only
// drifts. It can still look around, wait, hide and take its own shape again.
func TestMistRefuses(t *testing.T) {
	me := uuid.New()
	for name, tc := range map[string]struct {
		intent ActionIntent
		want   string
	}{
		"attack with a weapon":  {ActionIntent{Kind: srd521.MartialAttack}, srd521.GaseousFormReason},
		"use an item":           {ActionIntent{Kind: srd521.AbilityCheck, ItemID: uuid.New()}, srd521.GaseousFormReason},
		"Unarmed Strike":        {ActionIntent{Kind: combat.EncounterUnarmed}, srd521.GaseousFormReason},
		"cast a spell":          {ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.FireBoltSpell}, srd521.GaseousFormReason},
		"buy something":         {ActionIntent{Kind: srd521.TradeBuy}, srd521.GaseousFormReason},
		"pick a lock":           {ActionIntent{Kind: combat.EncounterSleight, EntryID: srd521.PickLock}, srd521.GaseousFormReason},
		"open a door":           {ActionIntent{Kind: srd521.OpenDoor}, srd521.GaseousFormReason},
		"encourage a friend":    {ActionIntent{Kind: srd521.BardicInspirationGive}, srd521.GaseousFormReason},
		"walk for an hour":      {ActionIntent{Kind: srd521.TravelHour}, srd521.GaseousFormMoveReason},
		"drop Prone":            {ActionIntent{Kind: combat.EncounterDropProne}, srd521.GaseousFormMoveReason},
		"jump":                  {ActionIntent{Kind: combat.EncounterJump}, srd521.GaseousFormMoveReason},
		"an ability check":      {ActionIntent{Kind: srd521.AbilityCheck, Ability: "wisdom"}, ""},
		"drift":                 {ActionIntent{Kind: combat.EncounterMove}, ""},
		"Dodge":                 {ActionIntent{Kind: combat.EncounterDodge}, ""},
		"end the turn":          {ActionIntent{Kind: combat.EncounterEndTurn}, ""},
		"take its own shape":    {ActionIntent{Kind: srd521.EndGaseousForm}, ""},
		"let Concentration go":  {ActionIntent{Kind: srd521.EndConcentration}, ""},
		"put out its own light": {ActionIntent{Kind: srd521.DismissLight}, ""},
	} {
		tc.intent.ActorID = me
		if got := mistRefuses(me, tc.intent); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}
