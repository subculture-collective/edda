package srd521

import "fmt"

const (
	// ItemAbsorbedKey counts the levels of the spells an Ioun Stone of Absorption
	// has canceled. At AbsorbLevels it burns out.
	ItemAbsorbedKey = "srd521_absorbed"
	AbsorbLevels    = 20

	absorbLess, absorbGreater = 4, 8
)

// absorbs is the highest level of a spell each kind of Ioun Stone cancels, the lesser
// kind first, so that a character with both spends the one that can do less.
var absorbs = []struct {
	variant string
	level   int
}{{"absorption", absorbLess}, {"greater-absorption", absorbGreater}}

func init() {
	for _, a := range absorbs {
		wornEffects[IounStoneID+"/"+a.variant] = wornEffect{attune: true,
			gives: fmt.Sprintf("while it orbits your head you can take a Reaction to cancel a spell of level %d or lower cast by a creature you can see; once it has canceled %d levels of spells, it loses its magic", a.level, AbsorbLevels),
			tells: fmt.Sprintf("in a fight, the character can take a Reaction to cancel a spell of level %d or lower cast by a creature it can see", a.level)}
	}
}

// AbsorbingStone is the Ioun Stone orbiting a character's head that can cancel a spell
// of that level, or "".
func AbsorbingStone(stats []byte, level, now int) (id, name string) {
	for _, a := range absorbs {
		if level < 1 || level > a.level {
			continue
		}
		if item, ok := wornNow(stats, now, func(i wornItem) bool { return i.Family == IounStoneID && i.Variant == a.variant }); ok {
			return item.id, item.Name
		}
	}
	return "", ""
}

// absorbedText says how much of its magic an Ioun Stone of Absorption has spent.
func (m MagicItem) absorbedText() string {
	if m.Absorbed == 0 {
		return ""
	}
	return fmt.Sprintf("; it has canceled %d of its %d levels", m.Absorbed, AbsorbLevels)
}

// Absorption is what an Ioun Stone of Absorption did to a spell.
type Absorption struct {
	ItemID string `json:"item_id"`
	Item   string `json:"item"`
	Level  int    `json:"level"`
	Before int    `json:"absorbed_before"`
	After  int    `json:"absorbed_after"`
	// Spent says the stone burned out.
	Spent bool             `json:"spent,omitempty"`
	Spell *FoeSpellReceipt `json:"spell"`
}

// AbsorbSpell cancels a spell of that level with a stone that has canceled before
// levels so far.
func AbsorbSpell(id, name string, before int, spell *FoeSpellReceipt, level int) (*Absorption, error) {
	if id == "" || before < 0 || before >= AbsorbLevels || spell == nil || level < 1 || level > absorbGreater {
		return nil, fmt.Errorf("no Ioun Stone can cancel this spell")
	}
	spell.Countered, spell.Stone = true, name
	r := &Absorption{ItemID: id, Item: name, Level: level, Before: before, After: before + level, Spell: spell}
	r.Spent = r.After >= AbsorbLevels
	return r, nil
}

// Note words the cancellation.
func (r *Absorption) Note() string {
	text := fmt.Sprintf("%s (Reaction).%s", r.Item, r.Spell.Note())
	if r.Spent {
		return text + fmt.Sprintf(" The stone has canceled %d levels of spells: it burns out, turns dull gray and falls, without magic.", r.After)
	}
	return text + fmt.Sprintf(" The stone has canceled %d of its %d levels of spells.", r.After, AbsorbLevels)
}
