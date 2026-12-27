package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// PlaceCurse is the trusted adapter through which a source puts a curse on a
// living character inside the caller's transaction. The source's own resolver
// builds the curse; nothing here reads client input, and the caller writes the
// public history entry. placed is false, and nothing changes, for a curse the
// character already has from that source.
func PlaceCurse(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, curse srd521.Curse) (placed bool, err error) {
	if _, err := uuid.Parse(curse.ID); err != nil {
		return false, fmt.Errorf("a curse needs a UUID")
	}
	_, _, stats, saves, err := lockedCharacter(ctx, tx, campaignID, actorID)
	if err != nil {
		return false, err
	}
	if saves.Dead {
		return false, ErrLifeEffectActor
	}
	stored, err := srd521.DecodeCurses(stats)
	if err != nil {
		return false, err
	}
	after, placed, err := srd521.AddCurse(stored, curse)
	if err != nil || !placed {
		return false, err
	}
	return true, saveStatList(ctx, tx, campaignID, actorID, srd521.CursesKey, after)
}

// endCurses ends the character's curses that match and returns them.
func endCurses(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, encounter *combat.Encounter, match func(srd521.Curse) bool) ([]srd521.Curse, error) {
	_, _, stats, _, err := lockedCharacter(ctx, tx, campaignID, actorID)
	if err != nil {
		return nil, err
	}
	stored, err := srd521.DecodeCurses(stats)
	if err != nil {
		return nil, err
	}
	var ended, kept []srd521.Curse
	for _, c := range stored {
		if match(c) {
			ended = append(ended, c)
		} else {
			kept = append(kept, c)
		}
	}
	if len(ended) == 0 {
		return nil, nil
	}
	encounter.Rot(actorID, srd521.Rotting(kept))
	return ended, saveStatList(ctx, tx, campaignID, actorID, srd521.CursesKey, kept)
}

// curseWords names the curses that ended.
func curseWords(ended []srd521.Curse) string {
	names := make([]string, len(ended))
	for i, c := range ended {
		names[i] = c.Name()
	}
	return strings.Join(names, ", ")
}

// breakCursedAttunement ends its holder's Attunement to one cursed magic item.
// The item keeps its curse and everything else recorded on it.
func breakCursedAttunement(ctx context.Context, tx pgx.Tx, campaignID, item, holder uuid.UUID) error {
	return guarded(ctx, tx, `UPDATE items SET properties=properties-$1::text,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND player_character_id=$4 AND properties->$1::text='true'::jsonb AND properties->$5::text='true'::jsonb`, srd521.ItemAttunedKey, item, campaignID, holder, srd521.ItemCursedKey)
}

// ReduceAbilityScore is the trusted adapter through which an effect lowers one
// ability score of a living character inside the caller's transaction. The
// effect's own resolver decides the amount; nothing here reads client input,
// and the caller writes the public history entry. No production source calls it
// yet.
func ReduceAbilityScore(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, encounter *combat.Encounter, reduction srd521.AbilityReduction) (*srd521.AbilityReductionReceipt, error) {
	if _, err := uuid.Parse(reduction.ID); err != nil {
		return nil, fmt.Errorf("an ability score reduction needs a UUID")
	}
	hp, maxHP, stats, saves, err := lockedCharacter(ctx, tx, campaignID, actorID)
	if err != nil {
		return nil, err
	}
	if saves.Dead {
		return nil, ErrLifeEffectActor
	}
	var level, xp int
	if err := tx.QueryRow(ctx, `SELECT level,experience FROM player_characters WHERE id=$1 AND campaign_id=$2`, actorID, campaignID).Scan(&level, &xp); err != nil {
		return nil, err
	}
	sheet, err := srd521.Project(stats, level, hp, maxHP, xp)
	if err != nil {
		return nil, err
	}
	bonus, err := srd521.MaximumBonus(stats)
	if err != nil {
		return nil, err
	}
	stored, err := srd521.DecodeAbilityReductions(stats)
	if err != nil {
		return nil, err
	}
	receipt, err := srd521.ResolveAbilityReduction(sheet, level, bonus, stored, reduction)
	if err != nil {
		return nil, err
	}
	if err := saveStatList(ctx, tx, campaignID, actorID, srd521.AbilityReductionsKey, append(slices.Clone(stored), receipt.Reduction)); err != nil {
		return nil, err
	}
	return receipt, moveHPMaximum(ctx, tx, campaignID, actorID, encounter, receipt.HPAfter, receipt.MaxHPAfter)
}

// restoreAbilityScore ends every reduction to one of the character's ability
// scores. The build's own score, with every earned increase, is what remains;
// a Hit Point maximum that a lower Constitution took returns and current Hit
// Points do not change.
func restoreAbilityScore(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, encounter *combat.Encounter, ability string) (restored int, err error) {
	hp, maxHP, stats, saves, err := lockedCharacter(ctx, tx, campaignID, actorID)
	if err != nil {
		return 0, err
	}
	stored, err := srd521.DecodeAbilityReductions(stats)
	if err != nil {
		return 0, err
	}
	removed, kept, lost := srd521.SplitAbilityReductions(stored, ability)
	if len(removed) == 0 || saves.Dead {
		return 0, ErrActionRefresh
	}
	if err := saveStatList(ctx, tx, campaignID, actorID, srd521.AbilityReductionsKey, kept); err != nil {
		return 0, err
	}
	return srd521.AbilityReductionTotal(removed, ability), moveHPMaximum(ctx, tx, campaignID, actorID, encounter, hp, maxHP+lost)
}

// moveHPMaximum saves a character's Hit Points and maximum, and copies them to
// its actor in an active encounter.
func moveHPMaximum(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, encounter *combat.Encounter, hp, maxHP int) error {
	if err := guarded(ctx, tx, `UPDATE player_characters SET hp=$1,max_hp=$2,updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, hp, maxHP, actorID, campaignID); err != nil {
		return err
	}
	if !activeEncounter(encounter) {
		return nil
	}
	if actor := encounterActor(encounter, actorID); actor != nil {
		actor.MaxHP = maxHP
		encounter.SetHP(actorID, hp)
	}
	return nil
}

// saveStatList saves a list under one key of a character's stats, dropping the
// key when the list is empty.
func saveStatList[T any](ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, key string, list []T) error {
	if len(list) == 0 {
		return guarded(ctx, tx, `UPDATE player_characters SET stats=stats-$3::text,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, actorID, campaignID, key)
	}
	encoded, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, actorID, campaignID, key, encoded)
}

// confirmRemoveCurse ends every curse on the creature touched, each in the
// record of the effect that placed it, or breaks the Attunement of a cursed
// magic item's owner. A creature under no recorded curse is touched to no
// effect.
func confirmRemoveCurse(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, plan *game.CohortPlan, target game.CohortTarget, encounter *combat.Encounter, casting *srd521.CastingBuild, r *srd521.CohortCastReceipt) error {
	result := func(outcome string) {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: target.ID.String(), Target: target.Name, Outcome: outcome})
	}
	switch target.Kind {
	case "item":
		if err := breakCursedAttunement(ctx, tx, campaignID, target.ID, target.Holder); err != nil {
			return err
		}
		result("is no longer attuned, so it can be taken off or discarded; the item keeps its curse, and other Attunements remain")
		return nil
	case "self", "character":
		ended, err := endCurses(ctx, tx, campaignID, target.ID, encounter, func(srd521.Curse) bool { return true })
		if err != nil {
			return err
		}
		if len(ended) == 0 {
			return ErrActionRefresh
		}
		result("is freed from every curse on it: " + curseWords(ended) + "; what they already took is not restored")
		return nil
	case "creature":
	default:
		return ErrActionRefresh
	}
	curses := plan.Curses[target.ID]
	if !curses.Any() {
		result("is touched, but no curse affects it")
		return nil
	}
	var names []string
	ended := func(spell, name string) {
		names = append(names, name)
		if source := srd521.SourceID(spell); !slices.Contains(r.SourceIDs, source) {
			r.SourceIDs = append(r.SourceIDs, source)
		}
	}
	if curses.Geas != "" {
		if err := endGeas(ctx, tx, campaignID, target.ID); err != nil {
			return err
		}
		if a := encounterActor(encounter, target.ID); a != nil {
			a.Conditions, _ = a.Without(func(c srd521.ConditionInstance) bool {
				return c.ID == srd521.GeasEffect{CastID: curses.Geas}.Charm().ID
			})
		}
		ended(srd521.GeasSpell, "Geas")
	}
	for _, hex := range curses.Hexes {
		if err := endCurseConcentration(ctx, tx, campaignID, hex.CasterID, hex.Concentration.ID, casting, r); err != nil {
			return err
		}
		ended(srd521.HexSpell, "Hex")
	}
	for _, curse := range curses.Bestow {
		if !activeEncounter(encounter) || !encounter.EndTurnEffect(curse.ID, target.ID) {
			return ErrActionRefresh
		}
		if curse.Concentration {
			if err := endCurseConcentration(ctx, tx, campaignID, curse.CasterID, curse.ID, casting, r); err != nil {
				return err
			}
		}
		ended(srd521.BestowCurseSpell, "Bestow Curse")
	}
	saved, err := endCreatureCurses(ctx, tx, campaignID, target.ID, encounter, "")
	if err != nil {
		return err
	}
	for _, curse := range saved {
		names = append(names, curse.Name())
		r.SourceIDs = append(r.SourceIDs, curse.Source)
	}
	freed := "is freed from every curse on it: " + strings.Join(names, ", ")
	if curses.Memory {
		if err := restoreMemory(ctx, tx, campaignID, target.ID); err != nil {
			return err
		}
		restored := "remembers what truly happened: what Modify Memory did is undone"
		if len(names) == 0 {
			freed = restored
		} else {
			freed += ". It also " + restored
		}
	}
	result(freed)
	return nil
}

// endCurseConcentration ends the Concentration that held one curse, on whoever
// cast it, the caster of this Remove Curse included.
func endCurseConcentration(ctx context.Context, tx pgx.Tx, campaignID, caster uuid.UUID, cast string, casting *srd521.CastingBuild, r *srd521.CohortCastReceipt) error {
	if c := casting.Concentration; c != nil && c.ID == cast {
		casting.Concentration, r.After = nil, nil
	}
	return guarded(ctx, tx, `UPDATE player_characters SET stats=stats#-'{srd521,casting,concentration}',updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2 AND stats#>>'{srd521,casting,concentration,id}'=$3`, campaignID, caster, cast)
}
