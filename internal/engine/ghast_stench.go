package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const (
	ghastStenchSource          = "srd-5.2.1:content/monsters/ghast"
	ghastStenchInstancePrefix  = "ghast-stench:"
	ghastStenchDC              = 10
	ghastStenchRadius          = 5
	ghastStenchImmunitySeconds = 24 * 60 * 60
)

type ghastStenchReceipt struct {
	Save    srd521.SaveRoll `json:"save"`
	Outcome string          `json:"outcome"`
	Source  string          `json:"source"`
	// The public turn receipt does not reveal source UUIDs, campaigns, hidden
	// creature names or the private immunity ledger.
}

// ghastStenchTurnStart is called only after actual initiative has settled or
// the encounter has advanced. It does not run on entry, actions or retries.
func (r *emanationRun) ghastStenchTurnStart(ctx context.Context, e *combat.Encounter) error {
	if !activeEncounter(e) || e.AlertSwap {
		return nil
	}
	actor := encounterActor(e, e.Active().ID)
	if actor == nil {
		return ErrActionRefresh
	}
	for _, old := range slices.Clone(actor.Instances) {
		if ownsGhastStenchInstance(old) {
			if _, err := ExpireConditionInstance(ctx, r.tx, r.campaignID, actor.ID, e, old.ID, old.Source); err != nil {
				return err
			}
		}
	}
	for _, source := range e.Actors {
		if source.Player || source.ID == actor.ID || source.HP <= 0 {
			continue
		}
		record := e.RosterOf(source.ID)
		if record == nil || record.Slug != srd521.FoeGhast {
			continue
		}
		// The undead beside a Ghast the player raised make no save that can't
		// matter.
		if facts, ok := e.FactsOf(actor.ID); ok && source.Ally && slices.ContainsFunc(game.MartialTarget{Bandit: facts.Bandit, Beast: facts.Beast, Foe: facts.Foe}.ConditionImmunities(), func(name string) bool { return strings.EqualFold(name, srd521.ConditionPoisoned) }) {
			continue
		}
		if _, err := record.Record(); err != nil {
			return ErrActionRefresh
		}
		near, authoritative := ghastStenchNear(e, actor, source.ID)
		if !authoritative {
			// A Ghast the player raised goes to a foe by itself, so only a ruling that a
			// move made stale is worth a question.
			if within, err := e.Within5(actor.ID, source.ID); source.Ally && (err != nil || !within) {
				continue
			}
			r.areaNotes = append(r.areaNotes, "Ghast Stench needs a current position ruling for this creature.")
			continue
		}
		if !near {
			continue
		}
		now, err := r.now(ctx, e)
		if err != nil {
			return err
		}
		var immune bool
		if err := r.tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM srd521_ghast_stench_immunities
			WHERE campaign_id=$1 AND source_id=$2 AND recipient_id=$3 AND expires_at>$4)`,
			r.campaignID, source.ID, actor.ID, now).Scan(&immune); err != nil {
			return err
		}
		if immune {
			continue
		}
		saver, err := r.ghastStenchSaver(ctx, e, source.ID, actor)
		if err != nil {
			return err
		}
		if saver == nil {
			r.areaNotes = append(r.areaNotes, "Ghast Stench needs this creature's supported Constitution save.")
			continue
		}
		roll, err := saver.Save.Roll(r.dice)
		if err != nil {
			return err
		}
		receipt := ghastStenchReceipt{Save: roll, Source: ghastStenchSource, Outcome: "immune-to-condition"}
		who := "A creature"
		if actor.Player {
			who = "You"
		} else if actor.Ally || source.Ally && actor.Hidden == nil {
			who = actor.Name
		}
		line := fmt.Sprintf("Ghast Stench: %s rolled %d against Constitution save DC %d%s.", who, roll.Total, roll.DC, saver.from())
		if roll.Success {
			if _, err := r.tx.Exec(ctx, `INSERT INTO srd521_ghast_stench_immunities(campaign_id,source_id,recipient_id,expires_at)
				VALUES($1,$2,$3,$4) ON CONFLICT (campaign_id,source_id,recipient_id) DO UPDATE SET expires_at=EXCLUDED.expires_at`,
				r.campaignID, source.ID, actor.ID, now+ghastStenchImmunitySeconds); err != nil {
				return err
			}
			receipt.Outcome = "immune-to-this-ghast"
			line += " Success: immune to this Ghast's Stench for 24 hours."
		} else {
			applied, err := ApplyConditionInstance(ctx, r.tx, r.campaignID, actor.ID, e, srd521.ConditionInstance{
				ID: ghastStenchInstancePrefix + uuid.NewString(), Condition: srd521.ConditionPoisoned, Source: ghastStenchSource,
			}, r.dice)
			if err != nil {
				return err
			}
			if applied.Applied {
				receipt.Outcome = "poisoned"
				line += " Failure: Poisoned until the start of that creature's next turn."
			} else {
				line += " Failure: the creature is immune to Poisoned."
			}
		}
		r.stenchSaves = append(r.stenchSaves, receipt)
		r.areaNotes = append(r.areaNotes, line)
	}
	return nil
}

func ghastStenchNear(e *combat.Encounter, actor *combat.EncounterActor, source uuid.UUID) (bool, bool) {
	sourceSpace := e.SpaceOf(source)
	if actor.Player {
		distance := e.DistanceTo(source)
		current := sourceSpace != nil && !sourceSpace.StenchDistanceStale && distance >= 0
		return current && distance <= ghastStenchRadius, current
	}
	// An ally that went to the other creature stands beside it, whatever was ruled before.
	if e.Paired(actor.ID, source) {
		near, err := e.Within5(actor.ID, source)
		return near, err == nil
	}
	targetSpace := e.SpaceOf(actor.ID)
	if sourceSpace == nil || targetSpace == nil || sourceSpace.StenchNearStale || targetSpace.StenchNearStale {
		return false, false
	}
	near, err := e.Within5(actor.ID, source)
	return near, err == nil
}

func (r *emanationRun) ghastStenchSaver(ctx context.Context, e *combat.Encounter, source uuid.UUID, actor *combat.EncounterActor) (*areaSaver, error) {
	if actor.Player {
		saver, err := saverForFacts(ctx, r.tx, r.campaignID, source, actor.ID, "constitution", "none", ghastStenchDC, e, nil)
		if err != nil {
			return nil, err
		}
		saver.notSpell().against(srd521.ConditionPoisoned)
		return saver, nil
	}
	// Stench isn't magical. The pinned Constitution save still flows
	// through the normal save owner for Bless, Bane and condition modifiers.
	return statBlockSaver(ctx, r.tx, r.campaignID, source, actor, "constitution", ghastStenchDC, e)
}

// ownsGhastStenchInstance addresses only this action's Poisoned
// contributions, not a different effect from the same monster stat block.
func ownsGhastStenchInstance(i srd521.ConditionInstance) bool {
	return i.Source == ghastStenchSource && i.Condition == srd521.ConditionPoisoned &&
		strings.HasPrefix(i.ID, ghastStenchInstancePrefix)
}

// closeGhastStench is the encounter handoff: Stench has no free-standing
// out-of-initiative duration. A defeated source does not end any instance
// while initiative still runs. Campaign-clock immunity is a separate ledger
// and is intentionally untouched by the handoff.
func closeGhastStench(e *combat.Encounter) {
	for n := range e.Actors {
		actor := &e.Actors[n]
		actor.Conditions, _ = actor.Without(ownsGhastStenchInstance)
	}
}
