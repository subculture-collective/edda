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

func (e *Engine) SetSummonDragonPlacement(ctx context.Context, campaign, owner, actor uuid.UUID, p srd521.DragonPlacement) error {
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
	var saved struct {
		Build srd521.Build `json:"srd521"`
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || !srd521.IsSpellCohortFixture(sheet) || json.Unmarshal(pc.Stats, &saved) != nil || !srd521.CohortEntitledAt(&saved.Build, srd521.CasterClassLevel(sheet), srd521.SummonDragonSpell) || pc.Status != "active" || pc.HP <= 0 || pc.CurrentLocationID == nil || p.Location != *pc.CurrentLocationID {
		return ErrRulingNotFound
	}
	if !p.Valid() {
		return RulingRefusal{Reason: "Declare a current visible, clear, unoccupied Large footprint within 60 feet."}
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	turn, err := game.DragonRulingTurn(ctx, tx, campaign)
	if err != nil {
		return err
	}
	if err = saveSummonDragonDraft(ctx, tx, campaign, actor, game.DragonPlacementDraft{Placement: p, At: now, Turn: turn}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func saveSummonDragonDraft(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, d game.DragonPlacementDraft) error {
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	return guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, actor, srd521.SummonDragonPlacementKey, raw)
}

func confirmSummonDragon(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, p *game.CohortPlan, t game.CohortTarget, req PreparedAction, r *srd521.CohortCastReceipt, sheet *srd521.CharacterSheet) error {
	d := p.SummonDragon
	resistance, breath, choiceOK := srd521.SummonDragonChoice(r.Choice)
	if d == nil || !d.Placement.Valid() || pc.CurrentLocationID == nil || d.Placement.Location != *pc.CurrentLocationID || t.ID != d.Placement.Point || t.Kind != "summon-dragon-space" ||
		!choiceOK || p.Material == nil || p.Material.ValueGP < 500 || p.Material.Quantity < 1 || d.At != r.TimeBefore || r.After == nil || r.After.ID != req.ActionID.String() || r.After.Spell != srd521.SummonDragonSpell || r.After.StartedAt != r.TimeAfter || r.After.CastSlotLevel != r.SlotLevel {
		return ErrActionRefresh
	}
	m := srd521.DraconicManifest{Cast: req.ActionID, Caster: pc.ID, Placement: d.Placement, Slot: r.SlotLevel, StartedAt: r.TimeAfter, ExpiresAt: r.After.ExpiresAt, PB: srd521.ProficiencyBonus(pc.Level), Resistance: resistance, Breath: breath, AttackBonus: sheet.Proficiency.Value + sheet.Spellcasting.Modifier.Value, SaveDC: srd521.SpellSaveDC(sheet)}
	stat, err := m.Record()
	if err != nil {
		return ErrActionRefresh
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	var id uuid.UUID
	if err = tx.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,hp,location_id,properties) VALUES($1,$2,$3,$4,jsonb_build_object($5::text,$6::jsonb)) RETURNING id`, campaign, "Draconic Spirit", stat.HP.Average, *pc.CurrentLocationID, srd521.SummonDragonNPCKey, raw).Scan(&id); err != nil {
		return err
	}
	hp := stat.HP.Average
	r.Results = append(r.Results, srd521.CohortResult{TargetID: id.String(), Target: "Draconic Spirit", Outcome: fmt.Sprintf("manifests here: Large Dragon, AC %d, %d Hit Points, proficiency +%d, Speed 30 ft., Fly 60 ft., Swim 30 ft. STR 19, DEX 14, CON 17, INT 10, WIS 14, CHA 14. It resists acid, cold, fire, lightning, and poison damage. You resist %s damage until the spell ends. Its Breath Weapon deals %s damage. It acts immediately after you on your initiative.", stat.AC, hp, stat.ProficiencyBonus, resistance, breath), HPAfter: &hp})
	return nil
}
