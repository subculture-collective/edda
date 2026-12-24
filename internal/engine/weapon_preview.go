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
// A True Strike mode may name the Spell Scroll it is cast from.
func (e *Engine) PreviewWeaponAttack(ctx context.Context, campaign, item uuid.UUID, mode string) (*game.ActionPreview, error) {
	mode, scroll, ok := SplitScrollMode(mode)
	if !ok {
		return nil, fmt.Errorf("unsupported weapon attack mode")
	}
	entry := item.String()
	if mode != "" {
		for _, part := range strings.Split(mode, "+") {
			switch part {
			case "light", "nick", srd521.SpeedOption, "throw", "finesse-strength", "finesse-dexterity", "elemental-acid", "elemental-cold", "elemental-fire", "elemental-lightning", "tactical-push", "tactical-sap", "tactical-slow", "two-hands", srd521.KnockOutOption, "true-strike-normal", "true-strike-radiant":
			default:
				return nil, fmt.Errorf("unsupported weapon attack mode")
			}
		}
		entry += "+" + mode
		if _, _, valid := srd521.ParseWeaponEntry(entry); !valid {
			return nil, fmt.Errorf("unsupported weapon attack mode")
		}
	}
	a, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: srd521.MartialAttack, EntryID: entry, ItemID: scroll})
	if err != nil {
		return nil, err
	}
	return a.Preview, nil
}

// SplitScrollMode takes the "scroll:<item ID>" choice out of a weapon mode. It
// is not ok for a malformed or repeated scroll, or one without True Strike.
func SplitScrollMode(mode string) (rest string, scroll uuid.UUID, ok bool) {
	var parts []string
	for _, part := range strings.Split(mode, "+") {
		id, named := strings.CutPrefix(part, "scroll:")
		if !named {
			parts = append(parts, part)
			continue
		}
		parsed, err := uuid.Parse(id)
		if err != nil || parsed == uuid.Nil || scroll != uuid.Nil {
			return "", uuid.Nil, false
		}
		scroll = parsed
	}
	rest = strings.Join(parts, "+")
	return rest, scroll, scroll == uuid.Nil || strings.Contains(rest, "true-strike-")
}
