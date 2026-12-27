package engine

import (
	"context"
	"errors"
	"math"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ErrConditionActor reports a condition change for an actor outside the
// campaign or the given encounter, or in a campaign without SRD 5.2.1 rules.
var ErrConditionActor = errors.New("condition actor is not in this campaign")

// ApplyConditionChange is the trusted adapter that applies or ends Incapacitated
// or Unconscious on a player character inside the caller's transaction. Callers
// build change from a result they already resolved (for example dropping to 0
// HP); nothing here reads client input, and the caller writes the public
// history entry with the returned receipt.
//
// It locks the actor row. While encounter is active the player actor's
// conditions live on it and the caller persists the encounter; otherwise they
// are saved in stats.srd521_conditions. Becoming Incapacitated ends
// Concentration through ApplyConcentrationEvents. Becoming Unconscious also
// drops held objects: equipped weapons and a Shield. The build's Shield, which
// the sheet's AC comes from, goes even when no item record holds it. Any other
// equipped item that is not armor stays equipped and is listed in the receipt
// for adjudication. Unknown condition state and a foreign actor fail closed
// with no change.
func ApplyConditionChange(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, encounter *combat.Encounter, change srd521.ConditionChange, dice srd521.Dice) (*srd521.ConditionReceipt, error) {
	var hp int
	var stats []byte
	err := tx.QueryRow(ctx, `SELECT p.hp,p.stats FROM player_characters p JOIN campaigns c ON c.id=p.campaign_id WHERE p.id=$1 AND p.campaign_id=$2 AND c.rules_version=$3 FOR UPDATE OF p`, actorID, campaignID, string(domain.RulesVersionSRD521)).Scan(&hp, &stats)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrConditionActor
	}
	if err != nil {
		return nil, err
	}
	var actor *combat.EncounterActor
	if encounter != nil && encounter.Status == "active" {
		for i := range encounter.Actors {
			if encounter.Actors[i].Player && encounter.Actors[i].ID == actorID {
				actor = &encounter.Actors[i]
			}
		}
		if actor == nil {
			return nil, ErrConditionActor
		}
	}
	var before srd521.Conditions
	if actor != nil {
		before = actor.Conditions
	} else if before, err = srd521.DecodeConditions(stats); err != nil {
		return nil, err
	}
	receipt, events, err := srd521.ResolveConditionChange(before, change)
	if err != nil {
		return nil, err
	}
	if !receipt.Changed {
		return receipt, nil
	}
	// The gear of a character in a Beast's shape is part of the Beast. Shapechange
	// leaves it in use.
	shape := game.CharacterShape(stats)
	if receipt.After.Unconscious && !before.Unconscious && (shape == nil || shape.Shapechanged()) {
		if err = dropHeldObjects(ctx, tx, campaignID, actorID, receipt); err != nil {
			return nil, err
		}
	}
	if len(events) > 0 {
		if receipt.Concentration, err = ApplyConcentrationEvents(ctx, tx, campaignID, actorID, hp, events, dice); err != nil {
			return nil, err
		}
	}
	// Incapacitated ends a Wild Shape form at once.
	if receipt.After.IsIncapacitated() && !before.IsIncapacitated() {
		if receipt.WildShapeEnded, err = endWildShapeOnIncapacitated(ctx, tx, campaignID, actorID, stats, encounter); err != nil {
			return nil, err
		}
		if receipt.WildShapeEnded != "" {
			receipt.SourceIDs = append(receipt.SourceIDs, "srd-5.2.1:character/feature/druid/wild-shape")
		}
		ended, err := endWhenIncapacitated(ctx, tx, campaignID, actorID)
		if err != nil {
			return nil, err
		}
		receipt.Note = strings.TrimSpace(receipt.Note + ended)
	}
	if actor != nil {
		actor.Conditions = receipt.After
		// Incapacitated ends a Rage at once.
		encounter.CheckRage()
		return receipt, nil
	}
	return receipt, saveConditions(ctx, tx, campaignID, actorID, receipt.After)
}

// dropHeldObjects unequips the actor's held items, takes a
// Shield out of the build and records both in receipt. Equipped items that may
// be held or worn stay equipped; receipt names them for adjudication rather
// than failing the change, so damage that drops the character still applies.
func dropHeldObjects(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, receipt *srd521.ConditionReceipt) error {
	held, err := game.ReadHeldObjects(ctx, tx, campaignID, actorID, true)
	if err != nil {
		return err
	}
	for _, item := range held.Drop {
		receipt.Dropped = append(receipt.Dropped, item.ID.String())
		if err := game.LetGo(ctx, tx, campaignID, actorID, item.ID.String(), math.MaxInt32); err != nil {
			return err
		}
	}
	for _, item := range held.Unclassified {
		receipt.Unclassified = append(receipt.Unclassified, item.ID.String())
	}
	receipt.Note = held.Note()
	// The sheet derives the Shield's AC from the build, so a build Shield goes
	// with or without an item record. Other build state stays.
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,shield}','false'::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND stats#>'{srd521,shield}'='true'::jsonb`, actorID, campaignID); err != nil {
		return err
	}
	if len(receipt.Dropped) == 0 {
		return nil
	}
	// A weapon the character lets go of loses its Shillelagh.
	_, err = tx.Exec(ctx, `UPDATE items SET equipped=false,properties=properties-'`+srd521.ShillelaghKey+`'-'`+srd521.SacredWeaponKey+`',updated_at=clock_timestamp() WHERE campaign_id=$1 AND player_character_id=$2 AND id::text=ANY($3)`, campaignID, actorID, receipt.Dropped)
	return err
}

// classImmune reports whether a character's own class feature keeps a condition
// away: Aura of Courage, Aura of Devotion or Nature's Ward. A sheet that can't be read
// gives nothing.
func classImmune(ctx context.Context, tx pgx.Tx, campaignID, creatureID uuid.UUID, condition string, before srd521.Conditions) bool {
	if condition != srd521.ConditionFrightened && condition != srd521.ConditionCharmed && condition != srd521.ConditionPoisoned {
		return false
	}
	sheet, err := playerSheet(ctx, tx, campaignID, creatureID)
	if err != nil {
		return false
	}
	switch condition {
	case srd521.ConditionFrightened:
		return srd521.SelfCourage(sheet, &before)
	case srd521.ConditionCharmed:
		return srd521.SelfDevotion(sheet, &before)
	}
	return srd521.HasFeature(sheet, srd521.FeatureNaturesWard)
}

// conditionHolder finds the creature a trusted condition source names: a
// player character of this SRD campaign, locked for update, or the NPC of the
// campaign's active encounter. While encounter is active a creature's
// conditions live on its encounter actor.
func conditionHolder(ctx context.Context, tx pgx.Tx, campaignID, creatureID uuid.UUID, encounter *combat.Encounter) (actor *combat.EncounterActor, player bool, hp int, before srd521.Conditions, err error) {
	var stats []byte
	err = tx.QueryRow(ctx, `SELECT p.hp,p.stats FROM player_characters p JOIN campaigns c ON c.id=p.campaign_id WHERE p.id=$1 AND p.campaign_id=$2 AND c.rules_version=$3 FOR UPDATE OF p`, creatureID, campaignID, string(domain.RulesVersionSRD521)).Scan(&hp, &stats)
	player = err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, false, 0, before, err
	}
	if encounter != nil && encounter.Status == "active" {
		for i := range encounter.Actors {
			if encounter.Actors[i].ID == creatureID && encounter.Actors[i].Player == player {
				actor = &encounter.Actors[i]
			}
		}
		if actor == nil {
			return nil, false, 0, before, ErrConditionActor
		}
	}
	switch {
	case actor == nil && !player:
		return nil, false, 0, before, ErrConditionActor
	case actor == nil:
		before, err = srd521.DecodeConditions(stats)
	case !player:
		var found bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM npcs n JOIN campaigns c ON c.id=n.campaign_id WHERE n.id=$1 AND n.campaign_id=$2 AND c.rules_version=$3)`, creatureID, campaignID, string(domain.RulesVersionSRD521)).Scan(&found)
		if err == nil && !found {
			err = ErrConditionActor
		}
		before = actor.Conditions
	default:
		err = nil
		before = actor.Conditions
	}
	return actor, player, hp, before, err
}

// ApplyConditionInstance is the trusted adapter through which a source, such as
// a spell, monster action or class feature, gives one creature a source-bound
// condition such as Stunned, Paralyzed, Poisoned or Restrained, inside the
// caller's transaction. The source's own resolver builds instance; nothing
// here reads client input, and the caller writes the public history entry and
// persists the encounter. The creature's condition immunity is read again: an
// NPC's from its encounter stat block; no supported player record has one.
// Becoming Incapacitated ends the character's Concentration and any grapple it
// holds. A creature's grapples are applied by the encounter instead.
func ApplyConditionInstance(ctx context.Context, tx pgx.Tx, campaignID, creatureID uuid.UUID, encounter *combat.Encounter, instance srd521.ConditionInstance, dice srd521.Dice) (*srd521.ConditionInstanceReceipt, error) {
	actor, player, hp, before, err := conditionHolder(ctx, tx, campaignID, creatureID, encounter)
	if err != nil {
		return nil, err
	}
	immunities, err := conditionImmunities(ctx, tx, campaignID, creatureID, encounter, instance, actor, player, before)
	if err != nil {
		return nil, err
	}
	receipt, events, err := srd521.ResolveInstanceApply(before, instance, immunities)
	if err != nil || !receipt.Applied {
		return receipt, err
	}
	// Concentration is tracked for characters only.
	if player && len(events) > 0 {
		if receipt.Concentration, err = ApplyConcentrationEvents(ctx, tx, campaignID, creatureID, hp, events, dice); err != nil {
			return nil, err
		}
	}
	if player && receipt.After.IsIncapacitated() && !before.IsIncapacitated() {
		if _, err := endWhenIncapacitated(ctx, tx, campaignID, creatureID); err != nil {
			return nil, err
		}
	}
	if actor != nil {
		actor.Conditions = receipt.After
		encounter.EndGrapples()
		return receipt, nil
	}
	return receipt, saveConditions(ctx, tx, campaignID, creatureID, receipt.After)
}

// conditionImmunities lists what makes a creature immune to the condition of an instance
// now, as conditionHolder read the creature.
func conditionImmunities(ctx context.Context, tx pgx.Tx, campaignID, creatureID uuid.UUID, encounter *combat.Encounter, instance srd521.ConditionInstance, actor *combat.EncounterActor, player bool, before srd521.Conditions) ([]string, error) {
	var immunities []string
	if !player {
		facts, _ := encounter.FactsOf(creatureID)
		immunities = game.MartialTarget{Bandit: facts.Bandit, Beast: facts.Beast, Foe: facts.Foe}.ConditionImmunities()
		if facts.Foe == nil && facts.Summon != nil {
			stat, recordErr := facts.Summon.Record()
			if recordErr != nil {
				return nil, ErrActionRefresh
			}
			immunities = stat.ConditionImmunities
		}
	} else if srd521.FreedomBlocks(instance.Condition) && srd521.MagicalSource(instance.Source) {
		// A spell or other magical effect can't paralyze or restrain a
		// character under Freedom of Movement or with a Ring of Free Action on.
		free, err := unhinderedNow(ctx, tx, campaignID, creatureID, encounter)
		if err != nil {
			return nil, err
		}
		if free {
			immunities = []string{instance.Condition}
		}
	} else if srd521.MagicSleep(instance) {
		// Trance: magic can't put an Elf to sleep.
		var stats []byte
		if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, creatureID, campaignID).Scan(&stats); err != nil {
			return nil, err
		}
		now, err := game.ReadSpellClock(ctx, tx, campaignID)
		if err != nil {
			return nil, err
		}
		if srd521.MagicCantSleep(stats, now) {
			immunities = []string{instance.Condition}
		}
	}
	// A worn magic item, such as a Periapt of Proof against Poison.
	if player {
		item, _, err := wornImmunity(ctx, tx, campaignID, creatureID, instance.Condition)
		if err != nil {
			return nil, err
		}
		if item != "" {
			immunities = append(immunities, instance.Condition)
		}
	}
	// Aura of Courage: a Paladin of level 10 or more that is not Incapacitated
	// is immune to Frightened. The instance already held stays (suppressed).
	if player && instance.Condition == srd521.ConditionFrightened && actor != nil && actor.Courage && !before.IsIncapacitated() {
		immunities = append(immunities, srd521.ConditionFrightened)
	}
	// Aura of Devotion: an Oath of Devotion Paladin of level 7 or more that is
	// not Incapacitated is immune to Charmed. The instance already held stays
	// (suppressed).
	if player && instance.Condition == srd521.ConditionCharmed && actor != nil && actor.Devotion && !before.IsIncapacitated() {
		immunities = append(immunities, srd521.ConditionCharmed)
	}
	// Both auras cover the Paladin's allies too.
	if encounter.AuraWards(creatureID, instance.Condition) {
		immunities = append(immunities, instance.Condition)
	}
	// Nature's Ward: a Circle of the Land Druid of level 10 or more is immune
	// to Poisoned.
	if player && instance.Condition == srd521.ConditionPoisoned && actor != nil && actor.PoisonImmune {
		immunities = append(immunities, srd521.ConditionPoisoned)
	}
	// Outside a fight no actor carries these three, so the sheet says so.
	if player && actor == nil && classImmune(ctx, tx, campaignID, creatureID, instance.Condition, before) {
		immunities = append(immunities, instance.Condition)
	}
	// Mindless Rage: a raging Berserker with it is immune to Charmed and
	// Frightened. An instance already held was ended as the Rage began.
	if player && (instance.Condition == srd521.ConditionCharmed || instance.Condition == srd521.ConditionFrightened) && actor != nil && actor.Rage != nil && actor.Rage.Mindless {
		immunities = append(immunities, instance.Condition)
	}
	// Heroism: its creature is immune to Frightened while the spell lasts.
	if instance.Condition == srd521.ConditionFrightened && actor != nil && encounter.Heroic(creatureID) {
		immunities = append(immunities, srd521.ConditionFrightened)
	}
	// Hallow's Courage: nobody it works on becomes Frightened on its ground.
	if instance.Condition == srd521.ConditionFrightened && encounter.HallowOn(creatureID, srd521.HallowCourage) != nil {
		immunities = append(immunities, srd521.ConditionFrightened)
	}
	// Calm Emotions: immune to Charmed and Frightened.
	if (instance.Condition == srd521.ConditionCharmed || instance.Condition == srd521.ConditionFrightened) && encounter.Calmed(creatureID) {
		immunities = append(immunities, instance.Condition)
	}
	// Mind Blank: immune to Charmed; Heroes' Feast: to Frightened and Poisoned;
	// Gaseous Form: to Prone.
	if player && (instance.Condition == srd521.ConditionProne || instance.Condition == srd521.ConditionCharmed || instance.Condition == srd521.ConditionFrightened || instance.Condition == srd521.ConditionPoisoned) {
		now, err := damageClock(ctx, tx, campaignID, encounter)
		if err != nil {
			return nil, err
		}
		wards, err := game.StoredWards(ctx, tx, campaignID, creatureID, now)
		if err != nil {
			return nil, err
		}
		if wards.Immune(instance.Condition) != "" {
			immunities = append(immunities, instance.Condition)
		}
	}
	return immunities, nil
}

// ExpireConditionInstance is the trusted adapter through which the source that
// applied one instance ends it. Every other contribution stays.
func ExpireConditionInstance(ctx context.Context, tx pgx.Tx, campaignID, creatureID uuid.UUID, encounter *combat.Encounter, instanceID, source string) (*srd521.ConditionInstanceReceipt, error) {
	actor, _, _, before, err := conditionHolder(ctx, tx, campaignID, creatureID, encounter)
	if err != nil {
		return nil, err
	}
	receipt, err := srd521.ResolveInstanceExpiry(before, instanceID, source)
	if err != nil {
		return nil, err
	}
	if actor != nil {
		actor.Conditions = receipt.After
		return receipt, nil
	}
	return receipt, saveConditions(ctx, tx, campaignID, creatureID, receipt.After)
}

// EndConditionsByEffect is the trusted adapter through which an effect that
// explicitly ends named conditions, such as Power Word Heal, removes their
// instances from a player character or an NPC petrified by Indigo. The
// effect's own resolver builds event after it resolves; nothing here reads
// client input, and the caller writes the public history entry with the
// returned receipt. Conditions from other sources stay, including an
// Incapacitated flag. Storage follows ApplyConditionChange: the active
// encounter's player actor, otherwise stats.srd521_conditions.
//
// Contagion lets its target save to stay Poisoned. Only a character casts it, on
// a foe, and this never reaches a foe, so that save has no occasion here.
func EndConditionsByEffect(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, encounter *combat.Encounter, event srd521.ConditionEndEvent) (*srd521.ConditionEndReceipt, error) {
	var stats []byte
	err := tx.QueryRow(ctx, `SELECT p.stats FROM player_characters p JOIN campaigns c ON c.id=p.campaign_id WHERE p.id=$1 AND p.campaign_id=$2 AND c.rules_version=$3 FOR UPDATE OF p`, actorID, campaignID, string(domain.RulesVersionSRD521)).Scan(&stats)
	if errors.Is(err, pgx.ErrNoRows) {
		if len(event.Conditions) == 1 && event.Conditions[0] == srd521.ConditionPetrified {
			return endIndigoPetrification(ctx, tx, campaignID, actorID, encounter, event)
		}
		return nil, ErrConditionActor
	}
	if err != nil {
		return nil, err
	}
	var actor *combat.EncounterActor
	if encounter != nil && encounter.Status == "active" {
		for i := range encounter.Actors {
			if encounter.Actors[i].Player && encounter.Actors[i].ID == actorID {
				actor = &encounter.Actors[i]
			}
		}
		if actor == nil {
			return nil, ErrConditionActor
		}
	}
	var before srd521.Conditions
	if actor != nil {
		before = actor.Conditions.Clone()
	} else if before, err = srd521.DecodeConditions(stats); err != nil {
		return nil, err
	}
	receipt, err := srd521.ResolveConditionEnd(before, event)
	if err != nil || len(receipt.Ended) == 0 {
		return receipt, err
	}
	if actor != nil {
		actor.Conditions = receipt.After
		return receipt, nil
	}
	return receipt, saveConditions(ctx, tx, campaignID, actorID, receipt.After)
}

// unhinderedNow reports a character whom no magic can paralyze or restrain now
// (srd521.Unhindered). The row is already locked by the caller.
func unhinderedNow(ctx context.Context, tx pgx.Tx, campaignID, characterID uuid.UUID, encounter *combat.Encounter) (bool, error) {
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, characterID, campaignID).Scan(&stats); err != nil {
		return false, err
	}
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return false, err
	}
	free, _ := srd521.Unhindered(stats, now)
	return free, nil
}
