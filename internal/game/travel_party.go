package game

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type TravelParty struct {
	Location uuid.UUID   `json:"location_id"`
	Revision uuid.UUID   `json:"revision"`
	Members  []uuid.UUID `json:"member_ids"`
}

type TravelPartyChoice struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type SpecialMovement struct {
	Form         string
	Revision     string
	EndsAt       int
	TerrainUntil int
}
type TravelPartyMember struct {
	Special         *SpecialMovement
	Character       domain.PlayerCharacter
	Normal, Current int
	Day             *srd521.TravelDay
}

func ReadTravelParty(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, lock bool) (*TravelParty, error) {
	sql := "SELECT location_id,revision,member_ids FROM srd521_travel_parties WHERE campaign_id=$1"
	if lock {
		sql += " FOR UPDATE"
	}
	p := &TravelParty{}
	err := db.QueryRow(ctx, sql, campaign).Scan(&p.Location, &p.Revision, &p.Members)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return p, err
}

// PartyChoices is private to the authenticated owner. Never automatically enroll nearby characters.
func PartyChoices(ctx context.Context, db statedb.DBTX, campaign, owner, location uuid.UUID) ([]TravelPartyChoice, error) {
	rows, err := db.Query(ctx, `SELECT id,name FROM player_characters WHERE campaign_id=$1 AND user_id=$2 AND current_location_id=$3 AND status='active' ORDER BY name,id`, campaign, owner, location)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	choices := []TravelPartyChoice{}
	for rows.Next() {
		var c TravelPartyChoice
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, err
		}
		choices = append(choices, c)
	}
	return choices, rows.Err()
}

func ValidPartyIDs(ids []uuid.UUID) bool {
	if len(ids) < 1 || len(ids) > 12 {
		return false
	}
	for i, id := range ids {
		if id == uuid.Nil || slices.Contains(ids[:i], id) {
			return false
		}
	}
	return true
}

// ReadPartyMembers resolves actual saved characters, not GM-asserted speeds.
// This walking fixture supports usual 30-foot Speed or the pinned sustained
// Riding Horse Wild Shape and stable Exhaustion,
// and rejects unresolved movement effects and extended/alternate speed travel.
func ReadPartyMembers(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, party *TravelParty, now int, lock bool) ([]TravelPartyMember, string, error) {
	unavailable := "An enrolled traveller is unavailable or has moved; refresh the party ruling."
	if party == nil || party.Location == uuid.Nil || !ValidPartyIDs(party.Members) {
		return nil, unavailable, nil
	}
	var known bool
	if err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM locations WHERE campaign_id=$1 AND id=$2)`, campaign.ID, party.Location).Scan(&known); err != nil {
		return nil, "", err
	}
	if !known {
		return nil, unavailable, nil
	}
	result := make([]TravelPartyMember, 0, len(party.Members))
	for _, id := range party.Members {
		_, p, err := ReadActionSnapshot(ctx, db, campaign.ID, id, campaign.CreatedBy, lock)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, unavailable, nil
		}
		if err != nil {
			return nil, "", err
		}
		if p.CurrentLocationID == nil || *p.CurrentLocationID != party.Location || p.Status != "active" || p.HP <= 0 {
			return nil, unavailable, nil
		}
		reason := "An enrolled traveller has no supported, stable walking Speed."
		sheet, err := srd521.Project(p.Stats, p.Level, p.HP, p.MaxHP, p.Experience)
		if err != nil {
			return nil, reason, nil
		}
		conditions, err := srd521.DecodeConditions(p.Stats)
		if err != nil || conditions.Effects().SpeedZero || conditions.IsProne() || conditions.IsIncapacitated() {
			return nil, reason, nil
		}
		if _, pending, _ := readDeclaredFall(p.Stats); pending {
			return nil, reason, nil
		}
		var envelope struct {
			Build srd521.Build `json:"srd521"`
		}
		if json.Unmarshal(p.Stats, &envelope) != nil || envelope.Build.Polymorph != nil || srd521.WingsFlyAt(&envelope.Build, sheet, now) > 0 {
			return nil, reason, nil
		}
		// The walking Speed the sheet derives: the species', what class features
		// add and what worn armor takes.
		normal := sheet.WalkingSpeed()
		var special *SpecialMovement
		if form := srd521.ActiveWildShape(&envelope.Build, now); form != nil {
			// Sustained, qualified transformation, not a combat step. The
			// pinned Horse form is actual 60-foot walking Speed for hours.
			m, rev, err := srd521.WildShapeRecord(form.Form)
			hours, _ := srd521.WildShapeTerms(sheet)
			if err != nil || form.Form != srd521.RidingHorseForm || form.Revision != rev || m.Speeds["walk"] != 60 || hours < 1 || form.Until-form.StartedAt != hours*3600 {
				return nil, reason, nil
			}
			srd521.ApplyWildShape(&envelope.Build, sheet, now)
			if sheet.Speed == nil || sheet.WalkingSpeed() != 60 || sheet.FlySpeed != 0 {
				return nil, reason, nil
			}
			normal = 60
			special = &SpecialMovement{Form: form.Form, Revision: form.Revision, EndsAt: form.Until}
			// A separate actual Freedom of Movement casting can provide the
			// terrain exception, only for the interval its effect covers.
			effect, err := srd521.DecodeFreedomOfMovement(p.Stats)
			if err != nil {
				return nil, reason, nil
			}
			if effect.Live(now) {
				special.TerrainUntil = effect.ExpiresAt
			}
		} else if sheet.Speed == nil {
			return nil, reason, nil
		}
		// No live transient Speed increase, flight or combat-only spell crosses this walking contract.
		if err := ApplyRangerSpellEffects(ctx, db, campaign.ID, id, now, sheet); err != nil {
			return nil, reason, nil
		}
		if sheet.WalkingSpeed() != normal || sheet.FlySpeed != 0 {
			return nil, reason, nil
		}
		for _, spell := range []string{srd521.HasteSpell, srd521.SlowSpell} {
			effects, err := ReadCohortEffects(ctx, db, campaign.ID, id, spell, now)
			if err != nil {
				return nil, "", err
			}
			if len(effects) > 0 {
				return nil, reason, nil
			}
		}
		current := max(0, normal-srd521.ExhaustionSpeedFeet(sheet.Exhaustion))
		// A creature at Speed 0 cannot walk, even at a Slow pace.
		if current <= 0 {
			return nil, reason, nil
		}
		day, err := ReadTravelDay(p.Stats)
		if err != nil {
			return nil, "An enrolled traveller has an unreadable travel record.", nil
		}
		result = append(result, TravelPartyMember{Special: special, Character: p, Normal: normal, Current: current, Day: day})
	}
	return result, "", nil
}
