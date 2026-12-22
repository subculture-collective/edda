package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Scribing Spell Scrolls from Cleric preparation (#2117), SRD 5.2.1 p. 103. One
// single-class Cleric scribes one of three named spells. The procedure only
// describes a project for the crafting ledger; the created scroll keeps the
// scribe's values, and reading it is item_activation.go's.
const (
	ProcedureScrollScribing = "scroll-scribing"
	ScrollScribingSourceID  = "srd-5.2.1:content/equipment/scribing-spell-scrolls"
	// ItemScribeKey is the item row property that holds a scribed scroll's saved
	// ScribeValues. A scroll without it is a found one.
	ItemScribeKey = "srd521_scroll_scribe"

	// SanctuarySpell can be prepared and scribed. Edda does not play its effect.
	SanctuarySpell = "sanctuary"
	// MirrorShardID is the srd521_id of Sanctuary's shard of glass from a mirror.
	MirrorShardID = "mirror-shard"

	spellScrollVariant = itemIdentityPrefix + "spell-scroll/variant/"
	// scribedSpellPart separates the Spell Scroll variant from the spell in a
	// scribing product. The created item keeps only the variant.
	scribedSpellPart = "/spell/"
	scribingSpike    = "the scribing coverage spike (#2122)"
)

// ScribingRow is one row of the Spell Scroll Costs table.
type ScribingRow struct {
	Days   int
	CostCP int64
}

// scribingRows are the ten printed rows, by spell level.
var scribingRows = [10]ScribingRow{
	{1, 15 * GoldValueCP}, {1, 25 * GoldValueCP}, {3, 100 * GoldValueCP}, {5, 150 * GoldValueCP}, {10, 1_000 * GoldValueCP},
	{25, 1_500 * GoldValueCP}, {40, 10_000 * GoldValueCP}, {50, 12_500 * GoldValueCP}, {60, 15_000 * GoldValueCP}, {120, 50_000 * GoldValueCP},
}

// ScribingRowFor returns the time and cost of a scroll of a spell level.
func ScribingRowFor(level int) (ScribingRow, bool) {
	if level < 0 || level >= len(scribingRows) {
		return ScribingRow{}, false
	}
	return scribingRows[level], true
}

// ScribeComponent is a Material component the scribe must have at hand: an item
// with this srd521_id, and for a priced one a recorded value of MinGP or more.
type ScribeComponent struct {
	ItemID   string
	Name     string
	MinGP    int
	Consumed bool
}

// Text names the component with its price.
func (c ScribeComponent) Text() string {
	if c.MinGP == 0 {
		return c.Name
	}
	return fmt.Sprintf("%s worth %d GP or more", c.Name, c.MinGP)
}

// ScribableSpell is one spell a Cleric can scribe, always at its own level.
type ScribableSpell struct {
	Spell     string
	Name      string
	Level     int
	Component *ScribeComponent
}

var scribableSpells = []ScribableSpell{
	{Spell: SacredFlameSpell, Name: "Sacred Flame"},
	{Spell: SanctuarySpell, Name: "Sanctuary", Level: 1, Component: &ScribeComponent{ItemID: MirrorShardID, Name: "a shard of glass from a mirror"}},
	{Spell: RevivifySpell, Name: "Revivify", Level: 3, Component: &ScribeComponent{ItemID: RevivifyDiamondID, Name: "a diamond", MinGP: RevivifyDiamondMinGP, Consumed: true}},
}

// ScrollVariant is the catalogue identity of a Spell Scroll of a spell level.
func ScrollVariant(level int) string {
	if level == 0 {
		return spellScrollVariant + "cantrip"
	}
	return fmt.Sprintf("%slevel-%d", spellScrollVariant, level)
}

// scrollVariantLevel is the spell level of a Spell Scroll's catalogue identity.
func scrollVariantLevel(identity string) (int, bool) {
	for level := range scribingRows {
		if ScrollVariant(level) == identity {
			return level, true
		}
	}
	return 0, false
}

// Product is the crafting product that bears the spell.
func (s ScribableSpell) Product() string {
	return ScrollVariant(s.Level) + scribedSpellPart + s.Spell
}

// Title names the scroll.
func (s ScribableSpell) Title() string { return "Spell Scroll (" + s.Name + ")" }

// Rarity is the printed rarity of a scroll of the spell's level.
func (s ScribableSpell) Rarity() string {
	if s.Level < 2 {
		return "common"
	}
	return "uncommon"
}

// ScribableSpellFor returns the spell a scribing product bears.
func ScribableSpellFor(product string) (ScribableSpell, bool) {
	for _, s := range scribableSpells {
		if s.Product() == product {
			return s, true
		}
	}
	return ScribableSpell{}, false
}

// ClericScribe is what a character's own Cleric preparation lets it scribe now:
// the prepared scribable spells and the values each scroll would save.
type ClericScribe struct {
	// Unavailable says why this character has no Cleric preparation to scribe.
	Unavailable string
	Spells      map[string]ScribeValues
}

// ClericScribing reads the scribe's own preparation. A Cleric cantrip counts
// only while it is one of the Cleric's own cantrips, so a feat's cantrip does
// not. level is the character's level, which for a single-class Cleric is also
// its Cleric level.
func ClericScribing(b *Build, sheet *CharacterSheet, level int) ClericScribe {
	switch {
	case b == nil || sheet == nil:
		return ClericScribe{Unavailable: "This character's preparation cannot be read."}
	case b.Multiclass != nil || IsMulticlassFixture(sheet):
		return ClericScribe{Unavailable: "A multiclass scribe belongs to " + scribingSpike + "."}
	case b.Class != "cleric":
		return ClericScribe{Unavailable: "Scribing this scroll needs a Cleric's own preparation. Other classes belong to " + scribingSpike + "."}
	}
	var held []string
	switch {
	case isClericCaster(b) && b.Casting.SpellCohort.Entitled && b.Casting.SpellCohort.Profile == ClericCastProfile:
		held = slices.Concat(b.Casting.SpellCohort.Spells, clericAlwaysPrepared(b, level))
	case b.Features == nil && b.Casting != nil && b.Casting.Choices != nil:
		for _, name := range slices.Concat(b.Casting.Choices.Cantrips, b.Casting.Choices.PreparedSpells) {
			held = append(held, strings.ReplaceAll(strings.ToLower(name), " ", "-"))
		}
	}
	bonus := sheet.Abilities["wisdom"].Modifier.Value + sheet.Proficiency.Value
	out := ClericScribe{Spells: map[string]ScribeValues{}}
	for _, s := range scribableSpells {
		if slices.Contains(held, s.Spell) {
			out.Spells[s.Spell] = ScribeValues{Spell: s.Spell, Class: "cleric", Level: level, SaveDC: 8 + bonus, AttackBonus: bonus}
		}
	}
	return out
}

// checkScribe revalidates the one scribe: its own preparation of the spell, and
// proficiency in Arcana or with Calligrapher's Supplies. Without Arcana it
// carries the supplies, unless the project relied on a GM ruling that assigns
// them.
func checkScribe(s ScribableSpell, w CraftWorker, owned []string, assigned bool) error {
	if w.ClericScribe.Unavailable != "" {
		return fmt.Errorf("%s", strings.TrimSuffix(w.ClericScribe.Unavailable, "."))
	}
	if _, ok := w.ClericScribe.Spells[s.Spell]; !ok {
		return fmt.Errorf("%s does not have %s prepared as a Cleric spell now", w.Name, s.Name)
	}
	if w.Arcana {
		return nil
	}
	supplies, err := EquipmentListingFor(CalligraphersSuppliesIdentity)
	if err != nil {
		return err
	}
	if !w.ProficientWith(supplies.Name) {
		return fmt.Errorf("%s has no recorded proficiency in Arcana or with %s", w.Name, supplies.Name)
	}
	if !assigned && !slices.Contains(owned, CalligraphersSuppliesIdentity) {
		return fmt.Errorf("%s has no Arcana proficiency and does not carry %s", w.Name, supplies.Name)
	}
	return nil
}

func describeScribing(p CraftProposal) (CraftDescriptor, error) {
	s, ok := ScribableSpellFor(p.Product)
	if !ok || len(p.Workers) == 0 {
		return CraftDescriptor{}, CraftRefusal(CraftRefusalFor(p.Product))
	}
	if len(p.Workers) != 1 {
		return CraftDescriptor{}, refuseCraft("Scribing a Spell Scroll takes no assistant.")
	}
	assigned := p.Rulings[RulingAssignedTool].Tool == CalligraphersSuppliesIdentity
	if err := checkScribe(s, p.Workers[0], p.Owned, assigned); err != nil {
		return CraftDescriptor{}, refuseCraft("Unavailable: %s.", err)
	}
	out := s.descriptor(p.Workers[0].ID)
	// The ruling is attached only when nothing else met the requirement.
	if assigned && checkScribe(s, p.Workers[0], p.Owned, false) != nil {
		out.Rulings = []string{RulingAssignedTool}
	}
	return out, nil
}

// descriptor is the one project that scribes the spell.
func (s ScribableSpell) descriptor(scribe string) CraftDescriptor {
	row := scribingRows[s.Level]
	return CraftDescriptor{Procedure: ProcedureScrollScribing,
		Product:      CraftProduct{Identity: s.Product(), Name: s.Title(), ItemType: "consumable", Slug: SpellScrollID, Rarity: s.Rarity()},
		Participants: []string{scribe}, Days: row.Days, CostCP: row.CostCP,
		SourceIDs: []string{ScrollScribingSourceID, ScrollVariant(s.Level), SourceID(s.Spell)}}
}

// validateScribing refuses a saved descriptor that is not exactly the one the
// table gives, so a changed cost, time, level or helper opens nothing.
func (d CraftDescriptor) validateScribing() error {
	s, ok := ScribableSpellFor(d.Product.Identity)
	if !ok || len(d.Participants) != 1 {
		return fmt.Errorf("a Spell Scroll has one scribe and one named spell")
	}
	want := s.descriptor(d.Participants[0])
	if d.Product != want.Product || d.Days != want.Days || d.CostCP != want.CostCP || d.Tool != "" || !slices.Equal(d.SourceIDs, want.SourceIDs) ||
		len(d.Rulings) > 1 || (len(d.Rulings) == 1 && d.Rulings[0] != RulingAssignedTool) {
		return fmt.Errorf("invalid Spell Scroll scribing descriptor")
	}
	return nil
}

func scrollScribingProcedure() CraftProcedure {
	p := CraftProcedure{ID: ProcedureScrollScribing, Tools: []string{CalligraphersSuppliesIdentity},
		RulingKinds: []string{RulingAssignedTool, RulingWorkdayWithoutComponents}, Describe: describeScribing}
	for _, s := range scribableSpells {
		p.Products = append(p.Products, CraftOffering{s.Product(), s.Title()})
	}
	return p
}

// scribingRefusal names why a scroll no procedure makes is refused.
func scribingRefusal(product string) (string, bool) {
	rest, ok := strings.CutPrefix(product, spellScrollVariant)
	if !ok {
		return "", false
	}
	variant, spell, named := strings.Cut(rest, scribedSpellPart)
	level, printed := scrollVariantLevel(spellScrollVariant + variant)
	switch {
	case !printed:
		return "A Spell Scroll holds a cantrip or a spell of level 1 to 9.", true
	case named && !knownSpell(spell):
		return "No SRD 5.2.1 spell list names that spell.", true
	}
	for _, s := range scribableSpells {
		if named && s.Spell == spell && s.Level != level {
			return fmt.Sprintf("A scroll bears %s at its own level, %d. The source gives no rule for scribing it at another level.", s.Name, s.Level), true
		}
	}
	return "Only Sacred Flame, Sanctuary and Revivify can be scribed from Cleric preparation, and Eldritch Blast by a Warlock. Every other spell, level and class belongs to " + scribingSpike + ".", true
}

// knownSpell reports a spell some class's printed list names.
func knownSpell(id string) bool {
	return slices.ContainsFunc([]string{"bard", "cleric", "druid", "paladin", "ranger", "sorcerer", "warlock", "wizard"}, func(class string) bool { return SpellOnClassList(class, id) })
}
