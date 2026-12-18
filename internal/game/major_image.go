package game

import (
	"context"
	"encoding/json"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"strings"
)

func ValidateMajorImageObservers(ctx context.Context, db statedb.DBTX, campaign, owner, caster uuid.UUID, d srd521.MajorImageRuling) bool {
	if !d.Valid() {
		return false
	}
	for _, id := range d.Observers {
		if id == caster {
			return false
		}
		var ok bool
		if err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM player_characters WHERE id=$1 AND campaign_id=$2 AND user_id=$3 AND current_location_id=$4 AND status='active' AND hp>0)`, id, campaign, owner, d.Scene).Scan(&ok); err != nil || !ok {
			return false
		}
	}
	return true
}
func prepareMajorImage(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, p *CohortPlan) (string, error) {
	var d srd521.MajorImageRuling
	if pc.CurrentLocationID == nil || pc.UserID != campaign.CreatedBy || !readContact(pc.Stats, srd521.MajorImageRulingKey, &d) || d.Scene != *pc.CurrentLocationID || !ValidateMajorImageObservers(ctx, db, campaign.ID, pc.UserID, pc.ID, d) {
		return "Major Image needs a current GM-attested visible clear-path point within 120 feet, a depiction no larger than 20 feet in each dimension, and explicit sensory observers.", nil
	}
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err != nil || conditions.Has(srd521.ConditionBlinded) {
		return "Major Image needs a point you can actually see.", nil
	}
	e, err := ReadEncounter(ctx, db, campaign.ID)
	if err != nil {
		return "", err
	}
	if e != nil && e.Status == "active" {
		return "Major Image initial placement is qualified outside encounters only.", nil
	}
	p.MajorImage = &d
	return "", nil
}
func verifiedMajorImage(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, m srd521.MajorImageMark) bool {
	var input string
	var raw []byte
	if err := db.QueryRow(ctx, `SELECT player_input,final_result#>'{AppliedToolCalls,0,Result,receipt,major_image}' FROM turn_attempts WHERE campaign_id=$1 AND id=$2 AND status='completed'`, campaign, m.Cast).Scan(&input, &raw); err != nil {
		return false
	}
	var req struct {
		ActionID uuid.UUID    `json:"action_id"`
		Intent   ActionIntent `json:"intent"`
	}
	var r srd521.MajorImageCastReceipt
	encoded, ok := strings.CutPrefix(input, "Prepared action: ")
	return ok && json.Unmarshal([]byte(encoded), &req) == nil && json.Unmarshal(raw, &r) == nil && req.ActionID == m.Cast && req.Intent.ActorID == m.Caster && req.Intent.Kind == srd521.SpellCast && req.Intent.EntryID == srd521.MajorImageSpell && req.Intent.SlotLevel == 3 && r.Cast == m.Cast && r.End == m.Start+srd521.MajorImageSeconds && r.Digest == m.Digest()
}
func prepareMajorImageObservation(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent) (*StoredAction, error) {
	p, err := prepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: pc.ID, Kind: srd521.AbilityCheck, Ability: "wisdom"}, false)
	if err != nil {
		return nil, err
	}
	result := &StoredAction{Preview: p}
	if !p.Available {
		return result, nil
	}
	p.Intent = intent
	p.Available = false
	p.Modifier = nil
	p.Options = []string{}
	p.SourceIDs = []string{}
	p.Costs = []ActionCost{}
	p.Reason = "No current authorized sensory depiction is available in this scene."
	if pc.CurrentLocationID == nil || pc.UserID != campaign.CreatedBy || pc.Status != "active" || pc.HP <= 0 || intent.ActorID != pc.ID || intent.Kind != srd521.MajorImageObserve || intent.EntryID != "" || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || intent.Quantity != 0 || intent.Coins != nil || intent.Load != nil || intent.Craft != nil {
		return result, nil
	}
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err != nil || conditions.IsIncapacitated() {
		return result, nil
	}
	now, err := ReadSpellClock(ctx, db, campaign.ID)
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(ctx, `SELECT id,stats->'srd521_major_image_mark',stats#>'{srd521,casting,concentration}',stats FROM player_characters WHERE campaign_id=$1 AND user_id=$2 AND id<>$3 AND status='active' AND hp>0 AND stats ? 'srd521_major_image_mark' ORDER BY id`, campaign.ID, pc.UserID, pc.ID)
	if err != nil {
		return nil, err
	}
	var possible []srd521.MajorImageMark
	for rows.Next() {
		var id uuid.UUID
		var mark, concentration, casterStats []byte
		var m srd521.MajorImageMark
		var c *srd521.Concentration
		if err = rows.Scan(&id, &mark, &concentration, &casterStats); err != nil {
			rows.Close()
			return nil, err
		}
		casterConditions, e := srd521.DecodeConditions(casterStats)
		if e == nil && !casterConditions.IsIncapacitated() && json.Unmarshal(mark, &m) == nil && json.Unmarshal(concentration, &c) == nil && m.Caster == id && m.Ruling.Scene == *pc.CurrentLocationID && m.Live(c, now) && m.PerceivedBy(pc.ID) {
			possible = append(possible, m)
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	var views []srd521.MajorImageMark
	for _, m := range possible {
		if verifiedMajorImage(ctx, db, campaign.ID, m) {
			views = append(views, m)
		}
	}
	if len(views) != 1 {
		return result, nil
	}
	m := views[0]
	// Only current known sensory output is named; no magical origin, source
	// DC, hidden caster or private target identity is revealed to the observer.
	if !conditions.Has(srd521.ConditionBlinded) {
		p.Options = append(p.Options, fmt.Sprintf("At %s, you see %s.", m.Ruling.Point, m.Ruling.Appearance))
	}
	if !conditions.Has(srd521.ConditionDeafened) && m.Ruling.Sound != "none" {
		p.Options = append(p.Options, "You hear "+m.Ruling.Sound+".")
	}
	if m.Ruling.Smell != "none" {
		p.Options = append(p.Options, "You smell "+m.Ruling.Smell+".")
	}
	p.Options = append(p.Options, "The apparent temperature is "+m.Ruling.Temperature+".")
	p.Reason = "Current sensory observation only; nothing is rolled or committed."
	return result, nil
}
