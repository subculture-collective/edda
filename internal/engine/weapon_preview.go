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
	_, options, _ := srd521.ParseWeaponEntry(entry)
	// Other weapons are available only for the qualified elemental, tactical or
	// knock-out choice. The shared stored-action preview validates ownership, spell
	// state, weapon ability, encounter budget and target availability.
	if a.Preview.Available && options.Elemental == "" && options.TrueStrike == "" && !options.KnockOut && !strings.Contains(mode, "tactical-") && a.Weapon != "dagger" && a.Weapon != "sickle" && a.Ammo == nil {
		a.Preview.Available, a.Preview.Targets, a.Preview.Options, a.Preview.Costs = false, nil, nil, nil
		a.Preview.Reason = "This terminal command supports Daggers, Sickles, equipped ammunition weapons, and qualified Tactical Master, Minor Elementals or knock-out weapon attacks."
	}
	return a.Preview, nil
}
