package game

import (
	"context"
	"encoding/json"
	"errors"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"time"
)

type ClairvoyancePlan struct {
	Ruling           srd521.ClairvoyanceRuling
	LocationRevision time.Time
	Path             uuid.UUID
	DoorRaw          []byte
	Focus            *CohortMaterial
	Sensor           *srd521.ClairvoyanceSensor
	Observation      string
}

// ReadClairvoyanceLocation consumes real same-campaign location records and
// explicit GM familiarity. An obvious behind-door location additionally
// requires the existing directed connection and actual known door authority;
// it doesn't expose the unseen destination's name, map, occupants or lore.
func ReadClairvoyanceLocation(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, r srd521.ClairvoyanceRuling, lock bool) (*ClairvoyancePlan, error) {
	if pc.CurrentLocationID == nil || !r.Valid(*pc.CurrentLocationID) {
		return nil, nil
	}
	p := &ClairvoyancePlan{Ruling: r}
	var known, visited bool
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	err := db.QueryRow(ctx, `SELECT player_known,player_visited,updated_at FROM locations WHERE campaign_id=$1 AND id=$2`+suffix, campaign.ID, r.Destination).Scan(&known, &visited, &p.LocationRevision)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	switch r.Familiarity {
	case "seen":
		if !known {
			return nil, nil
		}
	case "visited":
		if !visited {
			return nil, nil
		}
	case "obvious-behind-door":
		doors, err := readKnownDoors(ctx, db, campaign, pc, lock)
		if err != nil {
			return nil, err
		}
		for _, d := range doors {
			if d.ID == r.Door && d.Err == nil && d.Facts.DistanceFeet != nil && *d.Facts.DistanceFeet <= *r.DistanceFeet {
				p.DoorRaw = d.Raw
				break
			}
		}
		if len(p.DoorRaw) == 0 {
			return nil, nil
		}
		err = db.QueryRow(ctx, `SELECT id FROM location_connections WHERE campaign_id=$1 AND ((from_location_id=$2 AND to_location_id=$3) OR (bidirectional AND from_location_id=$3 AND to_location_id=$2)) ORDER BY id LIMIT 1`+suffix, campaign.ID, *pc.CurrentLocationID, r.Destination).Scan(&p.Path)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
	}
	return p, nil
}
func clairvoyanceWardUnknown(ctx context.Context, db statedb.DBTX, campaign, destination uuid.UUID, now int, lock bool) (bool, error) {
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	rows, err := db.Query(ctx, `SELECT stats FROM player_characters WHERE campaign_id=$1 AND stats ? $2 ORDER BY id`+suffix, campaign, srd521.PrivateSanctumWardsKey)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			return false, err
		}
		wards, err := ReadSanctumWards(raw)
		if err != nil {
			return true, nil
		}
		for _, w := range wards {
			if w.Cube.Location == destination && w.Live(now) {
				return true, nil
			}
		}
	}
	return false, rows.Err()
}
func prepareClairvoyance(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, now int, lock bool) (string, error) {
	const unavailable = "The GM has not ruled a familiar or obvious place within 1 mile for the sensor."
	var r srd521.ClairvoyanceRuling
	if !readContact(pc.Stats, srd521.ClairvoyanceRulingKey, &r) {
		return unavailable, nil
	}
	p, err := ReadClairvoyanceLocation(ctx, db, campaign, pc, r, lock)
	if err != nil {
		return "", err
	}
	if p == nil {
		return unavailable, nil
	}
	// Without qualified point-to-cube geometry, refuse a destination with a
	// live ward instead of inferring a safe spot or exposing ward information.
	ward, err := clairvoyanceWardUnknown(ctx, db, campaign.ID, r.Destination, now+600, lock)
	if err != nil {
		return "", err
	}
	if ward {
		return unavailable, nil
	}
	identity := srd521.ClairvoyanceFocus(plan.Choice)
	if identity == "" {
		return "Choose seeing or hearing.", nil
	}
	gear, err := readGear(ctx, db, campaign.ID, pc.ID, lock)
	if err != nil {
		return "", err
	}
	for _, g := range gear {
		if g.Quantity != 1 {
			continue
		}
		id := readItemIdentity(g.Properties)
		if id.Unreadable || id.CoinRecord || id.Barding != "" {
			continue
		}
		var raw map[string]json.RawMessage
		if json.Unmarshal(g.Properties, &raw) != nil {
			continue
		}
		var key string
		var value int
		if json.Unmarshal(raw["srd521_id"], &key) != nil || key != identity || json.Unmarshal(raw["value_gp"], &value) != nil || value < srd521.ClairvoyanceFocusGP {
			continue
		}
		if p.Focus == nil || value < p.Focus.ValueGP {
			p.Focus = &CohortMaterial{ID: g.ID, Quantity: 1, ValueGP: value}
		}
	}
	if plan.Item != nil {
		p.Focus = &CohortMaterial{Waived: true}
	}
	if p.Focus == nil {
		return "Clairvoyance needs the matching owned glass eye or jeweled horn worth 100+ GP, retained.", nil
	}
	plan.Clairvoyance = p
	plan.Material = p.Focus
	return "", nil
}

func prepareClairvoyancePerception(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, casting *srd521.CastingBuild, now int, lock bool) (string, error) {
	s, err := srd521.DecodeClairvoyanceSensor(pc.Stats, pc.ID, casting.Concentration, now)
	if err != nil || s == nil {
		return "No live Clairvoyance sensor is available.", nil
	}
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err != nil || conditions.IsIncapacitated() {
		return "No live Clairvoyance sensor is available.", nil
	}
	exists, err := clairvoyanceLocationExists(ctx, db, campaign.ID, s.Destination, lock)
	if err != nil {
		return "", err
	}
	if !exists {
		return "No live Clairvoyance sensor is available.", nil
	}
	mode := s.Mode
	if plan.Choice == srd521.ClairvoyanceSwitch {
		mode = srd521.OtherClairvoyanceSense(mode)
	}
	var view srd521.ClairvoyanceView
	text := ""
	if readContact(pc.Stats, srd521.ClairvoyanceViewKey, &view) {
		text = view.For(*s, mode, now)
	}
	if plan.Choice == srd521.ClairvoyancePerceive && text == "" {
		return "No current GM-authorized observation for the selected sense.", nil
	}
	plan.Clairvoyance = &ClairvoyancePlan{Sensor: s, Observation: text}
	return "", nil
}

func clairvoyanceLocationExists(ctx context.Context, db statedb.DBTX, campaign, location uuid.UUID, lock bool) (bool, error) {
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	var id uuid.UUID
	err := db.QueryRow(ctx, `SELECT id FROM locations WHERE id=$1 AND campaign_id=$2`+suffix, location, campaign).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}
func ReadLiveClairvoyance(ctx context.Context, db statedb.DBTX, campaign, caster uuid.UUID, now int, lock bool) (*srd521.ClairvoyanceSensor, error) {
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	var raw []byte
	err := db.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 AND status='active' AND hp>0`+suffix, caster, campaign).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(raw, &envelope) != nil || envelope.Build.Casting == nil {
		return nil, nil
	}
	conditions, err := srd521.DecodeConditions(raw)
	if err != nil || conditions.IsIncapacitated() {
		return nil, nil
	}
	s, err := srd521.DecodeClairvoyanceSensor(raw, caster, envelope.Build.Casting.Concentration, now)
	if err != nil || s == nil {
		return nil, nil
	}
	exists, err := clairvoyanceLocationExists(ctx, db, campaign, s.Destination, lock)
	if err != nil || !exists {
		return nil, err
	}
	return s, nil
}

// ProjectClairvoyanceOrb is receiver-scoped visual perception, not a magical
// origin, location disclosure or targetable entity. The actual saved spell
// effect must refer to a completed cast and current observer geometry.
func ProjectClairvoyanceOrb(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, observer domain.PlayerCharacter, sheet *srd521.CharacterSheet, now int) error {
	if observer.CurrentLocationID == nil || observer.Status != "active" || observer.HP <= 0 {
		return nil
	}
	var access srd521.ClairvoyanceOrbAccess
	if !readContact(observer.Stats, srd521.ClairvoyanceOrbKey, &access) || !access.Valid(*observer.CurrentLocationID) || access.At != now || !*access.ClearPath || access.Obscurement == "heavy" {
		return nil
	}
	canSee, err := qualifiedOrbSight(ctx, db, campaign, observer, access, now)
	if err != nil || !canSee {
		return err
	}
	sensor, err := ReadLiveClairvoyance(ctx, db, campaign, access.Caster, now, false)
	if err != nil || sensor == nil {
		return err
	}
	if sensor.Cast != access.Cast || sensor.Destination != access.Location {
		return nil
	}
	sheet.Capabilities = append(sheet.Capabilities, srd521.Capability{ID: "clairvoyance-visible-orb", Label: "You see a luminous orb about the size of the caster's fist.", SourceID: srd521.SourceID(srd521.ClairvoyanceSpell), Playable: false})
	return nil
}

func qualifiedOrbSight(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, observer domain.PlayerCharacter, access srd521.ClairvoyanceOrbAccess, now int) (bool, error) {
	conditions, err := srd521.DecodeConditions(observer.Stats)
	if err != nil || conditions.IsUnconscious() || conditions.Has(srd521.ConditionBlinded) {
		return false, nil
	}
	effects, err := srd521.DecodeRangerEffects(observer.Stats)
	if err != nil {
		return false, nil
	}
	see, trueSight := srd521.ClairvoyanceOrbSenses(effects, observer.ID.String(), *access.Distance, now)
	observed := func(effect *srd521.RangerEffect) (bool, error) {
		if effect == nil {
			return false, nil
		}
		var yes bool
		err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM turn_attempts WHERE campaign_id=$1 AND id::text=$2 AND status='completed')`, campaign, effect.CastID).Scan(&yes)
		return yes, err
	}
	canSee, err := observed(trueSight)
	if err != nil {
		return false, err
	}
	if !canSee && access.Light != "dark" {
		canSee, err = observed(see)
		if err != nil {
			return false, err
		}
	}
	if !canSee {
		return false, nil
	}

	return true, nil
}
