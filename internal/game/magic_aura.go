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

const MagicAuraTouchKey = "srd521_magic_aura_touch"
const MagicAuraKey = "srd521_magic_aura"

type MagicAuraTouchInput struct {
	Target uuid.UUID `json:"target_id"`
	Kind   string    `json:"kind"`
	Touch  *bool     `json:"touch"`
}

func (t MagicAuraTouchInput) Valid() bool {
	return t.Target != uuid.Nil && (t.Kind == "creature" || t.Kind == "object") && t.Touch != nil
}

type MagicAuraTouch struct {
	MagicAuraTouchInput
	Scene uuid.UUID `json:"scene"`
	At    int       `json:"at"`
}

type MagicAuraPlan struct {
	Touch     MagicAuraTouch
	Prior     *srd521.MagicAura
	Player    bool
	Mode      string
	FalseAura string
	Order     int
}

func ReadMagicAuraTarget(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, self CohortTarget, now int, lock bool) (*MagicAuraPlan, *CohortTarget, error) {
	var data struct {
		Touch *MagicAuraTouch `json:"srd521_magic_aura_touch"`
	}
	if pc.CurrentLocationID == nil || json.Unmarshal(pc.Stats, &data) != nil || data.Touch == nil {
		return nil, nil, nil
	}
	touch := *data.Touch
	if !touch.Valid() || !*touch.Touch || touch.Scene != *pc.CurrentLocationID || touch.At != now {
		return nil, nil, nil
	}
	needs := cohortNeeds{rangeFeet: 5, willing: true}
	var known []CohortTarget
	var err error
	if touch.Kind == "object" {
		known, err = readCohortObjects(ctx, db, campaign, pc, []uuid.UUID{touch.Target}, cohortNeeds{anywhere: true}, lock)
	} else if touch.Target == pc.ID {
		known = []CohortTarget{self}
	} else {
		known, err = readCohortCharacters(ctx, db, campaign, pc, needs, lock)
		if err == nil {
			var npcs []CohortTarget
			npcs, err = readCohortCreatures(ctx, db, campaign, pc, needs, lock)
			known = append(known, npcs...)
		}
	}
	if err != nil {
		return nil, nil, err
	}
	for _, t := range known {
		if t.ID != touch.Target || t.Object != nil && (*t.Object.Attended || t.Distance > 5 || t.Object.Cover == "total") {
			continue
		}
		p := &MagicAuraPlan{Touch: touch, Player: t.Kind == "self" || t.Kind == "character", Mode: "mask"}
		if touch.Kind == "object" {
			p.Mode = "false-aura"
		}
		source := `SELECT properties->$3 FROM npcs WHERE campaign_id=$1 AND id=$2 AND ($4::bool OR NOT properties ? 'srd521_object')`
		if p.Player {
			source = `SELECT stats->$3 FROM player_characters WHERE campaign_id=$1 AND id=$2 AND NOT $4::bool AND NOT COALESCE((stats#>>'{srd521_death_saves,dead}')::bool,false)`
		}
		if lock {
			source += " FOR UPDATE"
		}
		var raw []byte
		if err := db.QueryRow(ctx, source, campaign.ID, t.ID, MagicAuraKey, touch.Kind == "object").Scan(&raw); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, nil, nil
			}
			return nil, nil, err
		}
		if len(raw) > 0 {
			var effects map[string]srd521.MagicAura
			if json.Unmarshal(raw, &effects) != nil {
				return nil, nil, nil
			}
			if prior, ok := effects[pc.ID.String()]; ok {
				if !prior.Valid() || prior.LastAt > now || prior.Mode != p.Mode {
					return nil, nil, nil
				}
				p.Prior = &prior
			}
			if p.Mode == "false-aura" {
				for _, effect := range effects {
					if effect.Order > p.Order {
						p.Order = effect.Order
					}
				}
				if p.Order == int(^uint(0)>>1) {
					return nil, nil, nil
				}
				p.Order++
			}
		} else if p.Mode == "false-aura" {
			p.Order = 1
		}
		return p, &t, nil
	}
	return nil, nil, nil
}
