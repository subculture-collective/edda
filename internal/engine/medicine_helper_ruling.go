package engine

import (
	"context"
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) ListMedicineHelpers(ctx context.Context, campaign, owner, actor uuid.UUID) (*game.MedicineHelperScene, error) {
	if owner == uuid.Nil || actor == uuid.Nil || e.baseDB == nil {
		return nil, ErrRulingNotFound
	}
	c, pc, err := game.ReadActionSnapshot(ctx, e.baseDB, campaign, actor, owner, false)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRulingNotFound
	}
	if err != nil {
		return nil, err
	}
	scene, err := game.MedicineHelperChoices(ctx, e.baseDB, c, pc, nil, false)
	if scene == nil && err == nil {
		return nil, ErrRulingNotFound
	}
	return scene, err
}

func (e *Engine) DeclareMedicineHelper(ctx context.Context, campaign, owner uuid.UUID, d game.MedicineHelperDeclaration) (uuid.UUID, error) {
	if owner == uuid.Nil {
		return uuid.Nil, ErrRulingNotFound
	}
	if !d.Valid() {
		return uuid.Nil, RulingRefusal{Reason: "Certify a disclosed conscious and willing Priest Acolyte within 5 feet of the patient with an unobstructed path."}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return uuid.Nil, err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, d.ActorID, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrRulingNotFound
	}
	if err != nil {
		return uuid.Nil, err
	}
	scene, err := game.MedicineHelperChoices(ctx, tx, c, pc, &d.NPCID, true)
	if err != nil {
		return uuid.Nil, err
	}
	if scene == nil || scene.LocationID != d.LocationID || len(scene.Helpers) != 1 {
		return uuid.Nil, ErrRulingNotFound
	}
	if scene.Helpers[0].Revision != d.Revision {
		return uuid.Nil, RulingRefusal{Reason: "Refresh the patient, helper and scene before certifying aid.", Conflict: true}
	}
	_, source, err := game.MedicineHelperSource()
	if err != nil {
		return uuid.Nil, err
	}
	token := uuid.New()
	err = tx.QueryRow(ctx, `INSERT INTO srd521_medicine_helper_rulings(token,campaign_id,actor_id,npc_id,location_id,revision,priest_version,distance_feet)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8)
 ON CONFLICT(campaign_id,actor_id,npc_id) DO UPDATE SET
 token=CASE WHEN srd521_medicine_helper_rulings.revision=EXCLUDED.revision AND srd521_medicine_helper_rulings.priest_version=EXCLUDED.priest_version AND srd521_medicine_helper_rulings.distance_feet=EXCLUDED.distance_feet THEN srd521_medicine_helper_rulings.token ELSE EXCLUDED.token END,
 location_id=EXCLUDED.location_id,revision=EXCLUDED.revision,priest_version=EXCLUDED.priest_version,distance_feet=EXCLUDED.distance_feet RETURNING token`,
		token, campaign, d.ActorID, d.NPCID, d.LocationID, d.Revision, source, *d.Distance).Scan(&token)
	if err != nil {
		return uuid.Nil, err
	}
	return token, tx.Commit(ctx)
}
