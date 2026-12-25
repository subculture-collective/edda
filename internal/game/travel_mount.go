package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"slices"
)

const TravelMountTool = "gm_travel_mount"
const MountRestSeconds = 3600
const MountSource = "srd-5.2.1:content/mounts-and-other-animals/horse-riding"
const MountRestSource = "srd-5.2.1:content/rules-glossary/short-rest"

type MountDeclaration struct {
	Event         uuid.UUID  `json:"event_id"`
	Actor         uuid.UUID  `json:"actor_id"`
	Location      uuid.UUID  `json:"location_id"`
	Revision      string     `json:"revision"`
	Kind          string     `json:"kind"`
	Animal        *uuid.UUID `json:"animal_id,omitempty"`
	Horse         *uuid.UUID `json:"horse_id,omitempty"`
	SameMount     *bool      `json:"same_mount,omitempty"`
	Uninterrupted *bool      `json:"uninterrupted_stationary_rest,omitempty"`
}

func (d MountDeclaration) Validate() error {
	if d.Event == uuid.Nil || d.Actor == uuid.Nil || d.Location == uuid.Nil || d.Revision == "" {
		return fmt.Errorf("Choose current actor, scene, revision and event.")
	}
	switch d.Kind {
	case "bind":
		if d.Animal == nil || *d.Animal == uuid.Nil || d.Horse == nil || *d.Horse == uuid.Nil || d.SameMount == nil || !*d.SameMount || d.Uninterrupted != nil {
			return fmt.Errorf("Explicitly confirm both actual records name the same mount.")
		}
	case "rest":
		if d.Animal != nil || d.Horse != nil || d.SameMount != nil || d.Uninterrupted == nil || !*d.Uninterrupted {
			return fmt.Errorf("Confirm a full uninterrupted stationary Short Rest for the bound mount.")
		}
	default:
		return fmt.Errorf("Choose bind or rest.")
	}
	return nil
}
func (d MountDeclaration) Hash() string {
	raw, _ := json.Marshal(d)
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

type MountBinding struct {
	ID       uuid.UUID  `json:"id"`
	Actor    uuid.UUID  `json:"actor_id"`
	Animal   uuid.UUID  `json:"animal_id"`
	Horse    uuid.UUID  `json:"horse_id"`
	Revision uuid.UUID  `json:"revision"`
	BoundAt  int        `json:"bound_at"`
	RestID   *uuid.UUID `json:"last_rest_id,omitempty"`
	RestEnd  *int       `json:"last_rest_end,omitempty"`
}
type MountChoiceView struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}
type MountPlan struct {
	RestVerified bool              `json:"rest_verified"`
	Revision     string            `json:"revision"`
	Animals      []MountChoiceView `json:"animals"`
	Horses       []MountChoiceView `json:"horses"`
	Binding      *MountBinding     `json:"binding,omitempty"`
	CanRest      bool              `json:"can_rest"`
	Now          int               `json:"-"`
}
type MountReceipt struct {
	Event      uuid.UUID    `json:"event_id"`
	Kind       string       `json:"kind"`
	Binding    MountBinding `json:"binding"`
	TimeBefore int          `json:"time_before"`
	TimeAfter  int          `json:"time_after"`
	SourceIDs  []string     `json:"source_ids"`
	Reason     string       `json:"reason"`
}

func ReadTravelMountBinding(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, lock bool) (*MountBinding, error) {
	q := `SELECT id,actor_id,animal_id,horse_id,revision,bound_at,last_rest_id,last_rest_end FROM srd521_travel_mount_bindings WHERE campaign_id=$1 AND actor_id=$2`
	if lock {
		q += " FOR UPDATE"
	}
	b := &MountBinding{}
	err := db.QueryRow(ctx, q, campaign, actor).Scan(&b.ID, &b.Actor, &b.Animal, &b.Horse, &b.Revision, &b.BoundAt, &b.RestID, &b.RestEnd)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return b, err
}

// A rest is current, not a claim about an absent mount's past. Require an
// actual saved campaign clock and reject crossing dawn/day here rather than
// omitting other owners' midnight or recharging events.
func MountClock(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, lock bool) (int, error) {
	q := `SELECT day,hour,minute,second FROM campaign_time WHERE campaign_id=$1`
	if lock {
		q += " FOR UPDATE"
	}
	var d, h, m, s int
	if err := db.QueryRow(ctx, q, campaign).Scan(&d, &h, &m, &s); err != nil {
		return 0, err
	}
	if d < 1 || d > 24800 || h < 0 || h > 23 || m < 0 || m > 59 || s < 0 || s > 59 {
		return 0, fmt.Errorf("Invalid actual campaign clock.")
	}
	return (d-1)*86400 + h*3600 + m*60 + s, nil
}
func MountRestBoundary(now int) bool {
	return now%86400+MountRestSeconds < 86400 && len(srd521.DawnEvents(now, now+MountRestSeconds)) == 0
}
func PrepareTravelMountPlan(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, enc *combat.Encounter, lock bool) (*MountPlan, error) {
	if c.Status != domain.CampaignStatusActive || pc.Status != "active" || pc.HP <= 0 || pc.CurrentLocationID == nil || enc != nil && enc.Status == "active" {
		return nil, nil
	}
	size := srd521.CharacterSize(pc.Stats)
	if size != "small" && size != "medium" {
		return nil, nil
	}
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err != nil || conditions.IsIncapacitated() || conditions.Effects().SpeedZero || conditions.IsProne() {
		return nil, nil
	}
	now, err := MountClock(ctx, db, c.ID, lock)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if srd521.CurrentSize(pc.Stats, now) != size {
		return nil, nil
	}
	rider, err := resizedNow(ctx, db, c.ID, pc.ID, size, now)
	if err != nil {
		return nil, err
	}
	party, err := ReadTravelParty(ctx, db, c.ID, lock)
	if err != nil {
		return nil, err
	}
	if party == nil || party.Location != *pc.CurrentLocationID || !slices.Contains(party.Members, pc.ID) {
		return nil, nil
	}
	binding, err := ReadTravelMountBinding(ctx, db, c.ID, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	all, err := ReadTransports(ctx, db, c.ID, lock)
	if err != nil {
		return nil, err
	}
	rowID, _, err := srd521.TransportRow(srd521.TransportAnimal, "horse-riding")
	if err != nil {
		return nil, err
	}
	targets, err := readMartialTargets(ctx, db, c, pc, lock)
	if err != nil {
		return nil, err
	}
	p := &MountPlan{Animals: []MountChoiceView{}, Horses: []MountChoiceView{}, Binding: binding, Now: now}
	facts := []any{pc, party, binding, now}
	for _, a := range all {
		if a.Kind != srd521.TransportAnimal || a.RowID != rowID || !a.OwnedBy(pc.ID) || TransportInUse(all, a) != "" {
			continue
		}
		var taken bool
		if err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM srd521_travel_mount_bindings WHERE animal_id=$1 AND actor_id<>$2)`, a.ID, pc.ID).Scan(&taken); err != nil {
			return nil, err
		}
		if taken {
			continue
		}
		p.Animals = append(p.Animals, MountChoiceView{a.ID, a.Title()})
		facts = append(facts, a)
	}
	for _, h := range targets {
		if h.Horse == nil || !h.Ally || h.HP != h.Horse.Form.HP || h.Space.Validate() != nil || h.Space.LineOfSight == nil || !*h.Space.LineOfSight || h.Space.Cover == "total" {
			continue
		}
		eligibility := srd521.MountEligibility{RiderSize: size, MountSize: h.Horse.Form.Size, Willing: h.Horse.Willing, AppropriateAnatomy: h.Horse.Anatomy, DistanceFeet: h.Space.DistanceFeet}
		if _, err := eligibility.RidingHorse(h.Horse.Form); err != nil {
			continue
		}
		if horse, err := resizedNow(ctx, db, c.ID, h.ID, h.Horse.Form.Size, now); err != nil {
			return nil, err
		} else if srd521.SizeRank(horse) <= srd521.SizeRank(rider) {
			continue
		}
		var taken bool
		var stats, properties []byte
		if err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM srd521_travel_mount_bindings WHERE horse_id=$1 AND actor_id<>$2),stats,properties FROM npcs WHERE id=$1 AND campaign_id=$3`, h.ID, pc.ID, c.ID).Scan(&taken, &stats, &properties); err != nil {
			return nil, err
		}
		if taken || string(stats) != "{}" || !exactFieldsWith(properties, []string{"srd521_target"}, "srd521_wisdom_save", "srd521_physical_saves", "srd521_spell_target", "srd521_spell_defense") {
			continue
		}
		p.Horses = append(p.Horses, MountChoiceView{h.ID, h.Name})
		facts = append(facts, h)
	}
	if binding != nil {
		if binding.BoundAt > now || binding.RestEnd != nil && *binding.RestEnd > now {
			return nil, nil
		}
		if binding.RestID != nil {
			verified, err := VerifyTravelMountRest(ctx, db, c.ID, pc.ID, binding)
			if err != nil {
				return nil, err
			}
			if !verified {
				return nil, nil
			}
			p.RestVerified = true
		}
		if !slices.ContainsFunc(p.Animals, func(x MountChoiceView) bool { return x.ID == binding.Animal }) || !slices.ContainsFunc(p.Horses, func(x MountChoiceView) bool { return x.ID == binding.Horse }) {
			return nil, nil
		}
		p.CanRest = MountRestBoundary(now)
	} else if len(p.Animals) == 0 || len(p.Horses) == 0 {
		return nil, nil
	}
	raw, err := json.Marshal(facts)
	if err != nil {
		return nil, err
	}
	p.Revision = fmt.Sprintf("travel-mount-v1:%x", sha256.Sum256(raw))
	return p, nil
}

// VerifyTravelMountRest binds the actual elapsed rest to its saved event and
// public chronological owner proof. No rest is inferred from the clock alone.
func VerifyTravelMountRest(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, b *MountBinding) (bool, error) {
	if b == nil || b.Actor != actor || b.RestID == nil || b.RestEnd == nil {
		return false, nil
	}
	var raw []byte
	err := db.QueryRow(ctx, `SELECT receipt FROM srd521_travel_mount_events WHERE event_id=$1 AND campaign_id=$2 AND actor_id=$3`, *b.RestID, campaign, actor).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var r MountReceipt
	if json.Unmarshal(raw, &r) != nil || r.Event != *b.RestID || r.Kind != "rest" || r.Binding.ID != b.ID || r.Binding.Actor != actor || r.Binding.Horse != b.Horse || r.Binding.Animal != b.Animal || r.Binding.Revision != b.Revision || r.TimeAfter != *b.RestEnd || r.TimeAfter-r.TimeBefore != MountRestSeconds || r.TimeBefore < b.BoundAt {
		return false, nil
	}
	var spent bool
	if err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM srd521_travel_mount_events WHERE campaign_id=$1 AND receipt->>'kind'='mounted-use' AND receipt->>'spent_rest_id'=$2)`, campaign, r.Event.String()).Scan(&spent); err != nil {
		return false, err
	}
	if spent {
		return false, nil
	}
	var exists bool
	err = db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM session_logs WHERE campaign_id=$1 AND input_type='meta' AND tool_calls->0->>'Tool'=$2 AND tool_calls->0->'Arguments'->>'event_id'=$3 AND tool_calls->0->'Arguments'->>'kind'='rest' AND tool_calls->0->'Arguments'->>'time_before'=$4 AND tool_calls->0->'Arguments'->>'time_after'=$5)`, campaign, TravelMountTool, r.Event.String(), fmt.Sprint(r.TimeBefore), fmt.Sprint(r.TimeAfter)).Scan(&exists)
	return exists, err
}
