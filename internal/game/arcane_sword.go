package game

import (
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

type ArcaneSwordRuling struct {
	Point srd521.ArcaneSwordPoint `json:"point"`
	Clock int                     `json:"clock"`
	Turn  int                     `json:"turn"`
}

func ArcaneSwordTurn(ctx context.Context, db statedb.DBTX, campaign uuid.UUID) (int, error) {
	return readGlibnessTurn(ctx, db, campaign)
}
func ReadArcaneSword(pc domain.PlayerCharacter, now int) *srd521.ArcaneSwordMark {
	var d srd521.ArcaneSwordMark
	var env struct {
		Build srd521.Build `json:"srd521"`
	}
	if !readContact(pc.Stats, srd521.ArcaneSwordStateKey, &d) || json.Unmarshal(pc.Stats, &env) != nil ||
		env.Build.Casting == nil || !d.Live(pc.ID, env.Build.Casting.Concentration, now) {
		return nil
	}
	return &d
}

func prepareArcaneSword(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, p *CohortPlan, now int, lock bool) (string, error) {
	if pc.CurrentLocationID == nil {
		return "Arcane Sword needs a known point and creature in the current scene.", nil
	}
	repeat := p.Choice == srd521.ArcaneSwordRepeat
	var x ArcaneSwordRuling
	if !readContact(pc.Stats, srd521.ArcaneSwordDraftKey, &x) || (x.Point.Motion != nil) != repeat ||
		!x.Point.Reachable() || x.Point.Scene != *pc.CurrentLocationID || x.Clock != now {
		if repeat {
			return "Choose a current visible destination within 30 feet of your sword and a target within 5 feet of it.", nil
		}
		return "Arcane Sword needs a clear point within 90 feet and an exact target within 5 feet of the sword.", nil
	}
	turn, err := ArcaneSwordTurn(ctx, db, c.ID)
	if err != nil {
		return "", err
	}
	if x.Turn != turn {
		return "Arcane Sword needs a current point and target ruling.", nil
	}
	enc, err := ReadEncounter(ctx, db, c.ID)
	if err != nil {
		return "", err
	}
	active := enc != nil && enc.Status == "active"
	if repeat {
		d := ReadArcaneSword(pc, now)
		m := x.Point.Motion
		if !active || d == nil || enc.Active().ID != pc.ID || enc.ID != d.Encounter || enc.Round <= d.Round ||
			d.Scene != x.Point.Scene || d.Cast != m.Cast || d.Point != m.From || d.Slot < 7 || d.Slot > 9 {
			return "Move your own concentrating sword from its current point on a later turn of the same encounter.", nil
		}
		p.ArcaneSwordMark, p.RepeatSlot = d, d.Slot
	}
	if active && (!enc.IsFoe(x.Point.Target) || enc.Unseen(x.Point.Target)) {
		return "No visible living encounter foe matches the sword point.", nil
	}
	known, err := readCohortCreatures(ctx, db, c, pc, cohortNeeds{anywhere: true}, lock)
	if err != nil {
		return "", err
	}
	var exact []CohortTarget
	for _, t := range known {
		facts, ok := parseSpellTarget(t.Raw, pc.ID, pc.CurrentLocationID, true)
		if t.ID == x.Point.Target && ok && *facts.Sight {
			t.Distance, t.Cover, t.SwordOrigin = *x.Point.TargetDistance, x.Point.Cover, true
			exact = append(exact, t)
		}
	}
	p.Targets, err = withDefense(ctx, db, c.ID, exact, lock)
	if err != nil {
		return "", err
	}
	if len(p.Targets) != 1 {
		return "No matching known creature with spell attack defenses at the sword point.", nil
	}
	if !repeat {
		p.Material, err = readCostlyItem(ctx, db, c.ID, pc.ID, srd521.ArcaneSwordFocusID, srd521.ArcaneSwordFocusGP, lock)
		if err != nil {
			return "", err
		}
		if p.Material == nil {
			return "Arcane Sword needs an owned miniature sword worth 250+ GP (retained).", nil
		}
	}
	p.ArcaneSword = &x
	return "", nil
}
