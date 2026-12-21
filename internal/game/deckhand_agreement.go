package game

import (
	"context"
	"errors"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const deckhandDaySeconds = 86400

var ErrDeckhandUnavailable = errors.New("work agreement unavailable")

// DeckhandOffer is a private exact GM-attested commitment, not evidence of
// boarding, assignment to a vessel or qualification for a crew slot.
type DeckhandOffer struct {
	NPC                uuid.UUID `json:"npc_id"`
	Scene              uuid.UUID `json:"location_id"`
	NPCRevision        time.Time `json:"npc_revision"`
	PayerRevision      time.Time `json:"payer_revision"`
	OfferDay           int       `json:"offer_day"`
	RateCP             int64     `json:"rate_cp"`
	Role               string    `json:"role"`
	AcceptedByNPC      bool      `json:"accepted_by_npc"`
	NavalSkillVerified bool      `json:"naval_skill_verified"`
}

type PaidDeckhandAgreement struct {
	DeckhandOffer
	ChargeID uuid.UUID `json:"charge_id"`
	StartsAt int       `json:"starts_at"`
	EndsAt   int       `json:"ends_at"`
}

func deckhandNPC(ctx context.Context, db statedb.DBTX, campaign, scene, npc uuid.UUID, lock bool) (time.Time, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE OF n"
	}
	var revision time.Time
	var props, stats []byte
	err := db.QueryRow(ctx, `SELECT n.updated_at,n.properties,n.stats FROM npcs n
 JOIN locations l ON l.id=n.location_id AND l.campaign_id=n.campaign_id
 WHERE n.campaign_id=$1 AND l.id=$2 AND n.id=$3 AND n.alive AND (n.hp IS NULL OR n.hp>0)
 AND EXISTS(SELECT 1 FROM session_logs h WHERE h.campaign_id=n.campaign_id AND n.id=ANY(h.npcs_involved))`+locking,
		campaign, scene, npc).Scan(&revision, &props, &stats)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (!faithDisclosedCreature(props) || !medicineHelperConscious(props) || !medicineHelperConscious(stats))) {
		return time.Time{}, ErrDeckhandUnavailable
	}
	return revision, err
}

func (o DeckhandOffer) price() (int64, error) {
	if o.Role != "deckhand" || !o.AcceptedByNPC || !o.NavalSkillVerified || o.NPC == uuid.Nil || o.Scene == uuid.Nil {
		return 0, ErrDeckhandUnavailable
	}
	return srd521.HirelingPrice("skilled", true, 1, o.RateCP)
}

// BindDeckhandOffer seals the revisions and day that the owner's named
// declaration vouches for; the payer must separately accept by payment.
func BindDeckhandOffer(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, o DeckhandOffer) (ChargeFacts, error) {
	price, err := o.price()
	if err != nil || !deckhandPayer(c.ID, c.CreatedBy, c.Status, pc, o.Scene) {
		return ChargeFacts{}, ErrDeckhandUnavailable
	}
	o.NPCRevision, err = deckhandNPC(ctx, db, c.ID, o.Scene, o.NPC, true)
	if err != nil {
		return ChargeFacts{}, err
	}
	now, err := ReadSpellClock(ctx, db, c.ID)
	if err != nil {
		return ChargeFacts{}, err
	}
	o.PayerRevision = pc.UpdatedAt
	o.OfferDay = now/deckhandDaySeconds + 1
	return ChargeFacts{PriceCP: price, Label: "GM work agreement", Deckhand: &o}, nil
}

func deckhandPayer(campaign, owner uuid.UUID, status domain.CampaignStatus, pc domain.PlayerCharacter, scene uuid.UUID) bool {
	return status == domain.CampaignStatusActive && owner != uuid.Nil && pc.CampaignID == campaign && pc.UserID == owner &&
		pc.Status == "active" && pc.HP > 0 && pc.CurrentLocationID != nil && *pc.CurrentLocationID == scene
}

func preparePaidDeckhand(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, record EconomyRecord, facts ChargeFacts, lock bool) (*PaidDeckhandAgreement, error) {
	o := facts.Deckhand
	if o == nil || facts.Service != nil || record.CharacterID == nil || *record.CharacterID != pc.ID ||
		!deckhandPayer(c.ID, c.CreatedBy, c.Status, pc, o.Scene) || !pc.UpdatedAt.Equal(o.PayerRevision) || facts.Label != "GM work agreement" {
		return nil, ErrDeckhandUnavailable
	}
	price, err := o.price()
	if err != nil || price != facts.PriceCP {
		return nil, ErrDeckhandUnavailable
	}
	rev, err := deckhandNPC(ctx, db, c.ID, o.Scene, o.NPC, lock)
	if err != nil {
		return nil, err
	}
	now, err := ReadSpellClock(ctx, db, c.ID)
	if err != nil {
		return nil, err
	}
	if !rev.Equal(o.NPCRevision) || now/deckhandDaySeconds+1 != o.OfferDay {
		return nil, ErrDeckhandUnavailable
	}
	var overlaps bool
	err = db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM srd521_coin_receipts
 WHERE campaign_id=$1 AND operands->'deckhand_agreement'->>'npc_id'=$2
 AND (operands->'deckhand_agreement'->>'ends_at')::bigint>$3
 AND (operands->'deckhand_agreement'->>'starts_at')::bigint<$4)`, c.ID, o.NPC.String(), now, now+deckhandDaySeconds).Scan(&overlaps)
	if err != nil {
		return nil, err
	}
	if overlaps {
		return nil, ErrDeckhandUnavailable
	}
	return &PaidDeckhandAgreement{DeckhandOffer: *o, ChargeID: record.ID, StartsAt: now, EndsAt: now + deckhandDaySeconds}, nil
}
