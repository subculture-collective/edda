package game

import (
	"context"
	"encoding/json"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// meldStoneKey is the ruling, in the caster's own stats, of the stone the
// caster touches or stands merged in: the model can't write it.
const (
	meldStoneKey     = "srd521_meld_stone"
	meldStoneProfile = "meld-stone-v1"
)

// StoneRuling is the trusted statement of one stone object or surface. Exit is
// the unoccupied space closest to where the caster entered.
type StoneRuling struct {
	ID       uuid.UUID `json:"stone_id"`
	Name     string    `json:"name"`
	Distance int       `json:"distance_feet"`
	Fits     bool      `json:"fits_body"`
	State    string    `json:"state"`
	Exit     string    `json:"exit"`
}

// ReadStoneRuling reads the caster's ruling for its location, or nil.
func ReadStoneRuling(stats []byte, location *uuid.UUID) *StoneRuling {
	var stored map[string]json.RawMessage
	var r struct {
		StoneRuling
		Profile  string    `json:"profile"`
		Location uuid.UUID `json:"location_id"`
	}
	if location == nil || json.Unmarshal(stats, &stored) != nil || !exactFields(stored[meldStoneKey], "profile", "location_id", "stone_id", "name", "distance_feet", "fits_body", "state", "exit") || json.Unmarshal(stored[meldStoneKey], &r) != nil {
		return nil
	}
	states := []string{srd521.StoneIntact, srd521.StoneDamaged, srd521.StoneDestroyed, srd521.StoneTransmuted}
	if r.Profile != meldStoneProfile || r.Location != *location || r.ID == uuid.Nil || r.Name == "" || len(r.Name) > 80 || len(r.Exit) > 80 || r.Distance < 0 || !slices.Contains(states, r.State) {
		return nil
	}
	return &r.StoneRuling
}

// expulsion is the damage a ruling of the stone the caster is merged in deals:
// no ruling of that very stone expels no one.
func expulsion(m *srd521.MeldedStone, ruling *StoneRuling) (dice, flat int) {
	if m == nil || ruling == nil || ruling.ID.String() != m.StoneID || ruling.Exit == "" {
		return 0, 0
	}
	return srd521.StoneExpulsion(ruling.State, ruling.Fits)
}

const (
	meldedReason   = "You are merged with stone and can't see or move outside it: leave it with 5 feet of movement, or cast a spell on yourself."
	expelledReason = "The stone no longer holds you: resolve your expulsion from Meld into Stone."
)

// meldGate holds a merged caster to what the spell leaves it: leaving, spells
// on itself, hearing and saving throws. A ruled ruin of the stone waits to be
// resolved before anything else.
func meldGate(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID, pc domain.PlayerCharacter, intent ActionIntent, result *StoredAction) (string, error) {
	var stored map[string]json.RawMessage
	if json.Unmarshal(pc.Stats, &stored) != nil || stored[srd521.MeldedKey] == nil {
		return "", nil
	}
	now, err := ReadSpellClock(ctx, database, campaignID)
	if err != nil {
		return "", err
	}
	m := srd521.DecodeMelded(pc.Stats, now)
	if m == nil {
		return "", nil
	}
	spell, choice, cast := srd521.ParseCohortEntry(intent.EntryID)
	cast = cast && intent.Kind == srd521.SpellCast
	meld := cast && spell.ID == srd521.MeldStoneSpell
	if dice, flat := expulsion(m, ReadStoneRuling(pc.Stats, pc.CurrentLocationID)); dice+flat > 0 {
		if meld && choice == srd521.MeldExpelled {
			return "", nil
		}
		return expelledReason, nil
	}
	switch intent.Kind {
	case combat.EncounterEndTurn, combat.EncounterDecline, srd521.CounterspellDecline, srd521.DeathSave, srd521.SavingThrow, srd521.EndConcentration, srd521.DismissLight, DismissJump:
		return "", nil
	case srd521.AbilityCheck:
		if _, sight := SightPerceptionTarget(intent.EntryID); sight {
			return meldedReason, nil
		}
		if intent.Skill == "perception" && result.Preview.Available {
			result.Preview.Options = append(result.Preview.Options, "Merged with stone: hearing outside it has Disadvantage.")
		}
		return "", nil
	case srd521.SpellCast:
		if meld || intent.EntryID == setsOffHeld {
			return "", nil
		}
		// Only the caster itself can be the target of a spell from inside.
		if result.Cohort == nil || result.Cohort.Teleport != nil {
			return meldedReason, nil
		}
		result.Cohort.Targets = slices.DeleteFunc(result.Cohort.Targets, func(t CohortTarget) bool {
			return t.ID != pc.ID || t.Kind == "area" || t.Kind == "item"
		})
		result.Preview.Targets = slices.DeleteFunc(result.Preview.Targets, func(t ActionTarget) bool {
			return !slices.ContainsFunc(result.Cohort.Targets, func(o CohortTarget) bool { return o.ID == t.ID })
		})
		if len(result.Cohort.Targets) == 0 {
			return meldedReason, nil
		}
		return "", nil
	}
	return meldedReason, nil
}

// prepareMeld readies the cast on a stone the caster touches, the step out of
// it, and the resolution of a ruled ruin.
func prepareMeld(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, self CohortTarget, now int) (string, error) {
	m := srd521.DecodeMelded(pc.Stats, now)
	ruling := ReadStoneRuling(pc.Stats, pc.CurrentLocationID)
	plan.Stone, plan.Targets = ruling, []CohortTarget{self}
	if !srd521.MeldChoice(plan.Choice) {
		switch {
		case m != nil:
			return "You are already merged with stone.", nil
		case ruling == nil || ruling.Distance > 5 || !srd521.StoneAdmits(ruling.State, ruling.Fits):
			return "Meld into Stone needs a ruled stone object or surface you can touch that fully contains your body.", nil
		}
		return "", nil
	}
	if m == nil {
		return "You are not merged with stone.", nil
	}
	dice, flat := expulsion(m, ruling)
	if plan.Choice == srd521.MeldExpelled {
		if dice+flat == 0 {
			return "Nothing has expelled you from the stone.", nil
		}
		return "", nil
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	if encounter != nil && encounter.Status == "active" && (encounter.Active().ID != pc.ID || encounter.Budget.Movement < srd521.MeldExitFeet) {
		return "Leaving the stone takes 5 feet of movement on your turn.", nil
	}
	return "", nil
}
