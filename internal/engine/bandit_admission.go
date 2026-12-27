package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ListBanditAdmissions lists the creatures that fit statBlock, the Bandit
// when empty, and every admitted one.
func (e *Engine) ListBanditAdmissions(ctx context.Context, campaign, owner, actor uuid.UUID, statBlock string) (*game.BanditAdmissionScene, error) {
	if e.baseDB == nil || owner == uuid.Nil || actor == uuid.Nil {
		return nil, ErrRulingNotFound
	}
	c, pc, err := game.ReadActionSnapshot(ctx, e.baseDB, campaign, actor, owner, false)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRulingNotFound
	}
	if err != nil {
		return nil, err
	}
	if statBlock == "" {
		statBlock = game.BanditStatBlock
	}
	maxHP, err := game.RuledFoeHP(statBlock)
	if err != nil {
		return nil, err
	}
	scene, err := game.BanditAdmissionChoices(ctx, e.baseDB, c, pc, maxHP, false)
	if err == nil && scene == nil {
		return nil, ErrRulingNotFound
	}
	return scene, err
}

func (e *Engine) SetBanditAdmission(ctx context.Context, campaign, owner uuid.UUID, d game.BanditAdmissionDeclaration) error {
	if owner == uuid.Nil {
		return ErrRulingNotFound
	}
	if !d.Valid() {
		return RulingRefusal{Reason: "Choose a disclosed creature, a supported stat block, exact current distance and confirmed visible unobscured ground geometry, or remove the foe you reviewed."}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, d.ActorID, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	maxHP, err := game.MaxRuledFoeHP()
	if err != nil {
		return err
	}
	scene, err := game.BanditAdmissionChoices(ctx, tx, c, pc, maxHP, true)
	if err != nil {
		return err
	}
	if scene == nil || scene.LocationID != d.LocationID {
		return ErrRulingNotFound
	}
	i := slices.IndexFunc(scene.Candidates, func(q game.BanditAdmissionChoice) bool { return q.ID == d.NPCID })
	if i < 0 {
		return ErrRulingNotFound
	}
	q := scene.Candidates[i]
	if q.Revision != d.Revision {
		return RulingRefusal{Reason: "Refresh the same actor, creature and scene before changing who joins the next fight.", Conflict: true}
	}
	if *d.Admit && (q.NeedsFreshAttestation != (d.FreshUninjured != nil && *d.FreshUninjured) || !q.NeedsFreshAttestation && d.FreshUninjured != nil) {
		return RulingRefusal{Reason: "Attest a disclosed creature is fresh and uninjured only when its Hit Points are uninitialized."}
	}
	if !*d.Admit && !q.Admitted {
		return RulingRefusal{Reason: "This creature is not in the next fight.", Conflict: true}
	}
	if *d.Admit {
		slug := d.StatBlock
		if slug == "" {
			slug = game.BanditStatBlock
		}
		hp, err := game.RuledFoeHP(slug)
		if err != nil {
			return err
		}
		if q.HP() > hp {
			return RulingRefusal{Reason: "That creature has more Hit Points than the stat block allows. Choose another stat block."}
		}
		others := 0
		for _, other := range scene.Candidates {
			if other.Admitted && other.Ally == d.Ally && other.ID != q.ID {
				others++
			}
		}
		// A request without a stat block replaces the others.
		most, side := game.MaxAdmittedFoes, "are already added for this character"
		if d.Ally {
			most, side = game.MaxAdmittedAllies, "already fight beside this character"
		}
		if d.StatBlock != "" && others >= most {
			return RulingRefusal{Reason: fmt.Sprintf("%d creatures %s. Remove one first.", others, side), Conflict: true}
		}
	}
	if err := game.SaveBanditAdmission(ctx, tx, campaign, d, q); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// initializeAdmittedBandit runs only for an admitted creature that joined
// native initiative after its authenticated action preview has been rebuilt
// under campaign/actor/row locks. The source and hit point initialization
// commit with the same attempt and history or not at all.
func initializeAdmittedBandit(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, encounter *combat.Encounter, target *game.MartialTarget) error {
	b := target.BanditAdmission
	if b == nil {
		return nil
	}
	if actor != b.Actor || target.ID != b.NPC || b.HP != target.HP || b.HP < 1 || b.HP > b.Average || b.Fresh && b.HP != b.Average || encounter == nil || encounter.ID == uuid.Nil {
		return ErrActionRefresh
	}
	// The ruling is about its own shape, which a Polymorph can hide.
	facts, ok := encounter.OwnBlocks(b.NPC)
	if !ok || !sameProfile(facts.Bandit, target.Bandit) || !sameProfile(facts.Beast, target.Beast) || !sameProfile(facts.Foe, target.Foe) ||
		!slices.ContainsFunc(encounter.Actors, func(a combat.EncounterActor) bool {
			// A wounded roster foe keeps its stat block's maximum.
			return !a.Player && a.Ally == target.Ally && a.ID == b.NPC && a.HP == b.HP && (a.MaxHP == b.HP || a.MaxHP == b.Average)
		}) {
		return ErrActionRefresh
	}
	tag, err := tx.Exec(ctx, `UPDATE srd521_bandit_admissions a SET joined_encounter_id=$1
      WHERE campaign_id=$2 AND actor_id=$3 AND npc_id=$4 AND location_id=$5 AND revision=$6 AND basis=$7
      AND admitted AND fresh_uninjured=$8 AND bandit_version=$9 AND stat_block=$11 AND ally=$12 AND joined_encounter_id IS NULL
      AND EXISTS (SELECT 1 FROM npcs n WHERE n.id=$4 AND n.campaign_id=$2 AND n.location_id=$5 AND n.alive
        AND (CASE WHEN $8 THEN n.hp IS NULL ELSE n.hp=$10 END))`, encounter.ID, campaign, actor, b.NPC, b.Location, b.Revision, b.Basis, b.Fresh, b.Version, b.HP, b.StatBlock, target.Ally)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrActionRefresh
	}
	if !b.Fresh {
		return nil
	}
	tag, err = tx.Exec(ctx, `UPDATE npcs SET hp=$1,updated_at=clock_timestamp() WHERE campaign_id=$2 AND id=$3 AND location_id=$4 AND alive AND hp IS NULL`,
		b.Average, campaign, b.NPC, b.Location)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrActionRefresh
	}
	return nil
}

// sameProfile reports two absent or equal stat-block profiles.
func sameProfile[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
