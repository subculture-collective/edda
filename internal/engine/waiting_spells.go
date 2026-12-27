package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// waitingOutcome words what a waiting area leaves behind as it is cast.
func waitingOutcome(plan *game.CohortPlan, slot int) string {
	if plan.Spell.ID == srd521.DelayedBlastSpell {
		return fmt.Sprintf("a glowing bead hangs at the ruled point for up to 1 minute. It explodes when the spell ends: %dd6 damage so far, and 1d6 more each time your turn ends; ruled within 20 feet of it: %s", srd521.BeadDice(slot, 0), plan.Area.Names())
	}
	if plan.Spell.ID == srd521.ConjureAnimalsSpell {
		return fmt.Sprintf("a Large pack of spectral animals appears in an unoccupied space for up to 10 minutes. A creature that it comes within %d feet of, or that comes that near it or ends its turn there, makes a Dexterity save: %dd10 Slashing damage on a failure; ruled that near: %s", srd521.PackReach, max(plan.Spell.Level, slot), plan.Area.Names())
	}
	return fmt.Sprintf("a Large spirit that deals %s damage appears in the ruled space for up to 10 minutes. A creature that enters its space, or starts its turn within 5 feet of it, makes a Dexterity save while the spirit holds nobody: %dd8 damage and Restrained on a failure", srd521.ElementalDamage(plan.Choice), srd521.ElementalDice(slot, false))
}

// syncWaiting keeps what a waiting zone needs later with it: the spirit's
// damage type, the bead's Sphere, and who the cast's features protect from the
// bead or the wind.
func syncWaiting(encounter *combat.Encounter, caster *areaCaster, zone *combat.SpellZone) {
	c := caster.Build.Casting
	if c == nil || c.Concentration == nil || c.SpellCohort == nil || c.Concentration.ID != zone.CastID {
		return
	}
	switch zone.Spell {
	case srd521.ConjureElementalSpell:
		zone.Type = srd521.ElementalDamage(c.Concentration.Choice)
	case srd521.DelayedBlastSpell:
		zone.Type, zone.Cover, zone.Objects, zone.Spared = srd521.BeadType(c.SpellCohort.Area), nil, nil, nil
		if ruling, ok := ruleFor(encounter, caster, zone.Spell, zone.Slot); ok {
			zone.Objects = ruling.Objects
			for _, id := range zone.Members {
				if cover := ruling.Cover(id); cover != "none" {
					if zone.Cover == nil {
						zone.Cover = map[string]string{}
					}
					zone.Cover[id.String()] = cover
				}
			}
		}
		spareWaiting(zone, c.SpellCohort.Area)
	case srd521.GustOfWindSpell:
		zone.Spared = nil
		spareWaiting(zone, c.SpellCohort.Area)
	}
}

// spareWaiting adds the creatures the cast's features protect to a waiting zone.
func spareWaiting(zone *combat.SpellZone, cast *srd521.AreaCast) {
	spared, by := cast.Spares()
	zone.SparedBy = by
	for _, raw := range spared {
		if id, err := uuid.Parse(raw); err == nil {
			zone.Spared = append(zone.Spared, id)
		}
	}
}

// beadBlast is a Delayed Blast Fireball bead, or the held globe of a Freezing Sphere, that
// explodes now.
type beadBlast struct {
	spell    string
	castID   string
	caster   uuid.UUID
	location *uuid.UUID
	dc       int
	dice     int
	damage   string
	spared   []string
	sparedBy string
}

// beadTarget is one creature the explosion reaches.
type beadTarget struct {
	id    uuid.UUID
	cover string
}

// beadHit is what the explosion did to one creature.
type beadHit struct {
	id      uuid.UUID
	name    string
	ok      bool
	outcome string
	hurt    *hurt
}

// explode rolls the bead's damage once and makes each creature around it save.
// A creature the cast's feature protects succeeds without a roll and takes
// nothing.
func (b beadBlast) explode(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, targets []beadTarget, dice srd521.Dice) (hits []beadHit, rolls []int, total int, err error) {
	if rolls, total, _, err = srd521.RollSpellDamage(b.dice, 6, b.damage, dice); err != nil {
		return nil, nil, 0, err
	}
	area, _ := srd521.AreaSpellByID(b.spell)
	for _, t := range targets {
		actor := encounterActor(encounter, t.id)
		if activeEncounter(encounter) && (encounter.Away(t.id) || actor != nil && !actor.Player && actor.HP <= 0) {
			continue
		}
		saver, err := saverFor(ctx, tx, campaignID, b.caster, b.location, t.id, area.Ability, t.cover, b.dc, encounter)
		if err != nil {
			return nil, nil, 0, err
		}
		hit := beadHit{id: t.id, name: saver.Name, hurt: &hurt{}}
		if shut, err := spellShut(ctx, tx, campaignID, encounter, t.id, b.spell); err != nil {
			return nil, nil, 0, err
		} else if shut {
			hit.ok, hit.outcome = true, srd521.ShutOut(b.spell)
			hits = append(hits, hit)
			continue
		}
		if slices.Contains(b.spared, t.id.String()) {
			hit.ok, hit.outcome = true, saveWord(true, area.Ability)+" ("+b.sparedBy+"): no damage"
			hits = append(hits, hit)
			continue
		}
		if hit.ok, err = saver.Save.Resolve(dice); err != nil {
			return nil, nil, 0, err
		}
		if hit.hurt, err = damageAreaTarget(ctx, tx, campaignID, t.id, saver.Character, []srd521.DamagePart{{Type: b.damage, Amount: area.SaveDamage(total, hit.ok)}}, "bead-"+b.castID, encounter, dice); err != nil {
			return nil, nil, 0, err
		}
		hit.outcome = saveWord(hit.ok, area.Ability) + saver.from() + fmt.Sprintf(": takes %d %s damage", hit.hurt.Taken, b.damage)
		// What else the damage did is a sentence of its own.
		if note := strings.TrimSpace(hit.hurt.Note); note != "" {
			hit.outcome += ". " + strings.TrimSuffix(note, ".")
		}
		hits = append(hits, hit)
	}
	return hits, rolls, total, nil
}

// confirmBead makes a live bead explode, or plays a creature that touches it:
// on a failed Dexterity save the bead explodes, and on a success the creature
// leaves it or throws it.
func confirmBead(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, build *srd521.Build, sheet *srd521.CharacterSheet, plan *game.CohortPlan, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	bead, around := plan.Bead, plan.Area
	if bead == nil || around == nil || r.Before == nil || r.Before.ID != bead.CastID {
		return ErrActionRefresh
	}
	blast := beadBlast{spell: srd521.DelayedBlastSpell, castID: bead.CastID, caster: pc.ID, location: pc.CurrentLocationID, dc: bead.ItemDC, dice: srd521.BeadDice(bead.Slot, bead.Grown), damage: bead.Type, spared: bead.Spared, sparedBy: bead.SparedBy}
	if blast.dc == 0 {
		blast.dc = srd521.SpellSaveDC(sheet)
	}
	result := func(target, outcome string) {
		r.Results = append(r.Results, srd521.CohortResult{Target: target, Outcome: outcome})
	}
	where := "the bead explodes"
	if touch := bead.Touch; touch != nil {
		saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, touch.By, "dexterity", "none", blast.dc, encounter)
		if err != nil {
			return err
		}
		ok, err := saver.Save.Resolve(dice)
		if err != nil {
			return err
		}
		word := "touches the bead and " + saveWord(ok, "dexterity") + saver.from()
		switch {
		case !ok:
			result(saver.Name, word+": the bead explodes")
		case !touch.Throws:
			result(saver.Name, word+": the bead stays where it is")
			return nil
		case !touch.Hits:
			result(saver.Name, word+", then throws it: the bead comes to rest without exploding. Around it now: "+bead.Landing.Names())
			return moveBead(ctx, tx, campaignID, pc, bead)
		default:
			result(saver.Name, word+", then throws it: the bead strikes something and explodes there")
			around, where = bead.Landing, "the thrown bead explodes"
		}
		// The touch, not its caster, ends the spell.
		build.EndBead()
		if err := saveCaster(ctx, tx, campaignID, pc.ID, build, pc.HP); err != nil {
			return err
		}
		r.After = nil
	}
	// The bead is spent: the next reading of the zones must not explode it again.
	if activeEncounter(encounter) && encounter.Zone != nil && encounter.Zone.CastID == bead.CastID {
		encounter.Zone = nil
	}
	var targets []beadTarget
	for _, t := range around.Creatures {
		targets = append(targets, beadTarget{t.ID, t.Cover})
	}
	hits, rolls, total, err := blast.explode(ctx, tx, campaignID, encounter, targets, dice)
	if err != nil {
		return err
	}
	r.Dice, r.Total = append(r.Dice, rolls...), r.Total+total
	result(plan.Spell.Label, fmt.Sprintf("%s: %dd6 %s damage, %d in all", where, blast.dice, blast.damage, total))
	for _, h := range hits {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: h.id.String(), Target: h.name, Outcome: h.outcome, HPBefore: h.hurt.HPBefore, HPAfter: h.hurt.HPAfter})
	}
	started, err := ignite(ctx, tx, campaignID, request, encounter, around.Objects)
	if err != nil {
		return err
	}
	for _, o := range started {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: o.ID.String(), Target: o.Name, Outcome: "starts burning"})
	}
	return nil
}

// moveBead leaves the thrown bead where it came to rest.
func moveBead(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, bead *game.BeadPlan) error {
	ruling, err := json.Marshal(bead.Touch.Landing)
	if err != nil {
		return err
	}
	return guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_areas}',
		COALESCE(stats->'srd521_spell_areas','{}')||jsonb_build_object($3::text,$4::jsonb)),updated_at=clock_timestamp()
		WHERE campaign_id=$1 AND id=$2`, campaignID, pc.ID, srd521.DelayedBlastSpell, ruling)
}

// explodeBead makes a bead explode whose spell ended in the fight: its caster
// lost Concentration or ran out of time.
func (r *emanationRun) explodeBead(ctx context.Context, encounter *combat.Encounter, caster *areaCaster) error {
	zone := encounter.Bead
	encounter.Bead = nil
	dc, err := caster.zoneDC(zone)
	if err != nil {
		return err
	}
	sheet, err := srd521.Project(caster.Stats, caster.Level, caster.HP, caster.MaxHP, caster.XP)
	if err != nil {
		return ErrActionRefresh
	}
	spell, _ := srd521.CohortSpellByID(zone.Spell)
	blast := beadBlast{spell: srd521.DelayedBlastSpell, castID: zone.CastID, caster: caster.ID, location: caster.Location, dc: dc, dice: srd521.BeadDice(zone.Slot, zone.Grown), damage: zone.Type, sparedBy: zone.SparedBy}
	for _, id := range zone.Spared {
		blast.spared = append(blast.spared, id.String())
	}
	var targets []beadTarget
	for _, id := range zone.Members {
		cover := zone.Cover[id.String()]
		if cover == "" {
			cover = "none"
		}
		targets = append(targets, beadTarget{id, cover})
	}
	// Read before the damage, which can end the fight.
	objects, err := game.AreaObjects(ctx, r.tx, r.campaignID, caster.ID, caster.Location, zone.Objects, true)
	if err != nil {
		return err
	}
	hits, rolls, total, err := blast.explode(ctx, r.tx, r.campaignID, encounter, targets, srd521.PowerSpell(&caster.Build, sheet, spell, nil, false, r.dice))
	if err != nil {
		return err
	}
	note := fmt.Sprintf("%s ends, and its bead explodes: %dd6 %s damage, %d in all.", spell.Label, blast.dice, blast.damage, total)
	if len(hits) == 0 {
		note += " Nobody in this fight is within 20 feet of it."
	}
	r.areaNotes = append(r.areaNotes, note)
	receipt := func(id uuid.UUID, name, trigger, reason string) *srd521.AreaSaveReceipt {
		out := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: zone.CastID, Spell: zone.Spell, CreatureID: id.String(), Creature: name, Trigger: trigger, Reason: reason, SourceIDs: []string{srd521.SourceID(zone.Spell)}}
		r.areaSaves = append(r.areaSaves, out)
		return out
	}
	for _, h := range hits {
		out := receipt(h.id, h.name, srd521.BeadExplodes, h.name+" "+h.outcome+".")
		out.Success, out.Dice, out.Damage = h.ok, rolls, h.hurt.Taken
	}
	known := objects[:0]
	for _, o := range objects {
		ok, _, _, err := game.RainIgnition(ctx, r.tx, r.campaignID, o)
		if err != nil {
			return err
		}
		if !ok {
			r.areaNotes = append(r.areaNotes, fmt.Sprintf("The GM has not said whether the rain reaches the %s, so the bead leaves it unlit.", o.Name))
			continue
		}
		known = append(known, o)
	}
	started, err := ignite(ctx, r.tx, r.campaignID, PreparedAction{ActionID: r.actionID}, encounter, known)
	if err != nil {
		return err
	}
	for _, o := range started {
		receipt(o.ID, o.Name, srd521.BeadIgnites, o.Name+" starts burning.")
	}
	return nil
}

// spiritStrike is a conjured elemental spirit's saving throw: from a creature
// that enters its space or starts its turn beside it while it holds nobody, and
// at the start of each turn of the creature it holds.
func (r *emanationRun) spiritStrike(ctx context.Context, encounter *combat.Encounter, caster *areaCaster, zone *combat.SpellZone, actor *combat.EncounterActor, trigger string) error {
	id, name, held := actor.ID, actor.Name, encounter.Seized()
	repeat := held == id && trigger == srd521.ZoneTurnStart
	if !repeat {
		c := encounterActor(encounter, zone.CasterID)
		if held != uuid.Nil || id == zone.CasterID || actor.Ally || slices.Contains(zone.Spared, id) || c == nil || c.Has(srd521.ConditionBlinded) || encounter.Unseen(id) {
			return nil
		}
	}
	// A creature that came in this turn already saved this turn.
	key := turnKey(encounter)
	if trigger == srd521.ZoneTurnStart && zone.Saved[id.String()] == key {
		return nil
	}
	if zone.Saved == nil {
		zone.Saved = map[string]string{}
	}
	zone.Saved[id.String()] = key
	dc, err := caster.zoneDC(zone)
	if err != nil {
		return err
	}
	saver, err := saverFor(ctx, r.tx, r.campaignID, caster.ID, caster.Location, id, "dexterity", "none", dc, encounter)
	if err != nil {
		return err
	}
	ok, err := saver.Save.Resolve(r.dice)
	if err != nil {
		return err
	}
	receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: zone.CastID, Spell: zone.Spell, CreatureID: id.String(), Creature: name, Trigger: trigger, Success: ok, SourceIDs: []string{srd521.ElementalSource}}
	r.areaSaves = append(r.areaSaves, receipt)
	receipt.Reason = fmt.Sprintf("%s %s against the elemental spirit%s.", name, saveWord(ok, "dexterity"), saver.from())
	if ok {
		if repeat {
			encounter.Unhand(id)
			receipt.Reason += " It breaks free and is no longer Restrained."
		} else {
			receipt.Reason += " It takes no damage."
		}
		return nil
	}
	dice, total, err := srd521.RollCohortDice(srd521.ElementalDice(zone.Slot, repeat), 8, r.dice)
	if err != nil {
		return err
	}
	h, err := damageAreaTarget(ctx, r.tx, r.campaignID, id, actor.Player, []srd521.DamagePart{{Type: zone.Type, Amount: total}}, fmt.Sprintf("spirit-%s-%s-%s", zone.CastID, key, trigger), encounter, r.dice)
	if err != nil {
		return err
	}
	receipt.Dice, receipt.Damage = dice, h.Taken
	receipt.Reason += fmt.Sprintf(" It takes %d %s damage.", h.Taken, zone.Type) + h.Note
	if repeat || h.Killed || !activeEncounter(encounter) {
		return nil
	}
	applied, err := ApplyConditionInstance(ctx, r.tx, r.campaignID, id, encounter, zone.Grip(), r.dice)
	if err != nil {
		return err
	}
	if !applied.Applied {
		receipt.Reason += " The spirit can't hold it: it is immune to the Restrained condition."
		return nil
	}
	if encounter.Active().ID == id {
		encounter.StopIfPinned()
	}
	receipt.Reason += " The spirit holds it: it is Restrained until the spell ends or it breaks free, with a save at the start of each of its turns."
	return nil
}
