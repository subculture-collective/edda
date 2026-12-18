package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type WeatherRulingReceipt struct {
	Kind         string `json:"kind"`
	Mode         string `json:"mode"`
	Extinguished int    `json:"extinguished"`
	Reason       string `json:"reason"`
}

func (e *Engine) DeclareWeather(ctx context.Context, campaign, owner uuid.UUID, d game.WeatherDeclaration) (*WeatherRulingReceipt, error) {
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
	if c.Status != domain.CampaignStatusActive || pc.CurrentLocationID == nil || *pc.CurrentLocationID != d.Location {
		return nil, conflict("Refresh the current precipitation scene.")
	}
	var present bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM locations WHERE campaign_id=$1 AND id=$2)", campaign, d.Location).Scan(&present); err != nil {
		return nil, err
	}
	if !present {
		return nil, ErrRulingNotFound
	}
	w, err := game.ReadScenePrecipitation(ctx, tx, campaign, pc.CurrentLocationID)
	if err != nil {
		return nil, err
	}
	flames, err := game.ReadFlameChoices(ctx, tx, c, pc, true)
	if err != nil {
		return nil, err
	}
	open, ready, err := game.RainFlames(ctx, tx, campaign, d.Location, flames, true)
	if err != nil {
		return nil, err
	}
	if game.WeatherRevision(pc, enc, w, flames, ready) != d.Revision {
		return nil, conflict("Refresh the current precipitation and flame facts.")
	}
	receipt := &WeatherRulingReceipt{Kind: "weather-ruling", Mode: d.Mode}
	if d.Object != uuid.Nil {
		var f *game.FlameChoice
		for i := range flames {
			if flames[i].ID == d.Object {
				f = &flames[i]
				break
			}
		}
		if f == nil {
			return nil, ErrRulingNotFound
		}
		classified := game.FlameExposure{ID: uuid.New(), Object: f.ID, Location: d.Location, OriginCast: f.Cast, Profile: f.Profile, Mode: d.Mode}
		raw, err := json.Marshal(classified)
		if err != nil {
			return nil, err
		}
		douse := w != nil && w.Mode == srd521.HeavyRain && d.Mode == "open"
		tag, err := tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(CASE WHEN $5 THEN properties-'srd521_burning' ELSE properties END,'{srd521_flame_exposure}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND properties#>>'{srd521_burning,cast_id}'=$4`, raw, f.ID, campaign, f.Cast.String(), douse)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, ErrActionRefresh
		}
		if douse {
			receipt.Extinguished = 1
		}
		receipt.Reason = fmt.Sprintf("Declared known flame exposure: %s.", d.Mode)
		if douse {
			receipt.Reason += " Existing heavy rain extinguished the open flame."
		}
		if err := recordRuling(ctx, tx, campaign, "gm_flame_exposure", struct{}{}, receipt.Reason); err != nil {
			return nil, err
		}
		return receipt, nil
	}
	if d.Mode == srd521.HeavyRain {
		if !ready {
			return nil, RulingRefusal{Reason: "Rain unavailable until all current ordinary flame-exposure facts in the scene are resolved."}
		}
		for _, f := range open {
			tag, err := tx.Exec(ctx, `UPDATE npcs SET properties=properties-'srd521_burning',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND location_id=$3 AND properties#>>'{srd521_burning,cast_id}'=$4`, f.ID, campaign, d.Location, f.Cast.String())
			if err != nil {
				return nil, err
			}
			if tag.RowsAffected() != 1 {
				return nil, ErrActionRefresh
			}
			receipt.Extinguished++
		}
	}
	next := game.ScenePrecipitation{ID: uuid.New(), Location: d.Location, Mode: d.Mode}
	receipt.Reason = map[string]string{srd521.ClearPrecipitation: "Whole-scene heavy precipitation ended.", srd521.HeavySnow: "Heavy snow across the ruled scene: lightly obscured; Wisdom (Perception) has Disadvantage; flames stay lit.", srd521.HeavyRain: fmt.Sprintf("Heavy rain across the ruled scene: lightly obscured; Wisdom (Perception) has Disadvantage; extinguished %d declared open flames.", receipt.Extinguished)}[d.Mode]
	if err := recordRuling(ctx, tx, campaign, game.WeatherTool, next, receipt.Reason); err != nil {
		return nil, err
	}
	return receipt, nil
}
