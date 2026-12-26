package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Antimagic Field (SRD 5.2.1 PDF p. 109; adapted, see Attribution). It is a barrier that
// moves with its caster (barrier_spells.go), and the only one whose caster can't use magic
// either. What spells and magic items do for the caster is set aside while the field lasts,
// and its own clock runs on.
const (
	// QuelledKey holds a character's QuelledMagic. It is there for as long as the character
	// is in the middle of its own field, also when the field suppresses nothing.
	QuelledKey = "srd521_quelled"

	// InsideAntimagic is why a character can't use magic.
	InsideAntimagic = "You are inside your Antimagic Field, where no magic works. End your Concentration on it first."
)

// QuelledMagic is what a character's own Antimagic Field suppresses, as it is stored outside
// the field: records of the character's stats by their keys, its Light and Produce Flame,
// its story spells, and the part of the Hit Point maximum that Aid and Heroes' Feast gave.
// db.SettleQuelled puts all of it back.
type QuelledMagic struct {
	CastID string                     `json:"cast_id"`
	Keys   map[string]json.RawMessage `json:"keys,omitempty"`
	Light  *LightEffect               `json:"light,omitempty"`
	Flame  *FlameEffect               `json:"flame,omitempty"`
	Story  []json.RawMessage          `json:"story,omitempty"`
	Bonus  int                        `json:"bonus,omitempty"`
}

// quelledKeys are the records of a character's stats that a spell, a potion or a magic
// item's power left there and that an Antimagic Field suppresses.
var quelledKeys = []string{RangerEffectsKey, PotionsKey, AidKey, FeastKey, DeathWardKey, FreedomOfMovementKey,
	GlibnessStateKey, DisguiseMarkKey, SeemingMarkKey, RegenerateKey, "srd521_magic_aura", GeasKey}

// quelledStories are the lasting story spells on their own caster that need no
// Concentration. A Tiny Hut stands where it is.
var quelledStories = []string{ContingencySpell, BlinkSpell}

// Quelled reports a character in the middle of its own Antimagic Field.
func Quelled(stats []byte) bool {
	var envelope map[string]json.RawMessage
	return len(stats) > 0 && json.Unmarshal(stats, &envelope) == nil && len(envelope[QuelledKey]) > 0
}

// Quell sets aside what the Antimagic Field of a casting suppresses on its caster: it
// returns the stats without it, and the record of it. It takes the build's own part from
// build, and the stats still hold the build as it was: the caller saves both. The Hit Point
// bonus in the record comes off the character's maximum. The story spells are under
// storyKey.
func Quell(stats []byte, build *Build, cast, storyKey string) ([]byte, *QuelledMagic, error) {
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return nil, nil, fmt.Errorf("read the magic on the caster: %w", err)
	}
	if len(envelope[QuelledKey]) > 0 {
		return nil, nil, fmt.Errorf("the caster is inside an Antimagic Field already")
	}
	q := QuelledMagic{CastID: cast, Keys: map[string]json.RawMessage{}}
	for _, key := range quelledKeys {
		value := envelope[key]
		if len(value) == 0 {
			continue
		}
		if key == AidKey || key == FeastKey {
			var hp AidEffect
			if err := json.Unmarshal(value, &hp); err != nil {
				return nil, nil, fmt.Errorf("read the suppressed Hit Points: %w", err)
			}
			q.Bonus += hp.Bonus
		}
		q.Keys[key] = value
		delete(envelope, key)
	}
	if build.Casting != nil {
		if build.Casting.Light != nil {
			q.Light, build.Casting.Light = build.Casting.Light, nil
		}
		if cohort := build.Casting.SpellCohort; cohort != nil && cohort.Flame != nil {
			q.Flame, cohort.Flame = cohort.Flame, nil
		}
	}
	var err error
	if q.Story, err = quellStories(envelope, storyKey); err != nil {
		return nil, nil, err
	}
	conditions, err := DecodeConditions(stats)
	if err != nil {
		return nil, nil, err
	}
	if after := conditions.Quell(true, Wards{}); !after.Equal(conditions) {
		if envelope["srd521_conditions"], err = json.Marshal(after); err != nil {
			return nil, nil, err
		}
	}
	if envelope[QuelledKey], err = json.Marshal(q); err != nil {
		return nil, nil, err
	}
	out, err := json.Marshal(envelope)
	return out, &q, err
}

// quellStories takes the story spells that the field suppresses from the ones in envelope
// under key.
func quellStories(envelope map[string]json.RawMessage, key string) ([]json.RawMessage, error) {
	if len(envelope[key]) == 0 {
		return nil, nil
	}
	var all, kept, aside []json.RawMessage
	if err := json.Unmarshal(envelope[key], &all); err != nil {
		return nil, fmt.Errorf("read the spells of the caster: %w", err)
	}
	for _, raw := range all {
		var one struct {
			Spell string `json:"spell"`
		}
		if err := json.Unmarshal(raw, &one); err != nil {
			return nil, fmt.Errorf("read a spell of the caster: %w", err)
		}
		if slices.Contains(quelledStories, one.Spell) {
			aside = append(aside, raw)
		} else {
			kept = append(kept, raw)
		}
	}
	switch {
	case len(kept) == len(all):
		return aside, nil
	case len(kept) == 0:
		delete(envelope, key)
		return aside, nil
	}
	encoded, err := json.Marshal(kept)
	envelope[key] = encoded
	return aside, err
}

// spentConditions are the spells that are over once they are cast. The condition that one
// leaves behind is no ongoing spell, and an Antimagic Field doesn't suppress it.
var spentConditions = []string{AwakenSpell, ColorSpraySpell, CommandSpell, DivineWordSpell, FreezingSphereSpell, PowerWordStunSpell, PrismaticSpraySpell, RayOfSicknessSpell, SunburstSpell}

// ongoing reports a condition that an ongoing spell gives. Whoever fell Prone in one is
// simply on the ground.
func (i ConditionInstance) ongoing() bool {
	spell, ok := strings.CutPrefix(i.Source, prefix+"spells/")
	return ok && i.Condition != ConditionProne && !slices.Contains(spentConditions, spell)
}

// AnyQuelled reports a condition that an Antimagic Field or a Spell Immunity suppresses.
func (c Conditions) AnyQuelled() bool {
	return slices.ContainsFunc(c.Instances, func(i ConditionInstance) bool { return i.Quelled })
}

// Quell returns c with the conditions of ongoing spells suppressed, or working again. Those
// of a spell that the creature's wards make it immune to stay suppressed.
func (c Conditions) Quell(on bool, w Wards) Conditions {
	out := c.Clone()
	for i := range out.Instances {
		out.Instances[i].Quelled = on && out.Instances[i].ongoing() || w.shutsCondition(out.Instances[i])
	}
	return out
}
