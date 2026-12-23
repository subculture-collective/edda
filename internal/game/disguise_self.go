package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"slices"
	"strings"
)

func ValidateDisguiseRuling(ctx context.Context, db statedb.DBTX, campaign, owner, actor uuid.UUID, d srd521.DisguiseRuling, lock bool) bool {
	if !d.Valid() {
		return false
	}
	for _, id := range d.Observers {
		if id == actor {
			return false
		}
		var found bool
		if db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM player_characters WHERE id=$1 AND campaign_id=$2 AND user_id=$3 AND current_location_id=$4 AND status='active' AND hp>0)`, id, campaign, owner, d.Scene).Scan(&found) != nil || !found {
			return false
		}
	}
	for _, g := range d.Gear {
		if !disguiseGearOwned(ctx, db, campaign, actor, g.Item, lock) {
			return false
		}
	}
	return true
}
func disguiseGearOwned(ctx context.Context, db statedb.DBTX, campaign, actor, item uuid.UUID, lock bool) bool {
	q := `SELECT id FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND id=$3 AND quantity=1 AND item_type IN ('armor','weapon','gear','equipment','clothing','accessory','tool','misc') AND NOT jsonb_exists(properties,'srd521_gold')`
	if lock {
		q += " FOR UPDATE"
	}
	var found uuid.UUID
	if db.QueryRow(ctx, q, campaign, actor, item).Scan(&found) != nil || found != item {
		return false
	}
	transports, err := ReadTransports(ctx, db, campaign, lock)
	return err == nil && carrierOf(transports, item) == nil
}
func prepareDisguiseSelf(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, p *CohortPlan, lock bool) (string, error) {
	var d srd521.DisguiseRuling
	if pc.CurrentLocationID == nil || pc.UserID != campaign.CreatedBy || !readContact(pc.Stats, srd521.DisguiseRulingKey, &d) || d.Scene != *pc.CurrentLocationID || !ValidateDisguiseRuling(ctx, db, campaign.ID, pc.UserID, pc.ID, d, lock) {
		return "Disguise Self needs current witnessed actual body, matching apparent anatomy within one foot, current owned gear and authorized observers.", nil
	}
	// Reject an unsupported actual shape transformation: the witnessed body is the
	// ordinary actor, not an alternate Wild Shape body or an actively changed size.
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || sheet.EnlargedBy != "" {
		return "Disguise Self requires your normal witnessed body.", nil
	}
	enc, err := ReadEncounter(ctx, db, campaign.ID)
	if err != nil {
		return "", err
	}
	if enc != nil && enc.Status == "active" {
		return "Disguise Self can't be cast during an encounter yet.", nil
	}
	p.DisguiseSelf = &d
	return "", nil
}
func VerifiedDisguise(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, m srd521.DisguiseMark) bool {
	var input string
	var raw []byte
	// A disguise cast from a Hat of Disguise ends when the hat comes off.
	var worn bool
	if db.QueryRow(ctx, `SELECT player_input,receipt->'disguise_self',receipt->'charges' IS NULL OR EXISTS(SELECT 1 FROM items i WHERE i.id::text=receipt#>>'{charges,item_id}' AND i.player_character_id=$3 AND i.equipped AND i.quantity>0)
		FROM (SELECT player_input,final_result#>'{AppliedToolCalls,0,Result,receipt}' AS receipt FROM turn_attempts WHERE campaign_id=$1 AND id=$2 AND status='completed') a`, campaign, m.Cast, m.Caster).Scan(&input, &raw, &worn) != nil || !worn {
		return false
	}
	var req struct {
		ActionID uuid.UUID    `json:"action_id"`
		Intent   ActionIntent `json:"intent"`
	}
	var r srd521.MajorImageCastReceipt
	code, ok := strings.CutPrefix(input, "Prepared action: ")
	entry, slot := srd521.DisguiseSelfSpell, m.Slot
	if m.Choice == srd521.CohortMaskOfManyFaces {
		entry += ":" + m.Choice
		slot = 0
	}
	return ok && json.Unmarshal([]byte(code), &req) == nil && json.Unmarshal(raw, &r) == nil && req.ActionID == m.Cast && req.Intent.ActorID == m.Caster && req.Intent.Kind == srd521.SpellCast && req.Intent.EntryID == entry && req.Intent.SlotLevel == slot && r.Cast == m.Cast && r.End == m.Start+srd521.DisguiseSeconds && r.Digest == m.Digest()
}

type DisguiseObservationPlan struct {
	Audience srd521.DisguiseAudience
	Mark     srd521.DisguiseMark
	Now      int
	Touch    bool
}

func verifiedDisguiseDiscerned(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, m srd521.DisguiseMark, f srd521.MajorImageDiscerned) bool {
	if f.Action == uuid.Nil || f.Cast != m.Cast || f.End != m.Start+srd521.DisguiseSeconds {
		return false
	}
	var input string
	var raw []byte
	if db.QueryRow(ctx, `SELECT player_input,final_result#>'{AppliedToolCalls,0,Result,receipt}' FROM turn_attempts WHERE campaign_id=$1 AND id=$2 AND status='completed'`, campaign, f.Action).Scan(&input, &raw) != nil {
		return false
	}
	var req struct {
		ActionID uuid.UUID    `json:"action_id"`
		Intent   ActionIntent `json:"intent"`
	}
	var r srd521.MajorImageTouchReceipt
	code, ok := strings.CutPrefix(input, "Prepared action: ")
	return ok && json.Unmarshal([]byte(code), &req) == nil && json.Unmarshal(raw, &r) == nil && req.ActionID == f.Action && req.Intent.ActorID == actor && ((req.Intent.Kind == srd521.DisguiseTouch && req.Intent.EntryID == "") || (req.Intent.Kind == srd521.AbilityCheck && req.Intent.EntryID == srd521.DisguiseStudy)) && r.Cast == m.Cast && r.Discerned
}
func prepareDisguiseObservation(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	study := intent.Kind == srd521.AbilityCheck && intent.EntryID == srd521.DisguiseStudy
	touch := intent.Kind == srd521.DisguiseTouch
	base := ActionIntent{ActorID: pc.ID, Kind: srd521.AbilityCheck, Ability: "wisdom"}
	if study {
		base.Ability = "intelligence"
		base.Skill = "investigation"
	}
	p, err := prepareCharacterAction(ctx, campaign, pc, base, false)
	if err != nil {
		return nil, err
	}
	result := &StoredAction{Preview: p}
	if !p.Available {
		return result, nil
	}
	p.Intent = intent
	p.Available = false
	if !study {
		p.Modifier = nil
	}
	p.Options = []string{}
	p.Costs = []ActionCost{}
	p.SourceIDs = []string{}
	p.Reason = "No current authorized bodily appearance available."
	if pc.CurrentLocationID == nil || pc.UserID != campaign.CreatedBy || pc.Status != "active" || pc.HP <= 0 || intent.ActorID != pc.ID || (!study && intent.EntryID != "") || (!study && (intent.Ability != "" || intent.Skill != "")) || (study && ((intent.Ability != "" && intent.Ability != "intelligence") || (intent.Skill != "" && intent.Skill != "investigation"))) || intent.SlotLevel != 0 || intent.Quantity != 0 || intent.Coins != nil || intent.Load != nil || intent.Craft != nil {
		return result, nil
	}
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err != nil || conditions.IsIncapacitated() || conditions.Has(srd521.ConditionBlinded) {
		return result, nil
	}
	if touch || study {
		enc, err := ReadEncounter(ctx, db, campaign.ID)
		if err != nil {
			return nil, err
		}
		if enc != nil && enc.Status == "active" {
			return result, nil
		}
	}
	now, err := ReadSpellClock(ctx, db, campaign.ID)
	if err != nil {
		return nil, err
	}
	q := `SELECT id,stats->$4::text,stats->$6::text FROM player_characters WHERE campaign_id=$1 AND user_id=$2 AND id<>$3 AND status='active' AND hp>0 AND current_location_id=$5 AND stats ? $4::text ORDER BY id`
	if lock {
		q += " FOR UPDATE"
	}
	rows, err := db.Query(ctx, q, campaign.ID, pc.UserID, pc.ID, srd521.DisguiseMarkKey, *pc.CurrentLocationID, srd521.DisguiseAudienceKey)
	if err != nil {
		return nil, err
	}
	type candidate struct {
		Mark     srd521.DisguiseMark
		Audience srd521.DisguiseAudience
	}
	var choices []candidate
	for rows.Next() {
		var id uuid.UUID
		var raw, audienceRaw []byte
		var m srd521.DisguiseMark
		if err = rows.Scan(&id, &raw, &audienceRaw); err != nil {
			rows.Close()
			return nil, err
		}
		if json.Unmarshal(raw, &m) != nil || m.Caster != id || !m.Live(now) {
			continue
		}
		audience := m.InitialAudience()
		var current srd521.DisguiseAudience
		if len(audienceRaw) > 0 {
			if json.Unmarshal(audienceRaw, &current) != nil {
				continue
			}
			if current.Cast == m.Cast {
				if !current.Valid() {
					continue
				}
				audience = current
			}
		}
		if audience.Scene == *pc.CurrentLocationID && slices.Contains(audience.Observers, pc.ID) && (!touch || slices.Contains(audience.TouchObservers, pc.ID)) {
			choices = append(choices, candidate{Mark: m, Audience: audience})
		}

	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	var verified []candidate
	for _, c := range choices {
		if VerifiedDisguise(ctx, db, campaign.ID, c.Mark) {
			verified = append(verified, c)
		}
	}
	if len(verified) != 1 {
		return result, nil
	}
	m, audience := verified[0].Mark, verified[0].Audience
	var known []srd521.MajorImageDiscerned
	_ = readContact(pc.Stats, srd521.DisguiseDiscernedKey, &known)
	if slices.ContainsFunc(known, func(f srd521.MajorImageDiscerned) bool {
		return verifiedDisguiseDiscerned(ctx, db, campaign.ID, pc.ID, m, f)
	}) {
		p.Options = append(p.Options, "You alone have discerned this bodily disguise.")
		p.Reason = "Disguise known to you."
		return result, nil
	}
	p.Options = append(p.Options, fmt.Sprintf("You see %s, appearing %d inches tall and %s in build.", m.Ruling.Appearance, m.Ruling.Apparent.HeightInches, m.Ruling.Build))
	for _, g := range m.Ruling.Gear {
		if disguiseGearOwned(ctx, db, campaign.ID, m.Caster, g.Item, lock) {
			p.Options = append(p.Options, "Apparent gear: "+g.Appearance)
		}
	}
	if study || touch {
		result.DisguiseObservation = &DisguiseObservationPlan{Mark: m, Audience: audience, Now: now, Touch: touch}
		result.Clock = now
		raw, _ := json.Marshal([]any{p.ExpectedRevision, m, audience, now, intent.Kind, intent.EntryID, p.Options})
		p.ExpectedRevision = fmt.Sprintf("disguise-observe-v1:%x", sha256.Sum256(raw))
		p.Available = true
		p.Reason = ""
		if touch {
			p.Costs = []ActionCost{{ResourceID: "object-interaction", Amount: 1}}
			p.Options = append(p.Options, "Physically inspect the current body and apparent gear; no attack.")
		} else {
			p.Costs = []ActionCost{{ResourceID: "action", Amount: 1}}
			p.Options = append(p.Options, "Study: Intelligence (Investigation) against the hidden original DC.")
		}
	} else {
		p.Reason = "Current visual observation only; nothing committed."
	}
	return result, nil
}

func ValidateDisguiseAudience(ctx context.Context, db statedb.DBTX, campaign, owner, actor uuid.UUID, a srd521.DisguiseAudience) bool {
	if !a.Valid() {
		return false
	}
	for _, id := range a.Observers {
		if id == actor {
			return false
		}
		var ok bool
		if db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM player_characters WHERE id=$1 AND campaign_id=$2 AND user_id=$3 AND current_location_id=$4 AND status='active' AND hp>0)`, id, campaign, owner, a.Scene).Scan(&ok) != nil || !ok {
			return false
		}
	}
	return true
}
