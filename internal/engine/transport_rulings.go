package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// The GM rulings behind owned animals, drawn vehicles and vessels. Nothing
// else brings one into a campaign: no purchase, model tool or encounter does.

const gmTransportTool = "gm_transport"

// TransportDeclaration is one animal, drawn vehicle or vessel the GM declares.
// Name identifies the instance; Row names its table row. A vessel without an
// actor belongs to the party.
type TransportDeclaration struct {
	ActorID uuid.UUID `json:"actor_id"`
	Name    string    `json:"name"`
	Row     string    `json:"row"`
}

// VesselDamageDeclaration is one damage instance of one triggering event. Its
// EventID makes a retried declaration safe; no attacker is recorded.
type VesselDamageDeclaration struct {
	EventID uuid.UUID `json:"event_id"`
	srd521.VesselDamage
}

// VesselDamageReceipt is the saved result of one applied instance.
type VesselDamageReceipt struct {
	VesselID uuid.UUID `json:"vessel_id"`
	Row      string    `json:"row"`
	Name     string    `json:"name"`
	srd521.VesselDamage
	srd521.VesselDamageResult
	SourceIDs []string `json:"source_ids"`
}

// DeclaredBarding is the barding record a ruling gives a character.
type DeclaredBarding struct {
	ItemID uuid.UUID `json:"item_id"`
	srd521.Barding
}

const maxTransportName = 60

// DeclareTransport records one owned instance of a table row. A vessel starts
// at its row's full Hit Points with an unknown berth.
func (e *Engine) DeclareTransport(ctx context.Context, campaignID, ownerID uuid.UUID, kind string, d TransportDeclaration) (*game.Transport, error) {
	tx, done, err := e.beginRuling(ctx, campaignID, ownerID)
	if err != nil {
		return nil, err
	}
	defer done()
	identity, row, err := srd521.TransportRow(kind, d.Row)
	if err != nil {
		return nil, RulingRefusal{Reason: err.Error()}
	}
	name := strings.TrimSpace(d.Name)
	if name == "" || utf8.RuneCountInString(name) > maxTransportName || strings.IndexFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return nil, RulingRefusal{Reason: fmt.Sprintf("name must be 1 to %d printable characters", maxTransportName)}
	}
	transport := &game.Transport{Kind: kind, Identity: name, RowID: identity, Revision: 1}
	if d.ActorID != uuid.Nil {
		if err := rulingCharacter(ctx, tx, campaignID, ownerID, d.ActorID); err != nil {
			return nil, err
		}
		transport.CharacterID = &d.ActorID
	} else if kind != srd521.TransportVessel {
		return nil, RulingRefusal{Reason: "actor_id is required"}
	}
	if kind == srd521.TransportVessel {
		vessel, _ := srd521.VesselRowNamed(identity)
		transport.State.HitPoints = &vessel.HitPoints
	}
	var taken bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM srd521_transports WHERE campaign_id=$1 AND lower(identity)=lower($2) AND status='open')`, campaignID, name).Scan(&taken); err != nil {
		return nil, err
	}
	if taken {
		return nil, conflict("An animal or vehicle with that name is already declared.")
	}
	state, err := json.Marshal(transport.State)
	if err != nil {
		return nil, err
	}
	if err := tx.QueryRow(ctx, `INSERT INTO srd521_transports(campaign_id,character_id,kind,identity,row_id,state) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`, campaignID, transport.CharacterID, kind, name, identity, state).Scan(&transport.ID); err != nil {
		return nil, err
	}
	text := fmt.Sprintf("GM ruling: declared a %s.", row)
	if err := recordRuling(ctx, tx, campaignID, gmTransportTool, map[string]string{"change": "declared", "row": identity}, text); err != nil {
		return nil, err
	}
	return transport, nil
}

// rulingTransport locks the campaign's open instances and returns one.
func rulingTransport(ctx context.Context, tx pgx.Tx, campaignID, id uuid.UUID) ([]game.Transport, *game.Transport, error) {
	all, err := game.ReadTransports(ctx, tx, campaignID, true)
	if err != nil {
		return nil, nil, err
	}
	t := game.TransportByID(all, id)
	if t == nil {
		return nil, nil, ErrRulingNotFound
	}
	return all, t, nil
}

// WithdrawTransport removes a mistaken or lost instance. One that still
// carries, pulls or is hitched stays.
func (e *Engine) WithdrawTransport(ctx context.Context, campaignID, ownerID, id uuid.UUID) error {
	tx, done, err := e.beginRuling(ctx, campaignID, ownerID)
	if err != nil {
		return err
	}
	defer done()
	all, t, err := rulingTransport(ctx, tx, campaignID, id)
	if err != nil {
		return err
	}
	if reason := game.TransportInUse(all, *t); reason != "" {
		return conflict(reason)
	}
	if _, err := tx.Exec(ctx, `UPDATE srd521_transports SET status='withdrawn',revision=revision+1,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, id, campaignID); err != nil {
		return err
	}
	text := fmt.Sprintf("GM ruling: withdrew a %s.", t.RowName())
	return recordRuling(ctx, tx, campaignID, gmTransportTool, map[string]string{"change": "withdrawn", "row": t.RowID}, text)
}

// SetVesselBerth records whether a vessel is berthed and whether supplies and
// skilled labor are abundant there.
func (e *Engine) SetVesselBerth(ctx context.Context, campaignID, ownerID, vesselID uuid.UUID, berth game.VesselBerth) (*game.Transport, error) {
	tx, done, err := e.beginRuling(ctx, campaignID, ownerID)
	if err != nil {
		return nil, err
	}
	defer done()
	_, t, err := rulingTransport(ctx, tx, campaignID, vesselID)
	if err != nil {
		return nil, err
	}
	switch {
	case t.Kind != srd521.TransportVessel:
		return nil, RulingRefusal{Reason: "Only a vessel has a berth."}
	case berth.Abundant && !berth.Berthed:
		return nil, RulingRefusal{Reason: "Only a berthed vessel has abundant supplies and labor at hand."}
	}
	state := t.State
	state.Berth = &berth
	saved, err := game.SaveTransport(ctx, tx, campaignID, *t, state)
	if err != nil {
		return nil, err
	}
	if !saved {
		return nil, conflict("The vessel changed; try again.")
	}
	t.State, t.Revision = state, t.Revision+1
	where := "at sea"
	switch {
	case berth.Abundant:
		where = "berthed where supplies and skilled labor are abundant"
	case berth.Berthed:
		where = "berthed"
	}
	text := fmt.Sprintf("GM ruling: a %s is %s.", t.RowName(), where)
	if err := recordRuling(ctx, tx, campaignID, gmTransportTool, map[string]any{"change": "berth", "berthed": berth.Berthed, "abundant": berth.Abundant}, text); err != nil {
		return nil, err
	}
	return t, nil
}

// DamageVessel applies one already resolved damage instance to a vessel as
// part of declaring the event that dealt it. Repeating the same event returns
// the saved result without applying it again.
func (e *Engine) DamageVessel(ctx context.Context, campaignID, ownerID, vesselID uuid.UUID, d VesselDamageDeclaration) (*VesselDamageReceipt, error) {
	tx, done, err := e.beginRuling(ctx, campaignID, ownerID)
	if err != nil {
		return nil, err
	}
	defer done()
	if d.EventID == uuid.Nil {
		return nil, RulingRefusal{Reason: "event_id is required"}
	}
	request, err := json.Marshal(struct {
		VesselID uuid.UUID `json:"vessel_id"`
		VesselDamageDeclaration
	}{vesselID, d})
	if err != nil {
		return nil, err
	}
	var savedCampaign uuid.UUID
	var same bool
	var saved []byte
	err = tx.QueryRow(ctx, `SELECT campaign_id,request=$2::jsonb,receipt FROM srd521_vessel_damage WHERE event_id=$1`, d.EventID, request).Scan(&savedCampaign, &same, &saved)
	if err == nil {
		if savedCampaign != campaignID || !same {
			return nil, conflict("That event_id was already used for different damage.")
		}
		var receipt VesselDamageReceipt
		if err := json.Unmarshal(saved, &receipt); err != nil {
			return nil, err
		}
		return &receipt, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	_, t, err := rulingTransport(ctx, tx, campaignID, vesselID)
	if err != nil {
		return nil, err
	}
	row, ok := srd521.VesselRowNamed(t.RowID)
	if t.Kind != srd521.TransportVessel || !ok || t.State.HitPoints == nil {
		return nil, RulingRefusal{Reason: "Only a declared vessel takes this damage."}
	}
	result, err := srd521.ApplyVesselDamage(row, *t.State.HitPoints, d.VesselDamage)
	if err != nil {
		return nil, RulingRefusal{Reason: err.Error()}
	}
	state := t.State
	state.HitPoints = &result.After
	written, err := game.SaveTransport(ctx, tx, campaignID, *t, state)
	if err != nil {
		return nil, err
	}
	if !written {
		return nil, conflict("The vessel changed; try again.")
	}
	receipt := &VesselDamageReceipt{VesselID: vesselID, Row: row.Name, Name: t.Identity, VesselDamage: d.VesselDamage, VesselDamageResult: result, SourceIDs: []string{srd521.DamageThresholdSourceID, row.Identity}}
	encoded, err := json.Marshal(receipt)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO srd521_vessel_damage(event_id,campaign_id,vessel_id,request,receipt) VALUES($1,$2,$3,$4,$5)`, d.EventID, campaignID, vesselID, request, encoded); err != nil {
		return nil, err
	}
	text := fmt.Sprintf("GM ruling: %d %s damage to a %s. %s Hit Points %d to %d.", d.Amount, d.Type, row.Name, result.Reason, result.Before, result.After)
	if err := recordRuling(ctx, tx, campaignID, gmTransportTool, receipt.VesselDamageResult, text); err != nil {
		return nil, err
	}
	return receipt, nil
}

// DeclareBarding gives a character one barding record of an armor row. It
// states no purchase, and nothing can wear it: barding is only weighed and
// priced.
func (e *Engine) DeclareBarding(ctx context.Context, campaignID, ownerID, actorID uuid.UUID, armor string) (*DeclaredBarding, error) {
	tx, done, err := e.beginRuling(ctx, campaignID, ownerID)
	if err != nil {
		return nil, err
	}
	defer done()
	barding, err := srd521.BardingFor(armor)
	if errors.Is(err, srd521.ErrNoBarding) {
		return nil, RulingRefusal{Reason: err.Error()}
	}
	if err != nil {
		return nil, err
	}
	if err := rulingCharacter(ctx, tx, campaignID, ownerID, actorID); err != nil {
		return nil, err
	}
	properties, err := json.Marshal(map[string]any{"srd521_barding": barding.Armor, "srd521_acquisition": map[string]any{"kind": "gm-declared"}})
	if err != nil {
		return nil, err
	}
	declared := &DeclaredBarding{Barding: barding}
	if err := tx.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,quantity,properties) VALUES($1,$2,$3,'misc','common',false,1,$4) RETURNING id`, campaignID, actorID, barding.Name, properties).Scan(&declared.ItemID); err != nil {
		return nil, err
	}
	text := fmt.Sprintf("GM ruling: declared %s.", barding.Name)
	if err := recordRuling(ctx, tx, campaignID, gmTransportTool, map[string]string{"change": "barding", "armor": barding.Armor}, text); err != nil {
		return nil, err
	}
	return declared, nil
}
