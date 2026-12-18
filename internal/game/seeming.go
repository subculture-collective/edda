package game

import (
	"context"
	"encoding/json"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"slices"
	"strings"
)

type SeemingTargetPlan struct {
	Recipient uuid.UUID
	Willing   bool
	Disguise  srd521.DisguiseRuling
}

func SeemingCandidates(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, r srd521.SeemingRuling, rangeFeet int, lock bool) ([]CohortTarget, []SeemingTargetPlan, error) {
	if pc.CurrentLocationID == nil || pc.UserID != campaign.CreatedBy || r.Scene != *pc.CurrentLocationID || !r.Valid() {
		return nil, nil, nil
	}
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err != nil || conditions.Has(srd521.ConditionBlinded) {
		return nil, nil, nil
	}
	found, err := readCohortCharacters(ctx, db, campaign, pc, cohortNeeds{rangeFeet: rangeFeet, visible: true}, lock)
	if err != nil {
		return nil, nil, err
	}
	found = append([]CohortTarget{{ID: pc.ID, Kind: "self", Name: pc.Name, HP: pc.HP, MaxHP: pc.MaxHP, Raw: pc.Stats}}, found...)
	var targets []CohortTarget
	var plans []SeemingTargetPlan
	for _, d := range r.Recipients {
		i := slices.IndexFunc(found, func(t CohortTarget) bool { return t.ID == d.Recipient })
		if i < 0 || found[i].HP <= 0 || !ValidateDisguiseRuling(ctx, db, campaign.ID, pc.UserID, d.Recipient, d.Disguise, lock) {
			continue
		}
		t := found[i]
		willing := t.ID == pc.ID
		if !willing {
			var stored map[string]json.RawMessage
			if json.Unmarshal(t.Raw, &stored) != nil {
				continue
			}
			f, ok := parseSpellTarget(stored[spellTargetKey], pc.ID, pc.CurrentLocationID, false)
			if !ok || f.Willing == nil {
				continue
			}
			willing = *f.Willing
		}
		targets = append(targets, t)
		plans = append(plans, SeemingTargetPlan{Recipient: t.ID, Willing: willing, Disguise: d.Disguise})
	}
	return targets, plans, nil
}
func prepareSeeming(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, p *CohortPlan, rangeFeet int, lock bool) (string, error) {
	var r srd521.SeemingRuling
	if !readContact(pc.Stats, srd521.SeemingRulingKey, &r) {
		return "Seeming needs currently witnessed per-recipient bodies and gear.", nil
	}
	e, err := ReadEncounter(ctx, db, campaign.ID)
	if err != nil {
		return "", err
	}
	if e != nil && e.Status == "active" {
		return "Seeming is qualified outside encounters only.", nil
	}
	p.Targets, p.Seeming, err = SeemingCandidates(ctx, db, campaign, pc, r, rangeFeet, lock)
	p.MaxTargets = srd521.SeemingMaxWitnesses
	if err != nil {
		return "", err
	}
	if len(p.Targets) == 0 {
		return "No visible known witnessed body within 30 feet.", nil
	}
	return "", nil
}
func VerifiedSeeming(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, m srd521.SeemingMark) bool {
	var input string
	var raw []byte
	if db.QueryRow(ctx, `SELECT player_input,final_result#>'{AppliedToolCalls,0,Result,receipt,seeming}' FROM turn_attempts WHERE campaign_id=$1 AND id=$2 AND status='completed'`, campaign, m.Cast).Scan(&input, &raw) != nil {
		return false
	}
	var req struct {
		ActionID uuid.UUID    `json:"action_id"`
		Intent   ActionIntent `json:"intent"`
		Targets  []uuid.UUID  `json:"target_ids"`
	}
	var r srd521.SeemingCastReceipt
	code, ok := strings.CutPrefix(input, "Prepared action: ")
	return ok && json.Unmarshal([]byte(code), &req) == nil && json.Unmarshal(raw, &r) == nil && req.ActionID == m.Cast && req.Intent.ActorID == m.Caster && req.Intent.Kind == srd521.SpellCast && req.Intent.EntryID == srd521.SeemingSpell && req.Intent.SlotLevel == m.Slot && slices.Contains(req.Targets, m.Recipient) && r.Cast == m.Cast && r.End == m.Start+srd521.SeemingSeconds && slices.Contains(r.Digests, m.Digest())
}
func prepareSeemingObservation(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	p, err := prepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: pc.ID, Kind: srd521.AbilityCheck, Ability: "wisdom"}, false)
	if err != nil {
		return nil, err
	}
	r := &StoredAction{Preview: p}
	if !p.Available {
		return r, nil
	}
	p.Intent = intent
	p.Available = false
	p.Modifier = nil
	p.Options = []string{}
	p.Costs = []ActionCost{}
	p.SourceIDs = []string{}
	p.Reason = "No current authorized bodily appearance available."
	if pc.CurrentLocationID == nil || pc.UserID != campaign.CreatedBy || pc.Status != "active" || pc.HP <= 0 || intent.ActorID != pc.ID || intent.EntryID != "" || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || intent.Quantity != 0 || intent.Coins != nil || intent.Load != nil || intent.Craft != nil {
		return r, nil
	}
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err != nil || conditions.IsIncapacitated() || conditions.Has(srd521.ConditionBlinded) {
		return r, nil
	}
	now, err := ReadSpellClock(ctx, db, campaign.ID)
	if err != nil {
		return nil, err
	}
	q := `SELECT id,stats->$4::text FROM player_characters WHERE campaign_id=$1 AND user_id=$2 AND id<>$3 AND status='active' AND hp>0 AND current_location_id=$5 AND stats ? $4::text ORDER BY id`
	if lock {
		q += " FOR UPDATE"
	}
	rows, err := db.Query(ctx, q, campaign.ID, pc.UserID, pc.ID, srd521.SeemingMarkKey, *pc.CurrentLocationID)
	if err != nil {
		return nil, err
	}
	var candidates [][]srd521.SeemingMark
	for rows.Next() {
		var id uuid.UUID
		var raw []byte
		var stored []srd521.SeemingMark
		if err = rows.Scan(&id, &raw); err != nil {
			rows.Close()
			return nil, err
		}
		if json.Unmarshal(raw, &stored) != nil {
			continue
		}
		stored = slices.DeleteFunc(stored, func(m srd521.SeemingMark) bool { return m.Recipient != id || !m.Live(now) })
		if len(stored) > 0 {
			candidates = append(candidates, stored)
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for _, marks := range candidates {
		// Latest still-live equal effect applies; no older visual facts leak.
		for i := len(marks) - 1; i >= 0; i-- {
			m := marks[i]
			if !VerifiedSeeming(ctx, db, campaign.ID, m) {
				continue
			}
			if m.Ruling.Scene == *pc.CurrentLocationID && slices.Contains(m.Ruling.Observers, pc.ID) {
				p.Options = append(p.Options, fmt.Sprintf("You see %s, appearing %d inches tall and %s in build.", m.Ruling.Appearance, m.Ruling.Apparent.HeightInches, m.Ruling.Build))
				for _, g := range m.Ruling.Gear {
					if disguiseGearOwned(ctx, db, campaign.ID, m.Recipient, g.Item, lock) {
						p.Options = append(p.Options, "Apparent gear: "+g.Appearance)
					}
				}
			}
			break
		}
	}
	if len(p.Options) > 0 {
		p.Reason = "Current visual observation only; nothing committed."
	}
	return r, nil
}
