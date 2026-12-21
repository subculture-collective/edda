package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// The GM rulings behind coin actions. Each opens one record; the player's
// confirmed action uses it up, or the GM withdraws it. The public history names
// only that a ruling of that kind was made, never its price, value or payer.

func insertEconomyRecord(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, characterID *uuid.UUID, kind, subject string, facts any) (*game.EconomyRecord, error) {
	encoded, err := json.Marshal(facts)
	if err != nil {
		return nil, err
	}
	record := &game.EconomyRecord{Kind: kind, CharacterID: characterID, Subject: subject, Status: "open", Facts: encoded}
	if err := tx.QueryRow(ctx, `INSERT INTO srd521_economy_records(campaign_id,character_id,kind,subject,facts) VALUES($1,$2,$3,$4,$5) RETURNING id`, campaignID, characterID, kind, subject, encoded).Scan(&record.ID); err != nil {
		return nil, err
	}
	return record, nil
}

var economyRulingText = map[string]string{
	game.RecordCharge:          "a coin charge",
	game.RecordOffer:           "a trade offer",
	game.RecordValuable:        "a valuable",
	game.RecordLifestylePeriod: "a lifestyle period",
	game.RecordInclusionMark:   "an included purchase",
	game.RecordMagicPolicy:     "a magic-item trade policy",
}

func conflict(reason string) error { return RulingRefusal{Reason: reason, Conflict: true} }

// openEconomyRecord runs check under the ruling lock, then saves the record and
// its history line. check returns the record's character, subject and facts.
func (e *Engine) openEconomyRecord(ctx context.Context, campaignID, ownerID uuid.UUID, kind string, check func(pgx.Tx) (*uuid.UUID, string, any, error)) (*game.EconomyRecord, error) {
	tx, done, err := e.beginRuling(ctx, campaignID, ownerID)
	if err != nil {
		return nil, err
	}
	defer done()
	characterID, subject, facts, err := check(tx)
	if err != nil {
		return nil, err
	}
	var open bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM srd521_economy_records WHERE campaign_id=$1 AND kind=$2 AND subject=$3 AND character_id IS NOT DISTINCT FROM $4 AND status='open')`, campaignID, kind, subject, characterID).Scan(&open); err != nil {
		return nil, err
	}
	if open {
		return nil, conflict("That record is already open; withdraw it first.")
	}
	record, err := insertEconomyRecord(ctx, tx, campaignID, characterID, kind, subject, facts)
	if err != nil {
		return nil, err
	}
	text := fmt.Sprintf("GM ruling: opened %s.", economyRulingText[kind])
	if err := recordRuling(ctx, tx, campaignID, "gm_economy", map[string]string{"kind": kind, "change": "opened"}, text); err != nil {
		return nil, err
	}
	return record, nil
}

// rulingCharacter requires an active character of this campaign.
func rulingCharacter(ctx context.Context, tx pgx.Tx, campaignID, ownerID, actorID uuid.UUID) error {
	_, pc, err := game.ReadActionSnapshot(ctx, tx, campaignID, actorID, ownerID, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err == nil && pc.Status != "active" {
		return conflict("Only an active character can take part.")
	}
	return err
}

// OpenCharge records one exact price the character is asked to pay.
func (e *Engine) OpenCharge(ctx context.Context, campaignID, ownerID, actorID uuid.UUID, facts game.ChargeFacts) (*game.EconomyRecord, error) {
	return e.openEconomyRecord(ctx, campaignID, ownerID, game.RecordCharge, func(tx pgx.Tx) (*uuid.UUID, string, any, error) {
		if facts.Deckhand != nil {
			return nil, "", nil, RulingRefusal{Reason: "use the named work agreement control"}
		}
		if facts.Service != nil {
			if facts.PriceCP != 0 || facts.Label != "" || facts.Service.LocationID == uuid.Nil {
				return nil, "", nil, RulingRefusal{Reason: "supply only service terms"}
			}
			if err := rulingCharacter(ctx, tx, campaignID, ownerID, actorID); err != nil {
				return nil, "", nil, err
			}
			var here bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM player_characters p JOIN locations l ON l.id=p.current_location_id AND l.campaign_id=p.campaign_id WHERE p.id=$1 AND p.campaign_id=$2 AND l.id=$3)`, actorID, campaignID, facts.Service.LocationID).Scan(&here); err != nil {
				return nil, "", nil, err
			}
			if !here {
				return nil, "", nil, ErrRulingNotFound
			}
			quote, err := game.QuoteService(ctx, tx, campaignID, *facts.Service)
			if err != nil {
				return nil, "", nil, RulingRefusal{Reason: "invalid or unavailable service offer"}
			}
			return &actorID, "", quote, nil
		}
		if err := facts.Validate(); err != nil {
			return nil, "", nil, RulingRefusal{Reason: err.Error()}
		}
		return &actorID, "", facts, rulingCharacter(ctx, tx, campaignID, ownerID, actorID)
	})
}

// OpenMagicPolicy lets magic items be bought and sold in the campaign. It is
// off until the GM turns it on, and withdrawing the record turns it off again.
// It sets no price.
func (e *Engine) OpenMagicPolicy(ctx context.Context, campaignID, ownerID uuid.UUID) (*game.EconomyRecord, error) {
	return e.openEconomyRecord(ctx, campaignID, ownerID, game.RecordMagicPolicy, func(pgx.Tx) (*uuid.UUID, string, any, error) {
		return nil, "", struct{}{}, nil
	})
}

// OpenOffer records that someone at a location will sell, or buy, one item
// identity. A magic item needs the GM's policy and the GM's own price, and the
// returned record carries the rarity guide for the GM.
func (e *Engine) OpenOffer(ctx context.Context, campaignID, ownerID uuid.UUID, facts game.OfferFacts) (*game.EconomyRecord, error) {
	var guide *srd521.MagicValueGuide
	record, err := e.openEconomyRecord(ctx, campaignID, ownerID, game.RecordOffer, func(tx pgx.Tx) (*uuid.UUID, string, any, error) {
		if facts.Direction != srd521.OfferSells && facts.Direction != srd521.OfferBuys {
			return nil, "", nil, RulingRefusal{Reason: "direction must be sells or buys"}
		}
		var here bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM locations WHERE id=$1 AND campaign_id=$2)`, facts.LocationID, campaignID).Scan(&here); err != nil {
			return nil, "", nil, err
		}
		if !here {
			return nil, "", nil, ErrRulingNotFound
		}
		subject := facts.LocationID.String() + "|" + facts.Direction + "|" + facts.Identity
		_, magicErr := srd521.MagicListingFor(facts.Identity)
		if magicErr == nil {
			policies, err := game.OpenRecords(ctx, tx, campaignID, game.RecordMagicPolicy, true)
			if err != nil {
				return nil, "", nil, err
			}
			if len(policies) == 0 {
				return nil, "", nil, conflict("Turn the magic-item trade policy on before offering a magic item.")
			}
			if facts.PriceCP <= 0 || facts.PriceCP > srd521.MaxCoinPriceCP {
				return nil, "", nil, RulingRefusal{Reason: "A magic-item offer needs your price_cp, a positive whole number of Copper Pieces. No rarity value is applied for you."}
			}
			found, err := srd521.MagicGuide(facts.Identity, facts.Base)
			if err != nil {
				return nil, "", nil, RulingRefusal{Reason: err.Error()}
			}
			guide = &found
			if facts.Base != "" {
				subject += "|" + facts.Base
			}
			return nil, subject, facts, nil
		}
		if !errors.Is(magicErr, srd521.ErrNoMagicListing) {
			return nil, "", nil, magicErr
		}
		if facts.PriceCP != 0 || facts.Base != "" {
			return nil, "", nil, RulingRefusal{Reason: "Only a magic-item offer takes price_cp or base."}
		}
		if id, ok := game.ValuableRecordID(facts.Identity); ok {
			valuables, err := game.OpenRecords(ctx, tx, campaignID, game.RecordValuable, true)
			if err != nil {
				return nil, "", nil, err
			}
			found := false
			for _, v := range valuables {
				found = found || v.ID == id
			}
			if !found {
				return nil, "", nil, ErrRulingNotFound
			}
			if facts.Direction != srd521.OfferBuys {
				return nil, "", nil, RulingRefusal{Reason: "A recorded valuable can only be offered a buyer."}
			}
		} else if _, err := srd521.EquipmentListingFor(facts.Identity); errors.Is(err, srd521.ErrNoEquipmentListing) {
			return nil, "", nil, RulingRefusal{Reason: err.Error()}
		} else if err != nil {
			return nil, "", nil, err
		}
		return nil, subject, facts, nil
	})
	if err != nil {
		return nil, err
	}
	record.Guide = guide
	return record, nil
}

// OpenValuable records one owned object as a trade good, gem or art object with
// its value.
func (e *Engine) OpenValuable(ctx context.Context, campaignID, ownerID, actorID uuid.UUID, facts game.ValuableFacts) (*game.EconomyRecord, error) {
	return e.openEconomyRecord(ctx, campaignID, ownerID, game.RecordValuable, func(tx pgx.Tx) (*uuid.UUID, string, any, error) {
		switch {
		case facts.Class != srd521.ValuableTradeGood && facts.Class != srd521.ValuableGem && facts.Class != srd521.ValuableArtObject:
			return nil, "", nil, RulingRefusal{Reason: "class must be trade-good, gem or art-object"}
		case facts.ValueCP <= 0 || facts.ValueCP > srd521.MaxCoinPriceCP:
			return nil, "", nil, RulingRefusal{Reason: "value_cp must be a positive whole number of Copper Pieces"}
		}
		if err := rulingCharacter(ctx, tx, campaignID, ownerID, actorID); err != nil {
			return nil, "", nil, err
		}
		var properties []byte
		var quantity int
		err := tx.QueryRow(ctx, `SELECT properties,quantity FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 FOR UPDATE`, facts.ItemID, campaignID, actorID).Scan(&properties, &quantity)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, "", nil, ErrRulingNotFound
		}
		if err != nil {
			return nil, "", nil, err
		}
		identity := game.ReadItemIdentity(properties)
		if quantity != 1 || identity.Unreadable || identity.Equipment || identity.CoinRecord {
			return nil, "", nil, conflict("A valuable is one object that is not SRD Equipment or the coin record.")
		}
		return &actorID, facts.ItemID.String(), facts, nil
	})
}

// OpenLifestylePeriod records the campaign's current week or month. No clock
// advances or ends it.
func (e *Engine) OpenLifestylePeriod(ctx context.Context, campaignID, ownerID uuid.UUID, facts game.LifestylePeriodFacts) (*game.EconomyRecord, error) {
	return e.openEconomyRecord(ctx, campaignID, ownerID, game.RecordLifestylePeriod, func(pgx.Tx) (*uuid.UUID, string, any, error) {
		if err := facts.Validate(); err != nil {
			return nil, "", nil, RulingRefusal{Reason: err.Error()}
		}
		return nil, "", facts, nil
	})
}

// MarkInclusion marks one Inn Stay per Day or Meal purchase as part of the
// character's recorded lifestyle in the open period.
func (e *Engine) MarkInclusion(ctx context.Context, campaignID, ownerID, actorID uuid.UUID, row string) (*game.EconomyRecord, error) {
	return e.openEconomyRecord(ctx, campaignID, ownerID, game.RecordInclusionMark, func(tx pgx.Tx) (*uuid.UUID, string, any, error) {
		if provision, ok := srd521.ProvisionNamed(row); !ok || !provision.Inclusion {
			return nil, "", nil, RulingRefusal{Reason: "Only an Inn Stay per Day or a Meal row can be marked as included."}
		}
		if err := rulingCharacter(ctx, tx, campaignID, ownerID, actorID); err != nil {
			return nil, "", nil, err
		}
		state, err := game.ReadLifestyle(ctx, tx, campaignID, actorID, true)
		if err != nil {
			return nil, "", nil, err
		}
		if state == nil || state.Choice == nil {
			return nil, "", nil, conflict("The character has no recorded lifestyle for an open period.")
		}
		return &actorID, row, game.InclusionMarkFacts{PeriodID: state.Period.ID, Row: row}, nil
	})
}

// WithdrawEconomyRecord withdraws one open GM record. Withdrawing a lifestyle
// period closes it and its unused marks; withdrawing a valuable also withdraws
// its offers. A recorded lifestyle choice is never withdrawn: the source states
// no refund.
func (e *Engine) WithdrawEconomyRecord(ctx context.Context, campaignID, ownerID, recordID uuid.UUID) error {
	tx, done, err := e.beginRuling(ctx, campaignID, ownerID)
	if err != nil {
		return err
	}
	defer done()
	var kind, status string
	err = tx.QueryRow(ctx, `SELECT kind,status FROM srd521_economy_records WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, recordID, campaignID).Scan(&kind, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	if kind == game.RecordLifestyleChoice {
		return conflict("A recorded lifestyle is not withdrawn or refunded.")
	}
	if status != "open" {
		return conflict("That record is no longer open.")
	}
	if _, err := tx.Exec(ctx, `UPDATE srd521_economy_records SET status='withdrawn',updated_at=clock_timestamp() WHERE campaign_id=$1 AND status='open' AND (id=$2 OR (kind=$3 AND facts->>'period_id'=$4) OR (kind=$5 AND facts->>'identity'=$6))`,
		campaignID, recordID, game.RecordInclusionMark, recordID.String(), game.RecordOffer, game.ValuableIdentity(recordID)); err != nil {
		return err
	}
	text := fmt.Sprintf("GM ruling: withdrew %s.", economyRulingText[kind])
	return recordRuling(ctx, tx, campaignID, "gm_economy", map[string]string{"kind": kind, "change": "withdrawn"}, text)
}

// PreviewCoinAction prepares one coin action of the acting character for the
// TUI. A coin payment with no entry names the open charge. Preparation
// never writes.
func (e *Engine) PreviewCoinAction(ctx context.Context, campaignID uuid.UUID, intent game.ActionIntent) (*game.ActionPreview, error) {
	if e.baseDB == nil || !srd521.IsEconomy(intent.Kind) {
		return nil, ErrActionRefresh
	}
	c, pc, err := e.actingSnapshot(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	intent.ActorID = pc.ID
	if intent.Kind == srd521.CoinPayment && intent.EntryID == "" {
		state, err := game.ReadSheetEconomy(ctx, e.baseDB, campaignID, pc)
		if err != nil {
			return nil, err
		}
		if state.Charge != nil {
			intent.EntryID = state.Charge.ID
		}
	}
	prepared, err := game.PrepareStoredAction(ctx, e.baseDB, c, pc, intent, false)
	if err != nil {
		return nil, err
	}
	return prepared.Preview, nil
}

// CoinState reads the acting character's coin state for the TUI.
func (e *Engine) CoinState(ctx context.Context, campaignID uuid.UUID) (*srd521.SheetEconomy, error) {
	if e.baseDB == nil {
		return nil, ErrActionRefresh
	}
	_, pc, err := e.actingSnapshot(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	return game.ReadSheetEconomy(ctx, e.baseDB, campaignID, pc)
}

// SetSettlement records the current settlement class for one campaign scene.
func (e *Engine) SetSettlement(ctx context.Context, campaign, owner uuid.UUID, s game.Settlement) error {
	if s.LocationID == uuid.Nil || (s.Class != "village" && s.Class != "town" && s.Class != "city") {
		return RulingRefusal{Reason: "invalid settlement"}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM locations WHERE campaign_id=$1 AND id=$2)`, campaign, s.LocationID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrRulingNotFound
	}
	return recordRuling(ctx, tx, campaign, game.SettlementTool, s, "The GM recorded a settlement.")
}
