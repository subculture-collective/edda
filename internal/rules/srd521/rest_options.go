package srd521

import "strings"

// restOption is one choice a rest command names, with the text the rest's
// entry carries for it.
type restOption struct{ Name, Entry string }

// The options of each rest, in the order its entry lists them.
var (
	shortRestOptions = []restOption{
		{"dice=", "hit-dice-"}, {"dice-d6=", "hit-dice-d6-"}, {"dice-d8=", "hit-dice-d8-"}, {"dice-d10=", "hit-dice-d10-"}, {"dice-d12=", "hit-dice-d12-"}, {"restore=", "restore-"},
		{"memorize=", shortRestMemorize}, {"natural-recovery=", shortRestNaturalRecovery}, {"arcane-recovery=", shortRestArcaneRecovery},
		{"book=", restBook}, {"resilience=", restResilience}, {"hunter=", "+hunter="},
	}
	longRestOptions = []restOption{
		{"resumed=", longRestResumed}, {"stopped-after=", longRestStopped},
		{"prepare=", longRestPrepare}, {"cantrip=", longRestCantrip}, {"mastery=", longRestMastery},
		{"form=", longRestForm}, {"land=", longRestLand},
		{"book=", restBook}, {"resilience=", restResilience}, {"lineage-cantrip=", restLineageCantrip},
		{"hunter=", "+hunter="}, {"weapon-mastery=", "+weapon-mastery="},
	}
)

// RestEntry writes a Short or Long Rest's entry from options such as "dice=2"
// and "natural-recovery=1,1", given in any order. It reports false for another
// kind, an option that rest doesn't have, or one named twice; whether the
// choice is allowed is the rest's own check.
func RestEntry(kind string, options []string) (string, bool) {
	known := map[string][]restOption{ShortRest: shortRestOptions, LongRest: longRestOptions}[kind]
	values := map[string]string{}
	for _, option := range options {
		name, value, found := strings.Cut(option, "=")
		if name += "="; !found || value == "" || strings.Contains(value, "+") || values[name] != "" {
			return "", false
		}
		values[name] = value
	}
	var entry string
	for _, o := range known {
		value, named := values[o.Name]
		if !named {
			continue
		}
		delete(values, o.Name)
		if (o.Name == "restore=" || strings.HasPrefix(o.Name, "dice-d")) && entry != "" {
			entry += "+"
		}
		if o.Name == "weapon-mastery=" {
			value = strings.ReplaceAll(value, "_", " ")
		}
		entry += o.Entry + value
	}
	return entry, len(known) > 0 && len(values) == 0
}
