package engine

import (
	"context"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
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
func undeadFortitude(ctx context.Context, creature uuid.UUID, foe srd521.FoeStatBlock, hp, damage int, damageType string, encounter *combat.Encounter) (int, error) {
	f, _ := ctx.Value(fortitudeKey{}).(fortitudeCtx)
	if f.dice == nil {
		return 0, ErrActionRefresh
	}
	m, err := foe.Record()
	if err != nil {
		return 0, ErrActionRefresh
	}
	r, err := srd521.RollUndeadFortitude(m, hp, damage, damageType, f.critical, srd521.SavedBy(f.dice, creature.String(), actorName(encounter, creature)))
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

// foeRider rolls the saving throw a hit forces on its target and, on a
// failure, gives it the condition until the end of its next turn: the Ghoul's
// and the Ghast's Claw. The record says whom it spares. Nothing is rolled when
// the hit left the target at 0 Hit Points. actionID is the attack of the
// attacker's stat block that hit.
func foeRider(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, attacker uuid.UUID, stat srd521.FoeStatBlock, actionID string, target *combat.EncounterActor, attack *srd521.AttackReceipt, hp int, dice srd521.Dice) error {
	rider := attack.SaveRider
	if rider == nil || attack.Outcome == "miss" {
		return nil
	}
	if hp <= 0 {
		rider.Outcome = "none"
		return nil
	}
	creatureType, species := "humanoid", ""
	if target.Player {
		var stats []byte
		if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, target.ID, campaignID).Scan(&stats); err != nil {
			return err
		}
		species = srd521.SpeciesNamed(stats)
	} else {
		creatureType = npcType(encounter, target.ID)
	}
	spared, err := stat.RiderSpares(actionID, creatureType, species)
	if err != nil {
		return ErrActionRefresh
	}
	if spared {
		rider.Outcome = "exempt"
		return nil
	}
	var saver *areaSaver
	if target.Player {
		saver, err = saverFor(ctx, tx, campaignID, attacker, nil, target.ID, rider.Ability, "none", rider.DC, encounter)
	} else {
		saver, err = statBlockSaver(ctx, tx, campaignID, attacker, target, rider.Ability, rider.DC, encounter)
	}
	if err != nil {
		return err
	}
	if saver != nil {
		saver.notSpell()
	}
	if saver == nil {
		rider.Outcome = "unresolved"
		return nil
	}
	saver.against(rider.Condition)
	roll, err := saver.Save.Roll(dice)
	if err != nil {
		return err
	}
	rider.Roll, rider.AdvantageFrom = &roll, saver.Notes
	if roll.Success {
		rider.Outcome = "success"
		return nil
	}
	m, err := stat.Record()
	if err != nil {
		return ErrActionRefresh
	}
	watch := watchRoll(encounter, target.ID)
	instance := srd521.ConditionInstance{ID: "foe-" + rider.Condition + ":" + uuid.NewString(), Condition: rider.Condition, Source: m.ID}
	applied, err := ApplyConditionInstance(ctx, tx, campaignID, target.ID, encounter, instance, dice)
	if err != nil {
		return err
	}
	if !applied.Applied {
		rider.Outcome = "immune"
		return nil
	}
	rider.Outcome = "failure"
	// Until the end of the target's next turn: a hit during its own turn (an
	// Opportunity Attack) leaves that turn's end alone.
	encounter.AddTimed(combat.TimedCondition{HolderID: target.ID, InstanceID: instance.ID, Source: instance.Source, EndsOn: target.ID, SkipApplied: true})
	return watch.noteSave(ctx, tx, campaignID, encounter, attacker, attack.Weapon, rider.Ability, roll)
}

// npcType is the creature type of a non-player creature's stat block, or "".
func npcType(encounter *combat.Encounter, id uuid.UUID) string {
	facts, ok := encounter.FactsOf(id)
	if !ok {
		return ""
	}
	m, err := npcRecord(facts)
	if err != nil || m == nil {
		return ""
	}
	return m.Type
}

// npcRecord is the stat block of a non-player creature, or nil.
func npcRecord(facts combat.FoeFacts) (*srd521.Monster, error) {
	var stat srd521.Monster
	var err error
	switch {
	case facts.Foe != nil:
		stat, err = facts.Foe.Record()
	case facts.Bandit != nil:
		stat, _, err = facts.Bandit.Record()
	case facts.Beast != nil:
		stat, _, err = facts.Beast.Record()
	case facts.Summon != nil:
		stat, err = facts.Summon.Record()
	default:
		return nil, nil
	}
	if err != nil {
		return nil, ErrActionRefresh
	}
	return &stat, nil
}

// statBlockSaver is the saving throw of a non-player creature with a pinned
// stat block, or nil for one without. ability is Constitution, Wisdom or Charisma.
func statBlockSaver(ctx context.Context, tx pgx.Tx, campaignID, source uuid.UUID, actor *combat.EncounterActor, ability string, dc int, encounter *combat.Encounter) (*areaSaver, error) {
	facts, ok := encounter.FactsOf(actor.ID)
	key := map[string]string{"constitution": "con", "wisdom": "wis", "charisma": "cha"}[ability]
	if !ok || key == "" {
		return nil, nil
	}
	stat, err := npcRecord(facts)
	if err != nil || stat == nil {
		return nil, err
	}
	save, ok := stat.Abilities[key]
	if !ok {
		// A steed's stat block spells its abilities out.
		if save, ok = stat.Abilities[ability]; !ok {
			return nil, ErrActionRefresh
		}
	}
	return saverForFacts(ctx, tx, campaignID, source, actor.ID, ability, "none", dc, encounter,
		&game.CreatureFacts{ID: actor.ID, Name: actor.Name, HP: actor.HP, Defense: &game.SpellDefense{Constitution: save.Save, Wisdom: save.Save, Charisma: &save.Save}})
}

// riderNote words the rider for the turn's narrative.
func riderNote(attack *srd521.AttackReceipt, target string) string {
	if attack.Outcome == "miss" {
		return ""
	}
	return saveRiderNote(attack.SaveRider, target)
}

// saveNote words one of a saver's notes as a sentence: a name is what gave the save
// Advantage, and any other note says what it did.
func saveNote(note string) string {
	if strings.Contains(note, " gives ") || strings.Contains(note, " adds ") {
		return " " + note + "."
	}
	return " Advantage from " + note + "."
}

// saveRiderNote words one rider on target.
func saveRiderNote(r *srd521.FoeSaveRider, target string) string {
	if r == nil {
		return ""
	}
	switch {
	case r.Outcome == "unresolved":
		return fmt.Sprintf(" %s has no supported %s save; the %s condition needs a ruling.", target, r.Ability, r.Condition)
	case r.Roll == nil:
		return ""
	}
	if r.Outcome == "immune" {
		return fmt.Sprintf(" %s makes a %s saving throw (d20 %d = %d against DC %d) but can't have the %s condition.", target, r.Ability, r.Roll.Die, r.Roll.Total, r.DC, r.Condition)
	}
	word := "succeeds"
	if r.Outcome == "failure" {
		word = "fails"
	}
	note := fmt.Sprintf(" %s %s a %s saving throw (d20 %d = %d against DC %d).", target, word, r.Ability, r.Roll.Die, r.Roll.Total, r.DC)
	for _, from := range r.AdvantageFrom {
		note += saveNote(from)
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
	if encounter.Shuts(player.ID, srd521.HoldPersonSpell) {
		r.Immune = true
		return nil
	}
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
	instance, _ := srd521.AfflictionInstance(srd521.HoldPersonSpell, "", cast, "")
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
