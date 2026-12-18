package game

import (
	"context"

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
func prepareArcaneSword(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, p *CohortPlan, now int, lock bool) (string, error) {
	if pc.CurrentLocationID == nil {
		return "Arcane Sword needs a known point and creature in the current scene.", nil
	}
	var x ArcaneSwordRuling
	if !readContact(pc.Stats, srd521.ArcaneSwordDraftKey, &x) || !x.Point.Reachable() || x.Point.Scene != *pc.CurrentLocationID || x.Clock != now {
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
	if enc != nil && enc.Status == "active" {
		return "This fixture cannot substitute caster-centered encounter geometry for an Arcane Sword attack.", nil
	}
	known, err := readCohortCreatures(ctx, db, c, pc, cohortNeeds{anywhere: true}, lock)
	if err != nil {
		return "", err
	}
	var exact []CohortTarget
	for _, t := range known {
		facts, ok := parseSpellTarget(t.Raw, pc.ID, pc.CurrentLocationID, true)
		if t.ID == x.Point.Target && ok && *facts.Sight {
			t.Distance, t.Cover = *x.Point.TargetDistance, x.Point.Cover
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
	p.Material, err = readCostlyItem(ctx, db, c.ID, pc.ID, srd521.ArcaneSwordFocusID, srd521.ArcaneSwordFocusGP, lock)
	if err != nil {
		return "", err
	}
	if p.Material == nil {
		return "Arcane Sword needs an owned miniature sword worth 250+ GP (retained).", nil
	}
	p.ArcaneSword = &x
	return "", nil
}
