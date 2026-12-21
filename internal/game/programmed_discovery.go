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

func VerifiedProgrammedDiscovery(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, m srd521.ProgrammedMark, now int) bool {
	if !m.DiscoveryReady() || m.Phase(now) != "performing" || m.LastAction == nil || m.Last == nil {
		return false
	}
	read := func(id uuid.UUID, entry string, slot int) (*srd521.CohortCastReceipt, bool) {
		var input string
		var raw []byte
		if db.QueryRow(ctx, `SELECT player_input,final_result#>'{AppliedToolCalls,0,Result,receipt}' FROM turn_attempts WHERE campaign_id=$1 AND id=$2 AND status='completed'`, campaign, id).Scan(&input, &raw) != nil {
			return nil, false
		}
		var req struct {
			ActionID uuid.UUID    `json:"action_id"`
			Intent   ActionIntent `json:"intent"`
			Target   uuid.UUID    `json:"target_id"`
		}
		var r srd521.CohortCastReceipt
		code, ok := strings.CutPrefix(input, "Prepared action: ")
		if !ok || json.Unmarshal([]byte(code), &req) != nil || json.Unmarshal(raw, &r) != nil || req.ActionID != id || req.Intent.ActorID != m.Caster || req.Intent.Kind != srd521.SpellCast || req.Intent.EntryID != entry || req.Intent.SlotLevel != slot || req.Target != m.Declaration.Site.Point || r.ProgrammedIllusion == nil || r.ProgrammedIllusion.Cast != m.Cast {
			return nil, false
		}
		return &r, true
	}
	cast, ok := read(m.Cast, srd521.ProgrammedIllusionSpell, m.DiscoverySlot)
	if !ok || cast.TimeAfter != m.Since || cast.ProgrammedIllusion.State != "armed" || cast.ProgrammedIllusion.OriginProof != m.OriginDigest() {
		return false
	}
	trigger, ok := read(*m.LastAction, srd521.ProgrammedIllusionSpell+":"+srd521.ProgrammedIllusionTrigger, 0)
	return ok && trigger.TimeAfter == *m.Last && trigger.ProgrammedIllusion.State == "performing" && trigger.ProgrammedIllusion.EndsAt == *m.Last+m.Declaration.Seconds && trigger.ProgrammedIllusion.ReadyAt == *m.Last+m.Declaration.Seconds+srd521.ProgrammedIllusionResetSeconds && trigger.ProgrammedIllusion.PlaybackProof == m.DiscoveryDigest()
}
func ValidateProgrammedAudience(ctx context.Context, db statedb.DBTX, campaign, owner, caster uuid.UUID, a srd521.ProgrammedAudience) bool {
	if !a.Valid() {
		return false
	}
	for _, w := range a.Witnesses {
		if w.Actor == caster {
			return false
		}
		var ok bool
		if db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM player_characters WHERE id=$1 AND campaign_id=$2 AND user_id=$3 AND current_location_id=$4 AND status='active' AND hp>0)`, w.Actor, campaign, owner, a.Scene).Scan(&ok) != nil || !ok {
			return false
		}
	}
	return true
}

type ProgrammedDiscoveryPlan struct {
	Mark     srd521.ProgrammedMark
	Audience srd521.ProgrammedAudience
	Now      int
	Touch    bool
}
type programmedView struct {
	Mark     srd521.ProgrammedMark
	Audience srd521.ProgrammedAudience
	Witness  srd521.ProgrammedWitness
}

func readProgrammedViews(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, now int, lock bool) ([]programmedView, error) {
	q := `SELECT id,stats FROM player_characters WHERE campaign_id=$1 AND user_id=$2 AND id<>$3 AND stats ? $4::text AND stats ? $5::text ORDER BY id`
	if lock {
		q += " FOR UPDATE"
	}
	rows, err := db.Query(ctx, q, campaign.ID, pc.UserID, pc.ID, srd521.ProgrammedIllusionMarksKey, srd521.ProgrammedDiscoveryAudienceKey)
	if err != nil {
		return nil, err
	}
	var possible []programmedView
	for rows.Next() {
		var id uuid.UUID
		var stats []byte
		if err = rows.Scan(&id, &stats); err != nil {
			rows.Close()
			return nil, err
		}
		marks, e := ReadProgrammedMarks(stats)
		if e != nil {
			continue
		}
		var audience map[uuid.UUID]srd521.ProgrammedAudience
		if !readContact(stats, srd521.ProgrammedDiscoveryAudienceKey, &audience) {
			continue
		}
		for point, m := range marks {
			a, ok := audience[point]
			if !ok || m.Caster != id || a.Scene != *pc.CurrentLocationID || !a.For(m, now) {
				continue
			}
			w, present := a.Witness(pc.ID)
			if present {
				possible = append(possible, programmedView{m, a, w})
			}
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	var out []programmedView
	for _, v := range possible {
		if VerifiedProgrammedDiscovery(ctx, db, campaign.ID, v.Mark, now) {
			out = append(out, v)
		}
	}
	// Deterministic stable read rather than a map iteration leaking which source was considered first.
	slices.SortFunc(out, func(a, b programmedView) int {
		return strings.Compare(a.Audience.Point.String(), b.Audience.Point.String())
	})
	return out, nil
}
func verifiedProgrammedDiscerned(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, m srd521.ProgrammedMark, f srd521.ProgrammedDiscerned) bool {
	if f.Cast != m.Cast || f.Point != m.Declaration.Site.Point || f.Action == uuid.Nil {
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
	var r srd521.ProgrammedDiscoveryReceipt
	code, ok := strings.CutPrefix(input, "Prepared action: ")
	if !ok || json.Unmarshal([]byte(code), &req) != nil || json.Unmarshal(raw, &r) != nil || req.ActionID != f.Action || req.Intent.ActorID != actor {
		return false
	}
	point, recognized, _ := srd521.ProgrammedInspectionTarget(req.Intent.Kind, req.Intent.EntryID)
	return recognized && point == f.Point && r.Cast == f.Cast && r.Point == f.Point && r.Discerned
}
func prepareProgrammedDiscovery(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	point, selected, touch := srd521.ProgrammedInspectionTarget(intent.Kind, intent.EntryID)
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
	p.Reason = "No currently authorized performance is perceptible."
	if pc.CurrentLocationID == nil || pc.UserID != campaign.CreatedBy || pc.Status != "active" || pc.HP <= 0 || intent.ActorID != pc.ID || (!selected && (intent.Kind != srd521.ProgrammedObserve || intent.EntryID != "")) || (!study && (intent.Ability != "" || intent.Skill != "")) || (study && ((intent.Ability != "" && intent.Ability != "intelligence") || (intent.Skill != "" && intent.Skill != "investigation"))) || intent.SlotLevel != 0 || intent.Quantity != 0 || intent.Coins != nil || intent.Load != nil || intent.Craft != nil {
		return r, nil
	}
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err == nil {
		conditions, err = WithSilence(ctx, db, campaign.ID, pc.ID, conditions)
	}
	if err != nil || conditions.IsIncapacitated() {
		return r, nil
	}
	if selected {
		e, err := ReadEncounter(ctx, db, campaign.ID)
		if err != nil {
			return nil, err
		}
		if e != nil && e.Status == "active" {
			p.Reason = "Programmed Illusion inspection is qualified outside encounters only."
			return r, nil
		}
	}
	now, err := ReadSpellClock(ctx, db, campaign.ID)
	if err != nil {
		return nil, err
	}
	views, err := readProgrammedViews(ctx, db, campaign, pc, now, lock)
	if err != nil {
		return nil, err
	}
	var known []srd521.ProgrammedDiscerned
	_ = readContact(pc.Stats, srd521.ProgrammedDiscernedKey, &known)
	if selected {
		count := 0
		for _, v := range views {
			if v.Audience.Point == point {
				count++
			}
		}
		if count != 1 {
			return r, nil
		}
	}
	for _, v := range views {
		m, a, w := v.Mark, v.Audience, v.Witness
		if selected && a.Point != point {
			continue
		}
		see := *w.Sees && !conditions.Has(srd521.ConditionBlinded)
		hear := *w.Hears && !conditions.Has(srd521.ConditionDeafened) && *m.Declaration.Sounds != ""
		if study && !see || touch && !*w.Reachable {
			continue
		}
		discerned := slices.ContainsFunc(known, func(f srd521.ProgrammedDiscerned) bool {
			return verifiedProgrammedDiscerned(ctx, db, campaign.ID, pc.ID, m, f)
		})
		if discerned {
			if see {
				p.Options = append(p.Options, "You see through the programmed image.")
			}
			if hear {
				p.Options = append(p.Options, "Its sounds are hollow to you.")
			}
			continue
		}
		if see {
			p.Options = append(p.Options, "You see "+m.Declaration.Appearance+". Behavior: "+m.Declaration.Behavior+".")
		}
		if hear {
			p.Options = append(p.Options, "You hear "+*m.Declaration.Sounds+".")
		}
		if selected {
			r.ProgrammedDiscovery = &ProgrammedDiscoveryPlan{m, a, now, touch}
			r.Clock = now
			raw, _ := json.Marshal([]any{p.ExpectedRevision, m, a, now, intent, p.Options})
			p.ExpectedRevision = fmt.Sprintf("programmed-discovery-v1:%x", sha256.Sum256(raw))
			p.Available = true
			p.Reason = ""
			if touch {
				p.Costs = []ActionCost{{ResourceID: "object-interaction", Amount: 1}}
				p.Options = append(p.Options, "Interact with this explicitly reachable image. No roll.")
			} else {
				p.Costs = []ActionCost{{ResourceID: "action", Amount: 1}}
				p.Options = append(p.Options, "Use Study: Intelligence (Investigation) against the hidden original caster DC.")
			}
			return r, nil
		}
	}
	if len(p.Options) > 0 {
		p.Reason = "Current authorized sensory observation only; nothing committed."
	}
	return r, nil
}
