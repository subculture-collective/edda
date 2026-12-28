package game

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const NutritionKey = "srd521_nutrition"
const NutritionTool = "gm_nutrition_day"

type NutritionDeclaration struct {
	GoodberryNourished bool              `json:"goodberry_nourished,omitempty"`
	Actor              uuid.UUID         `json:"actor_id"`
	Location           uuid.UUID         `json:"location_id"`
	Revision           string            `json:"revision"`
	Water              *WaterDeclaration `json:"water,omitempty"`
	Quarters           *int              `json:"portion_quarters"`
	WholeDay           *bool             `json:"whole_day"`
	Discard            *bool             `json:"discard_remaining,omitempty"`
	Item               *uuid.UUID        `json:"item_id,omitempty"`
}

func (d NutritionDeclaration) Validate() error {
	if d.Actor == uuid.Nil || d.Location == uuid.Nil || d.Revision == "" || (d.Quarters == nil && d.Water == nil) || d.WholeDay == nil || !*d.WholeDay {
		return fmt.Errorf("Explicitly declare one complete day of actual intake.")
	}
	if d.Water != nil {
		if err := d.Water.Validate(); err != nil {
			return err
		}
	}
	if d.Quarters == nil {
		if d.Item != nil || d.Discard != nil || d.GoodberryNourished {
			return fmt.Errorf("Food not tracked uses no ration.")
		}
		return nil
	}
	n := *d.Quarters
	if n < 0 || n > 4 {
		return fmt.Errorf("Unknown daily food portion.")
	}
	if d.GoodberryNourished {
		if n != 4 || d.Item != nil || d.Discard != nil {
			return fmt.Errorf("Actual full-day Goodberry nourishment uses no ration.")
		}
		return nil
	}
	if n == 0 {
		if d.Item != nil || d.Discard != nil {
			return fmt.Errorf("No food eaten uses no ration.")
		}
	} else {
		if d.Item == nil || *d.Item == uuid.Nil {
			return fmt.Errorf("Choose a known owned day-ration package.")
		}
		if n < 4 && (d.Discard == nil || !*d.Discard) {
			return fmt.Errorf("Partially eaten package requires explicit disposal of the remainder.")
		}
		if n == 4 && d.Discard != nil {
			return fmt.Errorf("Full ration leaves no remainder to discard.")
		}
	}
	return nil
}
func (d NutritionDeclaration) Hash() string {
	raw, err := json.Marshal(d)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

type NutritionReceipt struct {
	GoodberryNourished bool `json:"goodberry_nourished,omitempty"`
	// Sustained says a magic item kept the character from needing food that day, so the
	// day counts as none without it.
	Sustained    bool                      `json:"sustained,omitempty"`
	Water        *WaterReceipt             `json:"water,omitempty"`
	Kind         string                    `json:"kind"`
	RulesVersion string                    `json:"rules_version"`
	Closure      uuid.UUID                 `json:"closure_id"`
	Day          int                       `json:"day"`
	TimeBefore   int                       `json:"time_before"`
	TimeAfter    int                       `json:"time_after"`
	Quarters     int                       `json:"portion_quarters"`
	Discarded    int                       `json:"discarded_quarters"`
	ZeroStreak   int                       `json:"zero_streak"`
	RationID     *uuid.UUID                `json:"ration_id,omitempty"`
	RationSource *uuid.UUID                `json:"ration_source,omitempty"`
	Check        *srd521.CheckReceipt      `json:"check,omitempty"`
	Exhaustion   *srd521.ExhaustionReceipt `json:"exhaustion,omitempty"`
	Unlocked     []string                  `json:"unlocked,omitempty"`
	SourceIDs    []string                  `json:"source_ids"`
	Reason       string                    `json:"reason"`
}

type NutritionDay struct {
	Hash    string           `json:"declaration_hash"`
	Receipt NutritionReceipt `json:"receipt"`
}
type NutritionHistory struct {
	Actor       uuid.UUID      `json:"actor_id"`
	LastDay     int            `json:"last_day"`
	LastClosure uuid.UUID      `json:"last_closure"`
	Days        []NutritionDay `json:"days"`
}

func ReadNutritionHistory(stats []byte) (*NutritionHistory, error) {
	var props map[string]json.RawMessage
	if json.Unmarshal(stats, &props) != nil {
		return nil, fmt.Errorf("Unreadable nutrition history.")
	}
	raw := props[NutritionKey]
	if len(raw) == 0 {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var h NutritionHistory
	if dec.Decode(&h) != nil || h.Actor == uuid.Nil || h.LastClosure == uuid.Nil || len(h.Days) == 0 || h.LastDay <= 0 {
		return nil, fmt.Errorf("Unreadable nutrition history.")
	}
	streak := 0
	first := h.Days[0].Receipt.Day
	for i, d := range h.Days {
		r := d.Receipt
		rule, err := srd521.ResolveNutritionDay(streak, r.Quarters)
		if r.Sustained {
			rule.ZeroStreak = 0
		}
		if err != nil || d.Hash == "" || r.Kind != "nutrition-day" || r.Closure == uuid.Nil || r.Day != first+i || r.TimeBefore/srd521.NutritionDaySeconds+1 != r.Day || r.TimeAfter != r.Day*srd521.NutritionDaySeconds || r.TimeBefore >= r.TimeAfter || r.ZeroStreak != rule.ZeroStreak || (r.Quarters > 0 && !r.GoodberryNourished) != (r.RationID != nil) || r.RationSource != nil && r.RationID == nil || (r.GoodberryNourished && (r.Quarters != 4 || r.RationID != nil || r.RationSource != nil)) || r.Quarters > 0 && r.Discarded != 4-r.Quarters || r.Quarters == 0 && r.Discarded != 0 {
			return nil, fmt.Errorf("Unreadable nutrition day history.")
		}
		streak = rule.ZeroStreak
	}
	last := h.Days[len(h.Days)-1].Receipt
	if last.Day != h.LastDay || last.Closure != h.LastClosure {
		return nil, fmt.Errorf("Unreadable nutrition history boundary.")
	}
	return &h, nil
}
func (h *NutritionHistory) PreviousStreak() int {
	if h == nil {
		return 0
	}
	return h.Days[len(h.Days)-1].Receipt.ZeroStreak
}
func (h *NutritionHistory) Replay(hash string) *NutritionReceipt {
	if h == nil {
		return nil
	}
	for _, d := range h.Days {
		if d.Hash == hash {
			r := d.Receipt
			return &r
		}
	}
	return nil
}

type NutritionRation struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	Quantity   int       `json:"quantity"`
	Source     uuid.UUID `json:"-"`
	Properties []byte    `json:"-"`
	// Bead is a Bead of Nourishment, which is eaten whole.
	Bead bool `json:"-"`
}

type NutritionPlan struct {
	GoodberryCovered bool                   `json:"goodberry_covered,omitempty"`
	GoodberryPartial bool                   `json:"goodberry_partial,omitempty"`
	WaterTracked     bool                   `json:"water_tracked,omitempty"`
	Waterskins       []NutritionRation      `json:"waterskins"`
	WaterHistory     *WaterHistory          `json:"-"`
	Revision         string                 `json:"revision"`
	Day              int                    `json:"day"`
	SecondsRemaining int                    `json:"seconds_remaining"`
	ZeroStreak       int                    `json:"zero_streak"`
	Tracked          bool                   `json:"tracked"`
	LastReason       string                 `json:"last_reason,omitempty"`
	Rations          []NutritionRation      `json:"rations"`
	Now              int                    `json:"-"`
	History          *NutritionHistory      `json:"-"`
	Sheet            *srd521.CharacterSheet `json:"-"`
	Conditions       srd521.Conditions      `json:"-"`
	Bless            string                 `json:"-"`
}

func NutritionClock(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, lock bool) (int, error) {
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	var day, h, m, s int
	if err := db.QueryRow(ctx, `SELECT day,hour,minute,second FROM campaign_time WHERE campaign_id=$1`+suffix, campaign).Scan(&day, &h, &m, &s); err != nil {
		return 0, err
	}
	if day < 1 || day > 24800 || h < 0 || h > 23 || m < 0 || m > 59 || s < 0 || s > 59 {
		return 0, fmt.Errorf("Invalid campaign clock.")
	}
	return (day-1)*86400 + h*3600 + m*60 + s, nil
}

func readNutritionRations(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, lock bool) ([]NutritionRation, error) {
	unpacked, err := readNutritionItems(ctx, db, campaign, actor, lock, "rations", "day")
	if err != nil {
		return nil, err
	}
	bought, err := readPurchasedNutritionItems(ctx, db, campaign, actor, lock, "rations")
	if err != nil {
		return nil, err
	}
	given, err := readGivenNutritionItems(ctx, db, campaign, actor, lock, "rations")
	if err != nil {
		return nil, err
	}
	beads, err := readBeads(ctx, db, campaign, actor, lock)
	if err != nil {
		return nil, err
	}
	return slices.Concat(unpacked, bought, given, beads), nil
}

// readBeads returns the Beads of Nourishment at hand.
func readBeads(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, lock bool) ([]NutritionRation, error) {
	items, err := ReadMagicAtHand(ctx, db, campaign, actor, lock, srd521.BeadOfNourishmentID)
	if err != nil {
		return nil, err
	}
	var out []NutritionRation
	for _, item := range items {
		out = append(out, NutritionRation{ID: item.ID, Name: item.Item.Name, Quantity: item.Quantity, Properties: item.Properties, Bead: true})
	}
	return out, nil
}

func readNutritionItems(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, lock bool, slug, unit string) ([]NutritionRation, error) {
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	rows, err := db.Query(ctx, `SELECT id,name,quantity,properties-'`+srd521.ContainerLiquidKey+`' FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND item_type='misc' AND rarity='common' AND NOT equipped AND quantity>0 AND properties->>'srd521_id'=$3 ORDER BY id`+suffix, campaign, actor, slug)
	if err != nil {
		return nil, err
	}
	rations, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (NutritionRation, error) {
		var r NutritionRation
		err := row.Scan(&r.ID, &r.Name, &r.Quantity, &r.Properties)
		return r, err
	})
	if err != nil {
		return nil, err
	}
	transports, err := ReadTransports(ctx, db, campaign, lock)
	if err != nil {
		return nil, err
	}
	out := []NutritionRation{}
	for _, r := range rations {
		if carrierOf(transports, r.ID) != nil || !exactFields(r.Properties, "srd521_id", "srd521_acquisition") {
			continue
		}
		var props struct {
			Acquisition json.RawMessage `json:"srd521_acquisition"`
		}
		var acq struct {
			Kind    string    `json:"kind"`
			Receipt uuid.UUID `json:"receipt"`
			Unit    string    `json:"unit"`
		}
		if json.Unmarshal(r.Properties, &props) != nil || !exactFields(props.Acquisition, "kind", "receipt", "unit") || json.Unmarshal(props.Acquisition, &acq) != nil || acq.Kind != "unpack" || acq.Unit != unit || acq.Receipt == uuid.Nil {
			continue
		}
		var calls []byte
		err := db.QueryRow(ctx, `SELECT calls FROM turn_attempts WHERE id=$1 AND campaign_id=$2 AND status='completed'`, acq.Receipt, campaign).Scan(&calls)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var applied []struct{ Result json.RawMessage }
		if json.Unmarshal(calls, &applied) != nil {
			continue
		}
		verified := false
		for _, call := range applied {
			var payload struct {
				Receipt *srd521.ItemReceipt `json:"receipt"`
			}
			if json.Unmarshal(call.Result, &payload) != nil || payload.Receipt == nil {
				continue
			}
			receipt := payload.Receipt
			stack := receipt.RationStack
			if slug == "waterskin" {
				stack = receipt.WaterskinStack
				if r.Quantity != 1 {
					continue
				}
			}
			if receipt.Kind != srd521.ItemUse || receipt.Action != "unpack" || receipt.RulesVersion != "srd-5.2.1" || receipt.Unpacked == nil || stack == nil || stack.ItemID != r.ID.String() || stack.OwnerID != actor.String() || stack.Quantity < r.Quantity {
				continue
			}
			for _, part := range receipt.Unpacked.Contents {
				if part.Item == slug && part.Unit == unit && part.Quantity == stack.Quantity {
					verified = true
				}
			}
		}
		if verified {
			r.Source = acq.Receipt
			out = append(out, r)
		}
	}
	return out, nil
}

// PrepareNutritionPlan qualifies an explicit current day's complete intake, not
// an observed meal or a guessed prior day. Only stable known Small/Medium
// creatures, one tracked living actor, and no active encounter qualify.
func PrepareNutritionPlan(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, enc *combat.Encounter, lock bool) (*NutritionPlan, error) {
	if c.Status != domain.CampaignStatusActive || pc.Status != "active" || pc.HP <= 0 || pc.CurrentLocationID == nil || enc != nil && enc.Status == "active" {
		return nil, nil
	}
	now, err := NutritionClock(ctx, db, c.ID, lock)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	day := now/86400 + 1
	history, err := ReadNutritionHistory(pc.Stats)
	if err != nil {
		return nil, nil
	}
	if history != nil && (history.Actor != pc.ID || history.LastDay != day-1) {
		return nil, nil
	}
	if history != nil {
		ok, err := VerifyNutritionHistory(ctx, db, c.ID, pc.ID, history)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, nil
		}
	}
	water, err := ReadWaterHistory(pc.Stats)
	if err != nil || water != nil && (water.Actor != pc.ID || water.LastDay != day-1) {
		return nil, nil
	}
	if water != nil {
		ok, err := VerifyNutritionHistory(ctx, db, c.ID, pc.ID, &water.NutritionHistory)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, nil
		}
	}
	var other bool
	if err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM player_characters WHERE campaign_id=$1 AND id<>$2 AND status='active' AND (stats ? 'srd521_nutrition' OR stats ? 'srd521_water') AND COALESCE(stats#>>'{srd521_death_saves,dead}','false')<>'true')`, c.ID, pc.ID).Scan(&other); err != nil {
		return nil, err
	}
	if other {
		return nil, nil
	}
	var present bool
	if err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM locations WHERE campaign_id=$1 AND id=$2)`, c.ID, *pc.CurrentLocationID).Scan(&present); err != nil {
		return nil, err
	}
	if !present {
		return nil, nil
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	baseSize := srd521.CharacterSize(pc.Stats)
	if err != nil || baseSize != "small" && baseSize != "medium" {
		return nil, nil
	}
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err != nil || conditions.IsIncapacitated() {
		return nil, nil
	}
	var env struct {
		Build srd521.Build    `json:"srd521"`
		Air   json.RawMessage `json:"srd521_suffocation"`
	}
	if json.Unmarshal(pc.Stats, &env) != nil || len(env.Air) > 0 && string(env.Air) != "null" || srd521.Shifted(&env.Build, now) || env.Build.Casting != nil && env.Build.Casting.Concentration != nil {
		return nil, nil
	}
	if _, pending, _ := readDeclaredFall(pc.Stats); pending {
		return nil, nil
	}
	if err := ApplyRangerSpellEffects(ctx, db, c.ID, pc.ID, now, sheet); err != nil {
		return nil, err
	}
	if sheet.Size != baseSize || sheet.EnlargedBy != "" {
		return nil, nil
	}
	if _, ok := sheet.Saves["constitution"]; !ok {
		return nil, nil
	}
	// The save belongs to the actual boundary, never a review-time
	// temporary bonus whose source expires earlier.
	if err := ApplyWardingBond(ctx, db, c.ID, pc.ID, day*86400, sheet); err != nil {
		return nil, err
	}
	bless, err := BlessCastID(ctx, db, c.ID, pc.ID, day*86400)
	if err != nil {
		return nil, err
	}
	rations, err := readNutritionRations(ctx, db, c.ID, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	skins, err := readNutritionItems(ctx, db, c.ID, pc.ID, lock, "waterskin", "item")
	if err != nil {
		return nil, err
	}
	boughtSkins, err := readPurchasedNutritionItems(ctx, db, c.ID, pc.ID, lock, "waterskin")
	if err != nil {
		return nil, err
	}
	givenSkins, err := readGivenNutritionItems(ctx, db, c.ID, pc.ID, lock, "waterskin")
	if err != nil {
		return nil, err
	}
	skins = append(append(skins, boughtSkins...), givenSkins...)
	covered, partial, err := GoodberryDayCoverage(ctx, db, c.ID, pc.ID, day)
	if err != nil {
		return nil, err
	}
	p := &NutritionPlan{GoodberryCovered: covered, GoodberryPartial: partial, WaterTracked: water != nil, WaterHistory: water, Waterskins: skins, Day: day, SecondsRemaining: day*86400 - now, ZeroStreak: history.PreviousStreak(), Tracked: history != nil, Rations: rations, Now: now, History: history, Sheet: sheet, Conditions: conditions, Bless: bless}
	if water != nil {
		p.LastReason = water.Days[len(water.Days)-1].Receipt.Reason
	}
	if history != nil {
		p.LastReason = history.Days[len(history.Days)-1].Receipt.Reason
	}
	facts := []any{pc, now, history, water, covered, partial, sheet.Saves["constitution"], bless}
	for _, r := range append(slices.Clone(rations), skins...) {
		facts = append(facts, []any{r.ID, r.Name, r.Quantity, r.Source, r.Properties})
	}
	raw, err := json.Marshal(facts)
	if err != nil {
		return nil, err
	}
	p.Revision = fmt.Sprintf("nutrition-day-v1:%x", sha256.Sum256(raw))
	return p, nil
}

func (d NutritionDay) Digest() string {
	raw, err := json.Marshal(d)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

// The public meta record retains a digest, never the private check/item
// receipt. Each stored daily event must match its actual owner event.
func VerifyNutritionHistory(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, h *NutritionHistory) (bool, error) {
	if h == nil {
		return true, nil
	}
	if h.Actor != actor {
		return false, nil
	}
	rows, err := db.Query(ctx, `SELECT tool_calls->0->'Arguments'->>'closure_id',tool_calls->0->'Arguments'->>'day',tool_calls->0->'Arguments'->>'digest' FROM session_logs WHERE campaign_id=$1 AND input_type='meta' AND tool_calls->0->>'Tool'=$2 AND tool_calls->0->'Arguments'->>'actor_id'=$3`, campaign, NutritionTool, actor.String())
	if err != nil {
		return false, err
	}
	proof := map[string]string{}
	for rows.Next() {
		var id, day, digest string
		if err := rows.Scan(&id, &day, &digest); err != nil {
			rows.Close()
			return false, err
		}
		if _, exists := proof[id+":"+day]; exists {
			rows.Close()
			return false, nil
		}
		proof[id+":"+day] = digest
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return false, err
	}
	for _, d := range h.Days {
		if d.Receipt.GoodberryNourished {
			covered, _, err := GoodberryDayCoverage(ctx, db, campaign, actor, d.Receipt.Day)
			if err != nil {
				return false, err
			}
			if !covered {
				return false, nil
			}
		}
		if proof[d.Receipt.Closure.String()+":"+fmt.Sprint(d.Receipt.Day)] != d.Digest() {
			return false, nil
		}
	}
	return true, nil
}
