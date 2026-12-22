package engine

import (
	"context"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// PreviewWeaponAttack prepares a terminal weapon choice through the shared
// encounter-aware action owner. Confirmation still revalidates the snapshot.
func (e *Engine) PreviewWeaponAttack(ctx context.Context, campaign, item uuid.UUID, mode string) (*game.ActionPreview, error) {
	entry := item.String()
	if mode != "" {
		for _, part := range strings.Split(mode, "+") {
			switch part {
			case "light", "nick", "throw", "finesse-strength", "finesse-dexterity", "elemental-acid", "elemental-cold", "elemental-fire", "elemental-lightning", "tactical-push", "tactical-sap", "tactical-slow", "two-hands", srd521.KnockOutOption, "true-strike-normal", "true-strike-radiant":
			default:
				return nil, fmt.Errorf("unsupported weapon attack mode")
			}
		}
		entry += "+" + mode
		if _, _, valid := srd521.ParseWeaponEntry(entry); !valid {
			return nil, fmt.Errorf("unsupported weapon attack mode")
		}
	}
	a, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: srd521.MartialAttack, EntryID: entry})
	if err != nil {
		return nil, err
	}
	return a.Preview, nil
}
