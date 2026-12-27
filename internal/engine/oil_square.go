package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) DeclareOilSquare(ctx context.Context, campaign, owner uuid.UUID, r game.OilSquareRuling) error {
	if owner == uuid.Nil {
		return ErrRulingNotFound
	}
	if r.RulingID != uuid.Nil {
		return RulingRefusal{Reason: "Oil square ruling ID is server owned."}
	}
	if err := r.Validate(); err != nil {
		return RulingRefusal{Reason: err.Error()}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, r.Actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	enc, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil {
		return err
	}
	if c.Status != domain.CampaignStatusActive || pc.Status != "active" || game.OilSquareRevision(pc, enc) != r.Revision || r.Revision == "" {
		return RulingRefusal{Reason: "Refresh the current Oil square encounter before ruling.", Conflict: true}
	}
	r.Revision = game.OilSquarePose(pc, enc)
	if !r.Matches(pc, enc) {
		return RulingRefusal{Reason: "Choose the actual current square and known encounter members."}
	}
	r.RulingID = uuid.New()
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_oil_square_ruling}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, raw, pc.ID, campaign)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrRulingNotFound
	}
	// Keep raw position/membership/revision in server state, not generic history.
	return recordRuling(ctx, tx, campaign, "gm_oil_square", map[string]any{"receipt_id": r.RulingID, "fingerprint": game.OilSquareRulingFingerprint(&r)}, "GM confirmed a known level Oil square and its creature membership.")
}
func confirmOilSquare(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, a *game.StoredAction, req PreparedAction) (*srd521.ItemReceipt, error) {
	p := a.Item.OilSquare
	e := a.Encounter
	if !activeEncounter(e) {
		return nil, ErrActionRefresh
	}
	r := &srd521.ItemReceipt{RulesVersion: "srd-5.2.1", Kind: srd521.ItemUse, ItemID: p.Item.String(), TimeBefore: a.Clock, TimeAfter: a.Clock, SourceIDs: []string{srd521.OilSquareSource}, OilSquare: &srd521.OilSquareReceipt{}}
	if p.Ignite {
		o := e.OilSquare
		if o == nil || o.Ignited || p.Ruling.Square == nil || *p.Ruling.Square != o.ID || o.LastRuling != p.Ruling.RulingID {
			return nil, ErrActionRefresh
		}
		o.Ignited = true
		o.EndsRound = e.Round + srd521.OilSquareBurnRounds
		o.EndsOwner = e.Active().ID
		r.Item = "Tinderbox"
		r.Action = "bonus"
		r.SourceIDs = append(r.SourceIDs, srd521.EquipmentIdentityForSlug("tinderbox"))
		r.OilSquare.Ignited = true
		r.OilSquare.EndsRound = o.EndsRound
		r.Reason = "The carried Tinderbox lights the exposed Oil square as a Bonus Action; it burns through the end of this turn two rounds later."
		return r, nil
	}
	if e.OilSquare != nil || p.Ruling.Square != nil {
		return nil, ErrActionRefresh
	}
	tag, err := tx.Exec(ctx, `UPDATE items SET quantity=quantity-1,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=$4 AND NOT equipped AND properties=$5::jsonb`, p.Item, campaign, pc.ID, p.Quantity, p.Properties)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, ErrActionRefresh
	}
	e.OilSquare = &combat.OilSquare{ID: p.Ruling.RulingID, Location: p.Ruling.Location, Owner: pc.ID, LastRuling: p.Ruling.RulingID, Members: slices.Clone(p.Ruling.Members)}
	r.Item = "Oil"
	r.Action = "utilize"
	r.OilSquare.Poured = true
	r.OilSquare.QuantityBefore = p.Quantity
	r.OilSquare.QuantityAfter = p.Quantity - 1
	r.Reason = "One flask of Oil covers the actual ruled level 5-foot square. It is not lit yet."
	return r, nil
}
func (e *Engine) PreviewOilSquare(ctx context.Context, campaign, item uuid.UUID, ignite bool) (*game.ActionPreview, error) {
	entry := item.String() + srd521.OilSquarePour
	if ignite {
		entry = item.String() + srd521.OilSquareIgnite
	}
	a, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: srd521.ItemUse, EntryID: entry})
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, ErrActionRefresh
	}
	return a.Preview, nil
}
func (r *emanationRun) syncOilSquare(ctx context.Context, e *combat.Encounter) error {
	if !activeEncounter(e) || e.OilSquare == nil {
		return nil
	}
	o := e.OilSquare
	weather, err := game.ReadScenePrecipitation(ctx, r.tx, r.campaignID, &o.Location)
	if err != nil {
		return err
	}
	if o.Ignited && weather != nil && weather.Mode == srd521.HeavyRain {
		e.OilSquare = nil
		r.areaNotes = append(r.areaNotes, "Heavy rain extinguishes the exposed burning Oil.")
		return nil
	}
	pending := r.oilMembership
	if pending == nil || pending.RulingID == o.LastRuling {
		return nil
	}
	if pending.Square == nil || *pending.Square != o.ID || pending.Location != o.Location {
		return ErrActionRefresh
	}
	members := pending.Members
	entered := o.Entered(members)
	o.LastRuling = pending.RulingID
	r.oilMembership = nil
	for _, id := range entered {
		if err := r.oilDamage(ctx, e, id, "enters"); err != nil {
			return err
		}
		if !activeEncounter(e) {
			break
		}
	}
	return nil
}
func (r *emanationRun) oilDamage(ctx context.Context, e *combat.Encounter, id uuid.UUID, trigger string) error {
	if !activeEncounter(e) || !e.OilDamageDue(id) {
		return nil
	}
	actor := encounterActor(e, id)
	if actor == nil {
		return ErrActionRefresh
	}
	h, err := damageAreaTarget(ctx, r.tx, r.campaignID, id, actor.Player, []srd521.DamagePart{{Type: "fire", Amount: srd521.OilSquareFire}}, "oil-square", e, r.dice)
	if err != nil {
		return err
	}
	reason := fmt.Sprintf("%s takes %d Fire damage from burning Oil (%s).%s", actor.Name, h.Taken, trigger, h.Note)
	r.oilTicks = append(r.oilTicks, srd521.OilSquareDamageReceipt{Target: actor.Name, Trigger: trigger, Fire: srd521.OilSquareFire, Taken: h.Taken, Reason: reason, SourceIDs: []string{srd521.OilSquareSource}})
	return nil
}
func (r *emanationRun) oilTurnEnd(ctx context.Context, e *combat.Encounter) error {
	if !activeEncounter(e) || e.OilSquare == nil {
		return nil
	}
	ends := e.OilEndsHere()
	if err := r.oilDamage(ctx, e, e.Active().ID, "turn-end"); err != nil {
		return err
	}
	if ends {
		e.OilSquare = nil
		r.areaNotes = append(r.areaNotes, "The Oil fire ends at the end of its igniter's turn two rounds later.")
	}
	return nil
}
