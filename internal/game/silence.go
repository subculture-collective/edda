package game

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// silenceRefusal is why a spell with a Verbal component can't be cast inside a
// Silence.
const silenceRefusal = "You are inside a Silence: a spell with a Verbal component can't be cast there."

// InSilence reports whether id, a creature or an object, is ruled entirely
// inside a live Silence.
func InSilence(ctx context.Context, database statedb.DBTX, campaignID, id uuid.UUID) (bool, error) {
	now, err := ReadSpellClock(ctx, database, campaignID)
	if err != nil {
		return false, err
	}
	spell, _ := srd521.CohortSpellByID(srd521.SilenceSpell)
	rows, err := database.Query(ctx, `SELECT stats,current_location_id FROM player_characters WHERE campaign_id=$1`, campaignID)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	inside := false
	for rows.Next() {
		var stats []byte
		var location *uuid.UUID
		if err := rows.Scan(&stats, &location); err != nil {
			return false, err
		}
		var env struct {
			Build srd521.Build `json:"srd521"`
		}
		if json.Unmarshal(stats, &env) != nil {
			continue
		}
		c := env.Build.Casting
		if c == nil || c.SpellCohort == nil || c.SpellCohort.Area == nil {
			continue
		}
		live := c.Concentration
		if live == nil || live.Spell != spell.ID || live.ID != c.SpellCohort.Area.CastID || live.StartedAt > now || live.ExpiresAt <= now {
			continue
		}
		r, ok := ReadAreaRuling(stats, location, spell, c.SpellCohort.Area.SlotLevel)
		inside = inside || ok && (slices.Contains(r.Creatures, id) || slices.Contains(r.Objects, id))
	}
	return inside, rows.Err()
}

// WithSilence adds Deafened to conditions while id is inside a Silence, for
// checks made outside an encounter, where no condition is recorded.
func WithSilence(ctx context.Context, database statedb.DBTX, campaignID, id uuid.UUID, conditions srd521.Conditions) (srd521.Conditions, error) {
	inside, err := InSilence(ctx, database, campaignID, id)
	if err != nil || !inside || conditions.Has(srd521.ConditionDeafened) {
		return conditions, err
	}
	r, _, err := srd521.ResolveInstanceApply(conditions, srd521.ConditionInstance{ID: srd521.SilenceSpell, Condition: srd521.ConditionDeafened, Source: srd521.SilenceSource}, nil)
	if err != nil {
		return conditions, err
	}
	return r.After, nil
}

// itemCasts reports a spell cast from a magic item, which needs none of its
// components (SRD 5.2.1 p. 206). A Spell Scroll waives only the Material ones.
func itemCasts(intent ActionIntent, result *StoredAction) bool {
	return intent.Kind == srd521.ItemUse && (result.Item == nil || result.Item.Scroll == nil)
}

// silenceGate refuses a casting with a Verbal component from inside a Silence.
func silenceGate(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID, pc domain.PlayerCharacter, intent ActionIntent, result *StoredAction) (string, error) {
	verbal := false
	switch {
	case itemCasts(intent, result):
		return "", nil
	case result.IsCohortCast():
		c := result.Cohort
		verbal = c.Spell.NeedsComponents(c.Choice) && !c.Spell.NoVerbal && !c.Metamagic.Has("subtle-spell")
	case intent.Kind == srd521.SpellCast:
		sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
		verbal = err != nil || srd521.SpellNeedsVerbal(sheet, intent.EntryID)
	case intent.Kind == combat.EncounterShield, intent.Kind == combat.EncounterHellishRebuke:
		verbal = true
	case intent.Kind == srd521.ItemUse:
		// Every Spell Scroll spell Edda reads has a Verbal component.
		verbal = result.Item != nil && result.Item.Scroll != nil
	}
	if !verbal {
		return "", nil
	}
	inside, err := InSilence(ctx, database, campaignID, pc.ID)
	if err != nil || !inside {
		return "", err
	}
	return silenceRefusal, nil
}
