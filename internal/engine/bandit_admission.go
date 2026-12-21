package engine

import (
	"context"
	"errors"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) ListBanditAdmissions(ctx context.Context, campaign, owner, actor uuid.UUID) (*game.BanditAdmissionScene, error) {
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
	scene, err := game.BanditAdmissionChoices(ctx, e.baseDB, c, pc, uuid.Nil, false)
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
		return RulingRefusal{Reason: "Choose a disclosed Bandit, exact current distance and confirmed visible unobscured ground geometry, or revoke the reviewed admission."}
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
	scene, err := game.BanditAdmissionChoices(ctx, tx, c, pc, d.NPCID, true)
	if err != nil {
		return err
	}
	if scene == nil || scene.LocationID != d.LocationID || len(scene.Candidates) != 1 {
		return ErrRulingNotFound
	}
	q := scene.Candidates[0]
	if q.Revision != d.Revision {
		return RulingRefusal{Reason: "Refresh the same actor, Bandit and scene before changing initiative admission.", Conflict: true}
	}
	if *d.Admit && (q.NeedsFreshAttestation != (d.FreshUninjured != nil && *d.FreshUninjured) || !q.NeedsFreshAttestation && d.FreshUninjured != nil) {
		return RulingRefusal{Reason: "Attest an existing disclosed Bandit is fresh and uninjured only when its Hit Points are uninitialized."}
	}
	if !*d.Admit && !q.Admitted {
		return RulingRefusal{Reason: "No current admission to revoke.", Conflict: true}
	}
	if err := game.SaveBanditAdmission(ctx, tx, campaign, d, q); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// initializeAdmittedBandit runs only for the selected target of native
// initiative after its authenticated action preview has been rebuilt under
// campaign/actor/row locks. The source and hit point initialization commit
// with the same attempt and history or not at all.
func initializeAdmittedBandit(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, encounter *combat.Encounter, target *game.MartialTarget) error {
	b := target.BanditAdmission
	if b == nil {
		return nil
	}
	if actor != b.Actor || target.ID != b.NPC || b.HP != target.HP || target.Bandit == nil || encounter == nil || encounter.ID == uuid.Nil {
		return ErrActionRefresh
	}
	profile, _ := encounter.FoeProfile(b.NPC)
	if profile == nil || *profile != *target.Bandit || !slices.ContainsFunc(encounter.Actors, func(a combat.EncounterActor) bool {
		return !a.Player && !a.Ally && a.ID == b.NPC && a.HP == b.HP && a.MaxHP == b.HP
	}) {
		return ErrActionRefresh
	}
	monster, _, err := target.Bandit.Record()
	if err != nil || b.HP < 1 || b.HP > monster.HP.Average || b.Fresh && b.HP != monster.HP.Average {
		return ErrActionRefresh
	}
	tag, err := tx.Exec(ctx, `UPDATE srd521_bandit_admissions a SET joined_encounter_id=$1
      WHERE campaign_id=$2 AND actor_id=$3 AND npc_id=$4 AND location_id=$5 AND revision=$6 AND basis=$7
      AND admitted AND fresh_uninjured=$8 AND bandit_version=$9 AND joined_encounter_id IS NULL
      AND EXISTS (SELECT 1 FROM npcs n WHERE n.id=$4 AND n.campaign_id=$2 AND n.location_id=$5 AND n.alive
        AND (CASE WHEN $8 THEN n.hp IS NULL ELSE n.hp=$10 END))`, encounter.ID, campaign, actor, b.NPC, b.Location, b.Revision, b.Basis, b.Fresh, target.Bandit.Version, b.HP)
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
		monster.HP.Average, campaign, b.NPC, b.Location)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrActionRefresh
	}
	return nil
}
