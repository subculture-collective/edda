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

func ValidateMajorImageObservers(ctx context.Context, db statedb.DBTX, campaign, owner, caster uuid.UUID, d srd521.MajorImageRuling) bool {
	return validateMajorObserverIDs(ctx, db, campaign, owner, caster, d, d.Valid())
}
func ValidateMajorImageMoveObservers(ctx context.Context, db statedb.DBTX, campaign, owner, caster uuid.UUID, d srd521.MajorImageRuling) bool {
	return validateMajorObserverIDs(ctx, db, campaign, owner, caster, d, d.ValidMove())
}
func validateMajorObserverIDs(ctx context.Context, db statedb.DBTX, campaign, owner, caster uuid.UUID, d srd521.MajorImageRuling, valid bool) bool {
	if !valid {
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
func prepareMajorImage(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, p *CohortPlan, slot int) (string, error) {
	spell := p.Spell.ID
	if p.Choice == srd521.DepictionMoveChoice(spell) {
		now, err := ReadSpellClock(ctx, db, campaign.ID)
		if err != nil {
			return "", err
		}
		var move srd521.MajorImageMoveRuling
		_ = readContact(pc.Stats, srd521.DepictionMoveKey(spell), &move)
		m := ReadLiveDepiction(ctx, db, campaign.ID, pc, now, spell)
		if spell == srd521.MajorImageSpell {
			m = ReadLiveMajorImageCast(ctx, db, campaign.ID, pc, now, move.Cast)
		}
		conditions, conditionErr := srd521.DecodeConditions(pc.Stats)
		if conditionErr != nil || conditions.IsIncapacitated() || m == nil || pc.CurrentLocationID == nil || *pc.CurrentLocationID != m.Ruling.Scene || !move.ValidFor(*m) || !ValidateMajorImageMoveObservers(ctx, db, campaign.ID, pc.UserID, pc.ID, move.Destination) {
			return "The image movement needs its current cast and point, the actual source range, and an authorized new depiction.", nil
		}
		e, err := ReadEncounter(ctx, db, campaign.ID)
		if err != nil {
			return "", err
		}
		if e != nil && e.Status == "active" {
			return "Major Image movement is qualified outside encounters only.", nil
		}
		p.MajorImageMove = &MajorImageMovePlan{Before: *m, Move: move}
		return "", nil
	}
	var d srd521.MajorImageRuling
	if pc.CurrentLocationID == nil || pc.UserID != campaign.CreatedBy || !readContact(pc.Stats, srd521.DepictionRulingKey(spell), &d) || d.Scene != *pc.CurrentLocationID || d.SpellID() != spell || !ValidateMajorImageObservers(ctx, db, campaign.ID, pc.UserID, pc.ID, d) {
		if spell == srd521.SilentImageSpell {
			return "Silent Image needs a current GM-ruled clear-path point within 60 feet, visual-only 15-foot cube and explicit observers.", nil
		}
		return "Major Image needs a current GM-attested visible clear-path point within 120 feet, a depiction no larger than 20 feet in each dimension, and explicit sensory observers.", nil
	}
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err != nil || (spell == srd521.MajorImageSpell && conditions.Has(srd521.ConditionBlinded)) {
		return "Major Image needs a point you can actually see.", nil
	}
	e, err := ReadEncounter(ctx, db, campaign.ID)
	if err != nil {
		return "", err
	}
	if e != nil && e.Status == "active" {
		return "Major Image initial placement is qualified outside encounters only.", nil
	}
	if spell == srd521.MajorImageSpell && slot >= 4 {
		active, ok := ReadPermanentMajorImages(pc.Stats)
		if !ok || len(active) >= srd521.MajorImagePermanentCapacity {
			return "No room for another verified permanent image.", nil
		}
	}
	p.MajorImage = &d
	return "", nil
}

type MajorImageMovePlan struct {
	Before srd521.MajorImageMark
	Move   srd521.MajorImageMoveRuling
}

// ReadPermanentMajorImages keeps every distinct actual cast; a later cast
// can never replace a previous image. An unreadable ledger fails closed.
func ReadPermanentMajorImages(stats []byte) (map[uuid.UUID]srd521.MajorImageMark, bool) {
	var outer map[string]json.RawMessage
	result := map[uuid.UUID]srd521.MajorImageMark{}
	if json.Unmarshal(stats, &outer) != nil {
		return nil, false
	}
	if raw, ok := outer[srd521.MajorImagePermanentKey]; ok {
		if json.Unmarshal(raw, &result) != nil || result == nil || len(result) > srd521.MajorImagePermanentCapacity {
			return nil, false
		}
		for id, m := range result {
			if id != m.Cast || !m.Permanent() {
				return nil, false
			}
		}
	}
	return result, true
}
func ReadLiveMajorImageCast(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, now int, cast uuid.UUID) *srd521.MajorImageMark {
	if cast == uuid.Nil {
		return nil
	}
	if marks, ok := ReadPermanentMajorImages(pc.Stats); ok {
		if m, found := marks[cast]; found && m.Caster == pc.ID && m.Live(nil, now) && verifiedMajorImage(ctx, db, campaign, m) {
			return &m
		}
	}
	if m := ReadLiveMajorImage(ctx, db, campaign, pc, now); m != nil && m.Cast == cast {
		return m
	}
	return nil
}

func ReadLiveMajorImage(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, now int) *srd521.MajorImageMark {
	return ReadLiveDepiction(ctx, db, campaign, pc, now, srd521.MajorImageSpell)
}
func ReadLiveDepiction(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, now int, spell string) *srd521.MajorImageMark {
	var m srd521.MajorImageMark
	var env struct {
		Build srd521.Build `json:"srd521"`
	}
	if pc.Status != "active" || pc.HP <= 0 || !readContact(pc.Stats, srd521.DepictionMarkKey(spell), &m) || json.Unmarshal(pc.Stats, &env) != nil || env.Build.Casting == nil || m.Caster != pc.ID || m.Ruling.SpellID() != spell || m.Permanent() || !m.Live(env.Build.Casting.Concentration, now) || !verifiedMajorImage(ctx, db, campaign, m) {
		return nil
	}
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err != nil || conditions.IsIncapacitated() {
		return nil
	}
	return &m
}
func verifiedMajorImage(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, m srd521.MajorImageMark) bool {
	spell := m.Ruling.SpellID()
	receiptField := "major_image"
	if spell == srd521.SilentImageSpell {
		receiptField = "silent_image"
	}
	read := func(action uuid.UUID, entry string, slot int) (*srd521.MajorImageCastReceipt, bool) {
		var input string
		var raw []byte
		if err := db.QueryRow(ctx, `SELECT player_input,final_result#>ARRAY['AppliedToolCalls','0','Result','receipt',$3::text] FROM turn_attempts WHERE campaign_id=$1 AND id=$2 AND status='completed'`, campaign, action, receiptField).Scan(&input, &raw); err != nil {
			return nil, false
		}
		var req struct {
			ActionID uuid.UUID    `json:"action_id"`
			Intent   ActionIntent `json:"intent"`
		}
		var r srd521.MajorImageCastReceipt
		code, ok := strings.CutPrefix(input, "Prepared action: ")
		if !ok || json.Unmarshal([]byte(code), &req) != nil || json.Unmarshal(raw, &r) != nil || req.ActionID != action || req.Intent.ActorID != m.Caster || req.Intent.Kind != srd521.SpellCast || req.Intent.EntryID != entry || req.Intent.SlotLevel != slot || r.Cast != m.Cast || r.End != m.End() || r.UntilDispelled != m.Permanent() {
			return nil, false
		}
		return &r, true
	}
	initialEntry, paidSlot := spell, m.InitialSlot()
	if m.Choice == srd521.CohortMistyVisions {
		initialEntry += ":" + m.Choice
		paidSlot = 0
	}
	origin, ok := read(m.Cast, initialEntry, paidSlot)
	if !ok || origin.Latest != nil || origin.OriginDigest != "" {
		return false
	}
	if m.Latest == nil {
		return origin.Digest == m.Digest() && m.OriginDigest == ""
	}
	if origin.Digest != m.OriginDigest {
		return false
	}
	current, ok := read(*m.Latest, spell+":"+srd521.DepictionMoveChoice(spell), 0)
	return ok && current.Latest != nil && *current.Latest == *m.Latest && current.OriginDigest == m.OriginDigest && current.Digest == m.Digest()
}

type MajorObservationPlan struct {
	Mark  srd521.MajorImageMark
	Now   int
	Touch bool
}

func verifiedMajorDiscerned(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, m srd521.MajorImageMark, f srd521.MajorImageDiscerned) bool {
	if f.Action == uuid.Nil || f.Cast != m.Cast || f.End != m.End() {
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
	var r srd521.MajorImageTouchReceipt
	code, ok := strings.CutPrefix(input, "Prepared action: ")
	return ok && json.Unmarshal([]byte(code), &req) == nil && json.Unmarshal(raw, &r) == nil && req.ActionID == f.Action && req.Intent.ActorID == actor && ((req.Intent.Kind == srd521.DepictionTouchKind(m.Ruling.SpellID()) && req.Intent.EntryID == "") || (req.Intent.Kind == srd521.AbilityCheck && req.Intent.EntryID == srd521.DepictionStudyEntry(m.Ruling.SpellID()))) && r.Cast == m.Cast && r.Discerned
}
func prepareMajorImageObservation(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	spell := srd521.DepictionObserverSpell(intent.Kind, intent.EntryID)
	study := intent.Kind == srd521.AbilityCheck && intent.EntryID == srd521.DepictionStudyEntry(spell)
	touch := intent.Kind == srd521.DepictionTouchKind(spell)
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
	p.SourceIDs = []string{}
	p.Costs = []ActionCost{}
	p.Reason = "No current authorized sensory depiction is available in this scene."
	if pc.CurrentLocationID == nil || pc.UserID != campaign.CreatedBy || pc.Status != "active" || pc.HP <= 0 || intent.ActorID != pc.ID || (!study && !touch && intent.Kind != srd521.MajorImageObserve && intent.Kind != srd521.SilentImageObserve) || (!study && intent.EntryID != "") || (study && ((intent.Ability != "" && intent.Ability != "intelligence") || (intent.Skill != "" && intent.Skill != "investigation"))) || (!study && (intent.Ability != "" || intent.Skill != "")) || intent.SlotLevel != 0 || intent.Quantity != 0 || intent.Coins != nil || intent.Load != nil || intent.Craft != nil {
		return result, nil
	}
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err == nil {
		conditions, err = WithSilence(ctx, db, campaign.ID, pc.ID, conditions)
	}
	if err != nil || conditions.IsIncapacitated() || ((study || touch || spell == srd521.SilentImageSpell) && conditions.Has(srd521.ConditionBlinded)) {
		return result, nil
	}
	if study || touch {
		e, err := ReadEncounter(ctx, db, campaign.ID)
		if err != nil {
			return nil, err
		}
		if e != nil && e.Status == "active" {
			p.Reason = "Major Image Study/interaction is qualified outside encounters only."
			return result, nil
		}
	}
	now, err := ReadSpellClock(ctx, db, campaign.ID)
	if err != nil {
		return nil, err
	}
	query := `SELECT id,stats->$4::text,stats#>'{srd521,casting,concentration}',stats,hp,status FROM player_characters
        WHERE campaign_id=$1 AND user_id=$2 AND id<>$3 AND (stats ? $4::text OR ($5 AND stats ? $6::text)) ORDER BY id`
	if lock {
		query += " FOR UPDATE"
	}
	rows, err := db.Query(ctx, query, campaign.ID, pc.UserID, pc.ID, srd521.DepictionMarkKey(spell), spell == srd521.MajorImageSpell, srd521.MajorImagePermanentKey)
	if err != nil {
		return nil, err
	}
	var possible []srd521.MajorImageMark
	for rows.Next() {
		var id uuid.UUID
		var mark, concentration, casterStats []byte
		var m srd521.MajorImageMark
		var c *srd521.Concentration
		var hp int
		var status string
		if err = rows.Scan(&id, &mark, &concentration, &casterStats, &hp, &status); err != nil {
			rows.Close()
			return nil, err
		}
		casterConditions, e := srd521.DecodeConditions(casterStats)
		if hp > 0 && status == "active" && e == nil && !casterConditions.IsIncapacitated() && json.Unmarshal(mark, &m) == nil && json.Unmarshal(concentration, &c) == nil && m.Caster == id && m.Ruling.SpellID() == spell && !m.Permanent() && m.Ruling.Scene == *pc.CurrentLocationID && m.Live(c, now) && m.PerceivedBy(pc.ID) && (!touch || m.Touchable(pc.ID)) {
			possible = append(possible, m)
		}
		if spell == srd521.MajorImageSpell {
			marks, ok := ReadPermanentMajorImages(casterStats)
			if ok {
				for _, stored := range marks {
					if stored.Caster == id && stored.Ruling.Scene == *pc.CurrentLocationID && stored.Live(nil, now) && stored.PerceivedBy(pc.ID) && (!touch || stored.Touchable(pc.ID)) {
						possible = append(possible, stored)
					}
				}
			}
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
	var discerned []srd521.MajorImageDiscerned
	_ = readContact(pc.Stats, srd521.DepictionDiscernedKey(spell), &discerned)
	known := slices.ContainsFunc(discerned, func(f srd521.MajorImageDiscerned) bool {
		return verifiedMajorDiscerned(ctx, db, campaign.ID, pc.ID, m, f)
	})
	if known {
		if !conditions.Has(srd521.ConditionBlinded) {
			p.Options = append(p.Options, "You see through the depiction at "+m.Ruling.Point+".")
		}
		if spell == srd521.MajorImageSpell && !conditions.Has(srd521.ConditionDeafened) && m.Ruling.Sound != "none" {
			p.Options = append(p.Options, "Its sound is faint to you.")
		}
		if spell == srd521.MajorImageSpell && m.Ruling.Smell != "none" {
			p.Options = append(p.Options, "Its smell is faint to you.")
		}
		if spell == srd521.MajorImageSpell {
			p.Options = append(p.Options, "Its apparent temperature is faint to you.")
		}
		p.Reason = "You alone have discerned this casting."
		return result, nil
	}
	// Only current known sensory output is named; no magical origin, source
	// DC, hidden caster or private target identity is revealed to the observer.
	if !conditions.Has(srd521.ConditionBlinded) {
		p.Options = append(p.Options, fmt.Sprintf("At %s, you see %s.", m.Ruling.Point, m.Ruling.Appearance))
	}
	if spell == srd521.MajorImageSpell && !conditions.Has(srd521.ConditionDeafened) && m.Ruling.Sound != "none" {
		p.Options = append(p.Options, "You hear "+m.Ruling.Sound+".")
	}
	if spell == srd521.MajorImageSpell && m.Ruling.Smell != "none" {
		p.Options = append(p.Options, "You smell "+m.Ruling.Smell+".")
	}
	if spell == srd521.MajorImageSpell {
		p.Options = append(p.Options, "The apparent temperature is "+m.Ruling.Temperature+".")
	}
	if study || touch {
		result.MajorObservation = &MajorObservationPlan{Mark: m, Now: now, Touch: touch}
		result.Clock = now
		raw, err := json.Marshal([]any{p.ExpectedRevision, m, now, intent.Kind, intent.EntryID})
		if err != nil {
			return nil, err
		}
		p.ExpectedRevision = fmt.Sprintf("major-image-observe-v1:%x", sha256.Sum256(raw))
		p.Available = true
		p.Reason = ""
		if touch {
			p.Options = append(p.Options, "Physically interact with this explicitly reachable depiction. No attack or check.")
			p.Costs = []ActionCost{{ResourceID: "object-interaction", Amount: 1}}
		} else {
			p.Options = append(p.Options, "Use one Study action: Intelligence (Investigation) against the hidden source DC.")
			p.Costs = []ActionCost{{ResourceID: "action", Amount: 1}}
		}
	} else {
		p.Reason = "Current sensory observation only; nothing is rolled or committed."
	}
	return result, nil
}
