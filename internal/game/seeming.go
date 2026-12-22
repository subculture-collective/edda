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
		return "Seeming can't be cast during an encounter yet.", nil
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
	if !(ok && json.Unmarshal([]byte(code), &req) == nil && json.Unmarshal(raw, &r) == nil && req.ActionID == m.Cast && req.Intent.ActorID == m.Caster && req.Intent.Kind == srd521.SpellCast && req.Intent.EntryID == srd521.SeemingSpell && req.Intent.SlotLevel == m.Slot && slices.Contains(req.Targets, m.Recipient) && r.Cast == m.Cast && r.End == m.Start+srd521.SeemingSeconds && slices.Contains(r.Digests, m.Digest())) {
		return false
	}
	var ended bool
	if db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM turn_attempts WHERE campaign_id=$1 AND status='completed' AND final_result#>>'{AppliedToolCalls,0,Result,receipt,kind}'='dismiss-seeming' AND final_result#>>'{AppliedToolCalls,0,Result,receipt,cast_id}'=$2 AND final_result#>>'{AppliedToolCalls,0,Result,receipt,caster_id}'=$3)`, campaign, m.Cast.String(), m.Caster.String()).Scan(&ended) != nil {
		return false
	}
	return !ended
}

type SeemingObservationPlan struct {
	Mark     srd521.SeemingMark
	Audience srd521.DisguiseAudience
	Now      int
	Touch    bool
}
type SeemingDismissPlan struct {
	Cast  uuid.UUID
	Marks []srd521.SeemingMark
	Now   int
}
type SeemingView struct {
	Mark     srd521.SeemingMark
	Audience srd521.DisguiseAudience
}

func seemingAudience(m srd521.SeemingMark, raw []byte) (srd521.DisguiseAudience, bool) {
	a := srd521.DisguiseAudience{Cast: m.Cast, Scene: m.Ruling.Scene, Observers: m.Ruling.Observers, TouchObservers: m.Ruling.TouchObservers}
	var list []srd521.DisguiseAudience
	if len(raw) > 0 && json.Unmarshal(raw, &list) != nil {
		return a, false
	}
	for _, x := range list {
		if x.Cast == m.Cast {
			if !x.Valid() {
				return a, false
			}
			return x, true
		}
	}
	return a, a.Valid()
}
func currentSeemingViews(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, now int, lock bool) ([]SeemingView, error) {
	q := `SELECT id,stats->$4::text,stats->$6::text FROM player_characters WHERE campaign_id=$1 AND user_id=$2 AND id<>$3 AND status='active' AND hp>0 AND current_location_id=$5 AND stats ? $4::text ORDER BY id`
	if lock {
		q += " FOR UPDATE"
	}
	rows, err := db.Query(ctx, q, campaign.ID, pc.UserID, pc.ID, srd521.SeemingMarkKey, *pc.CurrentLocationID, srd521.SeemingAudienceKey)
	if err != nil {
		return nil, err
	}
	type candidate struct {
		Marks    []srd521.SeemingMark
		Audience []byte
	}
	var candidates []candidate
	for rows.Next() {
		var id uuid.UUID
		var raw, aud []byte
		var stored []srd521.SeemingMark
		if err = rows.Scan(&id, &raw, &aud); err != nil {
			rows.Close()
			return nil, err
		}
		if json.Unmarshal(raw, &stored) != nil {
			continue
		}
		stored = slices.DeleteFunc(stored, func(m srd521.SeemingMark) bool { return m.Recipient != id || !m.Live(now) })
		if len(stored) > 0 {
			candidates = append(candidates, candidate{stored, aud})
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	var views []SeemingView
	for _, c := range candidates {
		for i := len(c.Marks) - 1; i >= 0; i-- {
			m := c.Marks[i]
			if !VerifiedSeeming(ctx, db, campaign.ID, m) {
				continue
			}
			a, ok := seemingAudience(m, c.Audience)
			if ok && a.Scene == *pc.CurrentLocationID && slices.Contains(a.Observers, pc.ID) {
				views = append(views, SeemingView{m, a})
			}
			break
		}
	}
	return views, nil
}
func verifiedSeemingDiscerned(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, m srd521.SeemingMark, d srd521.SeemingDiscerned) bool {
	if d.Cast != m.Cast || d.Recipient != m.Recipient || d.End != m.Start+srd521.SeemingSeconds || d.Action == uuid.Nil {
		return false
	}
	var input string
	var raw []byte
	if db.QueryRow(ctx, `SELECT player_input,final_result#>'{AppliedToolCalls,0,Result,receipt}' FROM turn_attempts WHERE campaign_id=$1 AND id=$2 AND status='completed'`, campaign, d.Action).Scan(&input, &raw) != nil {
		return false
	}
	var req struct {
		ActionID uuid.UUID    `json:"action_id"`
		Intent   ActionIntent `json:"intent"`
	}
	var r srd521.SeemingInspectionReceipt
	code, ok := strings.CutPrefix(input, "Prepared action: ")
	if !ok || json.Unmarshal([]byte(code), &req) != nil || json.Unmarshal(raw, &r) != nil || req.ActionID != d.Action || req.Intent.ActorID != actor {
		return false
	}
	target, recognized, _ := srd521.SeemingObservationTarget(req.Intent.Kind, req.Intent.EntryID)
	return recognized && target == m.Recipient && r.Cast == m.Cast && r.Recipient == m.Recipient && r.Discerned
}
func prepareSeemingObservation(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	target, selected, touch := srd521.SeemingObservationTarget(intent.Kind, intent.EntryID)
	study := selected && !touch
	base := ActionIntent{ActorID: pc.ID, Kind: srd521.AbilityCheck, Ability: "wisdom"}
	if study {
		base.Ability = "intelligence"
		base.Skill = "investigation"
	}
	p, err := prepareCharacterAction(ctx, campaign, pc, base, false)
	if err != nil {
		return nil, err
	}
	r := &StoredAction{Preview: p}
	if !p.Available {
		return r, nil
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
	if pc.CurrentLocationID == nil || pc.UserID != campaign.CreatedBy || pc.Status != "active" || pc.HP <= 0 || intent.ActorID != pc.ID || (!selected && (intent.Kind != srd521.SeemingObserve || intent.EntryID != "")) || (!study && (intent.Ability != "" || intent.Skill != "")) || (study && ((intent.Ability != "" && intent.Ability != "intelligence") || (intent.Skill != "" && intent.Skill != "investigation"))) || intent.SlotLevel != 0 || intent.Quantity != 0 || intent.Coins != nil || intent.Load != nil || intent.Craft != nil {
		return r, nil
	}
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err != nil || conditions.IsIncapacitated() || conditions.Has(srd521.ConditionBlinded) {
		return r, nil
	}
	if selected {
		e, err := ReadEncounter(ctx, db, campaign.ID)
		if err != nil {
			return nil, err
		}
		if e != nil && e.Status == "active" {
			p.Reason = "The disguise can't be studied or inspected during an encounter yet."
			return r, nil
		}
	}
	now, err := ReadSpellClock(ctx, db, campaign.ID)
	if err != nil {
		return nil, err
	}
	views, err := currentSeemingViews(ctx, db, campaign, pc, now, lock)
	if err != nil {
		return nil, err
	}
	var discerned []srd521.SeemingDiscerned
	_ = readContact(pc.Stats, srd521.SeemingDiscernedKey, &discerned)
	for _, v := range views {
		m, a := v.Mark, v.Audience
		if selected && m.Recipient != target {
			continue
		}
		if touch && !slices.Contains(a.TouchObservers, pc.ID) {
			continue
		}
		known := slices.ContainsFunc(discerned, func(d srd521.SeemingDiscerned) bool {
			return verifiedSeemingDiscerned(ctx, db, campaign.ID, pc.ID, m, d)
		})
		if known {
			p.Options = append(p.Options, "You discern that "+m.Ruling.Appearance+" is a disguise.")
			continue
		}
		p.Options = append(p.Options, fmt.Sprintf("You see %s, appearing %d inches tall and %s in build.", m.Ruling.Appearance, m.Ruling.Apparent.HeightInches, m.Ruling.Build))
		for _, g := range m.Ruling.Gear {
			if disguiseGearOwned(ctx, db, campaign.ID, m.Recipient, g.Item, lock) {
				p.Options = append(p.Options, "Apparent gear: "+g.Appearance)
			}
		}
		if selected {
			r.SeemingObservation = &SeemingObservationPlan{Mark: m, Audience: a, Now: now, Touch: touch}
			r.Clock = now
			raw, _ := json.Marshal([]any{p.ExpectedRevision, m, a, now, intent, p.Options})
			p.ExpectedRevision = fmt.Sprintf("seeming-inspection-v1:%x", sha256.Sum256(raw))
			p.Available = true
			p.Reason = ""
			if touch {
				p.Costs = []ActionCost{{ResourceID: "object-interaction", Amount: 1}}
				p.Options = append(p.Options, "Physically inspect the explicitly reachable body or apparent gear. No roll.")
			} else {
				p.Costs = []ActionCost{{ResourceID: "action", Amount: 1}}
				p.Options = append(p.Options, "Use Study: Intelligence (Investigation) against the original hidden DC.")
			}
			return r, nil
		}
	}
	if len(p.Options) > 0 {
		p.Reason = "Current visual observation only; nothing committed."
	}
	return r, nil
}
func prepareSeemingDismiss(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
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
	p.Reason = "No active owned casting to dismiss."
	id, e := uuid.Parse(intent.EntryID)
	if e != nil || id == uuid.Nil || pc.UserID != campaign.CreatedBy || pc.Status != "active" || pc.HP <= 0 || intent.ActorID != pc.ID || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || intent.Quantity != 0 || intent.Coins != nil || intent.Load != nil || intent.Craft != nil {
		return r, nil
	}
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err != nil || conditions.IsIncapacitated() {
		return r, nil
	}
	now, err := ReadSpellClock(ctx, db, campaign.ID)
	if err != nil {
		return nil, err
	}
	q := `SELECT id,stats->$3::text FROM player_characters WHERE campaign_id=$1 AND user_id=$2 AND stats ? $3::text ORDER BY id`
	if lock {
		q += " FOR UPDATE"
	}
	rows, err := db.Query(ctx, q, campaign.ID, pc.UserID, srd521.SeemingMarkKey)
	if err != nil {
		return nil, err
	}
	var candidates []srd521.SeemingMark
	for rows.Next() {
		var recipient uuid.UUID
		var raw []byte
		var marks []srd521.SeemingMark
		if err = rows.Scan(&recipient, &raw); err != nil {
			rows.Close()
			return nil, err
		}
		if json.Unmarshal(raw, &marks) != nil {
			continue
		}
		for _, m := range marks {
			if m.Recipient == recipient && m.Cast == id && m.Caster == pc.ID && m.Live(now) {
				candidates = append(candidates, m)
			}
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	var marks []srd521.SeemingMark
	for _, m := range candidates {
		if VerifiedSeeming(ctx, db, campaign.ID, m) {
			marks = append(marks, m)
		}
	}
	if len(marks) == 0 {
		return r, nil
	}
	encounter, err := ReadEncounter(ctx, db, campaign.ID)
	if err != nil {
		return nil, err
	}
	if encounter != nil && encounter.Status == "active" {
		for _, a := range encounter.Actors {
			if a.ID == pc.ID && a.IsIncapacitated() {
				return r, nil
			}
		}
	}
	if encounter != nil && encounter.Status == "active" && (encounter.AlertSwap || encounter.Reaction.Pending != nil || encounter.RollWindowOpen() != nil) {
		p.Reason = "Resolve the pending encounter decision before dismissing."
		return r, nil
	}
	r.Encounter = encounter
	r.Clock = now
	r.SeemingDismiss = &SeemingDismissPlan{Cast: id, Marks: marks, Now: now}
	raw, _ := json.Marshal([]any{p.ExpectedRevision, marks, now, encounter})
	p.ExpectedRevision = fmt.Sprintf("seeming-dismiss-v1:%x", sha256.Sum256(raw))
	p.Available = true
	p.Reason = ""
	p.Options = []string{"Dismiss only this casting on its recipients; no action, slot, or time cost."}
	p.SourceIDs = []string{srd521.SourceID(srd521.SeemingSpell)}
	return r, nil
}
