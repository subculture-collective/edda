package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// FamiliarHelp is the order to take the Help action, which any familiar can: its opening
// gives the next attack roll of an ally against the foe Advantage.
const FamiliarHelp = "help"

// FamiliarStay is the order to go beside a foe and stay there with the Dodge action, from
// where the familiar can deliver a touch spell.
const FamiliarStay = "stay"

// FamiliarStands reports an order that lasts until the familiar is told something else. Any
// other is one action.
func FamiliarStands(order string) bool { return order == FamiliarHelp || order == FamiliarStay }

// The special forms of Pact of the Chain that fight with a roster stat block (#1535), and
// what a familiar does on its own turn. A familiar can't attack, but it takes other
// actions as normal and always obeys, so an order costs its caster nothing: the
// Pseudodragon's Sting, the Quasit's Scare, the Sprite's Heart Sight, and the Invisibility
// and Shape-Shift of those that have them (creature_actions.go).
var rosterFamiliars = []string{FoeImp, FoePseudodragon, FoeQuasit, FoeSkeleton, FoeSprite}

// familiarRecord is a form's validated stat block and its revision.
func familiarRecord(form string) (Monster, string, error) {
	if slices.Contains(rosterFamiliars, form) {
		return FoeRecord(form)
	}
	c, err := SmallCreature(form)
	return c.Record, c.Version, err
}

// familiarBlock is the roster stat block a familiar fights with, or nil for a form that
// has none.
func (s Summon) familiarBlock() *FoeStatBlock {
	if !s.ChainForm || !slices.Contains(rosterFamiliars, s.Kind) {
		return nil
	}
	return &FoeStatBlock{Slug: s.Kind, Version: s.Version}
}

// FamiliarOrder is one action that a familiar takes on its next turn when its caster says
// so.
type FamiliarOrder struct {
	ID string `json:"id"`
	// What completes "Your familiar ... on its next turn".
	What string `json:"what"`
}

// BlockOrders lists the actions other than an attack that a familiar's stat block has.
func (s Summon) BlockOrders() []FamiliarOrder {
	if !s.Familiar() {
		return nil
	}
	var out []FamiliarOrder
	add := func(id, what string) { out = append(out, FamiliarOrder{ID: id, What: what}) }
	if s.Kind == FoePseudodragon {
		add(FoeSting, "stings the nearest foe it can get to")
	}
	if FoeTacticPlays(s.Kind, FoeTacticScare) {
		add(FoeTacticScare, fmt.Sprintf("uses Scare on the nearest foe within %d feet", ScareRangeFeet))
	}
	if FoeTacticPlays(s.Kind, FoeTacticHeartSight) {
		add(FoeTacticHeartSight, "uses Heart Sight on the nearest foe it can get to")
	}
	if FoeTacticPlays(s.Kind, FoeTacticInvisibility) {
		add(FoeTacticInvisibility, "casts Invisibility on itself")
	}
	for _, form := range ShiftFormNames(s.Kind) {
		what := "takes the form of a " + form
		if form == FoeTrueForm {
			what = "returns to its true form"
		}
		add(FoeShapeShiftPrefix+form, what)
	}
	return out
}

// FamiliarOrders lists what a familiar can be told to do on its turns besides an attack and
// the Dodge action.
func (s Summon) FamiliarOrders() []FamiliarOrder {
	if !s.Familiar() {
		return nil
	}
	return append(s.BlockOrders(),
		FamiliarOrder{ID: FamiliarHelp, What: "takes the Help action against a foe"},
		FamiliarOrder{ID: FamiliarStay, What: "stays beside a foe and takes the Dodge action"})
}

// Order is the action its caster told a familiar to take, or nil for an attack, the Dodge
// action or no order.
func (s Summon) Order() *FamiliarOrder {
	for _, o := range s.FamiliarOrders() {
		if o.ID == s.Command {
			return &o
		}
	}
	return nil
}

// ShiftFormNames lists the forms a creature with Shape-Shift takes, its true one last.
func ShiftFormNames(slug string) []string {
	var out []string
	for form := range shiftForms[slug] {
		if form != FoeTrueForm {
			out = append(out, form)
		}
	}
	slices.Sort(out)
	if len(out) > 0 {
		out = append(out, FoeTrueForm)
	}
	return out
}

// FormPace is the walking or flying Speed, whichever is faster, that a familiar has in a
// form of its Shape-Shift. Investment of the Chain Master's Speed stays.
func (s Summon) FormPace(form string) (int, error) {
	record, err := s.Record()
	if err != nil {
		return 0, err
	}
	if form == "" || form == FoeTrueForm {
		return max(record.Speeds["walk"], record.Speeds["fly"]), nil
	}
	f, ok := shiftForms[s.Kind][form]
	if !ok {
		return 0, fmt.Errorf("unsupported Shape-Shift form %q", form)
	}
	pace := max(f.walk, f.fly)
	if s.Investment == InvestmentFly {
		pace = max(pace, InvestmentFeet)
	}
	return pace, nil
}

// CanFly reports a creature with a Fly Speed: its stat block's, that of the form it has
// taken, or the one Investment of the Chain Master gave a familiar.
func CanFly(m Monster, block *FoeStatBlock, bond *Summon) bool {
	if bond != nil && bond.Investment == InvestmentFly {
		return true
	}
	if block != nil && block.Form != "" {
		return shiftForms[block.Slug][block.Form].fly > 0
	}
	return m.Speeds["fly"] > 0
}

// FamiliarSaveDC is the DC of a saving throw that a familiar forces: its stat block's, or
// the caster's spell save DC with Investment of the Chain Master (#1549).
func FamiliarSaveDC(s Summon, printed, casterDC int) int {
	if s.Familiar() && s.Investment != "" && casterDC > 0 {
		return casterDC
	}
	return printed
}

// TurnsDamage is the damage type that a hit of the commanded familiar deals in place of
// kind. Only Bludgeoning, Piercing or Slashing damage changes.
func (s Summon) TurnsDamage(kind string) string {
	if changed := changedDamage[s.Command]; s.Familiar() && s.Investment != "" && changed != "" && physicalDamage(strings.ToLower(kind)) {
		return changed
	}
	return kind
}

// FamiliarTakes is the damage a familiar takes from amount of one type after everything its
// stat block says about it.
func (s Summon) FamiliarTakes(kind string, amount int) int {
	record, err := s.Record()
	if err != nil {
		return amount
	}
	taken, resisted := StatBlockDamage(record, kind, amount)
	if len(resisted) > 0 {
		taken /= 2
	}
	return taken
}

// Turned changes the damage of the commanded familiar's hit to the type its caster chose.
func (s Summon) Turned(r *AttackReceipt) {
	if s.TurnsDamage(r.DamageType) == r.DamageType {
		return
	}
	r.DamageType = s.TurnsDamage(r.DamageType)
	r.SourceIDs = append(r.SourceIDs, investmentSource)
}

// FamiliarStrikes lists the entries of the attack that Pact of the Chain lets a familiar
// make in place of its caster: with its own damage and, for one that Investment of the
// Chain Master infused, with the changed types.
func (s Summon) FamiliarStrikes() []string {
	var out []string
	for _, entry := range []string{SummonCommandAttack, SummonCommandAttackNecrotic, SummonCommandAttackRadiant} {
		if _, err := FamiliarAttack(s, entry, ""); err == nil {
			out = append(out, entry)
		}
	}
	return out
}

// SheetFamiliar is what a character's sheet tells of the familiar at its scene.
type SheetFamiliar struct {
	Name string `json:"name"`
	// Orders are the actions it takes in a fight when its caster says so, and Strikes the
	// entries of Pact of the Chain's exchange, without that invocation none.
	Orders  []FamiliarOrder `json:"orders,omitempty"`
	Strikes []string        `json:"strikes,omitempty"`
}
