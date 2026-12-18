package game

import (
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

type MisleadRuling struct {
	Space srd521.MisleadSpace `json:"space"`
	Clock int                 `json:"clock"`
	Turn  int                 `json:"turn"`
}

func prepareMislead(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, p *CohortPlan, now int) (string, error) {
	const missing = "Mislead needs an authenticated ruling of your current occupied point."
	var target CohortTarget
	if p.Choice == srd521.MisleadReview {
		var d srd521.MisleadDouble
		var env struct {
			Build srd521.Build `json:"srd521"`
		}
		if !readContact(pc.Stats, srd521.MisleadDoubleKey, &d) || json.Unmarshal(pc.Stats, &env) != nil ||
			env.Build.Casting == nil || !d.Live(pc.ID, env.Build.Casting.Concentration, now) {
			return "No live double from your current Mislead concentration.", nil
		}
		p.MisleadDouble = &d
		target = CohortTarget{ID: pc.ID, Kind: "self", Name: pc.Name, HP: pc.HP, MaxHP: pc.MaxHP, Raw: pc.Stats}
	} else {
		var r MisleadRuling
		if !readContact(pc.Stats, srd521.MisleadSpaceKey, &r) || pc.CurrentLocationID == nil || !r.Space.Valid() ||
			r.Space.Scene != *pc.CurrentLocationID || r.Clock != now {
			return missing, nil
		}
		turn, err := MisleadTurn(ctx, db, c.ID)
		if err != nil {
			return "", err
		}
		if r.Turn != turn {
			return missing, nil
		}
		p.MisleadRuling = &r
		target = CohortTarget{ID: pc.ID, Kind: "self", Name: pc.Name, HP: pc.HP, MaxHP: pc.MaxHP, Raw: pc.Stats}
	}
	p.Targets = []CohortTarget{target}
	return "", nil
}

func MisleadTurn(ctx context.Context, db statedb.DBTX, campaign uuid.UUID) (int, error) {
	return readGlibnessTurn(ctx, db, campaign)
}
