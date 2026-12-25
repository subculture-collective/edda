package combat

import (
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// SpellZone is the caster's live Insect Plague or Sleet Storm in the encounter.
// Its membership is the caster's ruled area, narrowed to the encounter's
// actors, and is synced whenever an action is confirmed. The caster's saved
// Concentration owns the cast: when it ends, so does the zone.
type SpellZone struct {
	CastID   string      `json:"cast_id"`
	Spell    string      `json:"spell"`
	CasterID uuid.UUID   `json:"caster_id"`
	Slot     int         `json:"slot"`
	Members  []uuid.UUID `json:"members"`
	// Near lists the creatures within 10 feet of a Wall of Fire's hot side,
	// which it burns at the end of their turns.
	Near []uuid.UUID `json:"near,omitempty"`
	// Saved maps a creature to the turn of its last save, so a zone forces
	// one save per creature per turn.
	Saved map[string]string `json:"saved,omitempty"`
	// Anchor is a Web's ruled anchoring (srd521.WebAnchored, WebSurface or
	// WebUnanchored). Round and Turn name the turn the zone was cast or first
	// held on; an unanchored Web ends at the start of the caster's next turn.
	Anchor string `json:"anchor,omitempty"`
	Round  int    `json:"round,omitempty"`
	Turn   int    `json:"turn,omitempty"`
	// Stage is the turn of a spell that does something else on each of them
	// (srd521.HasTurns): 1 on the turn it was cast.
	Stage int `json:"stage,omitempty"`
	// DC is the caster's spell save DC, which a creature restrained by the
	// zone's webs must beat to break free. It is never shown.
	DC int `json:"dc,omitempty"`
	// ItemDC is the save DC of the item the zone was cast from, which its later
	// saves keep; without one they use the caster's.
	ItemDC int `json:"item_dc,omitempty"`
	// EndsRound and EndsTurn name the turn at whose start a Ground zone has run
	// out.
	EndsRound int `json:"ends_round,omitempty"`
	EndsTurn  int `json:"ends_turn,omitempty"`
	// Bound lists the creatures that failed a Zone of Truth save, or a Moonbeam's.
	Bound []uuid.UUID `json:"bound,omitempty"`
	// Spared lists the creatures the caster of a conjured area or of Spirit
	// Guardians leaves unaffected, and under Reverse Gravity those that hold on to
	// something fixed.
	Spared []uuid.UUID `json:"spared,omitempty"`
	// Top is how high up Reverse Gravity takes whoever it turns around: 100 feet, or
	// a ceiling below that.
	Top int `json:"top,omitempty"`
	// PackMoved is the turn of the spectral pack's last move.
	PackMoved string `json:"pack_moved,omitempty"`
	// Fires are the 5-foot Cubes of a Web that fire has reached.
	Fires []WebFire `json:"fires,omitempty"`
	// Type is the damage type of a conjured spirit's element, or of a bead.
	Type string `json:"type,omitempty"`
	// Grown counts the turns a bead's caster ended with the spell live, each
	// worth another die. Cover and Objects are what its ruling says of the
	// Sphere it will fill.
	Grown   int               `json:"grown,omitempty"`
	Cover   map[string]string `json:"cover,omitempty"`
	Objects []uuid.UUID       `json:"objects,omitempty"`
	// SparedBy is the feature that protects Spared from a bead.
	SparedBy string `json:"spared_by,omitempty"`
}

// WebFire is one burning 5-foot Cube of webs. It burns away at the start of
// the turn that comes 1 round after the fire reached it.
type WebFire struct {
	CubeID    string `json:"cube_id"`
	EndsRound int    `json:"ends_round"`
	EndsTurn  int    `json:"ends_turn"`
	// Hurt lists the creatures that already started a turn in the fire.
	Hurt   []uuid.UUID `json:"hurt,omitempty"`
	Burned bool        `json:"burned,omitempty"`
}

// Fire is the zone's record of a ruled Cube, or nil.
func (z *SpellZone) Fire(cube string) *WebFire {
	for i := range z.Fires {
		if z.Fires[i].CubeID == cube {
			return &z.Fires[i]
		}
	}
	return nil
}

// BurnsOut reports that the Cube's round has passed by the given turn.
func (f *WebFire) BurnsOut(round, turn int) bool {
	return round > f.EndsRound || (round == f.EndsRound && turn >= f.EndsTurn)
}

// TurnKey names the current turn, for once-per-turn records.
func (e *Encounter) TurnKey() string {
	if e.Extra > 0 {
		return fmt.Sprintf("%d-%d-%d", e.Round, e.Turn, e.Extra)
	}
	return fmt.Sprintf("%d-%d", e.Round, e.Turn)
}

// Zones lists the live zones: the Concentration's and the Ground one.
func (e *Encounter) Zones() []*SpellZone {
	var out []*SpellZone
	if e.Zone != nil {
		out = append(out, e.Zone)
	}
	return append(out, e.Ground...)
}

// AddGround records a Ground zone, replacing the caster's earlier cast of the
// same spell.
func (e *Encounter) AddGround(z *SpellZone) {
	e.Ground = slices.DeleteFunc(slices.Clone(e.Ground), func(o *SpellZone) bool { return o.Spell == z.Spell && o.CasterID == z.CasterID })
	e.Ground = append(e.Ground, z)
}

// ExpireGround ends the Ground zones whose span has run out at the turn that
// has just started, and returns them.
func (e *Encounter) ExpireGround() []*SpellZone {
	var gone []*SpellZone
	e.Ground = slices.DeleteFunc(slices.Clone(e.Ground), func(z *SpellZone) bool {
		expired := e.Round > z.EndsRound || (e.Round == z.EndsRound && e.Turn >= z.EndsTurn)
		if expired {
			gone = append(gone, z)
		}
		return expired
	})
	return gone
}

// Bound reports a creature a live Zone of Truth holds to the truth.
func (e *Encounter) Bound(id uuid.UUID) bool {
	return slices.ContainsFunc(e.Ground, func(g *SpellZone) bool {
		return g.Spell == srd521.ZoneOfTruthSpell && slices.Contains(g.Bound, id) && slices.Contains(g.Members, id)
	})
}

// HeldTrue reports a creature that a Moonbeam keeps in its true form: it failed a save
// against the beam and hasn't left it.
func (e *Encounter) HeldTrue(id uuid.UUID) bool {
	z := e.Zone
	return z != nil && z.Spell == srd521.MoonbeamSpell && slices.Contains(z.Bound, id) && slices.Contains(z.Members, id)
}

// Rule is the zone spell's obscurement, terrain and save triggers.
func (z *SpellZone) Rule() srd521.ZoneRule {
	r, _ := srd521.ZoneRuleAt(z.Spell, z.Stage)
	return r
}

// Collapsed reports an unanchored Web whose caster's next turn has started: the
// active actor is the caster and the turn is not the one it was cast on.
func (e *Encounter) Collapsed() bool {
	z := e.Zone
	return z != nil && z.Spell == srd521.WebSpell && z.Anchor == srd521.WebUnanchored && e.Active().ID == z.CasterID && (e.Round != z.Round || e.Turn != z.Turn)
}

// HoldEffect is the caster's live Hold Person: the creatures it holds, each
// with one Paralyzed instance from this cast, and the caster's save DC.
type HoldEffect struct {
	CastID string `json:"cast_id"`
	// Spell is the hold spell; empty means Hold Person.
	Spell    string      `json:"spell,omitempty"`
	CasterID uuid.UUID   `json:"caster_id"`
	DC       int         `json:"dc"`
	Targets  []uuid.UUID `json:"targets"`
	// Heightened is the one held creature affected by this cast's Metamagic.
	Heightened string `json:"heightened,omitempty"`
}

// HoldInstance is the Paralyzed instance Hold Person gives one creature.
func HoldInstance(castID string) srd521.ConditionInstance {
	return HoldInstanceOf(srd521.HoldPersonSpell, castID)
}

// HoldInstanceOf is the Paralyzed instance a hold spell gives one creature.
func HoldInstanceOf(spell, castID string) srd521.ConditionInstance {
	return srd521.ConditionInstance{ID: spell + ":" + castID, Condition: srd521.ConditionParalyzed, Source: srd521.HoldSource(spell)}
}

// Label is the hold spell's name.
func (h HoldEffect) Label() string {
	if h.Spell == srd521.HoldMonsterSpell {
		return "Hold Monster"
	}
	return "Hold Person"
}

// StartHold records that the caster holds target, whose instance the engine has
// already applied.
func (e *Encounter) StartHold(target uuid.UUID, effect HoldEffect) {
	if e.Hold == nil || e.Hold.CastID != effect.CastID {
		effect.Targets = nil
		e.Hold = &effect
	}
	if effect.Heightened == target.String() {
		e.Hold.Heightened = effect.Heightened
	}
	if !slices.Contains(e.Hold.Targets, target) {
		e.Hold.Targets = append(e.Hold.Targets, target)
	}
}

// EndHold ends Hold Person on one creature and only on it: its own instance
// goes, and any other source of Paralyzed stays. It reports whether the spell
// held it.
func (e *Encounter) EndHold(target uuid.UUID) bool {
	if e.Hold == nil || !slices.Contains(e.Hold.Targets, target) {
		return false
	}
	if a := e.actor(target); a != nil {
		a.Conditions, _ = a.Without(func(i srd521.ConditionInstance) bool {
			return i.ID == HoldInstanceOf(holdSpell(e.Hold), e.Hold.CastID).ID
		})
	}
	if e.Hold.Heightened == target.String() {
		e.Hold.Heightened = ""
	}
	e.Hold.Targets = slices.DeleteFunc(e.Hold.Targets, func(id uuid.UUID) bool { return id == target })
	if len(e.Hold.Targets) == 0 {
		e.Hold = nil
	}
	return true
}

func holdSpell(h *HoldEffect) string {
	if h.Spell == "" {
		return srd521.HoldPersonSpell
	}
	return h.Spell
}

// EndHolds ends Hold Person on every creature it holds and returns them.
func (e *Encounter) EndHolds() []uuid.UUID {
	if e.Hold == nil {
		return nil
	}
	ended := slices.Clone(e.Hold.Targets)
	for _, id := range ended {
		e.EndHold(id)
	}
	return ended
}

// TimedCondition is a condition instance its spell ends at the end of a turn:
// Stinking Cloud's poison at the end of the creature's current turn, Ray of
// Sickness's at the end of the caster's next turn. Round and Turn name the turn
// it was applied on; SkipApplied leaves that turn's end alone.
type TimedCondition struct {
	HolderID    uuid.UUID `json:"holder_id"`
	InstanceID  string    `json:"instance_id"`
	Source      string    `json:"source"`
	EndsOn      uuid.UUID `json:"ends_on"`
	Round       int       `json:"round"`
	Turn        int       `json:"turn"`
	SkipApplied bool      `json:"skip_applied,omitempty"`
	// AtStart ends the instance as EndsOn's next turn starts, not as it ends.
	AtStart bool `json:"at_start,omitempty"`
}

// AddTimed records one instance the engine has already applied. A newer one
// for the same instance replaces the older.
func (e *Encounter) AddTimed(t TimedCondition) {
	e.Timed = slices.DeleteFunc(e.Timed, func(o TimedCondition) bool { return o.HolderID == t.HolderID && o.InstanceID == t.InstanceID })
	t.Round, t.Turn = e.Round, e.Turn
	e.Timed = append(e.Timed, t)
}

// EndTimed ends, at the end of the active actor's turn, every timed instance
// that is due, and returns them. Only the spell's own instance goes.
func (e *Encounter) EndTimed() []srd521.ConditionInstance {
	var ended []srd521.ConditionInstance
	var keep []TimedCondition
	for _, t := range e.Timed {
		due := !t.AtStart && e.Active().ID == t.EndsOn && !(t.SkipApplied && t.Round == e.Round && t.Turn == e.Turn)
		if !due {
			keep = append(keep, t)
			continue
		}
		if a := e.actor(t.HolderID); a != nil {
			var gone []srd521.ConditionInstance
			a.Conditions, gone = a.Without(func(i srd521.ConditionInstance) bool { return i.ID == t.InstanceID && i.Source == t.Source })
			ended = append(ended, gone...)
			// A hurled creature returns as its Incapacitated instance ends.
			if t.Source == srd521.HurlThroughHellSource {
				a.HurledBy = uuid.Nil
			}
		}
	}
	e.Timed = keep
	return ended
}

// EndSource removes every instance the spell with source holds on the
// encounter's actors, and its timed records. It returns the holders.
func (e *Encounter) EndSource(source string) []uuid.UUID {
	var holders []uuid.UUID
	for i := range e.Actors {
		after, gone := e.Actors[i].Without(func(c srd521.ConditionInstance) bool { return c.Source == source })
		if len(gone) > 0 {
			e.Actors[i].Conditions = after
			holders = append(holders, e.Actors[i].ID)
		}
	}
	e.Timed = slices.DeleteFunc(e.Timed, func(t TimedCondition) bool { return t.Source == source })
	return holders
}

// Silenced reports a creature entirely inside a Silence, where no spell with a
// Verbal component can be cast.
func (e *Encounter) Silenced(id uuid.UUID) bool {
	return e.Zone != nil && e.Zone.Spell == srd521.SilenceSpell && slices.Contains(e.Zone.Members, id)
}

// Seized is the creature a conjured spirit holds, or uuid.Nil.
func (e *Encounter) Seized() uuid.UUID {
	if e.Zone != nil && e.Zone.Spell == srd521.ConjureElementalSpell {
		for _, a := range e.Actors {
			if a.HP > 0 && slices.ContainsFunc(a.Instances, func(i srd521.ConditionInstance) bool { return i.ID == e.Zone.Grip().ID }) {
				return a.ID
			}
		}
	}
	return uuid.Nil
}

// Grip is the Restrained condition a conjured spirit gives.
func (z *SpellZone) Grip() srd521.ConditionInstance {
	return srd521.ConditionInstance{ID: srd521.ConjureElementalSpell + ":" + z.CastID, Condition: srd521.ConditionRestrained, Source: srd521.ElementalSource}
}

// Unhand frees a creature from the conjured spirit that holds it. On its own
// turn it can move again.
func (e *Encounter) Unhand(id uuid.UUID) {
	e.changeSpeed(id, func(*EncounterActor) { e.EndSourceFor(id, srd521.ElementalSource) })
}

// EndSourceFor removes one holder's instances from the spell with source.
func (e *Encounter) EndSourceFor(holder uuid.UUID, source string) bool {
	a := e.actor(holder)
	if a == nil {
		return false
	}
	after, gone := a.Without(func(c srd521.ConditionInstance) bool { return c.Source == source })
	a.Conditions = after
	e.Timed = slices.DeleteFunc(e.Timed, func(t TimedCondition) bool { return t.HolderID == holder && t.Source == source })
	return len(gone) > 0
}

// Obscurement is the obscurement of the area id stands in: the live zone it is
// ruled inside, "" for none.
func (e *Encounter) Obscurement(id uuid.UUID) string {
	level := ""
	if e.Zone != nil && slices.Contains(e.Zone.Members, id) {
		level = e.Zone.Rule().Obscurement
	}
	if level != srd521.ObscurementHeavy && srd521.HeavyPrecipitation(e.SceneWeather) {
		return srd521.ObscurementLight
	}
	return level
}

// Unseen reports a creature in a Heavily Obscured area, which sight can't
// reach, so an attack or spell that needs to see it is not offered.
func (e *Encounter) Unseen(id uuid.UUID) bool {
	if p := e.player(); p != nil && p.ID != id {
		return e.obscurementSeenBy(id, p.ID) == srd521.ObscurementHeavy
	}
	return e.Obscurement(id) == srd521.ObscurementHeavy
}

// SpellHail is Ice Storm's Difficult Terrain, which lasts until the end of the
// caster's next turn. Round and Turn name the turn it was cast on.
type SpellHail struct {
	CasterID uuid.UUID   `json:"caster_id"`
	Members  []uuid.UUID `json:"members"`
	Round    int         `json:"round"`
	Turn     int         `json:"turn"`
}

// Sleep stages: Incapacitated until the end of the target's next turn, then
// Unconscious for the duration.
const (
	SleepIncapacitated = "incapacitated"
	SleepUnconscious   = "unconscious"
)

// SleepEffect is the caster's live Sleep on one actor. Its condition instances
// are on the actor; the caster's Concentration owns the cast.
type SleepEffect struct {
	CastID   string    `json:"cast_id"`
	CasterID uuid.UUID `json:"caster_id"`
	TargetID uuid.UUID `json:"target_id"`
	DC       int       `json:"dc"`
	Stage    string    `json:"stage"`
}

func sleepInstance(castID, condition string) srd521.ConditionInstance {
	return srd521.ConditionInstance{ID: "sleep:" + castID + ":" + condition, Condition: condition, Source: srd521.SleepSource}
}

func (e *Encounter) actor(id uuid.UUID) *EncounterActor {
	for i := range e.Actors {
		if e.Actors[i].ID == id {
			return &e.Actors[i]
		}
	}
	return nil
}

// Slow takes feet of Speed from target until the start of caster's next turn.
// Two slows from one spell don't stack. A magical effect can't reduce the Speed
// of a creature under Freedom of Movement.
func (e *Encounter) Slow(target, caster uuid.UUID, feet int) {
	if a := e.actor(target); a != nil && !a.FreeMovement {
		a.SlowedFeet, a.SlowedBy = feet, caster
	}
}

// DenyOpportunity stops target making Opportunity Attacks until the start of
// its next turn.
func (e *Encounter) DenyOpportunity(target uuid.UUID) {
	if a := e.actor(target); a != nil {
		a.NoOpportunity = true
	}
}

// CanOpportunityAttack reports whether the actor may take an Opportunity
// Attack, as far as spells decide it.
func (e *Encounter) CanOpportunityAttack(id uuid.UUID) bool {
	a := e.actor(id)
	return a != nil && !a.NoOpportunity && a.StaggeredBy == uuid.Nil && a.Wards.Mist == "" && a.Wards.Cloud == "" && !e.Slowed(id) && !e.Confused(id)
}

// Stagger records the player's Staggering Blow on target: Disadvantage on the
// next saving throw it makes, and no Opportunity Attacks until the start of
// by's next turn. A second blow renews both.
func (e *Encounter) Stagger(target, by uuid.UUID) {
	if a := e.actor(target); a != nil {
		a.StaggeredSave, a.StaggeredBy = true, by
	}
}

// TakeStaggered spends a pending Staggering Blow and reports whether there was
// one: the next saving throw the actor rolls has Disadvantage.
func (a *EncounterActor) TakeStaggered() bool {
	staggered := a.StaggeredSave
	a.StaggeredSave = false
	return staggered
}

// SaveConditions are the actor's conditions for the saving throw it is about to
// roll, with a pending Staggering Blow's Disadvantage, which this spends, and what a
// live Enlarge or Reduce does to a Strength save. Every
// foe save that reads Conditions reads them through this method; spell saves
// use TakeStaggered in saverFor.
func (a *EncounterActor) SaveConditions() srd521.Conditions {
	conditions := a.Conditions.WithResize(a.Resized)
	if a.TakeStaggered() {
		return conditions.WithSaveRider(srd521.StaggeringBlowSave)
	}
	return conditions
}

// clearTurnStart ends the effects that last until the start of the active
// actor's turn. It runs before the turn's budget is set, and for a defeated creature when
// its turn would have come.
func (e *Encounter) clearTurnStart() {
	active := e.Active().ID
	for i := range e.Actors {
		if e.Actors[i].SlowedBy == active {
			e.Actors[i].SlowedFeet, e.Actors[i].SlowedBy = 0, uuid.Nil
		}
		if e.Actors[i].HamstrungBy == active {
			e.Actors[i].HamstrungBy = uuid.Nil
		}
		if e.Actors[i].SunderedBy == active {
			e.Actors[i].SunderedBy = uuid.Nil
		}
		if e.Actors[i].StaggeredBy == active {
			e.Actors[i].StaggeredBy = uuid.Nil
		}
		if e.Actors[i].MasterySlowedBy == active {
			e.Actors[i].MasterySlowedBy = uuid.Nil
		}
		if e.Actors[i].ChilledBy == active {
			e.Actors[i].ChilledBy = uuid.Nil
		}
		if e.Actors[i].WebbedBy == active {
			e.Actors[i].WebbedBy = uuid.Nil
		}
	}
	e.Active().NoOpportunity, e.Active().ReactionSpent = false, false
	for i := range e.Actors {
		if e.Actors[i].StunAdvantageBy == active {
			e.Actors[i].StunAdvantageBy = uuid.Nil
		}
	}
	e.endTimedAtStart()
}

// Difficult reports Difficult Terrain under the actor from a live zone or
// hail. The fixture has no positions, so the rulings name who stands in it. A
// creature under Freedom of Movement ignores it.
func (e *Encounter) Difficult(id uuid.UUID) bool {
	if a := e.actor(id); a != nil && a.FreeMovement {
		return false
	}
	return e.IceDifficult(id) || slices.ContainsFunc(e.Zones(), func(z *SpellZone) bool { return z.Rule().Difficult && slices.Contains(z.Members, id) }) || (e.Hail != nil && slices.Contains(e.Hail.Members, id)) || slices.Contains(e.Tangled, id)
}

// Thickets reports ground where each foot costs the actor 4 feet: plants that
// Plant Growth thickened, or a Wall of Thorns.
func (e *Encounter) Thickets(id uuid.UUID) bool {
	return slices.Contains(e.Overgrown, id) || slices.ContainsFunc(e.Zones(), func(z *SpellZone) bool { return z.Rule().Thick && slices.Contains(z.Members, id) })
}

// EndHail ends Ice Storm's terrain once the end of the caster's next turn has
// come: the caster's turn that is not the one it was cast on.
func (e *Encounter) EndHail() {
	if e.Hail != nil && e.Active().ID == e.Hail.CasterID && (e.Round != e.Hail.Round || e.Turn != e.Hail.Turn) {
		e.Hail = nil
	}
}

// StartSleep makes target Incapacitated through Sleep's source-bound instance.
func (e *Encounter) StartSleep(target uuid.UUID, effect SleepEffect) error {
	a := e.actor(target)
	if a == nil || a.Player || e.Sleep != nil {
		return fmt.Errorf("Sleep needs the encounter's other creature and no Sleep already live")
	}
	after, err := a.WithInstance(sleepInstance(effect.CastID, srd521.ConditionIncapacitated))
	if err != nil {
		return err
	}
	a.Conditions = after
	effect.TargetID, effect.Stage = target, SleepIncapacitated
	e.Sleep = &effect
	return nil
}

// FallProne gives the actor the Prone condition and reports whether it did: a
// cloud of mist (Gaseous Form) is immune to it.
func (a *EncounterActor) FallProne() bool {
	if a.Wards.Immune(srd521.ConditionProne) != "" {
		return false
	}
	a.Prone = true
	return true
}

// FallAsleep replaces Sleep's Incapacitated instance with Unconscious, which
// also makes the actor Prone.
func (e *Encounter) FallAsleep() error {
	if e.Sleep == nil || e.Sleep.Stage != SleepIncapacitated {
		return fmt.Errorf("no Sleep is waiting for its second save")
	}
	a := e.actor(e.Sleep.TargetID)
	if a == nil {
		return fmt.Errorf("the sleeper is not in this encounter")
	}
	after, _ := a.Without(func(i srd521.ConditionInstance) bool { return i.Source == srd521.SleepSource })
	after.Prone = true
	after, err := after.WithInstance(sleepInstance(e.Sleep.CastID, srd521.ConditionUnconscious))
	if err != nil {
		return err
	}
	a.Conditions = after
	e.Sleep.Stage = SleepUnconscious
	return nil
}

// EndSleep ends Sleep on its target and only Sleep: its instances go, and any
// other Unconscious or Incapacitated source stays. It reports whether a Sleep
// ended, and the target.
func (e *Encounter) EndSleep() (uuid.UUID, bool) {
	if e.Sleep == nil {
		return uuid.Nil, false
	}
	target := e.Sleep.TargetID
	if a := e.actor(target); a != nil {
		a.Conditions, _ = a.Without(func(i srd521.ConditionInstance) bool { return i.Source == srd521.SleepSource })
	}
	e.Sleep = nil
	return target, true
}

// WakeOnDamage ends Sleep on id if it is the sleeper. Damage ends the spell on
// its target.
func (e *Encounter) WakeOnDamage(id uuid.UUID) bool {
	if e == nil || e.Sleep == nil || e.Sleep.TargetID != id {
		return false
	}
	_, ended := e.EndSleep()
	return ended
}

// EndFriendshipOnDamage ends Animal Friendship on a creature that took damage.
// The encounter holds only the caster and the foe, so any damage to the foe is
// the caster's or an ally's.
func (e *Encounter) EndFriendshipOnDamage(id uuid.UUID) bool {
	return e != nil && e.EndSourceFor(id, srd521.AnimalFriendshipSource)
}

// Teleport moves the player to a space whose distance from the other actor is
// feet, without provoking anything, and ends grapples that no longer reach.
func (e *Encounter) Teleport(feet int) error {
	return e.TeleportTo(map[uuid.UUID]int{e.npc().ID: feet})
}

// TeleportTo is Teleport with the space's distance from each creature that
// still stands. One that is left out keeps the distance it had.
func (e *Encounter) TeleportTo(feet map[uuid.UUID]int) error {
	if e.IceTracked() {
		return fmt.Errorf("Teleportation needs a GM ruling on the ice at its destination.")
	}
	if w := e.Enclosing(e.player().ID); w != nil && w.Facts().Rolls {
		return fmt.Errorf("The %s lets nothing through, and no teleport either.", w.Label)
	}
	if err := e.closed(feet); err != nil {
		return err
	}
	moved := map[uuid.UUID]Space{}
	for id, d := range feet {
		old := e.SpaceOf(id)
		if e.actor(id) == nil || old == nil || old.DistanceFeet == nil {
			return fmt.Errorf("Clarify spatial facts before teleporting.")
		}
		space := *old
		space.put(d, space.Rise)
		if err := space.Validate(); err != nil {
			return err
		}
		moved[id] = space
	}
	e.jump(feet)
	for i, a := range e.Actors {
		space, ok := moved[a.ID]
		switch {
		case !ok || a.Player:
		case a.Foe != nil:
			// A preview's copy of the encounter shares these facts.
			facts := *a.Foe
			facts.Space = &space
			e.Actors[i].Foe = &facts
		default:
			e.Space = &space
		}
	}
	if len(e.Walls) > 0 {
		e.SetWalls(e.Walls)
	}
	e.noteGhastStenchMove(e.player().ID, true)
	e.clearEyebiteFlightRoutes()
	e.EndGrapples()
	return nil
}

// FreeEscapable returns the nonmagical restraint the active actor can leave
// under Freedom of Movement: a Grappled or Restrained instance that no spell
// applied. A web or another magical effect is not one.
func (e *Encounter) FreeEscapable() *srd521.ConditionInstance {
	a := e.Active()
	if !a.FreeMovement || a.RingFree {
		return nil
	}
	for _, i := range a.Instances {
		if (i.Condition == srd521.ConditionGrappled || i.Condition == srd521.ConditionRestrained) && !srd521.MagicalSource(i.Source) {
			return &i
		}
	}
	return nil
}

// SpendFreeEscape spends 5 feet of the active actor's movement to leave one
// nonmagical restraint, with no check and no action. A restraint that left the
// actor's Speed at 0 is released first, and the 5 feet come from the Speed it
// gives back, so the escape needs a Speed of 5 or more and no movement yet.
func (e *Encounter) SpendFreeEscape(actor uuid.UUID) (srd521.ConditionInstance, error) {
	a := e.Active()
	held := e.FreeEscapable()
	if e.Status != "active" || a.ID != actor || held == nil {
		return srd521.ConditionInstance{}, fmt.Errorf("Freedom of Movement has no nonmagical restraint to release.")
	}
	if a.IsUnconscious() {
		return srd521.ConditionInstance{}, fmt.Errorf("%s", a.UnavailableReason(true))
	}
	after, _ := a.Without(func(i srd521.ConditionInstance) bool { return i.ID == held.ID })
	switch {
	case e.Budget.Movement >= 5:
		e.Budget.Movement -= 5
	default:
		freed := *a
		freed.Conditions = after
		speed := actorSpeed(freed)
		if e.Budget.Moved > 0 || speed < 5 {
			return srd521.ConditionInstance{}, fmt.Errorf("Escaping needs 5 feet of movement, and you have none.")
		}
		e.Budget.Movement = speed - 5
	}
	a.Conditions = after
	return *held, nil
}

// StopIfPinned zeroes the active actor's remaining movement when a condition
// gave to it during its turn, such as a web's Restraint, set its Speed to 0.
func (e *Encounter) StopIfPinned() {
	if actorSpeed(*e.Active()) == 0 {
		e.Budget.Movement = 0
	}
}

// EndSpellConditions removes the conditions that exist only while an encounter
// tracks their turns: a web's Restrained, Stinking Cloud's and Ray of
// Sickness's Poisoned, Hold Person's Paralyzed, Color Spray's Blinded and the
// afflictions of Blindness/Deafness and the charms. A completed encounter calls
// it before it hands the player's conditions back, so none outlives the turn
// order that would end it.
func (e *Encounter) EndSpellConditions() {
	for _, source := range []string{srd521.ElementalSource, srd521.GhoulSource, srd521.GhastSource, srd521.MummyGlareSource, srd521.QuasitRendSource, srd521.QuasitScareSource, srd521.SpriteBowSource, srd521.WebSource, srd521.EntangleSource, srd521.BlackTentaclesSource, srd521.RubbleSource, srd521.IceSource, srd521.SilenceSource, srd521.AnimalFriendshipSource, srd521.StinkingCloudSource, srd521.RayOfSicknessSource, srd521.ConjureFeySource, srd521.HoldPersonSource, srd521.HoldMonsterSource, srd521.PowerWordStunSource, srd521.SunburstSource, srd521.ColorSpraySource, srd521.BlindnessDeafnessSource, srd521.CharmPersonSource, srd521.CharmMonsterSource, srd521.DominateBeastSource, srd521.DominatePersonSource, srd521.DominateMonsterSource, srd521.EnsnaringStrikeSource, srd521.CunningPoisonSource, srd521.CunningKnockOutSource, srd521.CunningObscureSource, srd521.SourceID(srd521.HasteSpell), srd521.SourceID(srd521.ArcaneHandSpell)} {
		e.EndSource(source)
	}
	e.Hold, e.Afflictions = nil, nil
}
