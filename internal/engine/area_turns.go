package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// areaCaster is the encounter player's saved casting state, locked for the
// transaction.
type areaCaster struct {
	ID                   uuid.UUID
	Location             *uuid.UUID
	Stats                []byte
	Level, HP, MaxHP, XP int
	Build                srd521.Build
}

func (r *emanationRun) readAreaCaster(ctx context.Context, encounter *combat.Encounter) (*areaCaster, error) {
	for _, a := range encounter.Actors {
		if !a.Player {
			continue
		}
		return loadAreaCaster(ctx, r.tx, r.campaignID, a.ID)
	}
	return nil, ErrActionRefresh
}

// loadAreaCaster reads one character's saved casting state.
func loadAreaCaster(ctx context.Context, tx pgx.Tx, campaign, id uuid.UUID) (*areaCaster, error) {
	c := &areaCaster{ID: id}
	err := tx.QueryRow(ctx, `SELECT current_location_id,stats,level,hp,max_hp,experience FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, id, campaign).Scan(&c.Location, &c.Stats, &c.Level, &c.HP, &c.MaxHP, &c.XP)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrActionRefresh
	}
	if err != nil {
		return nil, err
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(c.Stats, &envelope) != nil {
		return nil, ErrActionRefresh
	}
	c.Build = envelope.Build
	return c, nil
}

// saveDC is the caster's spell save DC.
func (c *areaCaster) saveDC() (int, error) {
	sheet, err := srd521.Project(c.Stats, c.Level, c.HP, c.MaxHP, c.XP)
	if err != nil || sheet.Spellcasting == nil {
		return 0, ErrActionRefresh
	}
	return 8 + sheet.Proficiency.Value + sheet.Spellcasting.Modifier.Value, nil
}

// zoneDC is the save DC of a creature in the zone: the item's it was cast from,
// or the caster's.
func (c *areaCaster) zoneDC(zone *combat.SpellZone) (int, error) {
	if zone.ItemDC > 0 {
		return zone.ItemDC, nil
	}
	return c.saveDC()
}

// syncAreas keeps the encounter's zone, Sleep and hail true to the caster's
// saved Concentration and rulings. A cast whose Concentration ended is gone. A
// live zone is built from the caster's saved cast, so an encounter that starts
// under one holds it, with nobody entering. A creature the ruling now names
// that it did not before has entered, and saves once on this turn.
func (r *emanationRun) syncAreas(ctx context.Context, encounter *combat.Encounter) error {
	if !activeEncounter(encounter) {
		return nil
	}
	if err := r.syncOilSquare(ctx, encounter); err != nil || !activeEncounter(encounter) {
		return err
	}
	if err := r.crossWalls(ctx, encounter); err != nil || !activeEncounter(encounter) {
		return err
	}
	// Damage since the last settling owes Hideous Laughter's saves.
	if err := r.laughterDamageSaves(ctx, encounter); err != nil || !activeEncounter(encounter) {
		return err
	}
	if err := r.afflictionDamageSaves(ctx, encounter); err != nil || !activeEncounter(encounter) {
		return err
	}
	caster, err := r.readAreaCaster(ctx, encounter)
	if err != nil {
		return err
	}
	var fixture *srd521.SpellCohortFixture
	var concentration *srd521.Concentration
	if c := caster.Build.Casting; c != nil {
		fixture, concentration = c.SpellCohort, c.Concentration
	}
	now, err := r.now(ctx, encounter)
	if err != nil {
		return err
	}
	if err := settleShapes(ctx, r.tx, r.campaignID, encounter); err != nil {
		return err
	}
	if slices.ContainsFunc(encounter.Allies(), func(a combat.EncounterActor) bool {
		return a.Foe != nil && a.Foe.Summon != nil && a.Foe.Summon.Fleeting()
	}) {
		note, err := settleFleeting(ctx, r.tx, r.campaignID, encounter)
		if err != nil {
			return err
		}
		if note != "" {
			r.areaNotes = append(r.areaNotes, note)
		}
	}
	// Plant magic is saved on the caster, and who stands in the plants is the
	// ruling's to say.
	encounter.Overgrown, encounter.Tangled = game.ReadPlantState(caster.Stats, caster.Location, now).Occupants()
	syncSanctuary(encounter, caster)
	if err := r.syncWalls(ctx, encounter, caster, now); err != nil {
		return err
	}
	if err := r.syncBarriers(ctx, encounter, caster, now); err != nil {
		return err
	}
	if err := r.syncGrounds(ctx, encounter); err != nil || !activeEncounter(encounter) {
		return err
	}
	r.syncHand(encounter, caster, now)
	if fell, err := r.syncLift(ctx, encounter, caster, now); err != nil || !activeEncounter(encounter) {
		return err
	} else if fell {
		// A fall can end more than the hold, so everything is read again.
		return r.syncAreas(ctx, encounter)
	}
	// A caster merged with stone can't be found by the creatures outside it.
	encounter.Merged = uuid.Nil
	if srd521.DecodeMelded(caster.Stats, now) != nil {
		encounter.Merged = caster.ID
	}
	if encounter.Light, err = r.sceneLight(ctx, encounter, caster, now); err != nil {
		return err
	}
	live := fixture != nil && concentration != nil && concentration.StartedAt <= now && concentration.ExpiresAt > now
	encounter.Walled = nil
	if live && concentration.Spell == srd521.WindWallSpell {
		encounter.Walled = game.WindWalled(caster.Stats, caster.Location)
	}
	if live {
		encounter.SetMinorElementalsGround(concentration)
	} else {
		encounter.SetMinorElementalsGround(nil)
	}
	// Freedom of Movement and a worn ring are saved on the character, so they are
	// read again here.
	for i := range encounter.Actors {
		if a := &encounter.Actors[i]; a.Player && a.ID == caster.ID {
			a.FreeMovement, a.RingFree = srd521.Unhindered(caster.Stats, now)
			if a.FreeMovement {
				a.SlowedFeet, a.SlowedBy = 0, uuid.Nil
			}
		}
	}
	if zone := encounter.Zone; zone != nil && (!live || concentration.ID != zone.CastID) {
		endZone(encounter)
		if zone.Spell == srd521.ReverseGravitySpell {
			r.areaNotes = append(r.areaNotes, "Reverse Gravity ends.")
			// The falls can end more than the spell, so everything is read again.
			if fell, err := r.fall(ctx, encounter); err != nil || !activeEncounter(encounter) {
				return err
			} else if fell {
				return r.syncAreas(ctx, encounter)
			}
		}
	}
	if encounter.Bead != nil {
		// Its damage can end more than the bead, so everything is read again.
		if err := r.explodeBead(ctx, encounter, caster); err != nil || !activeEncounter(encounter) {
			return err
		}
		return r.syncAreas(ctx, encounter)
	}
	if globe := srd521.HeldGlobeOf(&caster.Build); globe.Due(now) {
		if err := r.globeTimesOut(ctx, encounter, caster, *globe); err != nil || !activeEncounter(encounter) {
			return err
		}
		return r.syncAreas(ctx, encounter)
	}
	if encounter.Sleep != nil && (!live || concentration.ID != encounter.Sleep.CastID) {
		target, _ := encounter.EndSleep()
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("Sleep ends on %s: its concentration ended.", actorName(encounter, target)))
	}
	if encounter.Hold != nil && (!live || concentration.ID != encounter.Hold.CastID) {
		label := encounter.Hold.Label()
		for _, id := range encounter.EndHolds() {
			r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s ends on %s: its concentration ended.", label, actorName(encounter, id)))
		}
	}
	// A condition that needs the caster's concentration (Flesh to Stone's
	// Restrained) goes with it.
	for _, a := range slices.Clone(encounter.Afflictions) {
		if a.Concentration && (!live || !a.OfCast(concentration.ID)) {
			// Flesh to Stone held for its whole minute leaves the creature
			// Petrified until something ends that condition.
			full := concentration != nil && a.OfCast(concentration.ID) && concentration.ExpiresAt <= now
			if full && encounter.PetrifyForever(a.TargetID, a.CastID) {
				r.areaNotes = append(r.areaNotes, fmt.Sprintf("Flesh to Stone ends, and %s stays Petrified: you concentrated for the whole minute.", actorName(encounter, a.TargetID)))
				continue
			}
			if full && a.Exile {
				if a.TargetID == encounter.Active().ID {
					// The spell's last round ends as its caster's turn starts.
					encounter.Outlast(a.TargetID, a.CastID)
				} else if err := r.exileBanished(ctx, encounter, a.TargetID); err != nil || !activeEncounter(encounter) {
					return err
				}
				continue
			}
			if gone := encounter.EndAffliction(a.TargetID, a.CastID); gone != nil {
				label := a.Spell
				if spell, found := srd521.CohortSpellByID(a.Spell); found {
					label = spell.Label
				}
				r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s ends on %s: its concentration ended.", label, actorName(encounter, a.TargetID)))
			}
		}
	}
	liveID := ""
	if live {
		liveID = concentration.ID
	}
	for _, t := range encounter.EndConcentrationEffects(liveID) {
		label := t.Spell
		if s, ok := srd521.CohortSpellByID(t.Spell); ok {
			label = s.Label
		}
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s ends on %s: its concentration ended.", label, actorName(encounter, t.TargetID)))
	}
	if err := r.hasteLethargy(ctx, encounter, false, live && concentration.Spell == srd521.HasteSpell); err != nil || !activeEncounter(encounter) {
		return err
	}
	for _, z := range encounter.ExpireGround() {
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s ends: its time has run out.", groundLabel(z)))
	}
	r.syncGuardian(encounter, caster, now)
	for _, g := range slices.Clone(encounter.Ground) {
		members := []uuid.UUID{}
		if g.Spell == srd521.GuardianOfFaithSpell {
			members = guardianMembers(encounter, caster)
		} else if ruling, ok := ruleFor(encounter, caster, g.Spell, g.Slot); ok {
			members = ruledMembers(encounter, ruling)
		}
		var entered []uuid.UUID
		for _, id := range members {
			if !slices.Contains(g.Members, id) {
				entered = append(entered, id)
			}
		}
		g.Members = members
		for _, id := range entered {
			if !g.Rule().Forces(srd521.ZoneEnters) {
				break
			}
			if err := r.zoneTrigger(ctx, encounter, caster, g, id, srd521.ZoneEnters); err != nil {
				return err
			}
		}
	}
	if h := encounter.Hail; h != nil && fixture != nil {
		if ruling, ok := ruleFor(encounter, caster, srd521.IceStormSpell, 4); ok {
			h.Members = ruledMembers(encounter, ruling)
		} else {
			h.Members = []uuid.UUID{}
		}
	}
	if !live || !srd521.ZoneSpell(concentration.Spell) || fixture.Area == nil || fixture.Area.CastID != concentration.ID {
		return nil
	}
	members := []uuid.UUID{}
	var near []uuid.UUID
	top := 0
	if ruling, ok := ruleFor(encounter, caster, concentration.Spell, fixture.Area.SlotLevel); ok {
		members, near = ruledMembers(encounter, ruling), ruledNear(encounter, ruling)
		if ruling.Top != nil {
			top = *ruling.Top
		}
	} else if concentration.Spell == srd521.ReverseGravitySpell {
		// Nobody falls because the ruling can't be read here.
		return nil
	}
	members = r.outsideBurned(encounter, caster, concentration.ID, members)
	if encounter.Zone == nil {
		zone := &combat.SpellZone{CastID: concentration.ID, Spell: concentration.Spell, CasterID: caster.ID, Slot: fixture.Area.SlotLevel, ItemDC: concentration.ItemDC, Members: members, Near: near, Saved: map[string]string{}, Round: encounter.Round, Turn: encounter.Turn}
		if ruling, ok := ruleFor(encounter, caster, concentration.Spell, fixture.Area.SlotLevel); ok {
			zone.Anchor = ruling.Anchor
		}
		if dc, err := caster.zoneDC(zone); err == nil {
			zone.DC = dc
		}
		for _, raw := range fixture.Area.Spared {
			if id, err := uuid.Parse(raw); err == nil {
				zone.Spared = append(zone.Spared, id)
			}
		}
		zone.Grown = srd521.BeadGrowth(concentration, now)
		if srd521.HasTurns(zone.Spell) {
			zone.Stage = srd521.SpellTurn(concentration, now)
		}
		if move, ok := srd521.AreaMoveOf(zone.Spell); ok && move.Later {
			// It was cast before the fight, so its caster can move it this turn.
			zone.Round = 0
		}
		syncWaiting(encounter, caster, zone)
		encounter.Zone = zone
		zone.Members = r.outsideBurned(encounter, caster, concentration.ID, zone.Members)
		encounter.StartAloft(top)
		return r.deafen(ctx, encounter, nil)
	}
	var entered, left []uuid.UUID
	for _, id := range members {
		if !slices.Contains(encounter.Zone.Members, id) {
			entered = append(entered, id)
		}
	}
	for _, id := range encounter.Zone.Members {
		if !slices.Contains(members, id) {
			left = append(left, id)
		}
	}
	encounter.Zone.Members = members
	encounter.Zone.Near = near
	encounter.KeepTop(top)
	syncWaiting(encounter, caster, encounter.Zone)
	// A creature that is no longer in the webs is no longer Restrained by them.
	if encounter.Zone.Spell == srd521.WebSpell {
		for _, id := range left {
			if encounter.EndSourceFor(id, srd521.WebSource) {
				r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s is no longer in the webs and is no longer Restrained by them.", actorName(encounter, id)))
			}
		}
	}
	if err := r.deafen(ctx, encounter, left); err != nil {
		return err
	}
	if !encounter.Zone.Rule().Forces(srd521.ZoneEnters) {
		return nil
	}
	for _, id := range entered {
		if err := r.zoneTrigger(ctx, encounter, caster, encounter.Zone, id, srd521.ZoneEnters); err != nil {
			return err
		}
	}
	if encounter.Zone.Spell != srd521.ReverseGravitySpell {
		return nil
	}
	if err := r.leaveReversal(ctx, caster, encounter.Zone, left); err != nil {
		return err
	}
	if fell, err := r.fall(ctx, encounter); err != nil || !fell || !activeEncounter(encounter) {
		return err
	}
	return r.syncAreas(ctx, encounter)
}

// deafen keeps Silence's Deafened condition on exactly the creatures entirely
// inside it.
func (r *emanationRun) deafen(ctx context.Context, encounter *combat.Encounter, left []uuid.UUID) error {
	zone := encounter.Zone
	if zone == nil || zone.Spell != srd521.SilenceSpell {
		return nil
	}
	for _, id := range left {
		encounter.EndSourceFor(id, srd521.SilenceSource)
	}
	instance := srd521.ConditionInstance{ID: "silence:" + zone.CastID, Condition: srd521.ConditionDeafened, Source: srd521.SilenceSource}
	for _, id := range zone.Members {
		actor := encounterActor(encounter, id)
		if actor == nil || slices.ContainsFunc(actor.Instances, func(i srd521.ConditionInstance) bool { return i.ID == instance.ID }) {
			continue
		}
		if _, err := ApplyConditionInstance(ctx, r.tx, r.campaignID, id, encounter, instance, r.dice); err != nil {
			return err
		}
	}
	return nil
}

// thorns makes each creature ruled inside Spike Growth take 2d4 Piercing
// damage for every 5 feet it has just traveled. Standing there, or being ruled
// inside, takes nothing.
func (r *emanationRun) thorns(ctx context.Context, encounter *combat.Encounter) error {
	if err := r.crossWalls(ctx, encounter); err != nil {
		return err
	}
	for _, step := range encounter.TakeTravel() {
		for range step.Feet / 5 {
			zone := encounter.Zone
			if !activeEncounter(encounter) || zone == nil || zone.Spell != srd521.SpikeGrowthSpell || !slices.Contains(zone.Members, step.ID) {
				break
			}
			actor := encounterActor(encounter, step.ID)
			if actor == nil || actor.HP <= 0 {
				break
			}
			// Damage to the caster can end the Concentration on the way.
			caster, err := r.readAreaCaster(ctx, encounter)
			if err != nil {
				return err
			}
			if c := caster.Build.Casting; c == nil || c.Concentration == nil || c.Concentration.ID != zone.CastID {
				endZone(encounter)
				break
			}
			dice, total, err := srd521.RollCohortDice(2, 4, r.dice)
			if err != nil {
				return err
			}
			h, err := damageAreaTarget(ctx, r.tx, r.campaignID, step.ID, actor.Player, []srd521.DamagePart{{Type: "piercing", Amount: total}}, fmt.Sprintf("thorns-%s-%d", r.actionID, len(r.areaSaves)), encounter, r.dice)
			if err != nil {
				return err
			}
			r.areaSaves = append(r.areaSaves, &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: zone.CastID, Spell: zone.Spell, CreatureID: step.ID.String(), Creature: actor.Name, Trigger: "moves", Feet: 5, Dice: dice, Damage: h.Taken,
				Reason:    fmt.Sprintf("%s travels 5 feet in the Spike Growth and takes %d piercing damage.", actor.Name, h.Taken) + h.Note,
				SourceIDs: []string{srd521.SourceID(zone.Spell)}})
		}
	}
	return nil
}

// ruleFor is who stands in the caster's live area now: the owner's ruling, or
// for an Emanation around the caster the declared distances.
func ruleFor(encounter *combat.Encounter, caster *areaCaster, spellID string, slot int) (game.AreaRuling, bool) {
	spell, ok := srd521.CohortSpellByID(spellID)
	if !ok {
		return game.AreaRuling{}, false
	}
	if r, ok := game.ReadAreaRuling(caster.Stats, caster.Location, spell, slot); ok {
		return r, true
	}
	return game.EmanationArea(caster.Location, encounter, spell, slot)
}

func actorName(e *combat.Encounter, id uuid.UUID) string {
	if a := encounterActor(e, id); a != nil {
		return a.Name
	}
	return "its target"
}

// zoneTrigger makes one creature save against the live zone, once per turn.
func (r *emanationRun) zoneTrigger(ctx context.Context, encounter *combat.Encounter, caster *areaCaster, zone *combat.SpellZone, id uuid.UUID, trigger string) error {
	actor := encounterActor(encounter, id)
	if zone == nil || actor == nil || !activeEncounter(encounter) || encounter.Away(id) || encounter.Beyond(zone) {
		return nil
	}
	// A creature the webs already hold needs no second save.
	if zone.Spell == srd521.WebSpell && slices.ContainsFunc(actor.Instances, func(i srd521.ConditionInstance) bool { return i.ID == "web:"+zone.CastID }) {
		return nil
	}
	switch zone.Spell {
	case srd521.ConjureElementalSpell:
		return r.spiritStrike(ctx, encounter, caster, zone, actor, trigger)
	case srd521.ReverseGravitySpell:
		return r.entersReversal(ctx, encounter, caster, zone, actor)
	case srd521.TsunamiSpell:
		return r.waveReaches(ctx, encounter, caster, zone, actor)
	}
	if slices.Contains(zone.Spared, id) || zone.Rule().Headwind && !encounter.Headwind(id) {
		return nil
	}
	// A conjured area forces nothing on its caster, or while the caster can't see.
	if srd521.ConjuredSpell(zone.Spell) {
		c := encounterActor(encounter, zone.CasterID)
		if id == zone.CasterID || c == nil || c.Has(srd521.ConditionBlinded) {
			return nil
		}
	}
	// Its caster shines a light only on a creature that it can see.
	if zone.Spell == srd521.ConjureCelestialSpell {
		c := encounterActor(encounter, zone.CasterID)
		if c == nil || c.Has(srd521.ConditionBlinded) || id != zone.CasterID && encounter.Unseen(id) {
			return nil
		}
	}
	key := turnKey(encounter)
	if zone.Saved == nil {
		zone.Saved = map[string]string{}
	}
	rule := zone.Rule()
	mark := id.String()
	if rule.Sure {
		// Wall of Fire burns once for entering and once more at the turn's end.
		mark += ":" + trigger
	}
	if zone.Saved[mark] == key {
		return nil
	}
	zone.Saved[mark] = key
	if zone.Spell == srd521.MoonbeamSpell && trigger == srd521.ZoneEnters {
		zone.Bound = slices.DeleteFunc(zone.Bound, func(b uuid.UUID) bool { return b == id })
	}
	if zone.Spell == srd521.ConjureCelestialSpell {
		if shone, err := r.healingLight(ctx, encounter, caster, zone, actor, trigger); shone || err != nil {
			return err
		}
	}
	if zone.Spell == srd521.GuardianOfFaithSpell {
		return r.guardianStrike(ctx, encounter, caster, zone, id, trigger)
	}
	if rule.Sure {
		return r.zoneBurn(ctx, encounter, zone, actor, trigger)
	}
	dc, err := caster.zoneDC(zone)
	if err != nil {
		return err
	}
	spell, _ := srd521.CohortSpellByID(zone.Spell)
	area, _ := srd521.AreaSpellByID(zone.Spell)
	saver, err := saverFor(ctx, r.tx, r.campaignID, caster.ID, caster.Location, id, area.Ability, "none", dc, encounter)
	if err != nil {
		return err
	}
	if zone.Spell == srd521.StinkingCloudSpell {
		saver.against(srd521.ConditionPoisoned)
	}
	ok, err := saver.Save.Resolve(r.dice)
	if err != nil {
		return err
	}
	receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: zone.CastID, Spell: zone.Spell, CreatureID: id.String(), Creature: actor.Name, Trigger: trigger, Success: ok, SourceIDs: []string{srd521.SourceID(zone.Spell)}}
	receipt.Reason = fmt.Sprintf("%s %s the %s save against %s (%s)%s.", actor.Name, map[bool]string{true: "succeeds on", false: "fails"}[ok], abilityLabel(area.Ability), spell.Label, trigger, saver.from())
	switch {
	case zone.Spell == srd521.SleetStormSpell:
		if !ok {
			if actor.FallProne() {
				receipt.Reason += " It has the Prone condition."
			} else {
				receipt.Reason += " It is immune to Prone."
			}
			if actor.Player {
				effects, err := applyConcentrationEvents(ctx, r.tx, r.campaignID, id, caster.hpNow(ctx, r.tx, r.campaignID), []srd521.ConcentrationEvent{{Kind: srd521.ConcentrationSleetStorm}}, encounter, r.dice)
				if err != nil {
					return err
				}
				r.concentration = append(r.concentration, effects...)
				for _, e := range effects {
					receipt.Reason += " " + e.Reason
				}
			}
		}
	case zone.Spell == srd521.GustOfWindSpell:
		r.gustTurnEnd(encounter, receipt, id)
	case zone.Spell == srd521.GreaseSpell:
		switch {
		case ok:
		case actor.IsProne():
			receipt.Reason += " It is already Prone."
		case !actor.FallProne():
			receipt.Reason += " It is immune to Prone."
		default:
			receipt.Reason += " It falls Prone."
		}
	case zone.Spell == srd521.ZoneOfTruthSpell:
		zone.Bound = slices.DeleteFunc(zone.Bound, func(b uuid.UUID) bool { return b == id })
		if ok {
			receipt.Reason += " It is unaffected, and you know it."
		} else {
			zone.Bound = append(zone.Bound, id)
			receipt.Reason += " It can't speak a deliberate lie while in the Sphere, and you know it."
		}
	case zone.Spell == srd521.StinkingCloudSpell:
		if !ok {
			instance := srd521.ConditionInstance{ID: "stinking-cloud:" + zone.CastID, Condition: srd521.ConditionPoisoned, Source: srd521.StinkingCloudSource}
			applied, err := ApplyConditionInstance(ctx, r.tx, r.campaignID, id, encounter, instance, r.dice)
			if err != nil {
				return err
			}
			if applied.Applied {
				encounter.AddTimed(combat.TimedCondition{HolderID: id, InstanceID: instance.ID, Source: instance.Source, EndsOn: id})
				receipt.Reason += " It has the Poisoned condition until the end of this turn and can't take an action or a Bonus Action."
				if encounter.Active().ID == id {
					encounter.Budget.Action, encounter.Budget.BonusAction, encounter.Budget.SurgeAction, encounter.Budget.Attacks = false, false, false, 0
				}
			} else {
				receipt.Reason += " It is immune to the Poisoned condition."
			}
		}
	case zone.Spell == srd521.WebSpell:
		if !ok {
			instance := srd521.ConditionInstance{ID: "web:" + zone.CastID, Condition: srd521.ConditionRestrained, Source: srd521.WebSource}
			applied, err := ApplyConditionInstance(ctx, r.tx, r.campaignID, id, encounter, instance, r.dice)
			if err != nil {
				return err
			}
			if applied.Applied {
				if encounter.Active().ID == id {
					encounter.StopIfPinned()
				}
				receipt.Reason += " It has the Restrained condition while in the webs or until it breaks free."
			} else {
				receipt.Reason += " It is not Restrained: spells and other magical effects can't restrain it, or it is immune."
			}
		}
	case zone.Spell == srd521.BlackTentaclesSpell:
		if !ok {
			rolls, err := srd521.RollAreaDamage(spell, 0, zone.Slot, r.dice)
			if err != nil {
				return err
			}
			h, err := damageAreaTarget(ctx, r.tx, r.campaignID, id, actor.Player, []srd521.DamagePart{{Type: rolls[0].Type, Amount: rolls[0].Total}}, fmt.Sprintf("zone-%s-%s", zone.CastID, key), encounter, r.dice)
			if err != nil {
				return err
			}
			receipt.Dice, receipt.Damage = rolls[0].Dice, h.Taken
			receipt.Reason += fmt.Sprintf(" It takes %d bludgeoning damage.", h.Taken) + h.Note
			// A creature the tentacles already hold stays Restrained by this one
			// instance; a new one is not stacked.
			if instance := tentacleInstance(zone.CastID); !slices.ContainsFunc(actor.Instances, func(i srd521.ConditionInstance) bool { return i.ID == instance.ID }) && activeEncounter(encounter) {
				applied, err := ApplyConditionInstance(ctx, r.tx, r.campaignID, id, encounter, instance, r.dice)
				if err != nil {
					return err
				}
				if applied.Applied {
					if encounter.Active().ID == id {
						encounter.StopIfPinned()
					}
					receipt.Reason += " It has the Restrained condition until the spell ends or it frees itself."
				} else {
					receipt.Reason += " It is immune to the Restrained condition."
				}
			}
		}
	case rule.Damage:
		rolls, err := srd521.RollAreaDamage(spell, 0, zone.Slot, r.dice)
		if err != nil {
			return err
		}
		switch {
		case rule.LaterType != "":
			rolls[0].Type = rule.LaterType
		case zone.Spell == srd521.SpiritGuardiansSpell:
			rolls[0].Type = srd521.SpiritGuardianDamage(caster.Stats)
		}
		amount := area.SaveDamage(rolls[0].Total, ok)
		receipt.Dice = rolls[0].Dice
		if amount > 0 {
			h, err := damageAreaTarget(ctx, r.tx, r.campaignID, id, actor.Player, []srd521.DamagePart{{Type: rolls[0].Type, Amount: amount}}, fmt.Sprintf("zone-%s-%s", zone.CastID, key), encounter, r.dice)
			if err != nil {
				return err
			}
			receipt.Damage = h.Taken
			receipt.Reason += fmt.Sprintf(" It takes %d %s damage.", h.Taken, rolls[0].Type) + h.Note
			if zone.Spell == srd521.MoonbeamSpell && !ok && !h.Killed {
				if err := r.beamBinds(ctx, encounter, zone, id, receipt); err != nil {
					return err
				}
			}
		} else {
			receipt.Reason += " It takes no damage."
		}
	}
	r.areaSaves = append(r.areaSaves, receipt)
	return nil
}

// beamBinds gives a creature that failed its save against a Moonbeam its true form, which
// it then keeps until it leaves the beam.
func (r *emanationRun) beamBinds(ctx context.Context, encounter *combat.Encounter, zone *combat.SpellZone, id uuid.UUID, receipt *srd521.AreaSaveReceipt) error {
	was, err := trueForm(ctx, r.tx, r.campaignID, id, encounter)
	if err != nil {
		return err
	}
	if was {
		receipt.Reason += " It" + strings.TrimPrefix(srd521.MoonbeamTrueForm, "; it") + "."
	}
	if !slices.Contains(zone.Bound, id) {
		zone.Bound = append(zone.Bound, id)
	}
	return nil
}

// zoneBurn deals a zone's later damage where it allows no saving throw: a Wall
// of Fire burns whoever enters it, or ends its turn in it or by its hot side.
func (r *emanationRun) zoneBurn(ctx context.Context, encounter *combat.Encounter, zone *combat.SpellZone, actor *combat.EncounterActor, trigger string) error {
	spell, _ := srd521.CohortSpellByID(zone.Spell)
	rolls, err := srd521.RollAreaDamage(spell, 0, zone.Slot, r.dice)
	if err != nil {
		return err
	}
	where := "enters"
	switch {
	case trigger == srd521.ZoneEnters:
	case slices.Contains(zone.Members, actor.ID):
		where = "ends its turn in"
	default:
		where = "ends its turn by the hot side of"
	}
	name := actor.Name
	h, err := damageAreaTarget(ctx, r.tx, r.campaignID, actor.ID, actor.Player, []srd521.DamagePart{{Type: rolls[0].Type, Amount: rolls[0].Total}}, fmt.Sprintf("zone-%s-%s-%s", zone.CastID, turnKey(encounter), trigger), encounter, r.dice)
	if err != nil {
		return err
	}
	r.areaSaves = append(r.areaSaves, &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: zone.CastID, Spell: zone.Spell, CreatureID: actor.ID.String(), Creature: name, Trigger: trigger, Dice: rolls[0].Dice, Damage: h.Taken,
		Reason:    fmt.Sprintf("%s %s %s and takes %d %s damage; it makes no saving throw.", name, where, spell.Label, h.Taken, rolls[0].Type) + h.Note,
		SourceIDs: []string{srd521.SourceID(zone.Spell)}})
	return nil
}

// hpNow is the caster's current Hit Points, read again after damage.
func (c *areaCaster) hpNow(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID) int {
	var hp int
	if tx.QueryRow(ctx, `SELECT hp FROM player_characters WHERE id=$1 AND campaign_id=$2`, c.ID, campaignID).Scan(&hp) != nil {
		return c.HP
	}
	return hp
}

// areaTurnEnd resolves what the end of the active creature's turn forces: an
// Insect Plague save where it stands, Sleep's second save for its sleeper, and
// the end of Ice Storm's terrain at the end of the caster's next turn.
func (r *emanationRun) areaTurnEnd(ctx context.Context, encounter *combat.Encounter) error {
	if err := r.syncAreas(ctx, encounter); err != nil || !activeEncounter(encounter) {
		return err
	}
	if err := r.oilTurnEnd(ctx, encounter); err != nil || !activeEncounter(encounter) {
		return err
	}
	creature := encounter.Active().ID
	// The bead gains a die each time its caster's turn ends with the spell live.
	if z := encounter.Zone; z != nil && z.Spell == srd521.DelayedBlastSpell && z.CasterID == creature {
		z.Grown++
	}
	for _, z := range encounter.Zones() {
		if !activeEncounter(encounter) || !z.Rule().Forces(srd521.ZoneTurnEnd) || !slices.Contains(z.Members, creature) && !slices.Contains(z.Near, creature) {
			continue
		}
		caster, err := r.readAreaCaster(ctx, encounter)
		if err != nil {
			return err
		}
		if err := r.zoneTrigger(ctx, encounter, caster, z, creature, srd521.ZoneTurnEnd); err != nil {
			return err
		}
	}
	if err := r.groundTurnEnd(ctx, encounter, creature); err != nil {
		return err
	}
	if z := encounter.Zone; z != nil && z.Spell == srd521.EarthquakeSpell && z.CasterID == creature && activeEncounter(encounter) {
		if err := r.quakeTurnEnd(ctx, encounter, z); err != nil {
			return err
		}
	}
	if activeEncounter(encounter) {
		if err := r.waveTurnEnd(ctx, encounter); err != nil {
			return err
		}
	}
	if s := encounter.Sleep; s != nil && s.TargetID == creature && s.Stage == combat.SleepIncapacitated && activeEncounter(encounter) {
		if err := r.sleepRepeat(ctx, encounter); err != nil {
			return err
		}
	}
	if h := encounter.Hold; h != nil && slices.Contains(h.Targets, creature) && activeEncounter(encounter) {
		if err := r.holdRepeat(ctx, encounter, creature); err != nil {
			return err
		}
	}
	for _, a := range encounter.AfflictionsOn(creature) {
		if !activeEncounter(encounter) {
			break
		}
		if err := r.afflictionRepeat(ctx, encounter, a, false); err != nil {
			return err
		}
	}
	if err := r.turnEffects(ctx, encounter, combat.TurnEnd); err != nil {
		return err
	}
	if err := r.suffocationTurnEnd(ctx, encounter); err != nil {
		return err
	}
	if activeEncounter(encounter) {
		if err := r.liftTurnEnd(ctx, encounter); err != nil {
			return err
		}
	}
	if activeEncounter(encounter) {
		for _, i := range encounter.EndTimed() {
			r.areaNotes = append(r.areaNotes, fmt.Sprintf("The %s condition from %s ends.", i.Condition, srd521.ConcentrationLabel(i.Source[strings.LastIndex(i.Source, "/")+1:])))
		}
		encounter.EndHail()
	}
	return nil
}

// holdRepeat is a held creature's Wisdom save at the end of its turn. On a
// success the spell ends on it; its Paralyzed instance goes and no other does.
func (r *emanationRun) holdRepeat(ctx context.Context, encounter *combat.Encounter, creature uuid.UUID) error {
	h := encounter.Hold
	caster, err := r.readAreaCaster(ctx, encounter)
	if err != nil {
		return err
	}
	spell := srd521.HoldPersonSpell
	if h.Spell != "" {
		spell = h.Spell
	}
	actor := encounterActor(encounter, creature)
	instance := combat.HoldInstanceOf(spell, h.CastID)
	if caster.ID != h.CasterID || caster.Build.Casting == nil || caster.Build.Casting.Concentration == nil ||
		caster.Build.Casting.Concentration.ID != h.CastID || caster.Build.Casting.Concentration.Spell != spell ||
		actor == nil || !slices.ContainsFunc(actor.Instances, func(i srd521.ConditionInstance) bool {
		return i.ID == instance.ID && i.Source == instance.Source && i.Condition == instance.Condition
	}) {
		encounter.EndHold(creature)
		return nil
	}
	saver, err := saverFor(ctx, r.tx, r.campaignID, h.CasterID, caster.Location, creature, "wisdom", "none", h.DC, encounter)
	if err != nil {
		return err
	}
	heightened := h.Heightened == creature.String()
	saver.Save.Disadvantage = saver.Save.Disadvantage || heightened
	save, err := saver.Save.Roll(r.dice)
	if err != nil {
		return err
	}
	name := actorName(encounter, creature)
	label := h.Label()
	receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: h.CastID, Spell: spell, CreatureID: creature.String(), Creature: name, Trigger: "repeat", Success: save.Success, Dice: save.Dice, SourceIDs: []string{srd521.SourceID(spell)}}
	if heightened {
		receipt.SourceIDs = append(receipt.SourceIDs, srd521.HeightenedSpellSource)
	}
	if save.Success {
		encounter.EndHold(creature)
		receipt.Reason = fmt.Sprintf("%s succeeds on the repeated Wisdom save: %s ends on it.", name, label)
	} else {
		receipt.Reason = fmt.Sprintf("%s fails the repeated Wisdom save and stays Paralyzed.", name)
	}
	if heightened {
		receipt.Reason += " Heightened Spell imposed Disadvantage."
	}
	r.areaSaves = append(r.areaSaves, receipt)
	return nil
}

// collapseWeb ends an unanchored Web at the start of its caster's next turn:
// the zone, the Restrained conditions it gave and the caster's Concentration.
func (r *emanationRun) collapseWeb(ctx context.Context, encounter *combat.Encounter, now int) error {
	return r.runsOut(ctx, encounter, now, srd521.WebSpell, "The unanchored web collapses on itself and Web ends.", "Web ended: its webs collapsed.")
}

// runsOut ends the caster's live zone of a spell before its time, with the Concentration
// on it. note tells everyone, and reason goes into the receipt.
func (r *emanationRun) runsOut(ctx context.Context, encounter *combat.Encounter, now int, spell, note, reason string) error {
	caster, err := r.readAreaCaster(ctx, encounter)
	if err != nil {
		return err
	}
	endZone(encounter)
	r.areaNotes = append(r.areaNotes, note)
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(caster.Stats, &envelope) != nil || envelope.Build.Casting == nil || envelope.Build.Casting.Concentration == nil || envelope.Build.Casting.Concentration.Spell != spell {
		return nil
	}
	c := envelope.Build.Casting
	hp := caster.hpNow(ctx, r.tx, r.campaignID)
	r.concentration = append(r.concentration, &srd521.EffectReceipt{RulesVersion: "srd-5.2.1", Kind: "concentration-expired", Reason: reason, Before: c.Concentration, TimeBefore: now, TimeAfter: now, HPBefore: hp, HPAfter: hp, SlotsBefore: c.SlotsLeft(), SlotsAfter: c.SlotsLeft(), HitDiceBefore: envelope.Build.HitDice, HitDiceAfter: envelope.Build.HitDice, SourceIDs: []string{srd521.SourceID(spell)}})
	c.Concentration = nil
	if c.SpellCohort != nil {
		c.SpellCohort.Area = nil
	}
	return saveCaster(ctx, r.tx, r.campaignID, caster.ID, &envelope.Build, hp)
}

// sleepRepeat is the sleeper's second Wisdom save at the end of its turn.
func (r *emanationRun) sleepRepeat(ctx context.Context, encounter *combat.Encounter) error {
	s := encounter.Sleep
	caster, err := r.readAreaCaster(ctx, encounter)
	if err != nil {
		return err
	}
	saver, err := saverFor(ctx, r.tx, r.campaignID, s.CasterID, caster.Location, s.TargetID, "wisdom", "none", s.DC, encounter)
	if err != nil {
		return err
	}
	ok, err := saver.Save.Resolve(r.dice)
	if err != nil {
		return err
	}
	name := actorName(encounter, s.TargetID)
	receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: s.CastID, Spell: srd521.SleepSpell, CreatureID: s.TargetID.String(), Creature: name, Trigger: "repeat", Success: ok, SourceIDs: []string{srd521.SourceID(srd521.SleepSpell)}}
	if ok {
		encounter.EndSleep()
		receipt.Reason = fmt.Sprintf("%s succeeds on the repeated Wisdom save: Sleep ends on it.", name)
	} else {
		if err := encounter.FallAsleep(); err != nil {
			return ErrActionRefresh
		}
		receipt.Reason = fmt.Sprintf("%s fails the repeated Wisdom save and falls Unconscious (Prone) for the duration, until it takes damage or is shaken awake.", name)
	}
	r.areaSaves = append(r.areaSaves, receipt)
	return nil
}

// areaTurnStart resolves what the start of the new active creature's turn
// forces: a Sleet Storm save for one that starts inside.
func (r *emanationRun) areaTurnStart(ctx context.Context, encounter *combat.Encounter) error {
	if err := r.syncAreas(ctx, encounter); err != nil || !activeEncounter(encounter) {
		return err
	}
	if err := r.ghastStenchTurnStart(ctx, encounter); err != nil {
		return err
	}
	if err := r.violetTurn(ctx, encounter); err != nil || !activeEncounter(encounter) {
		return err
	}
	creature := encounter.Active().ID
	for _, z := range encounter.Zones() {
		if z.Rule().Drifts && z.CasterID == creature {
			spell, _ := srd521.CohortSpellByID(z.Spell)
			r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s rolls %d feet away from you. The GM says who stands in it now.", spell.Label, srd521.DriftFeet))
		}
	}
	if err := r.stormTurnStart(ctx, encounter); err != nil || !activeEncounter(encounter) {
		return err
	}
	expired := encounter.ExpireAfflictions()
	if err := recordCharmEnded(ctx, r.tx, r.campaignID, expired); err != nil {
		return err
	}
	for _, a := range expired {
		label := a.Spell
		if s, ok := srd521.CohortSpellByID(a.Spell); ok {
			label = s.Label
		}
		if a.Exile {
			if err := r.exileBanished(ctx, encounter, a.TargetID); err != nil || !activeEncounter(encounter) {
				return err
			}
			continue
		}
		if a.Petrified != "" {
			r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s ends, and %s stays Petrified.", label, actorName(encounter, a.TargetID)))
			continue
		}
		if a.Source == srd521.IceSource {
			r.areaNotes = append(r.areaNotes, fmt.Sprintf("The ice that holds %s is gone.", actorName(encounter, a.TargetID)))
			continue
		}
		if a.Spell == srd521.PrismaticWallSpell {
			r.areaNotes = append(r.areaNotes, fmt.Sprintf("The light of the Prismatic Wall no longer blinds %s.", actorName(encounter, a.TargetID)))
			continue
		}
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s ends on %s: its time has run out.", label, actorName(encounter, a.TargetID)))
	}
	if err := r.glareTurn(ctx, encounter); err != nil {
		return err
	}
	// Turn Undead ends on every creature when the Cleric is Incapacitated or
	// dies; an Undead it still holds moves away on its turn.
	r.turnUndeadTurn(encounter, creature)
	// A creature Abjure Foes still frightens can do only one of moving, taking an
	// action or taking a Bonus Action on its turn.
	for _, a := range encounter.Afflictions {
		if a.Spell == srd521.AbjureFoesSpell && a.TargetID == creature {
			encounter.Budget.Dazed = true
			r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s is frightened by Abjure Foes: on this turn it can do only one of moving, taking an action or taking a Bonus Action.", actorName(encounter, creature)))
			break
		}
	}
	if err := r.holyNimbusTurn(ctx, encounter, creature); err != nil || !activeEncounter(encounter) {
		return err
	}
	for _, t := range encounter.ExpireTurnEffects() {
		if s, ok := srd521.CohortSpellByID(t.Spell); ok && t.Kind == combat.TurnEffectSearing {
			r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s ends on %s.", s.Label, actorName(encounter, t.TargetID)))
		}
	}
	if err := r.hasteLethargy(ctx, encounter, true, false); err != nil || !activeEncounter(encounter) {
		return err
	}
	if err := r.burningTurnStart(ctx, encounter); err != nil || !activeEncounter(encounter) {
		return err
	}
	if err := r.regenerationTurn(ctx, encounter); err != nil {
		return err
	}
	if err := r.phantasmTurn(ctx, encounter); err != nil || !activeEncounter(encounter) {
		return err
	}
	if err := r.turnEffects(ctx, encounter, combat.TurnStart); err != nil || !activeEncounter(encounter) {
		return err
	}
	if encounter.Collapsed() {
		now, err := r.now(ctx, encounter)
		if err != nil {
			return err
		}
		if err := r.collapseWeb(ctx, encounter, now); err != nil {
			return err
		}
	}
	if err := r.webFireTurn(ctx, encounter, creature); err != nil || !activeEncounter(encounter) {
		return err
	}
	return r.zoneTurnStart(ctx, encounter)
}

// zoneTurnStart makes the active creature save against each zone it starts its
// turn in. An encounter's first turn reaches it from the initiative roll.
func (r *emanationRun) zoneTurnStart(ctx context.Context, encounter *combat.Encounter) error {
	if !activeEncounter(encounter) || encounter.AlertSwap {
		return nil
	}
	if err := r.swims(ctx, encounter); err != nil {
		return err
	}
	creature := encounter.Active().ID
	for _, z := range encounter.Zones() {
		if !activeEncounter(encounter) || !z.Rule().Forces(srd521.ZoneTurnStart) || !slices.Contains(z.Members, creature) && !(z.Spell == srd521.ConjureElementalSpell && (slices.Contains(z.Near, creature) || encounter.Seized() == creature)) {
			continue
		}
		caster, err := r.readAreaCaster(ctx, encounter)
		if err != nil {
			return err
		}
		if err := r.zoneTrigger(ctx, encounter, caster, z, creature, srd521.ZoneTurnStart); err != nil {
			return err
		}
	}
	return r.directedTurn(ctx, encounter)
}

// areaNarrative words the saves a zone or Sleep forced, and notes the cast that
// ended. It leaves out what it told before.
func (r *emanationRun) areaNarrative() string {
	out := ""
	for _, n := range r.areaNotes[r.toldNotes:] {
		out += " " + n
	}
	for _, s := range r.areaSaves[r.toldSaves:] {
		out += " " + s.Reason
	}
	r.toldNotes, r.toldSaves = len(r.areaNotes), len(r.areaSaves)
	return out
}

// blurredAgainst reports whether the player's live Blur gives the NPC's attack
// Disadvantage: unless the NPC perceives the player with Blindsight or
// Truesight, from its pinned stat block or its trusted senses.
func blurredAgainst(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, player, npc *combat.EncounterActor) (bool, error) {
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, player.ID, campaignID).Scan(&stats); err != nil {
		return false, err
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(stats, &envelope) != nil || envelope.Build.Casting == nil || envelope.Build.Casting.Concentration == nil {
		return false, nil
	}
	c := envelope.Build.Casting.Concentration
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return false, err
	}
	if c.Spell != srd521.BlurSpell || c.StartedAt > now || c.ExpiresAt <= now {
		return false, nil
	}
	sees, err := npcSeesThroughIllusion(ctx, tx, campaignID, encounter, player, npc)
	return !sees, err
}

// npcSeesThroughIllusion reports whether the NPC perceives the player with
// Blindsight or Truesight, from its pinned stat block or its trusted senses:
// Blur and Mirror Image don't fool it.
func npcSeesThroughIllusion(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, player, npc *combat.EncounterActor) (bool, error) {
	var location *uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT current_location_id FROM player_characters WHERE id=$1 AND campaign_id=$2`, player.ID, campaignID).Scan(&location); err != nil {
		return false, err
	}
	var properties []byte
	if err := tx.QueryRow(ctx, `SELECT properties FROM npcs WHERE id=$1 AND campaign_id=$2`, npc.ID, campaignID).Scan(&properties); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, err
	}
	var pinned srd521.MonsterSenses
	facts, _ := encounter.FactsOf(npc.ID)
	switch {
	case encounter.Bandit != nil:
		m, _, err := encounter.Bandit.Record()
		if err != nil {
			return false, ErrActionRefresh
		}
		pinned = m.Senses
	case encounter.Beast != nil:
		m, err := encounter.Beast.Pinned()
		if err != nil {
			return false, ErrActionRefresh
		}
		pinned = m.Senses
	case facts.Foe != nil:
		// Generic roster foes own native stat-block senses too. Read the
		// actual attacker, not a guessed profile or another focused foe.
		m, err := facts.Foe.Record()
		if err != nil {
			return false, ErrActionRefresh
		}
		pinned = m.Senses
	}
	senses := game.ReadAttackerSenses(properties, npc.ID, location, pinned)
	s := encounter.Space
	if s == nil || s.Validate() != nil {
		return false, ErrActionRefresh
	}
	return srd521.SeesThroughBlur(senses.Blindsight, senses.Truesight, *s.DistanceFeet, *s.LineOfSight, s.Cover), nil
}
