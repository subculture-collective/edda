package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Roster foe traits (docs/foe-roster.md): Undead Fortitude, a hit's save
// rider, the Cultist Fanatic's Hold Person and the creature type a forced save
// carries to Holy Ward.

type fortitudeKey struct{}

// fortitudeDice are the dice an Undead Fortitude save rolls with, and Critical
// is whether the damage came from a Critical Hit.
type fortitudeCtx struct {
	dice     srd521.Dice
	critical bool
}

// withFortitudeDice lets damage to a Zombie roll its Undead Fortitude save.
func withFortitudeDice(ctx context.Context, dice srd521.Dice) context.Context {
	return context.WithValue(ctx, fortitudeKey{}, fortitudeCtx{dice: dice})
}

// withCriticalHit marks the damage that follows as a Critical Hit's, which
// Undead Fortitude does not save against.
func withCriticalHit(ctx context.Context, critical bool) context.Context {
	f, _ := ctx.Value(fortitudeKey{}).(fortitudeCtx)
	f.critical = critical
	return context.WithValue(ctx, fortitudeKey{}, f)
}

// undeadFortitude settles a Zombie's Undead Fortitude for damage that would
// reduce it from hp to 0, and returns the damage it takes: one less than hp
// when the save keeps it at 1 Hit Point. It fails closed without dice.
func undeadFortitude(ctx context.Context, foe srd521.FoeStatBlock, hp, damage int, damageType string, encounter *combat.Encounter) (int, error) {
	f, _ := ctx.Value(fortitudeKey{}).(fortitudeCtx)
	if f.dice == nil {
		return 0, ErrActionRefresh
	}
	r, err := srd521.ResolveUndeadFortitude(srd521.ZombieProfile{Version: foe.Version, ActionID: "slam"}, hp, damage, damageType, f.critical, f.dice)
	if err != nil {
		return 0, ErrActionRefresh
	}
	encounter.NoteFortitude(r)
	if r.Survived {
		return hp - 1, nil
	}
	return damage, nil
}

// foeType is the creature type of a roster foe, or "" for any other creature.
func foeType(encounter *combat.Encounter, id uuid.UUID) string {
	if encounter == nil {
		return ""
	}
	if foe := encounter.RosterOf(id); foe != nil {
		if m, err := foe.Record(); err == nil {
			return m.Type
		}
	}
	return ""
}

// foeRider rolls the saving throw a hit forces on the player and, on a
// failure, gives it the condition until the end of its next turn: the Ghoul's
// Claw. Nothing is rolled when the hit left the player at 0 Hit Points.
func foeRider(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, foe, player *combat.EncounterActor, attack *srd521.AttackReceipt, hp int, dice srd521.Dice) error {
	rider := attack.SaveRider
	if rider == nil || attack.Outcome == "miss" {
		return nil
	}
	if hp <= 0 {
		rider.Outcome = "none"
		return nil
	}
	saver, err := saverFor(ctx, tx, campaignID, foe.ID, nil, player.ID, rider.Ability, "none", rider.DC, encounter)
	if err != nil {
		return err
	}
	roll, err := saver.Save.Roll(dice)
	if err != nil {
		return err
	}
	rider.Roll, rider.AdvantageFrom = &roll, saver.Notes
	if roll.Success {
		rider.Outcome = "success"
		return nil
	}
	m, err := encounter.Foe.Record()
	if err != nil {
		return ErrActionRefresh
	}
	cast := uuid.NewString()
	instance := srd521.ConditionInstance{ID: "foe-" + rider.Condition + ":" + cast, Condition: rider.Condition, Source: m.ID}
	applied, err := ApplyConditionInstance(ctx, tx, campaignID, player.ID, encounter, instance, dice)
	if err != nil {
		return err
	}
	if !applied.Applied {
		rider.Outcome = "immune"
		return nil
	}
	rider.Outcome = "failure"
	// Until the end of the target's next turn: the span runs out as the foe's
	// next turn starts, after the player's turn has ended.
	encounter.StartAffliction(combat.Affliction{CastID: cast, Spell: m.Name + " " + attack.Weapon, CasterID: foe.ID, TargetID: player.ID, InstanceID: instance.ID, Source: instance.Source}, 1)
	return nil
}

// riderNote words the rider for the turn's narrative.
func riderNote(attack *srd521.AttackReceipt, target string) string {
	r := attack.SaveRider
	if r == nil || attack.Outcome == "miss" {
		return ""
	}
	switch {
	case r.Outcome == "none" || r.Roll == nil && r.Outcome == "":
		return ""
	case r.Outcome == "immune":
		return fmt.Sprintf(" %s makes a %s saving throw (d20 %d = %d against DC %d) but can't have the %s condition.", target, r.Ability, r.Roll.Die, r.Roll.Total, r.DC, r.Condition)
	}
	word := "succeeds"
	if r.Outcome == "failure" {
		word = "fails"
	}
	note := fmt.Sprintf(" %s %s a %s saving throw (d20 %d = %d against DC %d).", target, word, r.Ability, r.Roll.Die, r.Roll.Total, r.DC)
	for _, from := range r.AdvantageFrom {
		note += " Advantage from " + from + "."
	}
	if r.Outcome == "failure" {
		note += fmt.Sprintf(" %s has the %s condition until the end of its next turn.", target, r.Condition)
	}
	return note
}

// extraParts are a roster foe hit's further damage parts.
func extraParts(attack *srd521.AttackReceipt) []srd521.DamagePart {
	parts := make([]srd521.DamagePart, 0, len(attack.FoeExtra))
	for _, p := range attack.FoeExtra {
		parts = append(parts, srd521.DamagePart{Type: p.DamageType, Amount: p.Damage})
	}
	return parts
}

// holdPlayer finishes the Cultist Fanatic's Hold Person once it takes effect:
// the player's Wisdom saving throw against the foe's spell save DC, and on a
// failure the Paralyzed condition, which the player's repeated saves at the end
// of its turns can end. The spell lasts while the foe concentrates.
func holdPlayer(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, foe *combat.EncounterActor, r *srd521.FoeSpellReceipt, dice srd521.Dice) error {
	player := encounterPlayer(encounter)
	if player == nil || encounter.Foe == nil {
		return ErrActionRefresh
	}
	dc, err := encounter.Foe.FoeSpellSaveDC()
	if err != nil {
		return ErrActionRefresh
	}
	r.Target, r.TargetID = player.Name, player.ID.String()
	saver, err := saverFor(ctx, tx, campaignID, foe.ID, nil, player.ID, "wisdom", "none", dc, encounter)
	if err != nil {
		return err
	}
	roll, err := saver.Save.Roll(dice)
	if err != nil {
		return err
	}
	r.TargetSave, r.AdvantageFrom = &roll, saver.Notes
	if roll.Success {
		return nil
	}
	cast := uuid.NewString()
	instance := combat.HoldInstanceOf(srd521.HoldPersonSpell, cast)
	applied, err := ApplyConditionInstance(ctx, tx, campaignID, player.ID, encounter, instance, dice)
	if err != nil {
		return err
	}
	if !applied.Applied {
		r.Immune = true
		return nil
	}
	r.Held = true
	encounter.StartAffliction(combat.Affliction{CastID: cast, Spell: srd521.HoldPersonSpell, CasterID: foe.ID, TargetID: player.ID, InstanceID: instance.ID, Source: instance.Source, Ability: "wisdom", DC: dc, FoeCast: true}, srd521.EncounterRoundsPerMinute)
	return nil
}

// npcDamageNote keeps the settled total distinct from typed rolls. The
// primary damage type alone does not describe a mixed hit.
func npcDamageNote(attack *srd521.AttackReceipt) string {
	if len(attack.FoeExtra) == 0 {
		return fmt.Sprintf("%d %s damage", attack.Damage, attack.DamageType)
	}
	primary := attack.DamageModifier
	for _, die := range attack.DamageDice {
		primary += die
	}
	parts := fmt.Sprintf("%d %s", max(0, primary), attack.DamageType)
	for _, p := range attack.FoeExtra {
		parts += fmt.Sprintf(" + %d %s", p.Damage, p.DamageType)
	}
	return fmt.Sprintf("%d damage total (%s rolled)", attack.Damage, parts)
}
