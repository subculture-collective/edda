package game

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const SettlementTool = "gm_service_settlement"

type Settlement struct {
	LocationID uuid.UUID `json:"location_id"`
	Class      string    `json:"class"`
}

// ServiceOffer is a fixed agreement for this payer at this scene. The GM
// supplies the work, units and rate, never a player-selected total.
type ServiceOffer struct {
	LocationID  uuid.UUID `json:"location_id"`
	Kind        string    `json:"kind"`
	Proficient  bool      `json:"proficient,omitempty"`
	Units       int64     `json:"units,omitempty"`
	RateCP      int64     `json:"rate_cp,omitempty"`
	CasterID    uuid.UUID `json:"caster_id,omitempty"`
	Spell       string    `json:"spell,omitempty"`
	ComponentCP int64     `json:"component_cp,omitempty"`
}

// QuoteService is read both at declaration and on the locked confirmation
// path. Settlement and caster identity never come from the action request.
func QuoteService(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, offer ServiceOffer) (ChargeFacts, error) {
	var charge ChargeFacts
	charge.Service = &offer
	if offer.Kind != "spellcasting" {
		if offer.CasterID != uuid.Nil || offer.Spell != "" || offer.ComponentCP != 0 {
			return charge, errors.New("unexpected spell terms")
		}
		price, err := srd521.HirelingPrice(offer.Kind, offer.Proficient, offer.Units, offer.RateCP)
		if err != nil {
			return charge, err
		}
		unit := "days"
		if offer.Kind == "messenger" {
			unit = "miles"
		}
		if offer.Units == 1 {
			unit = strings.TrimSuffix(unit, "s")
		}
		charge.Label = fmt.Sprintf("%s · %d %s at %d CP each", offer.Kind, offer.Units, unit, offer.RateCP)
		charge.PriceCP = price
		return charge, nil
	}
	spell, ok := srd521.CohortSpellByID(offer.Spell)
	if !ok || spell.ID != srd521.RevivifySpell || spell.Level != 3 || offer.CasterID == uuid.Nil || offer.Proficient || offer.RateCP != 0 || offer.Units != 0 || offer.ComponentCP < srd521.RevivifyDiamondMinGP*srd521.GoldValueCP {
		return charge, errors.New("invalid spell service terms")
	}
	var settlement string
	var present bool
	err := db.QueryRow(ctx, `SELECT COALESCE((SELECT tool_calls->0->'Arguments'->>'class' FROM session_logs
 WHERE campaign_id=$1 AND input_type='meta' AND tool_calls->0->>'Tool'=$2
 AND tool_calls->0->'Arguments'->>'location_id'=$3 ORDER BY turn_number DESC LIMIT 1),''),
 EXISTS(SELECT 1 FROM npcs WHERE campaign_id=$1 AND location_id=$4 AND id=$5 AND alive)`, campaign, SettlementTool, offer.LocationID.String(), offer.LocationID, offer.CasterID).Scan(&settlement, &present)
	if err != nil {
		return charge, err
	}
	if !present {
		return charge, errors.New("service unavailable")
	}
	charge.Label = "Revivify (quote only)"
	charge.PriceCP, err = srd521.SpellServicePrice(settlement, spell.Level, spell.Level, offer.ComponentCP)
	return charge, err
}
