package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type GoodberryPlan struct {
	Item, Caster, Cast uuid.UUID
	Created, Expires   int
	Properties         []byte
	Give               bool
}

func prepareGoodberry(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, result *StoredAction, raw string, give, lock bool) (*StoredAction, error) {
	p := result.Preview
	p.Reason = "Choose a verified unexpired Goodberry in your carried inventory."
	id, err := uuid.Parse(raw)
	suffixEntry := ":eat"
	if give {
		suffixEntry = ":give"
	}
	if err != nil || intent.EntryID != id.String()+suffixEntry || intent != (ActionIntent{ActorID: pc.ID, Kind: srd521.ItemUse, EntryID: intent.EntryID}) || pc.HP <= 0 || pc.Status != "active" || pc.CurrentLocationID == nil {
		return result, nil
	}
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err != nil || conditions.IsIncapacitated() {
		return result, nil
	}
	now, err := NutritionClock(ctx, db, c.ID, lock)
	if errors.Is(err, pgx.ErrNoRows) {
		p.Reason = "The actual campaign clock is unavailable."
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	result.Clock = now
	suffix := ""
	if lock {
		suffix = " FOR UPDATE OF i,b"
	}
	b := &GoodberryPlan{Item: id, Give: give}
	err = db.QueryRow(ctx, `SELECT i.properties,b.cast_id,b.caster_id,b.created_at,b.expires_at FROM items i JOIN srd521_goodberry_sources b ON b.item_id=i.id AND b.campaign_id=i.campaign_id WHERE i.id=$1 AND i.campaign_id=$2 AND i.player_character_id=$3 AND i.quantity=1 AND NOT i.equipped AND i.item_type='consumable' AND i.rarity='common' AND b.holder_id=$3 AND b.consumed_at IS NULL AND b.created_at<=$4 AND b.expires_at>$4`+suffix, id, c.ID, pc.ID, now).Scan(&b.Properties, &b.Cast, &b.Caster, &b.Created, &b.Expires)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	if !srd521.GoodberryLive(b.Properties, now) || !exactFields(b.Properties, "srd521_id", srd521.GoodberryKey) {
		return result, nil
	}
	var props struct {
		ID     string `json:"srd521_id"`
		Source struct {
			Cast    uuid.UUID `json:"cast_id"`
			Caster  uuid.UUID `json:"caster_id"`
			Created int       `json:"created_at"`
			Expires int       `json:"expires_at"`
		} `json:"srd521_goodberry"`
	}
	if json.Unmarshal(b.Properties, &props) != nil || props.ID != srd521.GoodberrySpell || props.Source.Cast != b.Cast || props.Source.Caster != b.Caster || props.Source.Created != b.Created || props.Source.Expires != b.Expires {
		return result, nil
	}
	// This exact cast was committed by a qualified source. The private item
	// binding was written by the same transaction, never an inferred item label.
	var completed bool
	if err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM turn_attempts WHERE campaign_id=$1 AND id=$2 AND status='completed')`, c.ID, b.Cast).Scan(&completed); err != nil {
		return nil, err
	}
	if !completed {
		return result, nil
	}
	transports, err := ReadTransports(ctx, db, c.ID, lock)
	if err != nil {
		return nil, err
	}
	if carrierOf(transports, id) != nil {
		return result, nil
	}
	encounter, err := ReadEncounter(ctx, db, c.ID)
	if err != nil {
		return nil, err
	}
	if give && encounter != nil && encounter.Status == "active" {
		p.Reason = "Transfer this berry outside an encounter."
		return result, nil
	}
	var targets []ActionTarget
	facts := []any{p.ExpectedRevision, pc, b, now, encounter}
	if give {
		// Co-located active characters of the same authenticated owner only.
		// A selected recipient is a confirmed actual handover, not inferred distance.
		rows, err := db.Query(ctx, `SELECT id,name,hp,updated_at FROM player_characters WHERE campaign_id=$1 AND user_id=$2 AND current_location_id=$3 AND id<>$4 AND status='active' AND hp>0 ORDER BY id`, c.ID, pc.UserID, *pc.CurrentLocationID, pc.ID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var target ActionTarget
			var hp int
			var changed any
			if err := rows.Scan(&target.ID, &target.Label, &hp, &changed); err != nil {
				return nil, err
			}
			targets = append(targets, target)
			facts = append(facts, []any{target.ID, target.Label, hp, changed})
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		if len(targets) == 0 {
			p.Reason = "No other active owned creature in this scene can receive a berry."
			return result, nil
		}
	} else {
		targets = nil
	}
	data, err := json.Marshal(facts)
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("goodberry-v1:%x", sha256.Sum256(data))
	result.Item = &ItemPlan{ItemID: id, Properties: b.Properties, Quantity: 1, Goodberry: b, Bonus: !give, Encounter: !give}
	p.Available = true
	p.Reason = ""
	p.Targets = targets
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{srd521.SourceID(srd521.GoodberrySpell)}
	if give {
		p.Options = []string{fmt.Sprintf("Hand over this one actual Goodberry to the selected co-located character; expiry stays at campaign second %d.", b.Expires)}
	} else {
		p.Options = []string{fmt.Sprintf("Bonus Action: eat one actual Goodberry; regain 1 HP (capped at %d) and sustain yourself for 24 hours from now.", pc.MaxHP)}
		if reason := srd521.NoHealing(pc.Stats); reason != "" {
			p.Options = []string{"Bonus Action: eat one actual Goodberry and sustain yourself for 24 hours from now. " + reason}
		}
		p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}, {ResourceID: "item:" + id.String(), Amount: 1}}
	}
	return result, nil
}

// Only ledger intervals for this actual consumer can settle nourishment.
func GoodberryDayCoverage(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, day int) (bool, bool, error) {
	start, end := (day-1)*86400, day*86400
	rows, err := db.Query(ctx, `SELECT consumed_at FROM srd521_goodberry_sources WHERE campaign_id=$1 AND holder_id=$2 AND consumed_at IS NOT NULL AND consumed_at<$3 AND consumed_at+86400>$4 ORDER BY consumed_at`, campaign, actor, end, start)
	if err != nil {
		return false, false, err
	}
	defer rows.Close()
	times, err := pgx.CollectRows(rows, pgx.RowTo[int])
	if err != nil {
		return false, false, err
	}
	covered := srd521.CoversGoodberryDay(start, end, times)
	return covered, len(times) > 0 && !covered, nil
}
