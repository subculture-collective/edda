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

// bardBuild reads the acting Bard's stored build.
func bardBuild(pc domain.PlayerCharacter) (*srd521.Build, error) {
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	return &envelope.Build, nil
}

// resolveBardicInspiration gives the prepared recipient one die and spends one
// use. The recipient's held die and the Bard's spent count save together, and the
// recipient is read again under its row lock so a die it gained meanwhile is
// never overwritten. A character keeps the die in its stats, a creature in its
// properties.
func resolveBardicInspiration(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, prepared *game.StoredAction, targetID uuid.UUID) (*srd521.InspirationReceipt, error) {
	target := prepared.InspirationTarget(targetID)
	build, err := bardBuild(pc)
	if err != nil || target == nil {
		return nil, ErrActionRefresh
	}
	read, args := `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 AND user_id=$3 AND status='active' AND hp>0 FOR UPDATE`, []any{target.ID, campaignID, pc.UserID}
	write := `UPDATE player_characters SET stats=jsonb_set(stats,'{` + srd521.HeldInspirationKey + `}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`
	if target.Creature {
		read, args = `SELECT COALESCE(properties,'{}'::jsonb) FROM npcs WHERE id=$1 AND campaign_id=$2 AND alive AND hp>0 FOR UPDATE`, args[:2]
		write = `UPDATE npcs SET properties=jsonb_set(COALESCE(properties,'{}'::jsonb),'{` + srd521.HeldInspirationKey + `}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`
	}
	var stats []byte
	if err := tx.QueryRow(ctx, read, args...).Scan(&stats); err != nil {
		return nil, ErrActionRefresh
	}
	held, err := srd521.DecodeHeldInspiration(stats)
	if err != nil {
		return nil, ErrActionRefresh
	}
	receipt, die, err := srd521.GiveInspiration(build, sheet, pc.ID.String(), target.ID.String(), target.Name, held, prepared.Clock)
	if err != nil {
		return nil, ErrActionRefresh
	}
	encoded, err := json.Marshal(die)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, write, encoded, target.ID, campaignID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,inspiration_spent}',to_jsonb($1::int)),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, build.Features.InspirationSpent, pc.ID, campaignID); err != nil {
		return nil, err
	}
	return receipt, nil
}

// heldDie is the live Bardic Inspiration die a creature holds, or nil. Rolling it takes
// it away from the creature.
func heldDie(ctx context.Context, tx pgx.Tx, campaign, creature uuid.UUID, encounter *combat.Encounter) (*srd521.HeldDie, error) {
	var stored []byte
	err := tx.QueryRow(ctx, `SELECT jsonb_build_object('`+srd521.HeldInspirationKey+`',properties->'`+srd521.HeldInspirationKey+`') FROM npcs WHERE id=$1 AND campaign_id=$2 AND properties ? '`+srd521.HeldInspirationKey+`'`, creature, campaign).Scan(&stored)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	held, err := srd521.DecodeHeldInspiration(stored)
	if err != nil {
		return nil, err
	}
	now, err := damageClock(ctx, tx, campaign, encounter)
	if err != nil || !held.Live(now) {
		return nil, err
	}
	return &srd521.HeldDie{Sides: held.Die, Spend: func(int) error {
		return guarded(ctx, tx, `UPDATE npcs SET properties=properties-'`+srd521.HeldInspirationKey+`',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, creature, campaign)
	}}, nil
}

// inspirationKey holds the notes about the dice that one confirmed action's saving throws
// spent.
type inspirationKey struct{}

// withInspirationNotes returns a context whose saving throws note each Bardic
// Inspiration die a creature spent.
func withInspirationNotes(ctx context.Context) (context.Context, *string) {
	notes := new(string)
	return context.WithValue(ctx, inspirationKey{}, notes), notes
}

// notesInspiration has the die say what it added to its holder's saving throw. A spell's
// own account says only how the save ended.
func notesInspiration(ctx context.Context, name string, held *srd521.HeldDie) {
	notes, _ := ctx.Value(inspirationKey{}).(*string)
	if held == nil || notes == nil {
		return
	}
	spend := held.Spend
	held.Spend = func(rolled int) error {
		*notes += fmt.Sprintf(" %s adds a Bardic Inspiration die to a failed save: %d (1d%d).", name, rolled, held.Sides)
		return spend(rolled)
	}
}

// resolveFontOfInspiration expends one slot and regains one use, saving both
// counters together.
func resolveFontOfInspiration(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, slotLevel int) (*srd521.FontReceipt, error) {
	build, err := bardBuild(pc)
	if err != nil {
		return nil, ErrActionRefresh
	}
	receipt, err := srd521.UseFontOfInspiration(build, sheet, slotLevel)
	if err != nil {
		return nil, ErrActionRefresh
	}
	slots, err := json.Marshal(build.Features.SlotsSpent)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,features,inspiration_spent}',to_jsonb($1::int)),'{srd521,features,slots_spent}',$2::jsonb),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, build.Features.InspirationSpent, slots, pc.ID, campaignID); err != nil {
		return nil, err
	}
	return receipt, nil
}

// resolveSuperiorInspiration applies the Initiative recovery the encounter's
// start triggers. It returns nil for a character without the feature.
func resolveSuperiorInspiration(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet) (*srd521.SuperiorInspirationReceipt, error) {
	if !srd521.HasFeature(sheet, srd521.FeatureSuperiorInspiration) {
		return nil, nil
	}
	build, err := bardBuild(pc)
	if err != nil {
		return nil, ErrActionRefresh
	}
	receipt := srd521.SuperiorInspiration(build, sheet)
	if receipt == nil || receipt.Regained == 0 {
		return receipt, nil
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,inspiration_spent}',to_jsonb($1::int)),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, build.Features.InspirationSpent, pc.ID, campaignID); err != nil {
		return nil, err
	}
	return receipt, nil
}
