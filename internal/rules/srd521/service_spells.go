package srd521

import (
	"fmt"
	"slices"
)

// Planar Ally, Planar Binding and Simulacrum give a character a creature that serves it
// (SRD 5.2.1 PDF pp. 152 and 162; adapted, see Attribution). A bound creature is one of the
// story, a simulacrum is a new one, and an ally is one that another power sends: it serves
// only once the two have agreed on a price (planar_ally.go). All are summons (summons.go)
// for as long as they serve: they obey, and fight on their caster's side with a stat block
// of the foe roster.
const (
	PlanarBindingSpell = "planar-binding"
	SimulacrumSpell    = "simulacrum"

	// StoryOrder gives a servant another order, StoryRepair mends a simulacrum after its
	// caster's Long Rest, and StoryBargain asks an ally for a service. None takes an action.
	StoryOrder   = "order"
	StoryRepair  = "repair"
	StoryBargain = "bargain"

	BindingJewelID    = "binding-jewel"
	BindingJewelMinGP = 1000
	SimulacrumDustGP  = 1500
	// SimulacrumPointGP is what the components for each Hit Point of a repair cost.
	SimulacrumPointGP = 100
	// SimulacrumRangeFeet is how near the original stays during the casting. Only the
	// touch at its end needs less.
	SimulacrumRangeFeet = 10
	// ServantCommandFeet is how far Edda lets the caster's orders carry in a fight. The
	// rules name no distance.
	ServantCommandFeet = 60
	// CastingTwelveHours is Simulacrum's casting time.
	CastingTwelveHours = "twelve-hours"
)

var serviceSpells = []StorySpell{
	{CohortSpell: CohortSpell{ID: PlanarAllySpell, Label: "Planar Ally", Level: 6, Casting: CastingTenMinutes, RangeFeet: 60, Somatic: true}, Serves: true,
		Asks: "Whom you beseech, and by name the creature you want if you know one", Check: "Does your character know that being, and does it send help?"},
	{CohortSpell: CohortSpell{ID: PlanarBindingSpell, Label: "Planar Binding", Level: 5, Casting: CastingHour, RangeFeet: 60, Somatic: true, MaterialText: "a jewel worth 1,000+ GP, consumed", Costly: true}, Seconds: storyDay, Serves: true,
		Asks: "What you order the creature to do first", Check: "Is the creature within 60 feet of you for the whole hour of the casting?"},
	{CohortSpell: CohortSpell{ID: SimulacrumSpell, Label: "Simulacrum", Level: 7, Casting: CastingTwelveHours, RangeFeet: 5, Somatic: true, MaterialText: "powdered ruby worth 1,500+ GP, consumed", Costly: true}, Dispelled: true, Once: true, Serves: true,
		Asks: "What you order your simulacrum to do first", Check: "Is the creature within 10 feet of you for all twelve hours of the casting, and can you touch it then, and a pile of ice or snow as large as it is?"},
}

// bindingDays are how long a Planar Binding lasts, by the level of its slot.
var bindingDays = map[int]int{5: 1, 6: 10, 7: 30, 8: 180, 9: 366}

// servesUse reports a later use of a servant.
func servesUse(choice string) bool {
	return choice == StoryOrder || choice == StoryRepair || choice == StoryBargain
}

func servesUses(id string) []SpellChoice {
	if id == PlanarAllySpell {
		return []SpellChoice{{ID: StoryBargain, Label: "Ask your ally for a service (no action)", Slotless: true}, {ID: StoryEnd, Label: "Send your ally home (no action)", Slotless: true}}
	}
	out := []SpellChoice{{ID: StoryOrder, Label: "Give it another order (no action)", Slotless: true}}
	if id == SimulacrumSpell {
		out = append(out, SpellChoice{ID: StoryRepair, Label: "Repair it as you take a Long Rest", Slotless: true})
	}
	return out
}

// servesEffect is what a casting or a later use does.
func servesEffect(id, choice string) string {
	switch {
	case choice == StoryBargain:
		return "The creature does what the two agreed on, for the payment it asked, and then goes back to its home plane."
	case id == PlanarAllySpell:
		return "The being the caster beseeches sends a Celestial, an Elemental or a Fiend loyal to it, and perhaps not the one the caster asked for. The creature is free to do as it likes. The caster can ask it for a service in exchange for payment. It goes back to its home plane once the service is done or its time is over, and at once if the two can't agree."
	case choice == StoryOrder:
		return "The creature follows the new order from now on."
	case choice == StoryRepair:
		return "Components worth 100 GP for each Hit Point mend the simulacrum."
	case id == SimulacrumSpell:
		return "A pile of ice or snow becomes a copy of a Beast or a Humanoid, with the statistics that creature has now. It is a Construct with half the Hit Point maximum, and it can't cast this spell. It is Friendly to the caster and to the creatures the caster names. It obeys the caster and acts on their turn in a fight. It gains no levels and can't take a Short or Long Rest. Only a repair during the caster's Long Rest restores its Hit Points. At 0 Hit Points it is snow again and melts, and another casting destroys it."
	}
	return "A Celestial, an Elemental, a Fey or a Fiend makes a Charisma saving throw. On a failure it is bound to serve the caster, and follows their orders to the best of its ability. If it is Hostile, it tries to twist them for its own ends. Once it has done all it was told, it goes to the caster to say so. If they are on another plane, it goes back to where it was bound and stays there until the spell ends."
}

// ServesReason names why the spell can't make a servant of or from a creature called name
// with this stat block, or "".
func ServesReason(spell, name string, own Monster) string {
	switch {
	case own.SwarmOf != "":
		return name + " is many creatures, and " + map[string]string{PlanarBindingSpell: "Planar Binding", SimulacrumSpell: "Simulacrum"}[spell] + " takes one."
	case spell == PlanarBindingSpell && !slices.Contains([]string{"celestial", "elemental", "fey", "fiend"}, own.Type):
		return name + " is no Celestial, Elemental, Fey or Fiend, and Planar Binding binds only those."
	case spell == SimulacrumSpell && own.Type != "beast" && own.Type != "humanoid":
		return name + " is no Beast or Humanoid, and Simulacrum copies only those."
	}
	return ""
}

// NewBoundCreature is the bond of a creature with this stat block that caster has bound
// until campaign second until.
func NewBoundCreature(slug, caster, cast string, until int) (Summon, error) {
	return newBond(PlanarBindingSpell, slug, caster, cast, until)
}

func newBond(spell, slug, caster, cast string, until int) (Summon, error) {
	_, version, err := FoeRecord(slug)
	if err != nil {
		return Summon{}, err
	}
	s := Summon{Profile: SummonProfile, Kind: slug, Version: version, Source: spell, CasterID: caster, CastID: cast, ControlledUntil: until}
	return s, s.Validate()
}

// NewSimulacrum is the copy that caster makes of a creature with this stat block, size
// and Hit Point maximum, with its own stat block.
func NewSimulacrum(slug, size string, maxHP int, caster, cast string) (Summon, Monster, error) {
	_, version, err := FoeRecord(slug)
	if err != nil {
		return Summon{}, Monster{}, err
	}
	s := Summon{Profile: SummonProfile, Kind: slug, Version: version, Source: SimulacrumSpell, CasterID: caster, CastID: cast, Size: size, MaxHP: max(1, maxHP/2)}
	if err := s.Validate(); err != nil {
		return Summon{}, Monster{}, err
	}
	m, err := s.Record()
	return s, m, err
}

// Bound reports a creature that Planar Binding holds, Hired one that Planar Ally brought
// and that has agreed to a service, and Copied one that Simulacrum made.
func (s Summon) Bound() bool  { return s.Source == PlanarBindingSpell }
func (s Summon) Hired() bool  { return s.Source == PlanarAllySpell }
func (s Summon) Copied() bool { return s.Source == SimulacrumSpell }

// Serves reports any of them.
func (s Summon) Serves() bool { return s.Bound() || s.Hired() || s.Copied() }

// Released reports a bound creature that something freed in the middle of a fight. It
// takes the Dodge action until the fight is over. Release does that.
func (s Summon) Released() bool { return s.Bound() && s.ControlledUntil == releasedUntil }
func (s *Summon) Release()      { s.ControlledUntil, s.Command = releasedUntil, "" }

// releasedUntil is before any binding can end.
const releasedUntil = 1

// servantValid checks what only a servant's bond has.
func (s Summon) servantValid() bool {
	return s.Type == "" && !s.Dismissed && !s.ChainForm && !s.WildCompanion && s.Slot == 0 && s.AttackBonus == 0 && s.Copied() == (s.MaxHP > 0) && s.Copied() == (s.ControlledUntil == 0)
}

// servantRecord is a servant's stat block: its own, or that of a copy.
func servantRecord(s Summon) (Monster, error) {
	m, err := s.Roster().Record()
	if err != nil {
		return Monster{}, err
	}
	if !s.Copied() {
		return m, nil
	}
	original, _, err := FoeRecord(s.Kind)
	if err != nil {
		return Monster{}, err
	}
	if !slices.Contains(m.Sizes, s.Size) || ServesReason(SimulacrumSpell, original.Name, original) != "" {
		return Monster{}, fmt.Errorf("unsupported summon")
	}
	m.Sizes = []string{s.Size}
	return m, nil
}

// copyRecord is the stat block of a creature's copy with this Hit Point maximum.
func (p FoeStatBlock) copyRecord(m Monster) (Monster, error) {
	if p.Copy < 0 || p.Form != "" || p.Kept.Type != "" {
		return Monster{}, fmt.Errorf("unsupported %s", m.Name)
	}
	m.Type, m.HP = "construct", MonsterHP{Average: p.Copy}
	return m, nil
}
