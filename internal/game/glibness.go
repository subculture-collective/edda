package game

import (
	"context"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

func ReadGlibness(stats []byte, now int) *srd521.GlibnessState {
	var s srd521.GlibnessState
	if !readContact(stats, srd521.GlibnessStateKey, &s) || !s.Live(now) {
		return nil
	}
	return &s
}
func ReadGlibnessWindow(stats []byte, now, turn int) *srd521.GlibnessWindow {
	s := ReadGlibness(stats, now)
	var w srd521.GlibnessWindow
	if s == nil || !readContact(stats, srd521.GlibnessWindowKey, &w) || !w.Valid() || w.CastID != s.CastID || w.Turn != turn {
		return nil
	}
	return &w
}
func GlibnessChoices(stats []byte, now, turn int) []srd521.SpellChoice {
	if ReadGlibness(stats, now) == nil {
		return nil
	}
	out := []srd521.SpellChoice{{ID: srd521.GlibnessDismiss, Label: "Dismiss Glibness (no action)", Slotless: true}}
	if w := ReadGlibnessWindow(stats, now, turn); w != nil {
		die, _ := srd521.GlibnessKept(w.Receipt)
		out = append(out, srd521.SpellChoice{ID: srd521.GlibnessKeep, Label: fmt.Sprintf("Keep the Charisma check's rolled %d", die), Slotless: true}, srd521.SpellChoice{ID: srd521.GlibnessReplace, Label: fmt.Sprintf("Replace the Charisma check's rolled %d with 15", die), Slotless: true})
	}
	return out
}

// CampaignTurn is the number of the campaign's latest turn.
func CampaignTurn(ctx context.Context, db statedb.DBTX, campaign uuid.UUID) (int, error) {
	return readGlibnessTurn(ctx, db, campaign)
}

func readGlibnessTurn(ctx context.Context, db statedb.DBTX, campaign uuid.UUID) (int, error) {
	var turn int
	err := db.QueryRow(ctx, "SELECT COALESCE(MAX(turn_number),0) FROM session_logs WHERE campaign_id=$1", campaign).Scan(&turn)
	return turn, err
}
func projectGlibnessChoices(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, stats []byte, now int, sheet *srd521.CharacterSheet) error {
	if sheet.Spellcasting == nil || ReadGlibness(stats, now) == nil {
		return nil
	}
	for i := range sheet.Spellcasting.Spells {
		if s := &sheet.Spellcasting.Spells[i]; s.ID == srd521.GlibnessSpell {
			turn, err := readGlibnessTurn(ctx, db, campaign)
			if err != nil {
				return err
			}
			s.Choices = append(s.Choices, GlibnessChoices(stats, now, turn)...)
		}
	}
	return nil
}

type GlibnessPlan struct {
	State  *srd521.GlibnessState
	Window *srd521.GlibnessWindow
	Turn   int
}

func prepareGlibness(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, now int) (string, error) {
	if !srd521.GlibnessFollowUp(plan.Choice) {
		return "", nil
	}
	state := ReadGlibness(pc.Stats, now)
	if state == nil {
		return "No live Glibness remains.", nil
	}
	turn, err := readGlibnessTurn(ctx, db, campaign.ID)
	if err != nil {
		return "", err
	}
	w := ReadGlibnessWindow(pc.Stats, now, turn)
	if plan.Choice != srd521.GlibnessDismiss && w == nil {
		return "No immediately preceding replaceable Charisma check remains.", nil
	}
	plan.Glibness = &GlibnessPlan{State: state, Window: w, Turn: turn}
	return "", nil
}
func glibnessFollowUpTarget(s *StoredAction, actor uuid.UUID) bool {
	return s != nil && s.Cohort != nil && s.Cohort.Spell.ID == srd521.GlibnessSpell && s.Cohort.Glibness != nil && srd521.GlibnessFollowUp(s.Cohort.Choice) && len(s.Cohort.Targets) == 1 && s.Cohort.Targets[0].ID == actor
}
