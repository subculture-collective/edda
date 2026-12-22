package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// resolveSanctuary raises or moves the Druid's Nature's Sanctuary in the
// caller's transaction, whose action the caller already spent. Raising it
// spends one Wild Shape use; moving it spends none.
func resolveSanctuary(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, prepared *game.StoredAction, encounter *combat.Encounter, request PreparedAction) (*srd521.SanctuaryReceipt, string, error) {
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if !activeEncounter(encounter) || json.Unmarshal(pc.Stats, &envelope) != nil || srd521.NaturesSanctuaryReason(sheet, &envelope.Build) != "" {
		return nil, "", ErrActionRefresh
	}
	ruling, ruled := game.ReadSanctuaryRuling(pc.Stats, pc.CurrentLocationID)
	if !ruled {
		return nil, "", ErrActionRefresh
	}
	uses, _ := srd521.LandsAidUses(sheet)
	damage := srd521.NaturesWardResistance(envelope.Build.Features.Land)
	receipt := &srd521.SanctuaryReceipt{RulesVersion: "srd-5.2.1", Kind: srd521.FeatureNaturesSanctuary, Mode: "raise", Resistance: damage, UsesBefore: uses, UsesAfter: uses, Inside: []string{}, SourceIDs: prepared.Preview.SourceIDs}
	inside := encounter.SanctuaryMembers(pc.ID, ruling.Occupants)
	if request.Intent.Kind == combat.EncounterSanctuaryMove {
		live := encounter.LiveSanctuary()
		if live == nil || ruling.PointID == live.PointID || ruling.MoveFeet > srd521.NaturesSanctuaryMoveFeet {
			return nil, "", ErrActionRefresh
		}
		receipt.Mode = srd521.NaturesSanctuaryMove
		live.PointID, live.Inside, live.Resistance = ruling.PointID, inside, damage
	} else {
		if uses < 1 {
			return nil, "", ErrActionRefresh
		}
		receipt.UsesAfter = uses - 1
		if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,wild_shape_spent}',to_jsonb($1::int)),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, envelope.Build.Features.WildShapeSpent+1, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID)); err != nil {
			return nil, "", err
		}
		encounter.Sanctuary = &combat.Sanctuary{CasterID: pc.ID, PointID: ruling.PointID, Resistance: damage, EndsRound: encounter.Round + srd521.NaturesSanctuaryRounds, Inside: inside}
	}
	for _, id := range inside {
		if a := encounterActor(encounter, id); a != nil {
			receipt.Inside = append(receipt.Inside, a.Name)
		}
	}
	who := "nobody on your side stands in it"
	if len(receipt.Inside) > 0 {
		who = "in it: " + strings.Join(receipt.Inside, ", ")
	}
	narrative := fmt.Sprintf("Nature's Sanctuary rises for 1 minute; %s.", who)
	if receipt.Mode == srd521.NaturesSanctuaryMove {
		narrative = fmt.Sprintf("Nature's Sanctuary moves; %s.", who)
	}
	return receipt, narrative, nil
}

// syncSanctuary ends a Cube whose time is over or whose Druid can't keep it,
// and reads again who stands at its ruled point. A ruling for another point
// waits for the Bonus Action that moves the Cube there.
func syncSanctuary(encounter *combat.Encounter, caster *areaCaster) {
	s := encounter.LiveSanctuary()
	if s == nil {
		encounter.Sanctuary = nil
		return
	}
	if f := caster.Build.Features; f != nil {
		s.Resistance = srd521.NaturesWardResistance(f.Land)
	}
	if ruling, ok := game.ReadSanctuaryRuling(caster.Stats, caster.Location); ok && ruling.PointID == s.PointID {
		s.Inside = encounter.SanctuaryMembers(s.CasterID, ruling.Occupants)
	}
}
