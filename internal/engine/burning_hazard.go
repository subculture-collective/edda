package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) DeclareBurningContact(ctx context.Context, campaign, owner uuid.UUID, d game.BurningContactDeclaration) (*game.BurningHazard, error) {
	if owner == uuid.Nil {
		return nil, ErrRulingNotFound
	}
	if err := d.Validate(); err != nil {
		return nil, RulingRefusal{Reason: err.Error()}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return nil, err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, d.Actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRulingNotFound
	}
	if err != nil {
		return nil, err
	}
	enc, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil {
		return nil, err
	}
	if c.Status != domain.CampaignStatusActive || !game.BurningOwnTurn(pc, enc) || *pc.CurrentLocationID != d.Location {
		return nil, conflict("Refresh the current Burning scene.")
	}
	objects, err := game.ReadBurningObjects(ctx, tx, c, pc, true)
	if err != nil {
		return nil, err
	}
	if game.BurningRulingRevision(pc, enc, objects) != d.Revision {
		return nil, conflict("Refresh the current Burning scene.")
	}
	ground := ""
	if *d.Ground {
		ground = game.BurningGroundRevision(enc)
		if ground == "" {
			return nil, RulingRefusal{Reason: "Grounded rolling is unavailable at this position."}
		}
	}
	active, err := game.ReadBurningHazard(pc.Stats)
	if err != nil {
		return nil, conflict("Burning hazard unreadable.")
	}
	if d.Object == uuid.Nil {
		if active == nil {
			return nil, RulingRefusal{Reason: "No burning creature needs a ruling on the ground."}
		}
		active.GroundRevision = ground
	} else {
		weather, err := game.ReadScenePrecipitation(ctx, tx, campaign, pc.CurrentLocationID)
		if err != nil {
			return nil, err
		}
		if weather != nil && weather.Mode == srd521.HeavyRain {
			return nil, RulingRefusal{Reason: "Creature flame exposure during heavy rain needs a separate actual open/protected ruling."}
		}
		if active != nil {
			return nil, RulingRefusal{Reason: "The creature is already burning; extinguish before another contact."}
		}
		for _, o := range objects {
			if o.ID == d.Object {
				active = &game.BurningHazard{ID: uuid.New(), OriginObject: o.ID, OriginCast: o.Cast, Started: enc.TurnIdentity(), GroundRevision: ground}
				break
			}
		}
		if active == nil {
			return nil, ErrRulingNotFound
		}
	}
	raw, err := json.Marshal(active)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_burning_hazard}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, raw, d.Actor, campaign); err != nil {
		return nil, err
	}
	text := "GM ruling: a creature caught fire from a known burning object."
	if d.Object == uuid.Nil {
		text = "GM ruling: rolling on the ground is allowed against the current Burning hazard."
	}
	if err := recordRuling(ctx, tx, campaign, "gm_burning_contact", struct{}{}, text); err != nil {
		return nil, err
	}
	return active, nil
}
func (e *Engine) PreviewExtinguish(ctx context.Context, campaign uuid.UUID) (*game.ActionPreview, error) {
	prepared, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: combat.EncounterExtinguish})
	if err != nil {
		return nil, err
	}
	return prepared.Preview, nil
}

func (r *emanationRun) burningTurnStart(ctx context.Context, enc *combat.Encounter) error {
	if !activeEncounter(enc) || enc.AlertSwap || !enc.Active().Player {
		return nil
	}
	actor := enc.Active().ID
	var stats []byte
	if err := r.tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, actor, r.campaignID).Scan(&stats); err != nil {
		return err
	}
	fire, err := game.ReadBurningHazard(stats)
	if err != nil {
		return ErrActionRefresh
	}
	if fire == nil {
		return nil
	}
	turn := enc.TurnIdentity()
	if fire.Started == turn || fire.LastTick != nil && *fire.LastTick == turn {
		return nil
	}
	rolls, total, err := srd521.RollCohortDice(1, srd521.BurningHazardSides, r.dice)
	if err != nil {
		return err
	}
	hit, err := damagePlayer(ctx, r.tx, r.campaignID, actor, srd521.DamagePart{Type: "fire", Amount: total}, false, srd521.BurningHazardSource+":"+fire.ID.String(), enc, r.dice)
	if err != nil {
		return err
	}
	fire.LastTick = &turn
	fire.GroundRevision = ""
	raw, err := json.Marshal(fire)
	if err != nil {
		return err
	}
	tag, err := r.tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_burning_hazard}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND stats#>>'{srd521_burning_hazard,id}'=$4`, raw, actor, r.campaignID, fire.ID.String())
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrActionRefresh
	}
	receipt := &srd521.BurningTickReceipt{RulesVersion: "srd-5.2.1", Kind: "burning-turn-start", ID: fire.ID.String(), Turn: turn, Die: rolls[0], Damage: hit.Taken, HPBefore: hit.HPBefore, HPAfter: hit.HP, TempHPAbsorbed: hit.TempHPAbsorbed, Resistance: hit.Resistance, ZeroHP: hit.ZeroHP, SourceIDs: []string{srd521.BurningHazardSource}, Reason: fmt.Sprintf("Burning at the start of the turn: %d Fire damage (d4=%d)%s.", hit.Taken, rolls[0], srd521.ResistanceNote(hit.Resistance))}
	r.burningTicks = append(r.burningTicks, receipt)
	r.areaNotes = append(r.areaNotes, receipt.Reason)
	r.concentration = append(r.concentration, hit.Concentration...)
	return nil
}
func confirmExtinguish(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, enc *combat.Encounter) (map[string]any, error) {
	fire, err := game.ReadBurningHazard(pc.Stats)
	if err != nil || fire == nil || enc == nil || enc.Active().ID != pc.ID || !enc.Active().IsProne() {
		return nil, ErrActionRefresh
	}
	tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats-'srd521_burning_hazard',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND stats#>>'{srd521_burning_hazard,id}'=$3`, pc.ID, campaign, fire.ID.String())
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, ErrActionRefresh
	}
	return map[string]any{"rules_version": "srd-5.2.1", "kind": "extinguish-burning", "hazard_id": fire.ID, "condition": "prone", "action_spent": 1, "source_ids": []string{srd521.BurningHazardSource}}, nil
}
