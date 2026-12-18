package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const InstantSummonsCrushSuffix = ":crush-summons"

type HeldSummonsPlan struct {
	Mark                      srd521.InstantSummonsMark
	Carrier, Location         uuid.UUID
	CarrierName, LocationName string
	Remaining                 []srd521.InstantSummonsMark
}

func MarkedSummonsSapphire(raw []byte, id, actor uuid.UUID) (srd521.InstantSummonsMark, bool) {
	var envelope struct {
		Type string                    `json:"srd521_id"`
		GP   int                       `json:"value_gp"`
		Mark srd521.InstantSummonsMark `json:"srd521_instant_summons_sapphire"`
	}
	ok := json.Unmarshal(raw, &envelope) == nil && envelope.Type == srd521.InstantSummonsSapphireID &&
		envelope.Mark.Valid() && envelope.Mark.Sapphire == id && envelope.Mark.Caster == actor &&
		envelope.GP >= srd521.InstantSummonsMinGP && envelope.GP == envelope.Mark.SapphireGP
	return envelope.Mark, ok
}

func prepareHeldSummons(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, result *StoredAction, rawGem string, lock bool) (*StoredAction, error) {
	preview := result.Preview
	preview.Reason = "This branch requires the caster's linked sapphire and an authoritative other carrier; no recall is available here."
	gem, err := uuid.Parse(rawGem)
	if err != nil || gem == uuid.Nil || intent != (ActionIntent{ActorID: pc.ID, Kind: srd521.ItemUse, EntryID: gem.String() + InstantSummonsCrushSuffix}) || pc.CurrentLocationID == nil {
		return result, nil
	}
	var build struct {
		Data srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(pc.Stats, &build) != nil || build.Data.Casting == nil || !build.Data.Casting.Verbal {
		preview.Reason = "You must be able to speak the marked object's name."
		return result, nil
	}
	enc, err := ReadEncounter(ctx, db, campaign.ID)
	if err != nil {
		return nil, err
	}
	if enc != nil && enc.Status == "active" {
		preview.Reason = "The carried-object sapphire action is available only outside active encounters."
		return result, nil
	}
	rowLock := ""
	if lock {
		rowLock = " FOR UPDATE"
	}
	var gemRaw []byte
	var gemAt time.Time
	var equipped bool
	err = db.QueryRow(ctx, `SELECT properties,updated_at,equipped FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND id=$3 AND item_type='misc' AND quantity=1`+rowLock, campaign.ID, pc.ID, gem).Scan(&gemRaw, &gemAt, &equipped)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	mark, ok := MarkedSummonsSapphire(gemRaw, gem, pc.ID)
	if !ok {
		return result, nil
	}
	transports, err := ReadTransports(ctx, db, campaign.ID, lock)
	if err != nil {
		return nil, err
	}
	if carrierOf(transports, gem) != nil || carrierOf(transports, mark.Object) != nil {
		return result, nil
	}
	hands, err := ReadHeldObjects(ctx, db, campaign.ID, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	if equipped {
		if !slices.ContainsFunc(hands.Unclassified, func(h HeldItem) bool { return h.ID == gem }) {
			return result, nil
		}
		hands.Unclassified = slices.DeleteFunc(hands.Unclassified, func(h HeldItem) bool { return h.ID == gem })
	}
	if _, err := FreeHand(hands, nil); err != nil {
		preview.Reason = "A free hand is required to crush the sapphire."
		return result, nil
	}
	objectLock := ""
	if lock {
		objectLock = " FOR UPDATE OF i,p FOR SHARE OF l"
	}
	plan := HeldSummonsPlan{Mark: mark}
	var raw []byte
	var last time.Time
	err = db.QueryRow(ctx, `SELECT i.properties,i.updated_at,p.id,p.name,l.id,l.name
  FROM items i JOIN player_characters p ON p.id=i.player_character_id AND p.campaign_id=i.campaign_id
  JOIN locations l ON l.id=p.current_location_id AND l.campaign_id=p.campaign_id
  WHERE i.campaign_id=$1 AND i.id=$2 AND i.quantity=1 AND p.id<>$3 AND p.status='active' AND p.hp>0`+objectLock, campaign.ID, mark.Object, pc.ID).Scan(&raw, &last, &plan.Carrier, &plan.CarrierName, &plan.Location, &plan.LocationName)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	marks, err := srd521.DecodeSummonsMarks(raw)
	if err != nil || !slices.Contains(marks, mark) || strings.TrimSpace(plan.CarrierName) == "" || strings.TrimSpace(plan.LocationName) == "" {
		return result, nil
	}
	plan.Remaining = slices.DeleteFunc(marks, func(m srd521.InstantSummonsMark) bool { return m == mark })
	now, err := ReadSpellClock(ctx, db, campaign.ID)
	if err != nil {
		return nil, err
	}
	if now < mark.StartedAt {
		return result, nil
	}
	encoded, err := json.Marshal([]any{preview.ExpectedRevision, intent, plan, gemRaw, gemAt, raw, last, hands, now})
	if err != nil {
		return nil, err
	}
	preview.ExpectedRevision = fmt.Sprintf("instant-summons-held-v1:%x", sha256.Sum256(encoded))
	preview.Available, preview.Reason = true, ""
	preview.Options = []string{"Speak the marked object's name and crush this sapphire as a Magic action. Reveal the current carrier and location only in your private receipt. The object will not move."}
	preview.Costs = []ActionCost{{ResourceID: "magic-action", Amount: 1}, {ResourceID: "marked-sapphire", Amount: 1}}
	preview.SourceIDs = []string{srd521.InstantSummonsSource}
	preview.CostStatus = "fixture-only"
	result.Clock = now
	result.Item = &ItemPlan{ItemID: gem, Quantity: 1, HeldSummons: &plan}
	return result, nil
}

// SummonsHandoff declares one real, accepted handoff at both actors' saved
// scene. It never identifies or edits the invisible inscription.
type SummonsHandoff struct {
	From     uuid.UUID `json:"from_actor_id"`
	To       uuid.UUID `json:"to_actor_id"`
	Object   uuid.UUID `json:"object_id"`
	Location uuid.UUID `json:"location_id"`
	Accepted bool      `json:"accepted"`
}

func (d SummonsHandoff) Valid() bool {
	return d.From != uuid.Nil && d.To != uuid.Nil && d.From != d.To && d.Object != uuid.Nil && d.Location != uuid.Nil && d.Accepted
}
func SummonsHandoffGearClear(ctx context.Context, db statedb.DBTX, campaign, object uuid.UUID) (bool, error) {
	rows, err := ReadTransports(ctx, db, campaign, true)
	return err == nil && carrierOf(rows, object) == nil, err
}
