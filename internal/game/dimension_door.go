package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var ErrDoorMap = errors.New("A current, unambiguous mapped destination and separately willing companion are required.")

type DimensionDoorOffer struct {
	ID            uuid.UUID                  `json:"offer_id"`
	Ruling        srd521.DimensionDoorRuling `json:"ruling"`
	Clock         int                        `json:"clock"`
	ActorPose     string                     `json:"actor_pose"`
	CompanionPose string                     `json:"companion_pose,omitempty"`
	Scenes        string                     `json:"scene_revision"`
}

type DimensionDoorConsent struct {
	ID      uuid.UUID `json:"consent_id"`
	Offer   uuid.UUID `json:"offer_id"`
	Actor   uuid.UUID `json:"actor_id"`
	Pose    string    `json:"pose"`
	Willing bool      `json:"willing"`
}

type DimensionDoorPlan struct {
	Offer   DimensionDoorOffer
	Consent *DimensionDoorConsent
	Text    string
}

func DoorPose(pc domain.PlayerCharacter) string {
	c, err := srd521.DecodeConditions(pc.Stats)
	if err != nil || c.IsIncapacitated() || pc.CurrentLocationID == nil || pc.HP <= 0 || pc.Status != "active" {
		return ""
	}
	return cantripDigest([]any{pc.ID, pc.CurrentLocationID, pc.UpdatedAt})
}

func DimensionDoorAuthor(pc domain.PlayerCharacter) bool {
	var v struct {
		Build srd521.Build `json:"srd521"`
	}
	s, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	return err == nil && json.Unmarshal(pc.Stats, &v) == nil &&
		srd521.IsSpellCohortFixture(s) && srd521.CohortEntitledAt(&v.Build, srd521.CasterClassLevel(s), srd521.DimensionDoorSpell)
}

func ReadDoorOffer(pc domain.PlayerCharacter) (DimensionDoorOffer, bool) {
	var o DimensionDoorOffer
	ok := readContact(pc.Stats, srd521.DimensionDoorOfferKey, &o)
	return o, ok && o.ID != uuid.Nil && o.Ruling.Valid() && o.Ruling.Actor == pc.ID
}

func ReadDoorConsent(pc domain.PlayerCharacter) (DimensionDoorConsent, bool) {
	var s DimensionDoorConsent
	ok := readContact(pc.Stats, srd521.DimensionDoorConsentKey, &s)
	return s, ok && s.ID != uuid.Nil && s.Actor == pc.ID && s.Pose == DoorPose(pc)
}

// DoorSceneProof verifies the authored points refer to actual independent
// same-campaign location rows. In this fixture each arrival row is an exact
// usable position rather than a larger arbitrary area. Occupants disqualify it;
// the next leaf owns what happens when an arrival is known to be blocked.
func DoorSceneProof(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, r srd521.DimensionDoorRuling, lock bool) (string, error) {
	ids := []uuid.UUID{r.Origin, r.Arrival}
	if r.Companion != nil {
		ids = append(ids, r.Companion.Arrival)
	}
	stamps := make([]string, 0, len(ids))
	q := "SELECT updated_at::text FROM locations WHERE campaign_id=$1 AND id=$2 AND ($3 = 0 OR player_known)"
	if lock {
		q += " FOR UPDATE"
	}
	for i, id := range ids {
		var stamp string
		err := db.QueryRow(ctx, q, campaign, id, i).Scan(&stamp)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		if i > 0 && r.Fill != nil {
			fill := r.Fill
			if i == 2 {
				fill = r.Companion.Fill
			}
			proof, err := doorObjectProof(ctx, db, campaign, id, fill, lock)
			if err != nil {
				return "", err
			}
			if proof == "" {
				return "", nil
			}
			stamp += ":" + proof
		} else if i > 0 {
			var occupied bool
			err = db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM player_characters WHERE campaign_id=$1 AND current_location_id=$2 AND status='active') OR EXISTS(SELECT 1 FROM npcs WHERE campaign_id=$1 AND location_id=$2 AND alive)`, campaign, id).Scan(&occupied)
			if err != nil {
				return "", err
			}
			if occupied {
				return "", nil
			}
		}
		stamps = append(stamps, stamp)
	}
	return cantripDigest([]any{ids, stamps}), nil
}

func ValidateDoorOffer(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, o DimensionDoorOffer, now int, lock bool) (*domain.PlayerCharacter, error) {
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err != nil || o.Ruling.Mode == "seen" && conditions.Has(srd521.ConditionBlinded) {
		return nil, ErrDoorMap
	}
	if pc.CurrentLocationID == nil || *pc.CurrentLocationID != o.Ruling.Origin || o.Clock != now || o.ActorPose == "" || o.ActorPose != DoorPose(pc) ||
		c.Status != domain.CampaignStatusActive || !DimensionDoorAuthor(pc) {
		return nil, ErrDoorMap
	}
	e, err := ReadEncounter(ctx, db, c.ID)
	if err != nil {
		return nil, err
	}
	if e != nil && e.Status == "active" {
		return nil, ErrDoorMap
	}
	revision, err := DoorSceneProof(ctx, db, c.ID, o.Ruling, lock)
	if err != nil {
		return nil, err
	}
	if revision == "" || revision != o.Scenes {
		return nil, ErrDoorMap
	}
	p := o.Ruling.Companion
	if p == nil {
		return nil, nil
	}
	_, companion, err := ReadActionSnapshot(ctx, db, c.ID, p.Actor, pc.UserID, lock)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrDoorMap
	}
	if err != nil {
		return nil, err
	}
	if companion.CurrentLocationID == nil || *companion.CurrentLocationID != o.Ruling.Origin ||
		o.CompanionPose == "" || o.CompanionPose != DoorPose(companion) {
		return nil, ErrDoorMap
	}
	return &companion, nil
}

func prepareDimensionDoor(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, p *CohortPlan, now int, lock bool) (string, error) {
	o, ok := ReadDoorOffer(pc)
	if !ok {
		return ErrDoorMap.Error(), nil
	}
	companion, err := ValidateDoorOffer(ctx, db, c, pc, o, now, lock)
	if errors.Is(err, ErrDoorMap) {
		return ErrDoorMap.Error(), nil
	}
	if err != nil {
		return "", err
	}
	plan := &DimensionDoorPlan{Offer: o}
	plan.Text = fmt.Sprintf("Dimension Door: %s destination, exact signed offset %d east, %d north, %d up (feet).", o.Ruling.Mode, o.Ruling.Offset[0], o.Ruling.Offset[1], o.Ruling.Offset[2])
	if companion != nil {
		consent, ok := ReadDoorConsent(*companion)
		if !ok || consent.Offer != o.ID || !consent.Willing {
			return "The proposed companion must separately accept this exact offer.", nil
		}
		plan.Consent = &consent
		if o.Ruling.Fill == nil {
			plan.Text += " One companion accepted and will arrive in its separately mapped nearby space."
		} else {
			plan.Text += " One companion accepted and will attempt its separately mapped nearby space."
		}
	}
	if o.Ruling.Fill != nil {
		plan.Text += " Arrival resolves only at confirmation; a blocked arrival could leave travelers in place and deal 4d6 Force damage to each."
	}
	p.DimensionDoor = plan
	p.Targets = []CohortTarget{{ID: pc.ID, Name: "Ruled destination", Kind: "self", Raw: pc.Stats}}
	return "", nil
}

type DoorSceneView struct {
	Revision     string           `json:"revision,omitempty"`
	Destinations []RulingExit     `json:"destinations,omitempty"`
	Companions   []RulingExit     `json:"companions,omitempty"`
	Incoming     []DoorInvitation `json:"incoming,omitempty"`
}

type DoorInvitation struct {
	ID      uuid.UUID         `json:"offer_id"`
	Caster  uuid.UUID         `json:"caster_id"`
	Label   string            `json:"label"`
	Arrival string            `json:"arrival"`
	Offset  srd521.DoorVector `json:"offset"`
	Willing bool              `json:"willing"`
}

func ReadDoorScene(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter) (*DoorSceneView, error) {
	if DoorPose(pc) == "" {
		return nil, nil
	}
	enc, err := ReadEncounter(ctx, db, c.ID)
	if err != nil || enc != nil && enc.Status == "active" {
		return nil, err
	}
	view := &DoorSceneView{}
	if DimensionDoorAuthor(pc) {
		view.Revision = DoorPose(pc)
		for _, q := range []struct {
			query  string
			target *[]RulingExit
			args   []any
		}{
			{`SELECT id,name FROM locations WHERE campaign_id=$1 AND player_known AND id<>$2 ORDER BY name,id`, &view.Destinations, []any{c.ID, *pc.CurrentLocationID}},
			{`SELECT id,name FROM player_characters WHERE campaign_id=$1 AND current_location_id=$2 AND id<>$3 AND user_id=$4 AND status='active' AND hp>0 ORDER BY name,id`, &view.Companions, []any{c.ID, *pc.CurrentLocationID, pc.ID, pc.UserID}},
		} {
			rows, err := db.Query(ctx, q.query, q.args...)
			if err != nil {
				return nil, err
			}
			for rows.Next() {
				var x RulingExit
				if err := rows.Scan(&x.ID, &x.Name); err != nil {
					rows.Close()
					return nil, err
				}
				*q.target = append(*q.target, x)
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return nil, err
			}
			rows.Close()
		}
	}
	rows, err := db.Query(ctx, `SELECT id FROM player_characters WHERE campaign_id=$1 AND user_id=$2 AND current_location_id=$3 AND id<>$4 AND stats #>> ARRAY[$5::text,'ruling','companion','actor_id']=$4::text ORDER BY id`, c.ID, pc.UserID, *pc.CurrentLocationID, pc.ID.String(), srd521.DimensionDoorOfferKey)
	if err != nil {
		return nil, err
	}
	var candidates []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		candidates = append(candidates, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	now, err := ReadSpellClock(ctx, db, c.ID)
	if err != nil {
		return nil, err
	}
	for _, id := range candidates {
		_, caster, err := ReadActionSnapshot(ctx, db, c.ID, id, pc.UserID, false)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		o, ok := ReadDoorOffer(caster)
		if !ok || o.Ruling.Companion == nil || o.Ruling.Companion.Actor != pc.ID {
			continue
		}
		if _, err := ValidateDoorOffer(ctx, db, c, caster, o, now, false); errors.Is(err, ErrDoorMap) {
			continue
		} else if err != nil {
			return nil, err
		}
		var name string
		err = db.QueryRow(ctx, `SELECT name FROM locations WHERE campaign_id=$1 AND id=$2 AND player_known`, c.ID, o.Ruling.Companion.Arrival).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		decision, ok := ReadDoorConsent(pc)
		view.Incoming = append(view.Incoming, DoorInvitation{ID: o.ID, Caster: id, Label: caster.Name, Arrival: name, Offset: *o.Ruling.Offset, Willing: ok && decision.Offer == o.ID && decision.Willing})
	}
	if view.Revision == "" && len(view.Incoming) == 0 {
		return nil, nil
	}
	return view, nil
}
