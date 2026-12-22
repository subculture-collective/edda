package engine

import (
	"context"
	"encoding/json"
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) PreviewDragonCommand(ctx context.Context, campaign uuid.UUID, choice string) (*game.ActionPreview, error) {
	a, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: combat.EncounterCommandDragon, EntryID: choice})
	if err != nil {
		return nil, err
	}
	return a.Preview, nil
}

// SetDragonScene authorizes reach and the entire cone for one creature
// on this turn. The command itself belongs to the summoning character.
func (e *Engine) SetDragonScene(ctx context.Context, campaign, owner uuid.UUID, r game.DragonScene) error {
	if owner == uuid.Nil || r.Actor == uuid.Nil {
		return ErrRulingNotFound
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	_, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, r.Actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	enc, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil {
		return err
	}
	if r.Order(enc, pc.ID) == nil || enc.DragonSpirit().Foe.DragonOrder != nil {
		return RulingRefusal{Reason: "Declare the current spirit, clear reach, complete cone and any safe retreat before commanding it."}
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err = guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, r.Actor, game.DragonSceneKey, raw); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func resolveDragonTurn(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, e *combat.Encounter, dice srd521.Dice) ([]*srd521.AttackReceipt, string, error) {
	a := e.Active()
	m, o := a.Foe.Dragon, a.Foe.DragonOrder
	a.Foe.DragonOrder = nil
	if o != nil && o.Round == e.Round && o.Encounter == e.ID && o.Caster == m.Caster && o.Cast == m.Cast && o.Action != uuid.Nil && e.Living(o.Target) {
		a.Foe.Space.Near, a.Foe.Space.Within30 = nil, nil
		if o.RendFeet <= 5 {
			a.Foe.Space.Near = []uuid.UUID{o.Target}
		}
		attacks, breath, note, err := resolveDragonStrikes(ctx, tx, campaign, e, dice, o)
		if err != nil {
			return nil, "", err
		}
		e.DragonBreath = append(e.DragonBreath, breath...)
		return attacks, note, nil
	}
	if err := e.Spend(a.ID, combat.EncounterDodge); err != nil {
		return nil, "", ErrActionRefresh
	}
	note := " The Draconic Spirit takes the Dodge action."
	// A declared safe retreat changes its distance and ends engagement.
	// Never invent an escape route from the NPC's name or the caster's space.
	var raw []byte
	if err := tx.QueryRow(ctx, `SELECT stats->'srd521_dragon_scene' FROM player_characters WHERE campaign_id=$1 AND id=$2`, campaign, m.Caster).Scan(&raw); err != nil {
		return nil, "", err
	}
	var scene game.DragonScene
	if json.Unmarshal(raw, &scene) == nil && scene.Actor == m.Caster && scene.Spirit == a.ID && scene.Encounter == e.ID && scene.Round == e.Round && scene.Clear && scene.AvoidFeet > 0 && scene.AvoidFeet <= e.Budget.Movement && a.Foe.Space != nil && a.Foe.Space.DistanceFeet != nil {
		d := *a.Foe.Space.DistanceFeet + scene.AvoidFeet
		a.Foe.Space.DistanceFeet = &d
		a.Foe.Space.Near, a.Foe.Space.Within30 = nil, nil
		e.Budget.Movement -= scene.AvoidFeet
		note += " It moves away from danger along the clear route."
	}
	return nil, note, nil
}
