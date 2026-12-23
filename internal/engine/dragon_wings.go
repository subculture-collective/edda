package engine

import (
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// resolveDragonWings manifests, dismisses or restores the isolated Draconic
// Sorcerer's Dragon Wings in the active encounter; the caller already spent
// the Bonus Action a manifestation takes. The saved wings and the encounter's
// Speed change together: the encounter's Fly Speed is the wings'.
func resolveDragonWings(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, entry string, now int) (*srd521.DragonWingsReceipt, error) {
	if encounter == nil || encounter.Status != "active" {
		return nil, ErrActionRefresh
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	var (
		r   *srd521.DragonWingsReceipt
		err error
	)
	switch entry {
	case "":
		r, err = srd521.ManifestDragonWings(&envelope.Build, sheet, now)
		if err == nil {
			walk := sheet.WalkingSpeed()
			if walk == 0 {
				walk = 30
			}
			fly := srd521.DragonWingsFlySpeed + largeFormFeet(pc.Stats, now)
			encounter.SetActiveSpeed(max(walk, fly))
			if walk < fly {
				encounter.Active().WalkBeforeFlight = walk
			}
		}
	case srd521.DragonWingsDismissEntry:
		r, err = srd521.DismissDragonWings(&envelope.Build, sheet, now)
		if err == nil {
			encounter.SetActiveSpeed(sheet.WalkingSpeed())
		}
	case srd521.DragonWingsRestoreEntry:
		r, err = srd521.RestoreDragonWings(&envelope.Build, sheet)
	default:
		err = ErrActionRefresh
	}
	if err != nil {
		return nil, ErrActionRefresh
	}
	features, err := json.Marshal(envelope.Build.Features)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, features, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID)); err != nil {
		return nil, err
	}
	return r, nil
}

// encounterSpeeds preserves the walking allowance when Fly or Dragon Wings
// supplies a larger movement budget. Wild Shape replaces the walking form.
func encounterSpeeds(pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, now int, fly bool) (speed, walkBeforeFlight int) {
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	walk := sheet.WalkingSpeed()
	flight := 0
	if json.Unmarshal(pc.Stats, &envelope) == nil {
		flight = srd521.DragonWingsFlyAt(envelope.Build, sheet, now)
		if shape := srd521.ActiveWildShape(envelope.Build, now); shape != nil {
			if form, _, err := srd521.WildShapeRecord(shape.Form); err == nil {
				walk, flight = form.Speeds["walk"], 0
			}
		}
	}
	if fly {
		flight = max(flight, srd521.FlySpeedFeet)
	}
	if flight > 0 {
		flight += largeFormFeet(pc.Stats, now)
	}
	if flight <= walk {
		return walk, 0
	}
	if walk == 0 {
		walk = 30
	}
	return flight, walk
}
