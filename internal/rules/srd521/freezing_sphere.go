package srd521

import "encoding/json"

// Freezing Sphere (SRD 5.2.1 PDF p. 134; adapted, see Attribution) explodes where its
// caster sends it, or waits as a globe in the caster's hand. Where it strikes a body of
// water, the surface freezes and holds whoever was swimming there.
const (
	// IceSource is the source of the Restrained condition of whoever the ice traps. The
	// spell made the ice, so it is magical.
	IceSource = prefix + "spells/" + FreezingSphereSpell
	// IceSeconds is how long the ice lasts, over a square of IceFeet feet.
	IceSeconds = 60
	IceFeet    = 30
)

// Iced is the condition of a creature that was swimming where the globe of cast struck the
// water. dc is the caster's spell save DC, which a check to break free has to meet.
func Iced(cast string, dc int) ConditionInstance {
	return ConditionInstance{ID: EscapableInstancePrefix(IceSource) + cast, Condition: ConditionRestrained, Source: IceSource, EscapeDC: dc}
}

// TrappedDC is the Strength (Athletics) check that frees a creature from rubble or ice, or
// 0 when neither holds it.
func TrappedDC(i ConditionInstance) int {
	switch i.Source {
	case RubbleSource:
		return RubbleDC
	case IceSource:
		return i.EscapeDC
	}
	return 0
}

// The caster can hold the globe back (HoldGlobe). Whoever has it can throw it, hand it on
// or set it down, and after GlobeSeconds it explodes where it is.
const (
	HoldGlobe  = "hold-globe"
	ThrowGlobe = "throw-globe"
	GiveGlobe  = "give-globe"
	DropGlobe  = "drop-globe"
	TakeGlobe  = "take-globe"

	GlobeSeconds = 60
	// GlobeThrowFeet is how far a creature throws the globe. A sling's normal range is
	// shorter, so nobody is better off with one.
	GlobeThrowFeet = 40
	// GlobeReach is how near a creature has to be to take the globe from another.
	GlobeReach = 5
	// GlobeExplodes is the AreaSaveReceipt trigger of a globe that explodes in a fight.
	GlobeExplodes = "globe-explodes"
)

// HeldGlobe is a Freezing Sphere that has not exploded yet.
type HeldGlobe struct {
	CastID    string `json:"cast_id"`
	SlotLevel int    `json:"slot_level"`
	// DC is the save DC of the cast: its caster's, or that of the item it came from.
	DC        int `json:"save_dc"`
	StartedAt int `json:"started_at"`
	ExpiresAt int `json:"expires_at"`
	// Holder is the creature that carries the globe, and Name what it is called. With no
	// holder the globe lies on the ground. Location is where it was last handed over or
	// set down: the globe goes with its caster, but not with anybody else.
	Holder   string `json:"holder_id,omitempty"`
	Name     string `json:"holder,omitempty"`
	Location string `json:"location_id"`
	// Order is where the caster told the holder to throw the globe: the ruled area, kept
	// for the holder's own turn in the fight OrderedIn.
	Order     json.RawMessage `json:"order,omitempty"`
	OrderedIn string          `json:"ordered_in,omitempty"`
}

// NewGlobe is the globe that a cast at campaign second now leaves in its caster's hand.
func NewGlobe(cast, caster, name, location string, slot, dc, now int) *HeldGlobe {
	return &HeldGlobe{CastID: cast, SlotLevel: slot, DC: dc, StartedAt: now, ExpiresAt: now + GlobeSeconds, Holder: caster, Name: name, Location: location}
}

func (g *HeldGlobe) valid() bool {
	return g.CastID != "" && g.SlotLevel >= 6 && g.SlotLevel <= 9 && g.DC > 0 && g.StartedAt >= 0 && g.ExpiresAt == g.StartedAt+GlobeSeconds && g.Location != "" && (g.Holder == "") == (g.Name == "") && (g.OrderedIn == "") == (len(g.Order) == 0)
}

// PassTo leaves the globe with another holder, or on the ground when both are "". Whoever
// had it before throws it no more.
func (g *HeldGlobe) PassTo(holder, name, location string) {
	g.Holder, g.Name, g.Location, g.Order, g.OrderedIn = holder, name, location, nil, ""
}

// Live reports a globe that has not exploded at campaign second now.
func (g *HeldGlobe) Live(now int) bool {
	return g != nil && g.StartedAt <= now && now < g.ExpiresAt
}

// Due reports a globe whose minute is over.
func (g *HeldGlobe) Due(now int) bool { return g != nil && now >= g.ExpiresAt }

// HeldGlobeOf is the globe that a build's last Freezing Sphere left, or nil.
func HeldGlobeOf(b *Build) *HeldGlobe {
	if b == nil || b.Casting == nil || b.Casting.SpellCohort == nil {
		return nil
	}
	return b.Casting.SpellCohort.Globe
}

// GlobeUse reports a later use of a live globe.
func GlobeUse(choice string) bool {
	return choice == ThrowGlobe || choice == GiveGlobe || choice == DropGlobe || choice == TakeGlobe
}

// GlobeUses are what the caster can do with a live globe now.
func GlobeUses(g *HeldGlobe, caster string, now int) []SpellChoice {
	switch {
	case !g.Live(now):
		return nil
	case g.Holder == caster:
		return []SpellChoice{
			{ID: ThrowGlobe, Label: "Throw the globe up to 40 feet (action)", Slotless: true},
			{ID: GiveGlobe, Label: "Hand the globe to a creature within 5 feet (no action)", Slotless: true},
			{ID: DropGlobe, Label: "Set the globe down (no action; it doesn't shatter)", Slotless: true},
		}
	case g.Holder == "":
		return []SpellChoice{{ID: TakeGlobe, Label: "Pick the globe up (no action)", Slotless: true}}
	}
	return []SpellChoice{
		{ID: ThrowGlobe, Label: "Have " + g.Name + " throw the globe up to 40 feet (its action)", Slotless: true},
		{ID: TakeGlobe, Label: "Take the globe back from " + g.Name + " (no action)", Slotless: true},
	}
}

// AddGlobeUses lists what the caster of a live globe can do with it, also when it came
// from an item.
func AddGlobeUses(sheet *CharacterSheet, b *Build, caster string, now int) {
	uses := GlobeUses(HeldGlobeOf(b), caster, now)
	if sheet.Spellcasting == nil || len(uses) == 0 {
		return
	}
	spell, _ := CohortSpellByID(FreezingSphereSpell)
	listFollowUps(sheet.Spellcasting, spell, uses)
}

// GlobeDice is how many d6 of Cold damage a globe of this slot level deals.
func GlobeDice(slot int) int { return 10 + max(0, slot-6) }

// globeChoices is the option of the spell itself. The later uses are listed only while a
// globe is live (GlobeUses).
func globeChoices(id string) []SpellChoice {
	if id != FreezingSphereSpell {
		return nil
	}
	return []SpellChoice{{ID: HoldGlobe, Label: "Hold the globe back, to throw it within 1 minute"}}
}
