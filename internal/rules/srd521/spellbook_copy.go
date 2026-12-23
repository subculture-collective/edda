package srd521

import "fmt"

// SpellbookCopy copies the Wizard spell an owned Spell Scroll holds into the
// reader's own spellbook (SRD 5.2.1 PDF pp. 77, 244; adapted, see
// Attribution). It costs coins, so it is one of the economy actions.
const SpellbookCopy = "spellbook-copy"

// SpellbookCopySources are the rules a copied scroll applies.
func SpellbookCopySources() []string {
	return []string{wizardSpellcastingSource, "srd-5.2.1:content/items/spell-scroll"}
}

// ScrollCopy is what copying one scroll's spell takes.
type ScrollCopy struct {
	Spell string `json:"spell"`
	Name  string `json:"name"`
	// Level is the spell's own level, whatever level the scroll casts it at.
	Level   int   `json:"level"`
	DC      int   `json:"dc"`
	Hours   int   `json:"hours"`
	PriceCP int64 `json:"price_cp"`
}

// SpellbookCopyReceipt is the public account of one copied, or spoiled, scroll.
type SpellbookCopyReceipt struct {
	ScrollCopy
	Check  CheckReceipt `json:"check"`
	Copied bool         `json:"copied"`
	// TimeFrom and TimeAfter are campaign seconds.
	TimeFrom  int            `json:"time_before"`
	TimeAfter int            `json:"time_after"`
	Recharges []ItemRecharge `json:"recharges,omitempty"`
	// Expired is a spell whose Concentration ended meanwhile.
	Expired string `json:"expired,omitempty"`
}

// PlanScrollCopy prices copying a scroll's spell into the book, or says why
// the Wizard can't. It changes nothing.
func PlanScrollCopy(b *Build, level int, spell string) (*ScrollCopy, error) {
	book, err := wizardSpellbook(b, level)
	if err != nil || b.Multiclass != nil {
		return nil, fmt.Errorf("only a Wizard can copy a spell into a spellbook")
	}
	features := *b.Features
	features.Spellbook = book.clone()
	trial := *b
	trial.Features = &features
	entry, _ := WizardListSpell(spell)
	hours, gold := CopyFoundSpellCost(entry.Level)
	if _, err := CopyFoundSpell(&trial, level, spell, hours, gold); err != nil {
		return nil, err
	}
	return &ScrollCopy{Spell: spell, Name: entry.Name, Level: entry.Level, DC: 10 + entry.Level, Hours: hours, PriceCP: int64(gold) * 100}, nil
}

// CopyCheck is the check that copies a scroll's spell.
func CopyCheck() Check {
	return Check{Kind: AbilityCheck, Ability: "intelligence", Skill: "arcana"}
}
