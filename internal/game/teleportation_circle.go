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

type CircleTeleportPlan struct {
	State srd521.CircleState
	Sigil srd521.CircleSigil
	// To is the place of the circle that a casting links to.
	To             TripPlace
	Text           string
	Revision       string
	Origin         *srd521.CircleFloor
	Destination    *srd521.CircleFloor
	Progress       CircleProgress
	OriginRevision string
}

func ReadCircleState(raw []byte) (srd521.CircleState, bool) {
	var s srd521.CircleState
	if !readContact(raw, srd521.TeleportCircleKey, &s) || !s.Valid() {
		return srd521.CircleState{}, false
	}
	return s, true
}
func CircleLocation(ctx context.Context, db statedb.DBTX, campaign, id uuid.UUID, lock bool) (string, string, error) {
	var name, rev string
	q := "SELECT name,updated_at::text FROM locations WHERE campaign_id=$1 AND id=$2"
	if lock {
		q += " FOR UPDATE"
	}
	err := db.QueryRow(ctx, q, campaign, id).Scan(&name, &rev)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", nil
	}
	return name, rev, err
}
func prepareCircleTeleport(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, now int, lock bool) (string, error) {
	const unavailable = "The ruled placement of the circle doesn't hold any more. Rule on it again."
	if pc.CurrentLocationID == nil {
		return "Teleportation Circle needs a current location.", nil
	}
	enc, err := ReadEncounter(ctx, db, campaign.ID)
	if err != nil {
		return "", err
	}
	if enc != nil && enc.Status == "active" {
		return "One uninterrupted minute outside an encounter is required.", nil
	}
	s, ok := ReadCircleState(pc.Stats)
	if !ok {
		return "The storyteller hasn't said yet which two circles your character learned with this spell. Ask them.", nil
	}
	ruling := s.Ruling
	if s.RulingAt != now {
		ruling = srd521.CircleRuling{}
	}
	p := &CircleTeleportPlan{State: s}
	if plan.Choice == srd521.TeleportCircleStudy {
		c := ruling.Observed
		switch {
		case ruling.Unseen != "":
			return "The storyteller says that can't be done: " + sentence(ruling.Unseen), nil
		case c == nil:
			return "Say which circle your character studies, and ask the storyteller what sigils it shows.", nil
		case !c.Valid() || c.Location != *pc.CurrentLocationID && ruling.Scene != *pc.CurrentLocationID || s.Find(c.Address()) != nil:
			return "No currently observed new permanent sigil to study.", nil
		}
		for _, k := range s.Known {
			if k.Sequence == c.Sequence {
				return "That sequence is already known.", nil
			}
		}
		p.Sigil = *c
	} else {
		b := ruling.Placement
		switch {
		case ruling.Refused != "":
			return "The storyteller says that can't be done: " + sentence(ruling.Refused), nil
		case b == nil:
			return circleAsk(ctx, db, campaign, pc, s)
		}
		if b.Scene != *pc.CurrentLocationID || !b.Ground || b.Distance < 0 || b.Distance > 10 || b.Radius != 5 {
			return unavailable, nil
		}
		c := s.Find(b.Destination)
		if c == nil || !c.Valid() || c.Plane != b.Plane {
			return "Choose a known permanent circle on the same plane.", nil
		}
		p.Sigil = *c
		if b.FloorID != uuid.Nil {
			actual, ok, clockErr := CircleClock(ctx, db, campaign.ID, lock)
			if clockErr != nil {
				return "", clockErr
			}
			if !ok || actual != now || s.RulingActorAt == nil || !pc.UpdatedAt.Equal(*s.RulingActorAt) {
				return unavailable, nil
			}
			p.Origin, err = ReadCircleFloor(ctx, db, campaign.ID, b.FloorID, lock)
			if err != nil {
				return "", err
			}
			if p.Origin == nil || p.Origin.Scene != b.Scene || p.Origin.Plane != b.Plane || p.Origin.RecordedAt > now {
				return unavailable, nil
			}
			_, p.OriginRevision, err = CircleLocation(ctx, db, campaign.ID, p.Origin.Scene, lock)
			if err != nil {
				return "", err
			}
			if p.OriginRevision == "" || p.OriginRevision != b.SceneRevision {
				return unavailable, nil
			}
			p.Progress, err = ReadCircleProgress(ctx, db, campaign.ID, p.Origin.ID, pc.ID)
			if err != nil {
				return "", err
			}
			if p.Progress.LastCast != uuid.Nil && p.Progress.Day > (now+srd521.TeleportCircleSeconds)/86400 {
				return unavailable, nil
			}
		}
		plan.Material, err = plan.costly(ctx, db, campaign.ID, pc.ID, srd521.TeleportCircleInk, srd521.TeleportCircleInkGP, lock)
		if err != nil {
			return "", err
		}
		if plan.Material == nil {
			return "Teleportation Circle needs owned rare inks worth 50+ GP, consumed.", nil
		}
	}
	if p.Destination, ok, err = circleStands(ctx, db, campaign.ID, p.Sigil, lock); err != nil {
		return "", err
	}
	if !ok {
		return unavailable, nil
	}
	name, rev, err := CircleLocation(ctx, db, campaign.ID, p.Sigil.Location, lock)
	if err != nil {
		return "", err
	}
	if name == "" {
		return unavailable, nil
	}
	p.Revision, p.To = rev, TripPlace{ID: p.Sigil.Location, Name: name, Plane: srd521.PlaneName(p.Sigil.Plane)}
	p.Text = fmt.Sprintf("Known destination: %s. Sigil: %s.", name, p.Sigil.Sequence)
	if p.Origin != nil && p.Origin.Provenance == "" {
		p.Text += fmt.Sprintf(" This floor has %d previously confirmed consecutive paid casting days for you; only one completed cast counts per campaign day.", p.Progress.Streak)
	}
	if plan.Choice == srd521.TeleportCircleStudy {
		p.Text = "Study the currently observed permanent circle's sigil for one uninterrupted minute."
	}
	plan.CircleTeleport = p
	return "", nil
}
func EncodeCircleState(s srd521.CircleState) ([]byte, error) { return json.Marshal(s) }

func projectCircleKnowledge(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet) error {
	s, ok := ReadCircleState(pc.Stats)
	if !ok {
		return nil
	}
	for _, c := range s.Known {
		name, _, err := CircleLocation(ctx, db, campaign, c.Location, false)
		if err != nil {
			return err
		}
		if name == "" {
			continue
		}
		sheet.Capabilities = append(sheet.Capabilities, srd521.Capability{ID: "known-circle:" + c.Address().String(), Label: fmt.Sprintf("Known permanent sigil: %s — %s", name, c.Sequence), SourceID: "srd-5.2.1:content/spells/teleportation-circle", Playable: false})
	}
	return nil
}
