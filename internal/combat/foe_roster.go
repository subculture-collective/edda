package combat

import (
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Roster foes (docs/foe-roster.md): a foe whose facts carry a pinned
// srd521.FoeStatBlock instead of a Bandit or Beast profile.

// EncounterCounterspell casts Counterspell as the Reaction to a foe's spell
// that waits for the decision; the intent's SlotLevel is the slot.
const EncounterCounterspell = "combat-counterspell"

// EncounterAbsorb takes the Reaction of an Ioun Stone of Absorption, which cancels the
// waiting spell without a cast.
const EncounterAbsorb = "combat-absorb-spell"

// FoeSpellTrigger is a foe's spell that waits, before it takes effect, for
// the player's Counterspell decision, or for its Shield against Magic Missile.
// TargetID is then the caster.
type FoeSpellTrigger struct {
	Spell string `json:"spell"`
	// Shield says that the player can answer with Shield, and Uncountered that it
	// can't cast Counterspell.
	Shield      bool `json:"shield,omitempty"`
	Uncountered bool `json:"uncountered,omitempty"`
	// Stone names the Ioun Stone that can cancel it, and Level is the spell's.
	Stone string `json:"stone,omitempty"`
	Level int    `json:"level,omitempty"`
}

// Casting words what the foe is doing: "casting Hold Person on you".
func (t FoeSpellTrigger) Casting() string {
	switch t.Spell {
	case srd521.HoldPersonSpell:
		return "casting Hold Person on you"
	case srd521.MagicMissileSpell:
		return "casting Magic Missile at you"
	}
	return "casting Healing Word on itself"
}

// Answers names what the player can answer it with.
func (t FoeSpellTrigger) Answers() string {
	var with []string
	if t.Shield {
		with = append(with, "Shield")
	}
	if !t.Uncountered {
		with = append(with, "Counterspell")
	}
	if t.Stone != "" {
		with = append(with, "the "+t.Stone)
	}
	return strings.Join(with, " or ")
}

// RosterOf is creature id's roster stat block, or nil.
func (e *Encounter) RosterOf(id uuid.UUID) *srd521.FoeStatBlock {
	if facts, ok := e.FactsOf(id); ok {
		return facts.Foe
	}
	return nil
}

// FoeTurn plans the focus roster foe's attack. Beyond every played attack's
// reach or normal range it first walks toward the player. It then makes the
// first attack legal without Disadvantage at the distance, or none. It
// returns the feet closed and the action ID, or "".
func (e *Encounter) FoeTurn() (int, string, error) {
	if e.Foe == nil {
		return 0, "", fmt.Errorf("explicit roster foe required")
	}
	reach, err := e.foeReach()
	if err != nil {
		return 0, "", err
	}
	closed, _, err := e.Approach(reach)
	if err != nil {
		return 0, "", err
	}
	if e.Status != "active" {
		return closed, "", nil
	}
	return closed, e.FoeAttackNow(), nil
}

// FoeAttackNow is the first attack the focus roster foe makes from where it
// stands without Disadvantage, or "". Unseen targets and Total Cover need
// rulings Edda does not make.
func (e *Encounter) FoeAttackNow() string {
	if e.Foe == nil || e.Space == nil || e.Space.Validate() != nil || !*e.Space.LineOfSight || e.Space.Cover == "total" {
		return ""
	}
	held, attacks := e.player().Conditions, e.Foe.Attacks()
	if body := e.Foe.Body(); body != nil && e.Grips(e.npc().ID, e.player().ID) {
		// A Bugbear that holds its target strikes it instead of grabbing it again.
		slices.SortStableFunc(attacks, func(a, b string) int {
			switch grip := body.Rider(a).Grip; {
			case grip == body.Rider(b).Grip:
				return 0
			case grip:
				return -1
			}
			return 1
		})
	}
	for _, id := range attacks {
		if !e.armed(e.npc().ID, id) {
			continue
		}
		// An attack whose save rider gives a condition the player already has
		// adds nothing: the Ghoul bites instead of clawing a Paralyzed target.
		if rider, _ := e.Foe.Rider(id); rider != nil && held.Has(rider.Condition) {
			continue
		}
		if _, a, err := e.Foe.FoeAttack(id); err == nil && (e.Space.Behind == nil || a.Attack.Kind != "melee") && srd521.FoeAttackLegal(a, *e.Space.DistanceFeet) && !e.blown(a) && !e.drowned(a) {
			return id
		}
	}
	return ""
}

// FoeHoldPersonNow reports that the focus roster foe casts Hold Person on the
// player as its Action this turn: a Cultist Fanatic with its daily use unspent,
// whose Action is free, that the player sees within 60 feet. The player is a
// Humanoid (Edda records no species) and is not already held or down.
func (e *Encounter) FoeHoldPersonNow() bool {
	foe := e.Active()
	if e.Foe == nil || e.Space == nil || foe.ID != e.FocusFoe().ID || !e.Budget.Action || foe.BefuddlementCast != "" || foe.HP <= 0 || foe.Quelled || e.player().Quelled || e.Silenced(foe.ID) || e.Unseen(foe.ID) || !e.Space.SeenWithin(srd521.CounterspellRangeFeet) {
		return false
	}
	player := e.player()
	return player.HP > 0 && srd521.FoeCastsHoldPerson(*e.Foe, foe.UseSpent(srd521.FoeHoldPerson), true, player.Conditions.Has(srd521.ConditionParalyzed))
}

// FoeMissilesNow reports that the focus roster foe casts Magic Missile at the player as
// its Action this turn, from where it stands: a foe that has the spell at will, sees the
// player within 120 feet and has no attack it can make from there. It doesn't cast into a
// Shield or a Globe of Invulnerability, nor again once the darts did nothing. Under Slow
// the spell could fail, so it closes in instead.
func (e *Encounter) FoeMissilesNow() bool {
	foe, level := e.Active(), e.Foe.MissileLevel()
	if level == 0 || e.Space == nil || foe.ID != e.FocusFoe().ID || !e.Budget.Action || foe.BefuddlementCast != "" || foe.HP <= 0 || foe.UseSpent(srd521.FoeMissiles) || foe.Quelled || e.player().Quelled || e.Silenced(foe.ID) || e.Slowed(foe.ID) || e.NPCCharmed() {
		return false
	}
	player := e.player()
	return player.HP > 0 && !e.Shielded(player.ID) && !e.Globed(foe.ID, player.ID, level) && e.Space.Behind == nil && e.Space.SeenWithin(srd521.MissileRangeFeet) && e.FoeSeesPlayer() && e.FoeAttackNow() == ""
}

// NoteFortitude records an Undead Fortitude save for the confirmation's receipt.
func (e *Encounter) NoteFortitude(r *srd521.UndeadFortitudeReceipt) {
	e.foeFortitude = append(e.foeFortitude, r)
}

// Fortitudes are the Undead Fortitude saves this confirmation rolled, in order.
func (e *Encounter) Fortitudes() []*srd521.UndeadFortitudeReceipt {
	if e == nil {
		return nil
	}
	return e.foeFortitude
}

// NoteProtected records a creature that Gift of the Protectors kept from dropping to 0.
func (e *Encounter) NoteProtected(id uuid.UUID) {
	if e != nil {
		e.protected = append(e.protected, id)
	}
}

// Protected are the creatures it kept in this confirmation, in order.
func (e *Encounter) Protected() []uuid.UUID {
	if e == nil {
		return nil
	}
	return e.protected
}

// UseSpent reports a limited use the actor has spent in this encounter.
func (a EncounterActor) UseSpent(use string) bool { return slices.Contains(a.SpentUses, use) }

// FoeSpellPending reports a foe's spell waiting for the Counterspell decision.
func (e *Encounter) FoeSpellPending() bool {
	return e.Reaction != nil && e.Reaction.Pending != nil && e.Reaction.Pending.FoeSpell != nil
}

// SpendAbsorb spends the Reaction that an Ioun Stone of Absorption takes to cancel the
// waiting spell. It is no cast, so a rage doesn't stop it.
func (e *Encounter) SpendAbsorb() error {
	if e.Status != "active" || e.Active().Player || e.Reaction == nil || !e.Reaction.Available || !e.FoeSpellPending() || e.Reaction.Pending.FoeSpell.Stone == "" {
		return fmt.Errorf("No eligible reaction is pending.")
	}
	e.Reaction.Available = false
	return nil
}

// SpendCounterspell spends the player's Reaction on the pending spell.
func (e *Encounter) SpendCounterspell() error {
	if reason := e.RageCastReason(); reason != "" {
		return fmt.Errorf("%s", reason)
	}
	if e.Status != "active" || e.Active().Player || e.Reaction == nil || !e.Reaction.Available || !e.FoeSpellPending() || e.Reaction.Pending.FoeSpell.Uncountered {
		return fmt.Errorf("No eligible reaction is pending.")
	}
	e.Reaction.Available = false
	return nil
}

// MeleeAttack is the first played melee attack of a roster foe, or "": its
// Opportunity Attack and its attack on an ally within 5 feet.
func MeleeAttack(p *srd521.FoeStatBlock) string {
	if p == nil {
		return ""
	}
	for _, id := range p.Attacks() {
		if _, a, err := p.FoeAttack(id); err == nil && a.Attack.Kind == "melee" {
			return id
		}
	}
	return ""
}

// IsMeleeAttack reports that id is one of the roster foe's melee attacks.
func IsMeleeAttack(p *srd521.FoeStatBlock, id string) bool {
	if p == nil {
		return false
	}
	_, a, err := p.FoeAttack(id)
	return err == nil && a.Attack.Kind == "melee"
}

// MeleeAttackOn is a roster foe's attack on a creature of creatureType beside
// it: the first melee attack whose save rider can add something, or its last
// melee attack when none can (the Ghoul bites an Undead or a Paralyzed
// creature).
func MeleeAttackOn(p *srd521.FoeStatBlock, creatureType string, held srd521.Conditions) string {
	if p == nil {
		return ""
	}
	chosen := ""
	for _, id := range p.Attacks() {
		_, a, err := p.FoeAttack(id)
		if err != nil || a.Attack.Kind != "melee" {
			continue
		}
		chosen = id
		rider, _ := p.Rider(id)
		if rider == nil {
			return id
		}
		if spared, err := p.RiderSpares(id, creatureType, ""); err == nil && !spared && !held.Has(rider.Condition) {
			return id
		}
	}
	return chosen
}

// NoteFoeSpell records a resolved foe spell for the confirmation's receipt.
func (e *Encounter) NoteFoeSpell(r *srd521.FoeSpellReceipt) { e.foeSpells = append(e.foeSpells, r) }

// FoeSpells are the foe spells this confirmation resolved, in order.
func (e *Encounter) FoeSpells() []*srd521.FoeSpellReceipt { return e.foeSpells }
