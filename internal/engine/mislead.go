package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) SetMisleadSpace(ctx context.Context, campaign, owner, actor uuid.UUID, s srd521.MisleadSpace) error {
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
	if !s.Valid() {
		return RulingRefusal{Reason: "Mislead needs an explicit occupied point."}
	}
	if pc.CurrentLocationID == nil || *pc.CurrentLocationID != s.Scene || pc.HP <= 0 || pc.Status != "active" {
		return ErrRulingNotFound
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var saved struct {
		Build srd521.Build `json:"srd521"`
	}
	if err != nil || !srd521.IsSpellCohortFixture(sheet) || json.Unmarshal(pc.Stats, &saved) != nil ||
		!srd521.CohortEntitledAt(&saved.Build, srd521.CasterClassLevel(sheet), srd521.MisleadSpell) {
		return ErrRulingNotFound
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	turn, err := game.MisleadTurn(ctx, tx, campaign)
	if err != nil {
		return err
	}
	r := game.MisleadRuling{Space: s, Clock: now, Turn: turn}
	if err := saveMislead(ctx, tx, campaign, actor, srd521.MisleadSpaceKey, r); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func saveMislead(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, key string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, actor, key, raw)
}
func confirmMislead(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, p *game.CohortPlan, target game.CohortTarget, req PreparedAction, r *srd521.CohortCastReceipt) error {
	if target.Kind != "self" || target.ID != pc.ID {
		return ErrActionRefresh
	}
	if srd521.MisleadFollowUp(p.Choice) {
		d := p.MisleadDouble
		if d == nil || !d.Live(pc.ID, r.Before, r.TimeAfter) || r.TimeBefore != r.TimeAfter || r.SlotLevel != 0 {
			return ErrActionRefresh
		}
		switch p.Choice {
		case srd521.MisleadMove:
			op := p.MisleadOperation
			if op == nil || op.Route == nil || !op.Route.Valid(*d) || op.Behavior == nil || !op.Behavior.Valid() {
				return ErrActionRefresh
			}
			next := *d
			next.Point = op.Route.To
			if err := saveMislead(ctx, tx, campaign, pc.ID, srd521.MisleadDoubleKey, next); err != nil {
				return err
			}
			r.MisleadDouble = &next
			r.MisleadBehavior = op.Behavior
			out := fmt.Sprintf("Your double moves %d feet to its authorized point.", *op.Route.Distance)
			for _, v := range []struct{ name, value string }{{"Gestures", op.Behavior.Gesture}, {"Says", op.Behavior.Speech}, {"Behaves", op.Behavior.Behavior}} {
				if v.value != "" {
					out += " " + v.name + ": " + v.value + "."
				}
			}
			r.Results = append(r.Results, srd521.CohortResult{Target: "Your double", Outcome: out})
			return nil
		case srd521.MisleadSense:
			op := p.MisleadOperation
			if op == nil || op.Perception == nil || !op.Perception.Valid(*d) {
				return ErrActionRefresh
			}
			r.MisleadPerception = op.Perception
			r.MisleadDouble = d
			out := "Through your double, no additional sight or sound was reported."
			if *op.Perception.Visible != "" || *op.Perception.Audible != "" {
				out = "Through your double:"
				if *op.Perception.Visible != "" {
					out += " See: " + *op.Perception.Visible + "."
				}
				if *op.Perception.Audible != "" {
					out += " Hear: " + *op.Perception.Audible + "."
				}
			}
			r.Results = append(r.Results, srd521.CohortResult{Target: "Your double", Outcome: out})
			return nil
		}
		r.MisleadDouble = d
		r.Results = append(r.Results, srd521.CohortResult{Target: "Your double", Outcome: "The intangible, invulnerable image is still at the space you occupied when casting. It is not a creature."})
		return nil
	}
	a := p.MisleadRuling
	if a == nil || !a.Space.Valid() || pc.CurrentLocationID == nil || *pc.CurrentLocationID != a.Space.Scene || a.Clock != r.TimeBefore ||
		r.After == nil || r.After.ID != req.ActionID.String() || r.SlotLevel < 5 {
		return ErrActionRefresh
	}
	d := srd521.MisleadDouble{Cast: req.ActionID, Caster: pc.ID, Scene: a.Space.Scene, Point: a.Space.Point}
	if !d.Live(pc.ID, r.After, r.TimeAfter) {
		return ErrActionRefresh
	}
	if err := saveMislead(ctx, tx, campaign, pc.ID, srd521.MisleadDoubleKey, d); err != nil {
		return err
	}
	r.MisleadDouble = &d
	r.Results = append(r.Results, srd521.CohortResult{Target: "Your double", Outcome: "You become Invisible, and an intangible, invulnerable image replaces your appearance in your occupied space. Attacking, dealing damage or casting ends only your Invisible effect; the image lasts while you maintain this spell."})
	return nil
}

// Mislead uses the standard reveal triggers, but reads the actual confirmed
// action where the ordinary Invisibility path only classifies an intent.
func revealsMislead(intent game.ActionIntent, receipt any, standard bool) bool {
	switch r := receipt.(type) {
	case *srd521.UnarmedReceipt:
		return r.Attack != nil
	case *srd521.CohortCastReceipt:
		if r.SlowCast != nil && r.SlowCast.Failed {
			return false
		}
		// Preserve Mislead’s existing exhalation behavior independently of
		// ordinary Invisibility’s damage-only Dragon’s Breath exception.
		if intent.Kind == srd521.SpellCast && r.Spell == srd521.DragonsBreathSpell && r.Choice == srd521.CohortRepeat {
			return true
		}
		if intent.Kind == combat.EncounterShield || intent.Kind == combat.EncounterCounterspell {
			return true
		}
	case *srd521.ItemReceipt:
		if r.Scroll != nil {
			return r.Scroll.Cast
		}
		if r.MagicSensed != nil {
			return true
		}
	}
	return standard
}

// SetMisleadOperation stages either a GM-adjudicated route or vantage, or a
// separate voluntary performance by the authenticated owner of the caster.
// The campaign creator must also own this isolated casting character.
func (e *Engine) SetMisleadOperation(ctx context.Context, campaign, actorOwner, actor uuid.UUID, op game.MisleadOperation) error {
	tx, done, err := e.beginRuling(ctx, campaign, actorOwner)
	if err != nil {
		return err
	}
	defer done()
	_, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, actor, actorOwner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	if pc.HP <= 0 || pc.Status != "active" {
		return ErrRulingNotFound
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	d := game.LookupMislead(pc, now)
	if d == nil {
		return ErrRulingNotFound
	}
	key := ""
	switch {
	case op.Route != nil && op.Behavior == nil && op.Perception == nil && op.Route.Valid(*d):
		key = srd521.MisleadControlKey
	case op.Route == nil && op.Behavior != nil && op.Perception == nil && op.Behavior.Valid():
		key = srd521.MisleadDraftKey
	case op.Route == nil && op.Behavior == nil && op.Perception != nil && op.Perception.Valid(*d):
		key = srd521.MisleadSensesKey
	default:
		return RulingRefusal{Reason: "Invalid Mislead route, performance draft or perception ruling."}
	}
	turn, err := game.MisleadTurn(ctx, tx, campaign)
	if err != nil {
		return err
	}
	r := game.MisleadOperationRuling{Op: op, Cast: d.Cast, Point: d.Point, Clock: now, Turn: turn}
	if err := saveMislead(ctx, tx, campaign, actor, key, r); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
