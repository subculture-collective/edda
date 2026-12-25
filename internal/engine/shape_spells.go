package engine

import (
	"context"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// castShapes gives each creature its shape for a casting of Shapechange or Animal Shapes.
// It ends the caster's earlier casting first, and returns what is left of the caster's
// lasting spells and what became of each creature. The caller saves cast with them.
func castShapes(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, build *srd521.Build, story *game.StoryPlan, live []game.StoryMagic, cast *game.StoryMagic, encounter *combat.Encounter, now int) ([]game.StoryMagic, []srd521.CohortResult, error) {
	if story.Shapes == nil {
		return nil, nil, ErrActionRefresh
	}
	live = slices.DeleteFunc(slices.Clone(live), func(m game.StoryMagic) bool { return m.Spell == cast.Spell })
	if err := game.SaveStoryMagic(ctx, tx, campaign, pc.ID, live); err != nil {
		return nil, nil, err
	}
	if err := settleShapes(ctx, tx, campaign, encounter); err != nil {
		return nil, nil, err
	}
	results, err := giveShapes(ctx, tx, campaign, pc, build, story.Shapes, *cast, true, encounter, now)
	if err != nil {
		return nil, nil, err
	}
	// What the caster said is on the creatures from now on.
	cast.What = ""
	if cast.Spell == srd521.AnimalShapesSpell {
		cast.Shape = &game.ShapeRecord{}
		for _, one := range story.Shapes.Ones {
			cast.Shape.Ones = append(cast.Shape.Ones, game.ShapedOne{ID: one.ID, Name: one.Name, Form: one.Form})
		}
	}
	return live, results, nil
}

// giveShapes gives each creature the shape of the plan, as part of the spell that m is. The
// first one comes with the shape's Hit Points as Temporary Hit Points.
func giveShapes(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, build *srd521.Build, plan *game.ShapePlan, m game.StoryMagic, first bool, encounter *combat.Encounter, now int) ([]srd521.CohortResult, error) {
	saved, err := game.ReadShifted(ctx, tx, campaign)
	if err != nil {
		return nil, err
	}
	var out []srd521.CohortResult
	for _, one := range plan.Ones {
		form, err := srd521.ShapeFormRecord(one.Form)
		if err != nil {
			return nil, ErrActionRefresh
		}
		shape := &srd521.Polymorphed{Spell: m.Spell, Cast: m.Cast.String(), Caster: pc.ID.String(), Until: m.Until, Level: m.Slot}
		if at := slices.IndexFunc(saved, func(s game.Shifted) bool { return s.ID == one.ID && s.Shape.Cast == shape.Cast }); at >= 0 {
			shape = &saved[at].Shape
		}
		shape.Form, shape.Revision = form.Slug, form.Revision
		pool, err := takeShape(ctx, tx, campaign, pc.ID, build, one.ID, one.Character, shape, first, now)
		if err != nil {
			return nil, err
		}
		out = append(out, srd521.CohortResult{TargetID: one.ID.String(), Target: one.Name, Outcome: "becomes " + form.WithArticle() + pool})
	}
	if plan.Falls {
		if _, err := dropGear(ctx, tx, campaign, pc.ID); err != nil {
			return nil, err
		}
		build.Armor, build.Shield = "none", false
		out = append(out, srd521.CohortResult{TargetID: pc.ID.String(), Target: pc.Name, Outcome: "equipped gear falls to the ground"})
	}
	// The next shape is another choice.
	if err := game.ForgetStoryRuling(ctx, tx, campaign, pc.ID); err != nil || !activeEncounter(encounter) {
		return out, err
	}
	return out, syncShapes(ctx, tx, campaign, encounter, now)
}

// shiftShapes is the Magic action that gives the creatures of a live spell other shapes.
func shiftShapes(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, build *srd521.Build, plan *game.ShapePlan, m *game.StoryMagic, encounter *combat.Encounter, now int) ([]srd521.CohortResult, error) {
	if plan == nil {
		return nil, ErrActionRefresh
	}
	if m.Shape != nil {
		for _, one := range plan.Ones {
			if i := slices.IndexFunc(m.Shape.Ones, func(o game.ShapedOne) bool { return o.ID == one.ID }); i >= 0 {
				m.Shape.Ones[i].Form = one.Form
			}
		}
	}
	return giveShapes(ctx, tx, campaign, pc, build, plan, *m, false, encounter, now)
}

// leaveAnimalShape ends Animal Shapes on a character that spent the Bonus Action for it.
// settleShapes gives it its own shape at the end of the action.
func leaveAnimalShape(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction) (*srd521.OwnShapeReceipt, error) {
	if err := db.ReleasePolymorph(ctx, tx, campaign, pc.ID); err != nil {
		return nil, err
	}
	return &srd521.OwnShapeReceipt{RulesVersion: "srd-5.2.1", Kind: srd521.EndAnimalShape, SourceIDs: prepared.Preview.SourceIDs, Reason: fmt.Sprintf("%s ends Animal Shapes with a Bonus Action and takes its own shape again.", pc.Name)}, nil
}
