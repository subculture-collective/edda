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
	"strings"
)

type TerrainDiscoveryAuthorization struct {
	Ruling srd521.TerrainDiscoveryRuling `json:"ruling"`
	At     int                           `json:"at"`
}
type TerrainDiscoveryPlan struct {
	Mark   srd521.HallucinatoryMark
	Ruling srd521.TerrainDiscoveryRuling
	Now    int
	Touch  bool
}

func ReadTerrainDiscoveryMark(ctx context.Context, db statedb.DBTX, campaign, owner uuid.UUID, r srd521.TerrainDiscoveryRuling, now int, lock bool) (*srd521.HallucinatoryMark, error) {
	if !r.Valid() {
		return nil, nil
	}
	var stats []byte
	q := "SELECT stats FROM player_characters WHERE campaign_id=$1 AND user_id=$2 AND id=$3"
	if lock {
		q += " FOR UPDATE"
	}
	if err := db.QueryRow(ctx, q, campaign, owner, r.Caster).Scan(&stats); err != nil {
		return nil, nil
	}
	marks, err := ReadHallucinatoryMarks(stats)
	if err != nil {
		return nil, nil
	}
	m, ok := SelectHallucinatoryWitness(marks, r.Caster, r.Witness, now)
	if !ok || m.DC < 1 || m.DC > 30 {
		return nil, nil
	}
	actual, err := HallucinatoryActualTerrain(ctx, db, campaign, m.Placement, lock)
	if err != nil || !actual {
		return nil, err
	}
	var input string
	var raw []byte
	if err := db.QueryRow(ctx, `SELECT player_input,final_result#>'{AppliedToolCalls,0,Result,receipt}' FROM turn_attempts WHERE campaign_id=$1 AND id=$2 AND status='completed'`, campaign, m.Cast).Scan(&input, &raw); err != nil {
		return nil, nil
	}
	var req struct {
		ActionID uuid.UUID    `json:"action_id"`
		Intent   ActionIntent `json:"intent"`
	}
	var receipt srd521.CohortCastReceipt
	code, ok := strings.CutPrefix(input, "Prepared action: ")
	if !ok || json.Unmarshal([]byte(code), &req) != nil || json.Unmarshal(raw, &receipt) != nil || req.ActionID != m.Cast || req.Intent.ActorID != m.Caster || req.Intent.EntryID != srd521.HallucinatoryTerrainSpell || receipt.HallucinatoryTerrain == nil {
		return nil, nil
	}
	x, y := json.Marshal(m)
	z, e := json.Marshal(receipt.HallucinatoryTerrain)
	if y != nil || e != nil || string(x) != string(z) {
		return nil, nil
	}
	return &m, nil
}
func TerrainKnown(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, raw []byte, m srd521.HallucinatoryMark) bool {
	var all []srd521.TerrainDiscerned
	_ = readContact(raw, srd521.TerrainDiscernedKey, &all)
	for _, f := range all {
		if f.Cast != m.Cast || f.End != m.StartedAt+srd521.HallucinatoryTerrainSeconds {
			continue
		}
		var input string
		var out []byte
		if db.QueryRow(ctx, `SELECT player_input,final_result#>'{AppliedToolCalls,0,Result,receipt}' FROM turn_attempts WHERE campaign_id=$1 AND id=$2 AND status='completed'`, campaign, f.Action).Scan(&input, &out) != nil {
			continue
		}
		var req struct {
			ActionID uuid.UUID    `json:"action_id"`
			Intent   ActionIntent `json:"intent"`
		}
		var receipt srd521.TerrainDiscoveryReceipt
		code, ok := strings.CutPrefix(input, "Prepared action: ")
		if ok && json.Unmarshal([]byte(code), &req) == nil && json.Unmarshal(out, &receipt) == nil && req.ActionID == f.Action && req.Intent.ActorID == actor && srd521.IsTerrainDiscovery(req.Intent.Kind, req.Intent.EntryID) && receipt.Cast == m.Cast && receipt.Discerned {
			return true
		}
	}
	return false
}
func prepareTerrainDiscovery(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	study := intent.Kind == srd521.AbilityCheck && intent.EntryID == srd521.TerrainStudy
	touch := intent.Kind == srd521.TerrainTouch
	base := ActionIntent{ActorID: pc.ID, Kind: srd521.AbilityCheck, Ability: "wisdom"}
	if study {
		base.Ability = "intelligence"
		base.Skill = "investigation"
	}
	p, err := prepareCharacterAction(ctx, campaign, pc, base, false)
	if err != nil {
		return nil, err
	}
	res := &StoredAction{Preview: p}
	if !p.Available {
		return res, nil
	}
	p.Intent = intent
	p.Available = false
	p.Reason = "No current authorized natural terrain observation."
	p.Options = nil
	p.Costs = nil
	p.SourceIDs = nil
	if !study {
		p.Modifier = nil
	}
	if pc.CurrentLocationID == nil || pc.ID != intent.ActorID || pc.UserID != campaign.CreatedBy || pc.HP <= 0 || pc.Status != "active" || intent.SlotLevel != 0 || intent.Quantity != 0 || intent.Coins != nil || intent.Load != nil || intent.Craft != nil || (!study && (intent.EntryID != "" || intent.Ability != "" || intent.Skill != "")) || (study && ((intent.Ability != "" && intent.Ability != "intelligence") || (intent.Skill != "" && intent.Skill != "investigation"))) {
		return res, nil
	}
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err == nil {
		conditions, err = WithSilence(ctx, db, campaign.ID, pc.ID, conditions)
	}
	if err != nil || conditions.IsIncapacitated() {
		return res, nil
	}
	var auth TerrainDiscoveryAuthorization
	now, err := ReadSpellClock(ctx, db, campaign.ID)
	if err != nil {
		return nil, err
	}
	if !readContact(pc.Stats, srd521.TerrainDiscoveryRulingKey, &auth) || auth.At != now || !auth.Ruling.Valid() || auth.Ruling.Witness.Creature != pc.ID || auth.Ruling.Witness.Scene != *pc.CurrentLocationID {
		return res, nil
	}
	r := auth.Ruling
	m, err := ReadTerrainDiscoveryMark(ctx, db, campaign.ID, pc.UserID, r, now, lock)
	if err != nil || m == nil {
		return res, err
	}
	if conditions.Has(srd521.ConditionBlinded) {
		v := false
		r.Witness.Sees = &v
	}
	if conditions.Has(srd521.ConditionDeafened) {
		v := false
		r.Witness.Hears = &v
	}
	if TerrainKnown(ctx, db, campaign.ID, pc.ID, pc.Stats, *m) {
		p.Options = []string{srd521.TerrainOverlay(r.Witness, *m)}
		p.Reason = "You alone have discerned this casting."
		return res, nil
	}
	pres := r.Witness.Presentation(m.Placement)
	for _, x := range []string{pres.Look, pres.Sound, pres.Smell} {
		if x != "" {
			p.Options = append(p.Options, x)
		}
	}
	if !study && !touch {
		p.Reason = "Current sensory observation only."
		return res, nil
	}
	if touch && !r.ObviousTouch || study && (!*r.Witness.Sees || r.ObviousTouch) {
		return res, nil
	}
	enc, err := ReadEncounter(ctx, db, campaign.ID)
	if err != nil {
		return nil, err
	}
	if enc != nil && enc.Status == "active" {
		p.Reason = "Terrain examination is qualified outside encounters only."
		return res, nil
	}
	res.TerrainDiscovery = &TerrainDiscoveryPlan{Mark: *m, Ruling: r, Now: now, Touch: touch}
	res.Clock = now
	raw, err := json.Marshal([]any{p.ExpectedRevision, res.TerrainDiscovery, intent})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("terrain-discovery:%x", sha256.Sum256(raw))
	p.Available = true
	p.Reason = ""
	if touch {
		p.Options = append(p.Options, "Physically examine the explicitly obvious tactile difference; no check.")
		p.Costs = []ActionCost{{ResourceID: "object-interaction", Amount: 1}}
	} else {
		p.Options = append(p.Options, "Study: Intelligence (Investigation) against the hidden source DC.")
		p.Costs = []ActionCost{{ResourceID: "action", Amount: 1}}
	}
	return res, nil
}
