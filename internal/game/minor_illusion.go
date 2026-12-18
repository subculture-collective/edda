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

func ValidateIllusionObservers(ctx context.Context, db statedb.DBTX, campaign, owner, caster uuid.UUID, d srd521.MinorIllusionRuling) bool {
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
func prepareMinorIllusion(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, p *CohortPlan, lock bool) (string, error) {
	var d srd521.MinorIllusionRuling
	if pc.CurrentLocationID == nil || pc.UserID != campaign.CreatedBy || !readContact(pc.Stats, srd521.MinorIllusionRulingKey, &d) || d.Scene != *pc.CurrentLocationID || !ValidateIllusionObservers(ctx, db, campaign.ID, pc.UserID, pc.ID, d) {
		return "Minor Illusion sound needs a current GM-authored point within 30 feet and explicit audible observers.", nil
	}
	e, err := ReadEncounter(ctx, db, campaign.ID)
	if err != nil {
		return "", err
	}
	if e != nil && e.Status == "active" {
		return "Minor Illusion sound is qualified outside encounters only.", nil
	}
	p.Illusion = &d
	return "", nil
}

type IllusionStudyPlan struct {
	Mark srd521.MinorIllusionMark
	Now  int
}

func verifiedIllusionCast(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, m srd521.MinorIllusionMark) bool {
	var input string
	var raw []byte
	if err := db.QueryRow(ctx, `SELECT player_input,final_result#>'{AppliedToolCalls,0,Result,receipt,minor_illusion}' FROM turn_attempts WHERE campaign_id=$1 AND id=$2 AND status='completed'`, campaign, m.Cast).Scan(&input, &raw); err != nil {
		return false
	}
	var req struct {
		ActionID uuid.UUID    `json:"action_id"`
		Intent   ActionIntent `json:"intent"`
	}
	var r srd521.MinorIllusionCastReceipt
	encoded, ok := strings.CutPrefix(input, "Prepared action: ")
	return ok && json.Unmarshal([]byte(encoded), &req) == nil && json.Unmarshal(raw, &r) == nil && req.ActionID == m.Cast && req.Intent.ActorID == m.Caster && req.Intent.Kind == srd521.SpellCast && req.Intent.EntryID == srd521.MinorIllusionSpell+":"+srd521.MinorIllusionSound && req.Intent.SlotLevel == 0 && r.Cast == m.Cast && r.End == m.Start+srd521.MinorIllusionSeconds && r.Digest == m.Digest()
}
func verifiedFaint(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, m srd521.MinorIllusionMark, f srd521.MinorIllusionFaint) bool {
	if f.Action == uuid.Nil || f.Cast != m.Cast || f.End != m.Start+srd521.MinorIllusionSeconds {
		return false
	}
	var input string
	var raw []byte
	if err := db.QueryRow(ctx, `SELECT player_input,final_result#>'{AppliedToolCalls,0,Result,receipt}' FROM turn_attempts WHERE campaign_id=$1 AND id=$2 AND status='completed'`, campaign, f.Action).Scan(&input, &raw); err != nil {
		return false
	}
	var req struct {
		ActionID uuid.UUID    `json:"action_id"`
		Intent   ActionIntent `json:"intent"`
	}
	var receipt srd521.MinorIllusionStudyReceipt
	encoded, ok := strings.CutPrefix(input, "Prepared action: ")
	return ok && json.Unmarshal([]byte(encoded), &req) == nil && json.Unmarshal(raw, &receipt) == nil && req.ActionID == f.Action && req.Intent.ActorID == actor && req.Intent.Kind == srd521.AbilityCheck && req.Intent.EntryID == srd521.MinorIllusionStudy && receipt.Cast == m.Cast && receipt.Discerned
}
func prepareIllusionStudy(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	base := ActionIntent{ActorID: pc.ID, Kind: srd521.AbilityCheck, Ability: "intelligence", Skill: "investigation"}
	preview, err := prepareCharacterAction(ctx, campaign, pc, base, false)
	if err != nil {
		return nil, err
	}
	result := &StoredAction{Preview: preview}
	if !preview.Available {
		return result, nil
	}
	preview.Intent = intent
	preview.Available = false
	preview.Reason = "No current audible sound is available to study."
	if pc.CurrentLocationID == nil || pc.UserID != campaign.CreatedBy || intent.ActorID != pc.ID || intent.EntryID != srd521.MinorIllusionStudy || intent.Ability != "" && intent.Ability != "intelligence" || intent.Skill != "" && intent.Skill != "investigation" || intent.SlotLevel != 0 || intent.Quantity != 0 || intent.Coins != nil || intent.Load != nil || intent.Craft != nil {
		return result, nil
	}
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err != nil || conditions.Has(srd521.ConditionDeafened) || conditions.IsIncapacitated() {
		return result, nil
	}
	encounter, err := ReadEncounter(ctx, db, campaign.ID)
	if err != nil {
		return nil, err
	}
	if encounter != nil && encounter.Status == "active" {
		preview.Reason = "Sound Study is qualified outside encounters only."
		return result, nil
	}
	now, err := ReadSpellClock(ctx, db, campaign.ID)
	if err != nil {
		return nil, err
	}
	result.Clock = now
	query := `SELECT id,stats->'srd521_minor_illusion_mark' FROM player_characters WHERE campaign_id=$1 AND user_id=$2 AND id<>$3 AND stats ? 'srd521_minor_illusion_mark' ORDER BY id`
	if lock {
		query += " FOR UPDATE"
	}
	rows, err := db.Query(ctx, query, campaign.ID, pc.UserID, pc.ID)
	if err != nil {
		return nil, err
	}
	var possible []srd521.MinorIllusionMark
	for rows.Next() {
		var id uuid.UUID
		var raw []byte
		var m srd521.MinorIllusionMark
		if err = rows.Scan(&id, &raw); err != nil {
			rows.Close()
			return nil, err
		}
		if json.Unmarshal(raw, &m) == nil && m.Caster == id && m.Ruling.Scene == *pc.CurrentLocationID && m.Audible(pc.ID, now) {
			possible = append(possible, m)
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	var eligible []srd521.MinorIllusionMark
	for _, m := range possible {
		if verifiedIllusionCast(ctx, db, campaign.ID, m) {
			eligible = append(eligible, m)
		}
	}
	if len(eligible) != 1 {
		return result, nil
	}
	m := eligible[0]
	var faint []srd521.MinorIllusionFaint
	_ = readContact(pc.Stats, srd521.MinorIllusionFaintKey, &faint)
	isFaint := slices.ContainsFunc(faint, func(f srd521.MinorIllusionFaint) bool { return verifiedFaint(ctx, db, campaign.ID, pc.ID, m, f) })
	preview.Options = []string{fmt.Sprintf("You hear a %s sound at %s: %s.", m.Ruling.Volume, m.Ruling.Point, m.Ruling.Sound)}
	if isFaint {
		preview.Options = []string{fmt.Sprintf("You hear the sound faintly at %s: %s.", m.Ruling.Point, m.Ruling.Sound)}
		preview.Reason = "You have discerned this illusion; the current sound is faint only for you."
		return result, nil
	}
	result.IllusionStudy = &IllusionStudyPlan{Mark: m, Now: now}
	raw, err := json.Marshal([]any{preview.ExpectedRevision, m, now})
	if err != nil {
		return nil, err
	}
	preview.ExpectedRevision = fmt.Sprintf("study-sound-v1:%x", sha256.Sum256(raw))
	preview.Costs = []ActionCost{{ResourceID: "action", Amount: 1}}
	preview.Available = true
	preview.Reason = ""
	preview.Options = append(preview.Options, "Use a Study action: Intelligence (Investigation) against the source's hidden DC.")
	return result, nil
}
