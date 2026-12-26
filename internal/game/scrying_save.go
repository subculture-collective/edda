package game

import (
	"context"
	"encoding/json"
	"errors"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type ScryingTargetFacts struct {
	ID       uuid.UUID
	Name     string
	Location uuid.UUID
	Defense  *SpellDefense
	Raw      []byte
}
type ScryingPlan struct {
	Ruling        srd521.ScryingRuling
	Subject       ScryingTargetFacts
	Focus         *CohortMaterial
	ConnectionRaw []byte
	Attempts      []srd521.ScryingAttempt
	Sensor        *LiveScryingSensor
	View          *srd521.ScryingView
	Fixed         *ScryingLocationPlan
}

// ReadScryingTarget reads only a real previously known creature, independent
// of ordinary visible targeting. Its location and defense stay server-only.
func ReadScryingTarget(ctx context.Context, db statedb.DBTX, campaign, subject, location uuid.UUID, lock bool) (*ScryingTargetFacts, error) {
	suffix := ""
	if lock {
		suffix = " FOR UPDATE OF n"
	}
	f := &ScryingTargetFacts{ID: subject}
	var defense, roster []byte
	err := db.QueryRow(ctx, `SELECT n.name,n.location_id,n.properties,n.properties->'srd521_spell_defense',n.properties->'srd521_target' FROM npcs n WHERE n.id=$1 AND n.campaign_id=$2 AND n.location_id=$3 AND n.alive AND n.hp>0 AND EXISTS(SELECT 1 FROM session_logs l WHERE l.campaign_id=n.campaign_id AND n.id=ANY(l.npcs_involved))`+suffix, subject, campaign, location).Scan(&f.Name, &f.Location, &f.Raw, &defense, &roster)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	d, ok := ParseSpellDefense(defense)
	if !ok || withStatBlock(d, roster) != nil {
		return nil, nil
	}
	f.Defense = d
	return f, nil
}

const noScryingFocus = "Scrying needs a focus that you own and that is worth 1,000 GP or more, such as a crystal ball, a mirror or a font filled with water. You keep it."

func prepareScrying(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, now int, lock bool) (string, error) {
	const reason = "Scrying needs a current GM-authorized known subject and actual same-plane facts."
	if pc.CurrentLocationID == nil {
		return reason, nil
	}
	var r srd521.ScryingRuling
	if !readContact(pc.Stats, srd521.ScryingRulingKey, &r) || r.Validate(*pc.CurrentLocationID) != nil || !*r.SamePlane {
		return reason, nil
	}
	subject, err := ReadScryingTarget(ctx, db, campaign.ID, r.Target, r.TargetLocation, lock)
	if err != nil {
		return "", err
	}
	if subject == nil {
		return reason, nil
	}
	if r.SensorDistance != nil {
		ward, err := SecuredAgainst(ctx, db, campaign.ID, r.TargetLocation, now+600, lock, srd521.SanctumSensors, srd521.SanctumDivination)
		if err != nil {
			return "", err
		}
		if ward {
			return reason, nil
		}
	}
	attempts, err := srd521.DecodeScryingAttempts(pc.Stats)
	if err != nil {
		return reason, nil
	}
	for _, a := range attempts {
		if a.At > now {
			return reason, nil
		}
	}
	if srd521.ScryingBlocked(attempts, r.Target, now) {
		return "That subject successfully resisted your Scrying; you cannot recast on it for 24 hours.", nil
	}
	gear, err := readGear(ctx, db, campaign.ID, pc.ID, lock)
	if err != nil {
		return "", err
	}
	p := &ScryingPlan{Ruling: r, Subject: *subject, Attempts: attempts}
	for _, g := range gear {
		if g.Quantity != 1 {
			continue
		}
		id := readItemIdentity(g.Properties)
		if id.Unreadable || id.CoinRecord || id.Barding != "" {
			continue
		}
		if g.ID == r.ConnectionItem {
			p.ConnectionRaw = g.Properties
		}

	}
	if r.ConnectionItem != uuid.Nil && len(p.ConnectionRaw) == 0 {
		return reason, nil
	}
	p.Focus = plan.scryingFocus(gear)
	if p.Focus == nil {
		return noScryingFocus, nil
	}
	plan.Scrying = p
	plan.Material = p.Focus
	return "", nil
}

// scryingFocus is the caster's least valuable recorded focus. An item's
// casting needs none.
func (p *CohortPlan) scryingFocus(gear []gearRecord) *CohortMaterial {
	if p.Item != nil {
		return &CohortMaterial{Waived: true}
	}
	var focus *CohortMaterial
	for _, g := range gear {
		if g.Quantity != 1 {
			continue
		}
		id := readItemIdentity(g.Properties)
		if id.Unreadable || id.CoinRecord || id.Barding != "" {
			continue
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal(g.Properties, &fields) != nil {
			continue
		}
		var identity string
		var value int
		if json.Unmarshal(fields["srd521_id"], &identity) != nil || !srd521.ScryingFocusIdentity(identity) || json.Unmarshal(fields["value_gp"], &value) != nil || value < srd521.ScryingFocusGP {
			continue
		}
		if focus == nil || value < focus.ValueGP {
			focus = &CohortMaterial{ID: g.ID, Quantity: 1, ValueGP: value}
		}
	}
	return focus
}
