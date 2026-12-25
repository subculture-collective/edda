package srd521

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Wind Walk (SRD 5.2.1 p. 174; adapted, see Attribution) turns its caster and up to
// ten willing creatures into wisps of cloud. It is a story spell: the storyteller says
// who is close enough. What the spell does to each of them is kept on the creature
// itself (WindWalk), because each changes in and out of the cloud on its own.
const (
	WindWalkSpell = "wind-walk"
	// WindWalkFlyFeet is a cloud's Fly Speed.
	WindWalkFlyFeet = 300
	// WindWalkTurn is the Magic action that begins to change the form of the creature
	// that takes it, which is complete WindWalkTurnSeconds later. Outside a fight
	// WindWalkAll changes everybody of the same casting who is there.
	WindWalkTurn        = "wind-walk-turn"
	WindWalkAll         = "all"
	WindWalkTurnSeconds = 60
	// WindWalkDescent is how far a cloud in the air sinks when the spell ends. It falls
	// the rest of the way.
	WindWalkDescent = 600
	// WindWalkKey holds a creature's WindWalk, among a character's stats or another
	// creature's properties.
	WindWalkKey = "srd521_wind_walk"
	// WindWalkCloud and WindWalkOwnShape are the capabilities of a character that the
	// spell holds, in one form and the other.
	WindWalkCloud    = "wind-walk-cloud"
	WindWalkOwnShape = "wind-walk-own"

	// WindWalkReason is why a cloud can't take an action, and WindWalkMoveReason why it
	// can't move in another way.
	WindWalkReason     = "You are a wisp of cloud: all you can do is move, Dash or begin to take your own shape again, which takes a minute."
	WindWalkMoveReason = "You are a wisp of cloud: you fly, hover and can't be Prone."
	// WindWalkHourReason is why a cloud doesn't travel by the hour on foot.
	WindWalkHourReason = "You are a wisp of cloud: say in the story where you fly. You cover about 30 miles in an hour."

	windWalkCompany = 10
	windWalkFeet    = 30
	// windWalkInstance starts the ID of the Stunned condition of a cloud that takes its
	// own shape again.
	windWalkInstance = "wind-walk:"
)

var cloudSpells = []StorySpell{
	{CohortSpell: CohortSpell{ID: WindWalkSpell, Label: "Wind Walk", Level: 6, Casting: CastingMinute, RangeFeet: windWalkFeet, Somatic: true, MaterialText: "a candle"}, Seconds: 8 * storyHour,
		Effect: "The caster and up to ten willing creatures within 30 feet look like wisps of cloud. A cloud flies 300 feet a turn, about 30 miles in an hour, and hovers. It can't be knocked Prone, weapons do half damage to it, and all it can do is move, Dash or begin to take its own shape again. Changing back takes a Magic action and then 1 minute, for which the creature is Stunned. Becoming a cloud again takes a Magic action and 1 minute too. A cloud that is in the air when the spell ends sinks gently to the ground, up to 600 feet; from higher up it falls the rest of the way."},
}

// WindWalk is the Wind Walk on one creature.
type WindWalk struct {
	Cast   string `json:"cast_id"`
	Caster string `json:"caster_id"`
	// Slot is the slot level it was cast at.
	Slot  int `json:"slot"`
	At    int `json:"at"`
	Until int `json:"until"`
	// Cloud says that the creature is a cloud, or becomes one: Turning is the second at
	// which the change under way is complete, or 0.
	Cloud   bool `json:"cloud"`
	Turning int  `json:"turning,omitempty"`
}

// WindWalkOn reads the Wind Walk on a creature, whose stats or properties these are,
// at campaign second now. It is nil without one.
func WindWalkOn(stored []byte, now int) *WindWalk {
	var envelope struct {
		Walk *WindWalk `json:"srd521_wind_walk"`
	}
	if json.Unmarshal(stored, &envelope) != nil || envelope.Walk == nil || envelope.Walk.At > now || now >= envelope.Walk.Until {
		return nil
	}
	return envelope.Walk
}

// Changing reports a change of form under way at campaign second now.
func (w *WindWalk) Changing(now int) bool { return w != nil && now < w.Turning }

// IsCloud reports a creature that is a cloud at campaign second now: it stays one until
// it has its own shape again.
func (w *WindWalk) IsCloud(now int) bool { return w != nil && w.Cloud != w.Changing(now) }

// Reverting reports a cloud that is taking its own shape again, which Stuns it.
func (w *WindWalk) Reverting(now int) bool { return w.IsCloud(now) && w.Changing(now) }

// Turn begins the other form at campaign second now.
func (w WindWalk) Turn(now int) WindWalk {
	w.Cloud, w.Turning = !w.Cloud, now+WindWalkTurnSeconds
	return w
}

// Stun is the Stunned condition of a cloud that is taking its own shape again.
func (w WindWalk) Stun() ConditionInstance {
	return ConditionInstance{ID: windWalkInstance + w.Cast, Condition: ConditionStunned, Source: SourceID(WindWalkSpell), Until: w.Turning}
}

// IsWindWalkInstance reports the ID of a condition that Stun gave.
func IsWindWalkInstance(id string) bool { return strings.HasPrefix(id, windWalkInstance) }

// Label says on the sheet what the spell does to a character at campaign second now.
func (w *WindWalk) Label(now int) string {
	left := fmt.Sprintf(" (%s left)", TimeLeft(w.Until-now))
	switch {
	case w.Reverting(now):
		return "Wind Walk" + left + ": you are taking your own shape again and are Stunned until that is done."
	case w.IsCloud(now):
		return "Wind Walk" + left + ": you are a wisp of cloud. You have a Fly Speed of 300 feet and hover, Resistance to Bludgeoning, Piercing and Slashing damage, and Immunity to the Prone condition. All you can do is move, Dash or begin to take your own shape again."
	case w.Changing(now):
		return "Wind Walk" + left + ": you are becoming a wisp of cloud."
	}
	return "Wind Walk" + left + ": you have your own shape, and can become a wisp of cloud again."
}

// WindWalkResistances are a cloud's: weapons do half damage to it.
func WindWalkResistances(cast string) []ResistanceSource {
	return weaponResistances(WindWalkSpell, "Wind Walk", cast)
}
