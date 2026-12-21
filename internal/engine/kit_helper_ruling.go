package engine

import (
	"context"
	"errors"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) ListKitHelpers(ctx context.Context, campaign, owner, actor uuid.UUID) (*game.KitHelperScene, error) {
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
	scene, err := game.KitHelperChoices(ctx, e.baseDB, c, pc, nil, false)
	if scene == nil && err == nil {
		return nil, ErrRulingNotFound
	}
	return scene, err
}

func (e *Engine) DeclareKitHelper(ctx context.Context, campaign, owner uuid.UUID, d game.KitHelperDeclaration) (uuid.UUID, error) {
	if owner == uuid.Nil {
		return uuid.Nil, ErrRulingNotFound
	}
	if !d.Valid() {
		return uuid.Nil, RulingRefusal{Reason: "Certify that the chosen disclosed helper is conscious, willing and able to administer this exact Healer’s Kit within 5 feet with a clear path."}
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
	scene, err := game.KitHelperChoices(ctx, tx, c, pc, &d.ItemID, true)
	if err != nil {
		return uuid.Nil, err
	}
	if scene == nil || scene.LocationID != d.LocationID || len(scene.Kits) != 1 || !slices.ContainsFunc(scene.Helpers, func(h game.KitHelperChoice) bool { return h.ID == d.NPCID }) {
		return uuid.Nil, ErrRulingNotFound
	}
	if scene.Kits[0].Revision != d.Revision {
		return uuid.Nil, RulingRefusal{Reason: "Refresh the patient, kit, helper and scene before certifying aid.", Conflict: true}
	}
	var token uuid.UUID
	err = tx.QueryRow(ctx, `INSERT INTO srd521_kit_helper_rulings(token,campaign_id,actor_id,item_id,npc_id,location_id,revision,distance_feet)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8)
 ON CONFLICT(campaign_id,actor_id,item_id,npc_id) DO UPDATE SET
 token=CASE WHEN srd521_kit_helper_rulings.revision=excluded.revision AND srd521_kit_helper_rulings.distance_feet=excluded.distance_feet THEN srd521_kit_helper_rulings.token ELSE excluded.token END,
 location_id=excluded.location_id,revision=excluded.revision,distance_feet=excluded.distance_feet RETURNING token`, uuid.New(), campaign, d.ActorID, d.ItemID, d.NPCID, d.LocationID, d.Revision, *d.Distance).Scan(&token)
	if err != nil {
		return uuid.Nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return uuid.Nil, err
	}
	return token, nil
}

// PreviewPurchasedHealersKitAid requires an explicit actor selected by /as.
func (e *Engine) PreviewPurchasedHealersKitAid(ctx context.Context, campaign, kit uuid.UUID) (*game.ActionPreview, error) {
	if _, named := ActorFromContext(ctx); !named || kit == uuid.Nil {
		return nil, ErrActionRefresh
	}
	prepared, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: "ally-aid", EntryID: kit.String() + game.PurchasedHealersKitSuffix})
	if err != nil {
		return nil, err
	}
	return prepared.Preview, nil
}
