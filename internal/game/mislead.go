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
	if srd521.MisleadFollowUp(p.Choice) {
		d := LookupMislead(pc, now)
		if d == nil {
			return "No double is here whose exact place the GM recorded. If your sheet shows one, the storyteller plays it.", nil
		}
		p.MisleadDouble = d
		if why, err := prepareMisleadOperation(ctx, db, c, pc, p, now); why != "" || err != nil {
			return why, err
		}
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

type MisleadOperation struct {
	Route      *srd521.MisleadRoute      `json:"route,omitempty"`
	Behavior   *srd521.MisleadBehavior   `json:"behavior,omitempty"`
	Perception *srd521.MisleadPerception `json:"perception,omitempty"`
}
type MisleadOperationRuling struct {
	Op    MisleadOperation `json:"operation"`
	Cast  uuid.UUID        `json:"cast_id"`
	Point uuid.UUID        `json:"point_id"`
	Clock int              `json:"clock"`
	Turn  int              `json:"turn"`
}

func LookupMislead(pc domain.PlayerCharacter, now int) *srd521.MisleadDouble {
	var d srd521.MisleadDouble
	var env struct {
		Build srd521.Build `json:"srd521"`
	}
	if !readContact(pc.Stats, srd521.MisleadDoubleKey, &d) || json.Unmarshal(pc.Stats, &env) != nil ||
		env.Build.Casting == nil || !d.Live(pc.ID, env.Build.Casting.Concentration, now) {
		return nil
	}
	return &d
}

func prepareMisleadOperation(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, p *CohortPlan, now int) (string, error) {
	d := p.MisleadDouble
	turn, err := MisleadTurn(ctx, db, c.ID)
	if err != nil {
		return "", err
	}
	read := func(key string) *MisleadOperationRuling {
		var x MisleadOperationRuling
		if !readContact(pc.Stats, key, &x) || x.Clock != now || x.Turn != turn || x.Cast != d.Cast || x.Point != d.Point {
			return nil
		}
		return &x
	}
	if p.Choice == srd521.MisleadMove {
		path := read(srd521.MisleadControlKey)
		draft := read(srd521.MisleadDraftKey)
		if path == nil || path.Op.Route == nil || !path.Op.Route.Valid(*d) || draft == nil || draft.Op.Behavior == nil || !draft.Op.Behavior.Valid() {
			return "Moving the double needs a current GM route and your own performance draft.", nil
		}
		sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
		if err != nil {
			return "You have no Speed to move with.", nil
		}
		speed := sheet.WalkingSpeed()
		enc, err := ReadEncounter(ctx, db, c.ID)
		if err != nil {
			return "", err
		}
		if enc != nil && enc.Status == "active" {
			if enc.Active().ID != pc.ID {
				return "Directing the double needs your Magic action on your turn.", nil
			}
			speed, err = enc.CurrentWalkingSpeed()
			if err != nil {
				return "", err
			}
		} else {
			if sheet.Speed == nil {
				return "You have no Speed to move with.", nil
			}
			conditions, err := srd521.DecodeConditions(pc.Stats)
			if err != nil {
				return "You have no Speed to move with.", nil
			}
			if conditions.Effects().SpeedZero {
				speed = 0
			}
		}
		if speed < 0 || *path.Op.Route.Distance > 2*speed {
			return "The double cannot move farther than twice your Speed.", nil
		}
		p.MisleadOperation = &MisleadOperation{Route: path.Op.Route, Behavior: draft.Op.Behavior}
	} else if p.Choice == srd521.MisleadSense {
		view := read(srd521.MisleadSensesKey)
		if view == nil || view.Op.Perception == nil || !view.Op.Perception.Valid(*d) {
			return "The GM has recorded nothing to observe at the double's point.", nil
		}
		p.MisleadOperation = &view.Op
	}
	return "", nil
}
