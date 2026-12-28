package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Source-bound conditions (SRD 5.2.1 Rules Glossary pp. 177-191; adapted, see
// Attribution). Each one is held as a ConditionInstance that names the trusted
// effect that applied it and, where the rules need one, the creature it is tied
// to. Two sources of the same condition are two instances: ending one leaves
// the other. Nothing here applies a condition; spells, monster actions and
// class features that do so are trusted callers that build the instance.
const (
	ConditionBlinded    = "blinded"
	ConditionCharmed    = "charmed"
	ConditionDeafened   = "deafened"
	ConditionFrightened = "frightened"
	ConditionGrappled   = "grappled"
	ConditionInvisible  = "invisible"
	ConditionParalyzed  = "paralyzed"
	ConditionPetrified  = "petrified"
	ConditionProne      = "prone"
	ConditionPoisoned   = "poisoned"
	ConditionRestrained = "restrained"
	ConditionStunned    = "stunned"
	// ConditionDiscord is what Symbol's Discord does. It is no condition of the
	// glossary, but it holds a creature the same way.
	ConditionDiscord = "discord"
)

// Grapple hands. A grappler holds one grapple per free hand.
const (
	GrappleHandMain = "main"
	GrappleHandOff  = "off"
)

// trustedSourcePrefix is the only source namespace an instance may name.
const trustedSourcePrefix = "srd-5.2.1:"

// sourceBound lists the conditions whose rules name another creature: the
// charmer, the source of fear and the grappler.
var sourceBound = map[string]bool{ConditionCharmed: true, ConditionFrightened: true, ConditionGrappled: true}

var instanceConditions = map[string]bool{
	ConditionProne:         true,
	ConditionIncapacitated: true, ConditionUnconscious: true,
	ConditionBlinded: true, ConditionCharmed: true, ConditionDeafened: true, ConditionFrightened: true,
	ConditionGrappled: true, ConditionInvisible: true, ConditionParalyzed: true, ConditionPetrified: true, ConditionPoisoned: true, ConditionRestrained: true, ConditionStunned: true,
	ConditionDiscord: true, ConditionManacled: true, ConditionTrapped: true,
}

// ConditionInstance is one source-bound condition. ID is unique on its holder.
// Source is the trusted effect key that applied it. Creator is the creature it
// is tied to (required for Charmed, Frightened and Grappled). A Grappled
// instance also records the grappler's occupied hand, its reach and the escape
// DC, all from the grappler's trusted record. The ice of a Freezing Sphere
// records an escape DC too. No instance has an invented
// duration: it lasts until its source or one of the rules below ends it.
type ConditionInstance struct {
	ID        string `json:"id"`
	Condition string `json:"condition"`
	Source    string `json:"source"`
	Creator   string `json:"creator,omitempty"`
	Hand      string `json:"hand,omitempty"`
	ReachFeet int    `json:"reach_feet,omitempty"`
	EscapeDC  int    `json:"escape_dc,omitempty"`
	// Until is the campaign second at which a timed instance ends, or 0.
	Until int `json:"until,omitempty"`
	// Quelled marks the instance of an ongoing spell that an Antimagic Field suppresses. The
	// creature doesn't have the condition for as long, and its time runs on.
	Quelled bool `json:"quelled,omitempty"`
}

// Validate refuses an instance the supported rules cannot hold.
func (i ConditionInstance) Validate() error {
	switch {
	case i.Until < 0:
		return fmt.Errorf("the %s condition has an invalid end time", i.Condition)
	case i.ID == "":
		return fmt.Errorf("a condition instance needs an ID")
	case !instanceConditions[i.Condition]:
		return fmt.Errorf("unsupported condition %q", i.Condition)
	case !strings.HasPrefix(i.Source, trustedSourcePrefix):
		return fmt.Errorf("the %s condition needs a trusted source", i.Condition)
	case sourceBound[i.Condition] && i.Creator == "":
		return fmt.Errorf("the %s condition needs the creature that caused it", i.Condition)
	case !sourceBound[i.Condition] && i.Creator != "":
		return fmt.Errorf("the %s condition is not tied to a creature", i.Condition)
	}
	grapple := i.Condition == ConditionGrappled
	if grapple && (i.Hand != GrappleHandMain && i.Hand != GrappleHandOff || i.ReachFeet < 5 || i.EscapeDC < 1) {
		return fmt.Errorf("a grapple needs the grappler's hand, reach and escape DC")
	}
	ice := i.Source == IceSource
	if !grapple && (i.Hand != "" || i.ReachFeet != 0 || i.EscapeDC != 0 && !ice) {
		return fmt.Errorf("only a grapple records a hand, reach or escape DC")
	}
	if ice && i.EscapeDC < 1 {
		return fmt.Errorf("the ice needs its escape DC")
	}
	return nil
}

func validateInstances(instances []ConditionInstance) error {
	ids := map[string]bool{}
	hands := map[string]bool{}
	for _, i := range instances {
		if err := i.Validate(); err != nil {
			return err
		}
		if ids[i.ID] {
			return fmt.Errorf("condition instance %q is recorded twice", i.ID)
		}
		ids[i.ID] = true
		if i.Condition == ConditionGrappled {
			if hands[i.Creator+"/"+i.Hand] {
				return fmt.Errorf("one hand cannot hold two grapples")
			}
			hands[i.Creator+"/"+i.Hand] = true
		}
	}
	return nil
}

// Has reports whether any source gives c the condition.
func (c Conditions) Has(condition string) bool {
	return slices.ContainsFunc(c.Instances, func(i ConditionInstance) bool { return i.Condition == condition && !i.Quelled })
}

// HasFromSource reports whether the effect with source gave c the condition.
func (c Conditions) HasFromSource(condition, source string) bool {
	return slices.ContainsFunc(c.Instances, func(i ConditionInstance) bool { return i.Condition == condition && i.Source == source && !i.Quelled })
}

// CantTakeActions reports Stinking Cloud's poison: while Poisoned in that way
// the creature can't take an action or a Bonus Action. It may still move and
// take a Reaction.
func (c Conditions) CantTakeActions() bool {
	return c.HasFromSource(ConditionPoisoned, StinkingCloudSource)
}

// HasFrom reports whether creator caused the condition on c.
func (c Conditions) HasFrom(condition, creator string) bool {
	return slices.ContainsFunc(c.Instances, func(i ConditionInstance) bool { return i.Condition == condition && i.Creator == creator && !i.Quelled })
}

// Creators lists the creatures tied to c's instances of condition.
func (c Conditions) Creators(condition string) []string {
	var out []string
	for _, i := range c.Instances {
		if i.Condition == condition && !i.Quelled && !slices.Contains(out, i.Creator) {
			out = append(out, i.Creator)
		}
	}
	return out
}

// IsZero reports a state with no condition.
func (c Conditions) IsZero() bool { return c.Equal(Conditions{}) }

// Equal compares two condition states, instances included in order.
func (c Conditions) Equal(o Conditions) bool {
	return c.Prone == o.Prone && c.Incapacitated == o.Incapacitated && c.Unconscious == o.Unconscious && slices.Equal(c.Instances, o.Instances)
}

// Clone returns c with its own copy of the instances.
func (c Conditions) Clone() Conditions {
	c.Instances = slices.Clone(c.Instances)
	return c
}

// WithInstance adds one trusted instance. A duplicate ID or an invalid result
// is refused and c is unchanged.
func (c Conditions) WithInstance(i ConditionInstance) (Conditions, error) {
	after := c.Clone()
	after.Instances = append(after.Instances, i)
	if err := after.Validate(); err != nil {
		return c, err
	}
	return after, nil
}

// HeldSuffix marks a condition that lasts as long as the instance whose ID it follows:
// a creature that a Beast's bite holds is Restrained while it is Grappled.
const HeldSuffix = ":held"

// Without removes the instances keep rejects, and what lasted only as long as they did,
// and returns the ended ones.
func (c Conditions) Without(end func(ConditionInstance) bool) (Conditions, []ConditionInstance) {
	after := c
	after.Instances = nil
	var ended []ConditionInstance
	over := map[string]bool{}
	for _, i := range c.Instances {
		if end(i) {
			over[i.ID], over[i.ID+HeldSuffix] = true, true
		}
	}
	for _, i := range c.Instances {
		if over[i.ID] {
			ended = append(ended, i)
		} else {
			after.Instances = append(after.Instances, i)
		}
	}
	return after, ended
}

// Labels for the Advantage and Disadvantage conditions give a d20 test.
const (
	AttackerBlinded     = "attacker is Blinded"
	TargetBlinded       = "target is Blinded"
	AttackerInvisible   = "attacker is Invisible"
	TargetInvisible     = "target is Invisible"
	AttackerFrightened  = "attacker is Frightened and can see the source of its fear"
	AttackerPoisoned    = "attacker is Poisoned"
	AttackerGrappled    = "attacker is Grappled and the target is not its grappler"
	AttackerProne       = "attacker is Prone"
	TargetProneWithin   = "target is Prone within 5 feet"
	TargetProneBeyond   = "target is Prone beyond 5 feet"
	TargetUnconscious   = "target is Unconscious"
	TargetParalyzed     = "target is Paralyzed"
	TargetStunned       = "target is Stunned"
	TargetPetrified     = "target is Petrified"
	AttackerRestrained  = "attacker is Restrained"
	TargetRestrained    = "target is Restrained"
	TargetObscured      = "target is in a Heavily Obscured area and can't be seen"
	AttackerObscured    = "attacker is in a Heavily Obscured area and can't be seen"
	InvisibleInitiative = "you are Invisible"
	CheckerFrightened   = "you are Frightened and can see the source of your fear"
	CheckerPoisoned     = "you are Poisoned"
)

// The obscurement of the area a creature stands in (SRD 5.2.1 Rules Glossary
// p. 183; adapted, see Attribution). A Heavily Obscured area blocks sight: an
// observer is Blinded when trying to see something there. A Lightly Obscured
// one only gives Disadvantage on sight-based Wisdom (Perception) checks.
const (
	ObscurementLight = "light"
	ObscurementHeavy = "heavy"
)

// Combatant is one creature in a d20 test: its ID, its conditions, the
// obscurement of the area it stands in ("" for none) and whether a sense lets
// it see Invisible creatures. No supported source grants that sense yet, so
// callers pass false unless a trusted record says otherwise.
type Combatant struct {
	ID            string
	Conditions    Conditions
	Obscurement   string
	SeesInvisible bool
	// Blindsight says the observer perceives the target with Blindsight: in
	// range, it needs neither sight nor a target that is visible.
	Blindsight bool
}

// CanSee reports whether observer can see target, as far as conditions and the
// target's Heavily Obscured area decide it. Scene facts (line of sight, light,
// cover) are the caller's ruling and apply on top.
func CanSee(observer, target Combatant) bool {
	if observer.Blindsight {
		return true
	}
	if observer.Conditions.Has(ConditionBlinded) || target.Obscurement == ObscurementHeavy {
		return false
	}
	return !target.Conditions.Has(ConditionInvisible) || observer.SeesInvisible
}

// AttackFacts is what conditions do to one attack roll.
type AttackFacts struct {
	Advantage     []string
	Disadvantage  []string
	CriticalOnHit string
	SourceIDs     []string
}

// ConditionAttack applies the attacker's and the target's conditions to one
// attack roll. within reports a target within 5 feet. sees(observer, creature)
// is the caller's scene ruling on whether observer has line of sight to
// creature, ignoring conditions; known is false when that ruling is
// unresolved, and a Frightened attacker then fails closed. A Charmed attacker
// cannot attack its charmer.
func ConditionAttack(attacker, target Combatant, within bool, sees func(observer, creature string) (seen, known bool)) (AttackFacts, error) {
	var f AttackFacts
	add := func(adv bool, label, condition string) {
		if adv {
			f.Advantage = append(f.Advantage, label)
		} else {
			f.Disadvantage = append(f.Disadvantage, label)
		}
		source := prefix + "rules-glossary/" + condition
		if condition == "obscured" {
			source = prefix + "exploration/vision-and-light"
		}
		if !slices.Contains(f.SourceIDs, source) {
			f.SourceIDs = append(f.SourceIDs, source)
		}
	}
	a, t := attacker.Conditions, target.Conditions
	if a.HasFromSource(ConditionCharmed, SourceID(IrresistibleDanceSpell)) {
		f.Disadvantage = append(f.Disadvantage, "Irresistible Dance")
		f.SourceIDs = append(f.SourceIDs, SourceID(IrresistibleDanceSpell))
	}
	if t.HasFromSource(ConditionCharmed, SourceID(IrresistibleDanceSpell)) {
		f.Advantage = append(f.Advantage, "Irresistible Dance")
		if !slices.Contains(f.SourceIDs, SourceID(IrresistibleDanceSpell)) {
			f.SourceIDs = append(f.SourceIDs, SourceID(IrresistibleDanceSpell))
		}
	}
	if a.HasFrom(ConditionCharmed, target.ID) {
		return f, fmt.Errorf("You are Charmed by this creature and can't attack it.")
	}
	if a.Has(ConditionBlinded) {
		add(false, AttackerBlinded, ConditionBlinded)
	}
	if t.Has(ConditionBlinded) {
		add(true, TargetBlinded, ConditionBlinded)
	}
	if t.Has(ConditionInvisible) && !CanSee(attacker, target) && !a.Has(ConditionBlinded) {
		add(false, TargetInvisible, ConditionInvisible)
	}
	if a.Has(ConditionInvisible) && !CanSee(target, attacker) && !t.Has(ConditionBlinded) {
		add(true, AttackerInvisible, ConditionInvisible)
	}
	if target.Obscurement == ObscurementHeavy && !a.Has(ConditionBlinded) {
		add(false, TargetObscured, "obscured")
	}
	if attacker.Obscurement == ObscurementHeavy && !t.Has(ConditionBlinded) {
		add(true, AttackerObscured, "obscured")
	}
	frightened, err := SeesFearSource(attacker, sees)
	if err != nil {
		return f, err
	}
	if frightened {
		add(false, AttackerFrightened, ConditionFrightened)
	}
	if a.Has(ConditionPoisoned) {
		add(false, AttackerPoisoned, ConditionPoisoned)
	}
	if a.Has(ConditionDiscord) {
		f.Disadvantage = append(f.Disadvantage, DiscordDisadvantage)
		f.SourceIDs = append(f.SourceIDs, SourceID(SymbolSpell))
	}
	if a.Has(ConditionManacled) {
		f.Disadvantage = append(f.Disadvantage, AttackerManacled)
		f.SourceIDs = append(f.SourceIDs, EquipmentIdentityForSlug("manacles"))
	}
	if a.Has(ConditionGrappled) && !a.HasFrom(ConditionGrappled, target.ID) {
		add(false, AttackerGrappled, ConditionGrappled)
	}
	if a.Has(ConditionRestrained) {
		add(false, AttackerRestrained, ConditionRestrained)
	}
	if t.Has(ConditionRestrained) {
		add(true, TargetRestrained, ConditionRestrained)
	}
	if a.IsProne() {
		add(false, AttackerProne, "prone")
	}
	switch {
	case t.IsProne() && within:
		add(true, TargetProneWithin, "prone")
	case t.IsProne():
		add(false, TargetProneBeyond, "prone")
	}
	if t.IsUnconscious() {
		add(true, TargetUnconscious, "unconscious")
		if within {
			f.CriticalOnHit = "target is Unconscious within 5 feet"
		}
	}
	if t.Has(ConditionParalyzed) {
		add(true, TargetParalyzed, ConditionParalyzed)
		if within && f.CriticalOnHit == "" {
			f.CriticalOnHit = "target is Paralyzed within 5 feet"
		}
	}
	if t.Has(ConditionStunned) {
		add(true, TargetStunned, ConditionStunned)
	}
	if t.Has(ConditionPetrified) {
		add(true, TargetPetrified, ConditionPetrified)
	}
	return f, nil
}

// SeesFearSource reports whether a Frightened creature can see any source of
// its fear. An unresolved sight ruling for a source fails closed.
func SeesFearSource(c Combatant, sees func(observer, creature string) (seen, known bool)) (bool, error) {
	if c.Conditions.Has(ConditionBlinded) {
		return false, nil
	}
	for _, source := range c.Conditions.Creators(ConditionFrightened) {
		// A ward frightens creatures that are near it.
		if strings.HasPrefix(source, wardCreator) {
			return true, nil
		}
		if sees == nil {
			return false, fmt.Errorf("Clarify whether the source of fear is in sight.")
		}
		seen, known := sees(c.ID, source)
		if !known {
			return false, fmt.Errorf("Clarify whether the source of fear is in sight.")
		}
		if seen {
			return true, nil
		}
	}
	return false, nil
}

// CheckSenses names the senses an ability check relies on. A check that
// needs sight fails automatically while Blinded, one that needs hearing while
// Deafened. The caller's adjudication decides which checks need which sense.
type CheckSenses struct {
	Sight   bool
	Hearing bool
}

// ConditionCheck applies the roller's conditions to one ability check: the
// reason it fails automatically, or the Disadvantage it has. Saving throws are
// not touched here; see AutoFailsSave.
func ConditionCheck(roller Combatant, senses CheckSenses, sees func(observer, creature string) (seen, known bool)) (autoFail string, disadvantage []string, sources []string, err error) {
	c := roller.Conditions
	switch {
	case senses.Sight && c.Has(ConditionBlinded):
		return "you are Blinded and the check requires sight", nil, []string{prefix + "rules-glossary/blinded"}, nil
	case senses.Hearing && c.Has(ConditionDeafened):
		return "you are Deafened and the check requires hearing", nil, []string{prefix + "rules-glossary/deafened"}, nil
	}
	frightened, err := SeesFearSource(roller, sees)
	if err != nil {
		return "", nil, nil, err
	}
	if frightened {
		disadvantage = append(disadvantage, CheckerFrightened)
		sources = append(sources, prefix+"rules-glossary/frightened")
	}
	if c.Has(ConditionPoisoned) {
		disadvantage = append(disadvantage, CheckerPoisoned)
		sources = append(sources, prefix+"rules-glossary/poisoned")
	}
	if c.Has(ConditionDiscord) {
		disadvantage = append(disadvantage, DiscordDisadvantage)
		sources = append(sources, SourceID(SymbolSpell))
	}
	return "", disadvantage, sources, nil
}

// CharmerSocialAdvantage reports whether roller has Advantage on a check to
// interact socially with target because target is Charmed by roller.
func CharmerSocialAdvantage(roller string, target Conditions) bool {
	return target.HasFrom(ConditionCharmed, roller)
}

// CanApproach reports why a Frightened creature can't willingly move closer to
// a source of its fear, or "" when it can.
func (c Conditions) CanApproach(creature string) string {
	if c.HasFrom(ConditionFrightened, creature) {
		return "You are Frightened of this creature and can't willingly move closer to it."
	}
	return ""
}

// GrappleDragExtra is the extra movement per foot a grappler pays to move the
// creature it grapples: 1 foot, or 0 when the grappled creature is Tiny or two
// or more sizes smaller. Unknown sizes fail closed.
func GrappleDragExtra(grapplerSize, grappledSize string) (int, error) {
	g, t := slices.Index(creatureSizes, grapplerSize), slices.Index(creatureSizes, grappledSize)
	if g < 0 || t < 0 {
		return 0, fmt.Errorf("Clarify both creatures' sizes before moving a grappled creature.")
	}
	if t == 0 || g-t >= 2 {
		return 0, nil
	}
	return 1, nil
}

// GrappleEndings returns the Grappled instances on held that end now: their
// grappler is Incapacitated, or the distance to it exceeds the grapple's
// reach. grappler returns the grappler's conditions and distance; ok false
// means it is not a known creature, and its grapple ends too, since nothing
// holds the grapple.
func GrappleEndings(held Conditions, grappler func(id string) (Conditions, int, bool)) []string {
	var ended []string
	for _, i := range held.Instances {
		if i.Condition != ConditionGrappled {
			continue
		}
		c, distance, ok := grappler(i.Creator)
		if !ok || c.IsIncapacitated() || distance > i.ReachFeet {
			ended = append(ended, i.ID)
		}
	}
	return ended
}

// ConditionEndEvent is a trusted effect that explicitly ends named conditions
// on one creature, such as Power Word Heal (SRD 5.2.1 p. 154). The spell's own
// resolver builds it after it resolves; it is never decoded from client input.
type ConditionEndEvent struct {
	Source     string
	Conditions []string
	// InstanceID names the one instance an effect that ends only one, such as
	// Lesser Restoration, ends.
	InstanceID string
}

// endsOneInstance lists the effects that end exactly one named instance.
var endsOneInstance = map[string]bool{prefix + "spells/lesser-restoration": true, restoringTouchSource: true, DispelBreakSource: true}

// endingEffects lists each trusted effect and the conditions it may end. A
// source outside this list, or a condition it does not name, is refused.
var endingEffects = map[string][]string{
	prefix + "spells/power-word-heal":     {ConditionCharmed, ConditionFrightened, ConditionParalyzed, ConditionPoisoned, ConditionStunned},
	prefix + "spells/greater-restoration": {ConditionCharmed, ConditionPetrified},
	// Dispel Evil and Good's Break Enchantment ends one chosen instance per
	// event, only from a creature of one of its types (DispelBreakInstances).
	DispelBreakSource: {ConditionCharmed, ConditionFrightened},
	// Mindless Rage ends both as a Berserker's Rage begins.
	MindlessRageSource:                   {ConditionCharmed, ConditionFrightened},
	HealSource:                           {ConditionBlinded, ConditionDeafened, ConditionPoisoned},
	prefix + "spells/lesser-restoration": {ConditionBlinded, ConditionDeafened, ConditionParalyzed, ConditionPoisoned},
	// Self-Restoration ends one of these on the Monk, never on another creature.
	selfRestorationSource: {ConditionCharmed, ConditionFrightened, ConditionPoisoned},
	// Lay On Hands removes the Poisoned condition, for pool points the caller
	// spends. Restoring Touch ends one chosen instance of one of its six
	// conditions (RestoringTouchConditions) per event; the caller pays 5 points
	// for each and chains the events in one receipt.
	layOnHandsSource:     {ConditionPoisoned},
	restoringTouchSource: {ConditionBlinded, ConditionCharmed, ConditionDeafened, ConditionFrightened, ConditionParalyzed, ConditionStunned},
}

// ConditionEndReceipt records which instances a trusted effect ended.
type ConditionEndReceipt struct {
	RulesVersion string              `json:"rules_version"`
	Source       string              `json:"source"`
	Ended        []ConditionInstance `json:"ended"`
	Before       Conditions          `json:"before"`
	After        Conditions          `json:"after"`
	SourceIDs    []string            `json:"source_ids"`
}

// ResolveConditionEnd ends every instance of the event's named conditions on
// before. Each named condition must be one the source may end. Other
// conditions, including an Incapacitated flag or instance from an unrelated
// source, stay.
func ResolveConditionEnd(before Conditions, event ConditionEndEvent) (*ConditionEndReceipt, error) {
	if err := before.Validate(); err != nil {
		return nil, err
	}
	allowed, ok := endingEffects[event.Source]
	if !ok {
		return nil, fmt.Errorf("unsupported condition-ending source %q", event.Source)
	}
	if len(event.Conditions) == 0 {
		return nil, fmt.Errorf("a condition-ending effect must name its conditions")
	}
	for _, name := range event.Conditions {
		if !slices.Contains(allowed, name) {
			return nil, fmt.Errorf("this effect does not end the %s condition", name)
		}
	}
	if one := endsOneInstance[event.Source]; one != (event.InstanceID != "") || (one && len(event.Conditions) != 1) {
		return nil, fmt.Errorf("this effect needs exactly the instance it can end")
	}
	after, ended := before.Without(func(i ConditionInstance) bool {
		return slices.Contains(event.Conditions, i.Condition) && (event.InstanceID == "" || i.ID == event.InstanceID)
	})
	if event.InstanceID != "" && len(ended) != 1 {
		return nil, fmt.Errorf("that condition instance is not there")
	}
	r := &ConditionEndReceipt{RulesVersion: "srd-5.2.1", Source: event.Source, Ended: ended, Before: before.Clone(), After: after, SourceIDs: []string{event.Source}}
	for _, name := range event.Conditions {
		r.SourceIDs = append(r.SourceIDs, prefix+"rules-glossary/"+name)
	}
	return r, nil
}

// DropProneSource identifies the voluntary drop (SRD 5.2.1 p. 14).
const DropProneSource = "srd-5.2.1:content/rules-glossary/prone"

// IsProne reads both legacy state and independent sources. A read never
// invents provenance for an old flag.
func (c Conditions) IsProne() bool { return c.Prone || c.Has(ConditionProne) }

// EndProne ends the condition itself (p. 186), preserving unrelated sources.
func (c *Conditions) EndProne() {
	*c, _ = c.Without(func(i ConditionInstance) bool { return i.Condition == ConditionProne })
	c.Prone = false
}
