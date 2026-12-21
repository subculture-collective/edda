package game

import (
	"slices"
)

// KnockSuppressionSeconds is the ten minutes an Arcane Lock stays suppressed.
const KnockSuppressionSeconds = 600

// knockable reports whether Knock has an explicit access barrier to affect.
func knockable(o *ObjectFacts, now int) bool {
	if o == nil {
		return false
	}
	if o.ArcaneLock != nil && *o.ArcaneLock && (o.ArcaneLockSuppressedUntil == nil || now >= *o.ArcaneLockSuppressedUntil) {
		return true
	}
	return slices.ContainsFunc(o.Access, func(v string) bool { return v == "locked" || v == "stuck" || v == "barred" })
}

// ApplyKnock changes precisely one declared obstruction. An Arcane Lock takes
// precedence because Knock suppresses that spell rather than dispelling it.
func ApplyKnock(o *ObjectFacts, now int) (string, bool) {
	if !knockable(o, now) {
		return "", false
	}
	if o.ArcaneLock != nil && *o.ArcaneLock && (o.ArcaneLockSuppressedUntil == nil || now >= *o.ArcaneLockSuppressedUntil) {
		until := now + KnockSuppressionSeconds
		o.ArcaneLockSuppressedUntil = &until
		return "Arcane Lock is suppressed for 10 minutes; the target can be opened and closed", true
	}
	for i, v := range o.Access {
		switch v {
		case "locked":
			o.Access[i] = "unlocked"
			return "one mundane lock is unlocked", true
		case "stuck":
			o.Access[i] = "unstuck"
			return "the target is unstuck", true
		case "barred":
			o.Access[i] = "unbarred"
			return "one bar is removed", true
		}
	}
	return "", false
}
