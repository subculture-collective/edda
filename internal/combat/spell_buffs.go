package combat

import (
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Spells whose effect lives on the player in an encounter and is read when a
// foe attacks it, or when it moves. Each is a turn effect on the caster.
const (
	// TurnEffectMirrorImage is Mirror Image: Amount duplicates remain, and the
	// spell ends when the last is destroyed. It takes no Concentration.
	TurnEffectMirrorImage = "mirror-image"
	// TurnEffectFireShield is Fire Shield: Choice is the shield, warm or
	// chill. It takes no Concentration.
	TurnEffectFireShield = "fire-shield"
	// TurnEffectExpeditious is Expeditious Retreat: while the caster
	// concentrates, a Bonus Action Dash.
	TurnEffectExpeditious = "expeditious-retreat"
	// TurnEffectHaste is Haste on a creature: Speed doubled
	// (EncounterActor.HasteSpell), +2 Armor Class, Advantage on Dexterity
	// saving throws and a limited extra action. Concentration.
	TurnEffectHaste = "haste"
	// HasteFromPotion is the Choice of a Potion of Speed's Haste, which takes no
	// Concentration and leaves no lethargy.
	HasteFromPotion = "potion"
	// TurnEffectLethargy is the wave of lethargy that follows Haste: Choice is
	// the Incapacitated instance it gave, and the actor's Speed is 0 (
	// EncounterActor.Lethargic). It ends as the creature's next turn ends.
	TurnEffectLethargy = "haste-lethargy"
	// TurnEffectShield is Shield on the caster: +5 Armor Class until the start
	// of its next turn. It takes no Concentration.
	TurnEffectShield = "shield"
	// TurnEffectSmiteProtection is the Oath of Devotion's Smite of
	// Protection on the player: Half Cover until the start of its next turn.
	TurnEffectSmiteProtection = "smite-of-protection"
	// TurnEffectBestowCurse is Bestow Curse on a creature that failed its
	// Wisdom save: Choice is the curse (an ability, "attack", "dodge" or
	// "necrotic"). The Dodge curse saves at the start of each of its turns
	// (Ability, DC). It ends with the caster's Concentration.
	TurnEffectBestowCurse = "bestow-curse"
	// TurnEffectConfusion is Confusion on a creature that failed its Wisdom
	// save: no Bonus Action or Reaction, a d10 turn table at the start of each
	// of its turns, and a Wisdom save at the end of each that ends the spell on
	// a success. It ends with the caster's Concentration.
	TurnEffectConfusion = "confusion"
	// TurnEffectDance is Irresistible Dance on a creature that succeeded on its
	// Wisdom save: it dances comically until the end of its next turn and spends
	// all its movement dancing in place (EncounterActor.Dancing, a Speed of 0).
	TurnEffectDance = "irresistible-dance"
	// TurnEffectRottingFist is a Mummy's curse on a creature other than a
	// character: it can't regain Hit Points until the curse ends. A character
	// keeps its curse outside encounters too (srd521.Curse).
	TurnEffectRottingFist = "rotting-fist"
)

// replaceTurnEffect ends the creature's earlier effect of kind: the spell
// doesn't combine with itself.
func (e *Encounter) replaceTurnEffect(target uuid.UUID, kind string) {
	for _, t := range slices.Clone(e.TurnEffects) {
		if t.Kind == kind && t.TargetID == target {
			e.EndTurnEffect(t.ID, t.TargetID)
		}
	}
}

// AddSelfSpell records a spell effect of kind on the caster for rounds, in
// place of the same kind from an earlier cast.
func (e *Encounter) AddSelfSpell(t TurnEffect, rounds int) {
	e.replaceTurnEffect(t.TargetID, t.Kind)
	// A new Haste on a creature that is hasted takes the place of the old one,
	// which ends without lethargy.
	if t.Kind == TurnEffectHaste {
		e.LethargyDue = slices.DeleteFunc(slices.Clone(e.LethargyDue), func(id uuid.UUID) bool { return id == t.TargetID })
	}
	e.AddTurnEffect(t, rounds)
}

// MirrorImages is how many duplicates the creature has left.
func (e *Encounter) MirrorImages(id uuid.UUID) int {
	if t := e.turnEffectOn(id, TurnEffectMirrorImage); t != nil {
		return t.Amount
	}
	return 0
}

// SetMirrorImages saves how many duplicates remain after a hit. None remaining
// ends the spell.
func (e *Encounter) SetMirrorImages(id uuid.UUID, left int) {
	t := e.turnEffectOn(id, TurnEffectMirrorImage)
	switch {
	case t == nil:
	case left <= 0:
		e.EndTurnEffect(t.ID, id)
	default:
		t.Amount = left
	}
}

// FireShieldOf is the creature's live Fire Shield, or "" for none: "warm" or
// "chill".
func (e *Encounter) FireShieldOf(id uuid.UUID) (cast, choice string) {
	if e == nil || e.Status != "active" {
		return "", ""
	}
	if t := e.turnEffectOn(id, TurnEffectFireShield); t != nil {
		return t.ID, t.Choice
	}
	return "", ""
}

// Hasted reports a creature under Haste.
func (e *Encounter) Hasted(id uuid.UUID) bool {
	return e != nil && e.turnEffectOn(id, TurnEffectHaste) != nil
}

// ArmorBonus is what a live Haste (2) and a live Shield (5) add to the
// creature's Armor Class.
func (e *Encounter) ArmorBonus(id uuid.UUID) int {
	bonus := 0
	if e.Hasted(id) {
		bonus += srd521.HasteArmorBonus
	}
	if e.Shielded(id) {
		bonus += srd521.ShieldArmorBonus
	}
	return bonus
}

// AddShield records Shield on the player, lasting until the start of its next
// turn: the first turn of its that begins after now.
func (e *Encounter) AddShield(player uuid.UUID, cast string) {
	e.untilNextTurn(player, TurnEffect{ID: cast, Kind: TurnEffectShield, Spell: srd521.ShieldSpell, CasterID: player, TargetID: player})
}

// AddSmiteProtection records Smite of Protection on the player, lasting until
// the start of its next turn. radius is the reach of its Aura of Protection in
// feet, which covers its allies too.
func (e *Encounter) AddSmiteProtection(player uuid.UUID, cast string, radius int) {
	e.untilNextTurn(player, TurnEffect{ID: cast, Kind: TurnEffectSmiteProtection, Spell: srd521.DivineSmiteSpell, CasterID: player, TargetID: player, Amount: radius})
}

// CoverOf is the creature's cover: the declared cover, or Half Cover from
// Nature's Sanctuary or a live Smite of Protection when that is better. Cover
// never adds up.
func (e *Encounter) CoverOf(id uuid.UUID, declared string) string {
	if (declared != "none" && declared != "") || e == nil {
		return declared
	}
	if e.InSanctuary(id) || e.inSmiteProtection(id) {
		return "half"
	}
	return declared
}

// inSmiteProtection reports a creature in the aura of a live Smite of
// Protection: the Paladin, or a living ally whose ruled distance from the
// Paladin is within the aura. An unresolved distance is outside it, and the
// aura covers no one while its Paladin is Incapacitated.
func (e *Encounter) inSmiteProtection(id uuid.UUID) bool {
	paladin := e.player()
	if paladin == nil || paladin.IsIncapacitated() {
		return false
	}
	smite := e.turnEffectOn(paladin.ID, TurnEffectSmiteProtection)
	if smite == nil {
		return false
	}
	distance := e.DistanceTo(id)
	return id == paladin.ID || e.IsAlly(id) && distance >= 0 && distance <= smite.Amount
}

// untilNextTurn adds a self effect that ends when the player's next turn
// begins.
func (e *Encounter) untilNextTurn(player uuid.UUID, effect TurnEffect) {
	round, turn := e.Round, 0
	for i, a := range e.Actors {
		if a.ID == player {
			turn = i
		}
	}
	if turn <= e.Turn {
		round++
	}
	e.AddSelfSpell(effect, 0)
	last := &e.TurnEffects[len(e.TurnEffects)-1]
	last.EndsRound, last.EndsTurn = round, turn
}

// Shielded reports a creature under a live Shield.
func (e *Encounter) Shielded(id uuid.UUID) bool {
	return e != nil && e.turnEffectOn(id, TurnEffectShield) != nil
}

// Expeditious reports a creature that concentrates on Expeditious Retreat.
func (e *Encounter) Expeditious(id uuid.UUID) bool {
	return e != nil && e.Status == "active" && e.turnEffectOn(id, TurnEffectExpeditious) != nil
}

// Hasten doubles the actor's Speed and gives it the movement the doubling adds
// this turn, as Haste's cast does. Its record is the turn effect.
func (e *Encounter) Hasten(id uuid.UUID) {
	a := e.actor(id)
	if a == nil || a.HasteSpell {
		return
	}
	before := actorSpeed(*a)
	a.HasteSpell = true
	if e.Status == "active" && e.Active().ID == id {
		e.Budget.Movement += actorSpeed(*a) - before
		e.Budget.HasteAction = true
	}
}

// GrantDash adds the active actor's Speed to this turn's movement, as the Dash
// action does, without spending an action.
func (e *Encounter) GrantDash() {
	if e.Status == "active" && !e.Budget.SpeedZero {
		e.Budget.Movement += actorSpeed(*e.Active())
	}
}

// Cursed is the curse a creature bears from Bestow Curse, or "".
func (e *Encounter) Cursed(id uuid.UUID) string {
	if e == nil {
		return ""
	}
	if t := e.turnEffectOn(id, TurnEffectBestowCurse); t != nil {
		return t.Choice
	}
	return ""
}

// CursedSave reports a creature whose Bestow Curse or Contagion names ability:
// it has Disadvantage on saving throws with it.
func (e *Encounter) CursedSave(id uuid.UUID, ability string) bool {
	curse := e.Cursed(id)
	return curse != "" && curse == ability || e != nil && e.contagious(id, ability)
}

// Confused reports a creature that failed Confusion's save.
func (e *Encounter) Confused(id uuid.UUID) bool {
	return e != nil && e.turnEffectOn(id, TurnEffectConfusion) != nil
}

// TakeLethargyDue returns, and clears, the creatures whose Haste ended since the
// engine last settled.
func (e *Encounter) TakeLethargyDue() []uuid.UUID {
	due := e.LethargyDue
	e.LethargyDue = nil
	return due
}

// Lethargic reports a creature under Haste's wave of lethargy.
func (e *Encounter) Lethargic(id uuid.UUID) bool {
	return e != nil && e.turnEffectOn(id, TurnEffectLethargy) != nil
}

// AddLethargy records the lethargy whose Incapacitated instance is instance on a
// creature whose Haste has just ended, until the end of its next turn: that turn
// when it is just starting (thisTurn), else its following one. Its Speed is 0,
// and a turn it is already in has no movement left.
func (e *Encounter) AddLethargy(id uuid.UUID, instance string, thisTurn bool) {
	a := e.actor(id)
	if a == nil || e.Lethargic(id) {
		return
	}
	index := slices.IndexFunc(e.Actors, func(o EncounterActor) bool { return o.ID == id })
	round := e.Round
	if !thisTurn && index <= e.Turn {
		round++
	}
	// The effect runs out as the turn after that one starts.
	end := TurnEffect{ID: instance, Kind: TurnEffectLethargy, Spell: srd521.HasteSpell, CasterID: id, TargetID: id, Choice: instance, EndsRound: round, EndsTurn: index + 1}
	if index+1 >= len(e.Actors) {
		end.EndsRound, end.EndsTurn = round+1, 0
	}
	e.TurnEffects = append(slices.Clone(e.TurnEffects), end)
	a.Lethargic = true
	if e.Status == "active" && e.Active().ID == id {
		e.Budget.Movement, e.Budget.HasteAction = 0, false
	}
}

// Dancing reports a creature held in place by Irresistible Dance.
func (e *Encounter) Dancing(id uuid.UUID) bool {
	if e == nil {
		return false
	}
	a := e.actor(id)
	return e.turnEffectOn(id, TurnEffectDance) != nil || (a != nil && a.HasFromSource(srd521.ConditionCharmed, srd521.SourceID(srd521.IrresistibleDanceSpell)))
}

// AddDance records Irresistible Dance's success on a creature, until the end of
// its next turn: that turn if it has yet to take it this round, else its
// following one. Its Speed is 0 meanwhile, and a turn it is already in has no
// movement left. A second cast does not extend it.
func (e *Encounter) AddDance(id uuid.UUID, caster uuid.UUID, cast string) {
	a := e.actor(id)
	if a == nil || e.Dancing(id) {
		return
	}
	index := slices.IndexFunc(e.Actors, func(o EncounterActor) bool { return o.ID == id })
	round := e.Round
	if index <= e.Turn {
		round++
	}
	// The effect runs out as the turn after the creature's own starts.
	end := TurnEffect{ID: cast, Kind: TurnEffectDance, Spell: srd521.IrresistibleDanceSpell, CasterID: caster, TargetID: id, EndsRound: round, EndsTurn: index + 1}
	if index+1 >= len(e.Actors) {
		end.EndsRound, end.EndsTurn = round+1, 0
	}
	e.TurnEffects = append(slices.Clone(e.TurnEffects), end)
	a.Dancing = true
	if e.Status == "active" && e.Active().ID == id {
		e.Budget.Movement = 0
	}
}

// FlameBlade is the creature's live Flame Blade, or nil.
func (e *Encounter) FlameBlade(id uuid.UUID) *TurnEffect {
	return e.turnEffectOn(id, TurnEffectFlameBlade)
}

// SetFlameBladeReleased lets go of the creature's Flame Blade or calls it back.
// The spell and its Concentration go on either way.
func (e *Encounter) SetFlameBladeReleased(id uuid.UUID, released bool) bool {
	t := e.FlameBlade(id)
	if t == nil {
		return false
	}
	t.Choice = ""
	if released {
		t.Choice = FlameBladeReleased
	}
	return true
}
