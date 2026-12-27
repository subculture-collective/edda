package engine

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) SetTerrainDiscovery(ctx context.Context, campaign, owner, actor uuid.UUID, r srd521.TerrainDiscoveryRuling) error {
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	_, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	if pc.CurrentLocationID == nil || pc.HP <= 0 || pc.Status != "active" || !r.Valid() || r.Witness.Scene != *pc.CurrentLocationID || r.Witness.Creature != pc.ID {
		return ErrRulingNotFound
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	m, err := game.ReadTerrainDiscoveryMark(ctx, tx, campaign, owner, r, now, true)
	if err != nil {
		return err
	}
	if m == nil {
		return RulingRefusal{Reason: "No current verified terrain source for this observer."}
	}
	if err = saveHallucinatory(ctx, tx, campaign, actor, srd521.TerrainDiscoveryRulingKey, game.TerrainDiscoveryAuthorization{Ruling: r, At: now}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func confirmTerrainDiscovery(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, p *game.StoredAction, req PreparedAction, dice srd521.Dice) (*srd521.TerrainDiscoveryReceipt, error) {
	a := p.TerrainDiscovery
	if a == nil || req.Intent.ActorID != pc.ID || req.TargetID != uuid.Nil || len(req.TargetIDs) != 0 || !srd521.IsTerrainDiscovery(req.Intent.Kind, req.Intent.EntryID) || !a.Mark.Live(a.Now) {
		return nil, ErrActionRefresh
	}
	r := &srd521.TerrainDiscoveryReceipt{Cast: a.Mark.Cast, OutcomeText: "You have not discerned the terrain."}
	if a.Touch {
		if req.Intent.Kind != srd521.TerrainTouch || !a.Ruling.ObviousTouch {
			return nil, ErrActionRefresh
		}
		r.Discerned = true
	} else {
		if req.Intent.Kind != srd521.AbilityCheck || req.Intent.EntryID != srd521.TerrainStudy || a.Ruling.ObviousTouch {
			return nil, ErrActionRefresh
		}
		conditions, err := srd521.DecodeConditions(pc.Stats)
		if err != nil {
			return nil, err
		}
		guidance, err := game.GuidanceCastID(ctx, tx, campaign, pc.ID, "investigation", a.Now)
		if err != nil {
			return nil, err
		}
		enhanced, err := game.EnhanceAbilityCastID(ctx, tx, campaign, pc.ID, "intelligence", a.Now)
		if err != nil {
			return nil, err
		}
		check, err := srd521.ResolveCheck(sheet, srd521.Check{Kind: srd521.AbilityCheck, Tester: pc.ID.String(), Ability: "intelligence", Skill: "investigation", Guidance: guidance, Enhanced: enhanced, Conditions: &conditions}, srd521.Difficulty{Value: a.Mark.DC, OutcomeKnown: true}, dice)
		if err != nil {
			return nil, err
		}
		receipt := check.PlayerReceipt()
		r.Check = &receipt
		r.Discerned = check.Success()
	}
	if r.Discerned {
		var outer map[string]json.RawMessage
		var found []srd521.TerrainDiscerned
		if json.Unmarshal(pc.Stats, &outer) != nil || (len(outer[srd521.TerrainDiscernedKey]) > 0 && json.Unmarshal(outer[srd521.TerrainDiscernedKey], &found) != nil) {
			return nil, ErrActionRefresh
		}
		found = slices.DeleteFunc(found, func(x srd521.TerrainDiscerned) bool { return x.End <= a.Now || x.Cast == a.Mark.Cast })
		found = append(found, srd521.TerrainDiscerned{Cast: a.Mark.Cast, Action: req.ActionID, End: a.Mark.StartedAt + srd521.HallucinatoryTerrainSeconds})
		if err := saveHallucinatory(ctx, tx, campaign, pc.ID, srd521.TerrainDiscernedKey, found); err != nil {
			return nil, err
		}
		r.OutcomeText = srd521.TerrainOverlay(a.Ruling.Witness, a.Mark)
	}
	return r, nil
}
