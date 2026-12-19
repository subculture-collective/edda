package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"strings"
)

const GazeRulingKey = "srd521_gaze_two_minds_ruling"
const GazeLinkKey = "srd521_gaze_two_minds_link"
const GazeConnect = "connect"
const GazeMaintain = "maintain"
const GazePerceive = "perceive"

type GazeRuling struct {
	Recipient         uuid.UUID `json:"recipient_id"`
	CasterLocation    uuid.UUID `json:"caster_location_id"`
	RecipientLocation uuid.UUID `json:"recipient_location_id"`
	SamePlane         *bool     `json:"same_plane"`
	Willing           *bool     `json:"willing"`
	Touch             *bool     `json:"touch"`
	View              *GazeView `json:"view,omitempty"`
}
type GazeView struct {
	Space  combat.Space `json:"space"`
	Visual string       `json:"visual"`
}

func (r GazeRuling) Valid() bool {
	return r.Recipient != uuid.Nil && r.CasterLocation != uuid.Nil && r.RecipientLocation != uuid.Nil && r.SamePlane != nil && r.Willing != nil && r.Touch != nil && (!*r.Touch || r.CasterLocation == r.RecipientLocation) && (r.View == nil || len(r.View.Visual) > 0 && len(r.View.Visual) <= 500 && strings.TrimSpace(r.View.Visual) == r.View.Visual && r.View.Space.Door == "" && r.View.Space.Validate() == nil)
}

type GazeLink struct {
	ID        uuid.UUID `json:"source_id"`
	Latest    uuid.UUID `json:"latest_action_id"`
	Encounter uuid.UUID `json:"encounter_id"`
	Caster    uuid.UUID `json:"caster_id"`
	Recipient uuid.UUID `json:"recipient_id"`
	EndRound  int       `json:"ends_round"`
	EndTurn   int       `json:"ends_turn"`
}

func (s GazeLink) Live(e *combat.Encounter, owner uuid.UUID) bool {
	return e != nil && e.Status == "active" && s.ID != uuid.Nil && s.Latest != uuid.Nil && s.Encounter == e.ID && s.Caster == owner && s.Recipient != uuid.Nil && s.Recipient != owner && s.EndRound > 1 && s.EndTurn >= 0 && s.EndTurn < len(e.Actors) && e.Actors[s.EndTurn].ID == owner && (e.Round < s.EndRound || e.Round == s.EndRound && e.Turn <= s.EndTurn)
}

type GazePlan struct {
	Ruling            GazeRuling
	Link              GazeLink
	RecipientRevision string
	Mode              string
}
type GazeReceipt struct {
	Link    GazeLink `json:"link"`
	Outcome string   `json:"outcome"`
	Sources []string `json:"source_ids"`
}

func GazeRecipient(ctx context.Context, db statedb.DBTX, campaign, owner uuid.UUID, pc domain.PlayerCharacter, r GazeRuling, lock bool) (domain.PlayerCharacter, bool, error) {
	if !r.Valid() || pc.ID == r.Recipient || pc.CurrentLocationID == nil || *pc.CurrentLocationID != r.CasterLocation {
		return domain.PlayerCharacter{}, false, nil
	}
	_, subject, err := ReadActionSnapshot(ctx, db, campaign, r.Recipient, owner, lock)
	if errors.Is(err, pgx.ErrNoRows) {
		return subject, false, nil
	}
	if err != nil {
		return subject, false, err
	}
	return subject, subject.CurrentLocationID != nil && *subject.CurrentLocationID == r.RecipientLocation && subject.HP > 0 && subject.Status == "active", nil
}
func GazeEntitled(pc domain.PlayerCharacter) bool {
	s, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	return err == nil && srd521.IsSpellCohortFixture(s) && srd521.WarlockLevel(s) >= srd521.GazeTwoMindsLevel && srd521.HasFeature(s, srd521.FeatureGazeTwoMinds)
}
func prepareGaze(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	p, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if err != nil {
		return nil, err
	}
	res := &StoredAction{Preview: p}
	p.Intent = intent
	if !p.Available {
		return res, nil
	}
	p.Available = false
	p.Modifier = nil
	p.Options = nil
	p.Costs = nil
	p.SourceIDs = nil
	p.Reason = "No current authorized Gaze of Two Minds connection."
	if pc.ID != intent.ActorID || pc.UserID != campaign.CreatedBy || !GazeEntitled(pc) || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || intent.Quantity != 0 || intent.Coins != nil || intent.Load != nil || intent.Craft != nil {
		return res, nil
	}
	enc, err := ReadEncounter(ctx, db, campaign.ID)
	if err != nil {
		return nil, err
	}
	if enc == nil || enc.Status != "active" {
		p.Reason = "Gaze of Two Minds needs an encounter that tracks the caster's own turns."
		return res, nil
	}
	var r GazeRuling
	if !readContact(pc.Stats, GazeRulingKey, &r) {
		return res, nil
	}
	subject, ok, err := GazeRecipient(ctx, db, campaign.ID, pc.UserID, pc, r, lock)
	if err != nil || !ok {
		return res, err
	}
	var l GazeLink
	_ = readContact(pc.Stats, GazeLinkKey, &l)
	live := l.Live(enc, pc.ID) && l.Recipient == r.Recipient && verifiedGaze(ctx, db, campaign.ID, l)
	if intent.EntryID == GazePerceive {
		if !live || r.View == nil {
			return res, nil
		}
		c, err := srd521.DecodeConditions(subject.Stats)
		if err != nil || c.Has(srd521.ConditionBlinded) {
			return res, nil
		}
		now, err := ReadSpellClock(ctx, db, campaign.ID)
		if err != nil {
			return nil, err
		}
		facts := ReadSenses(subject.Stats)
		if facts == nil {
			facts = &combat.Senses{}
		} else {
			copy := *facts
			facts = &copy
		}
		effects, err := srd521.DecodeRangerEffects(subject.Stats)
		if err != nil {
			return nil, err
		}
		for _, effect := range effects {
			if effect.Spell == srd521.DarkvisionSpell && effect.StartedAt <= now && now < effect.ExpiresAt {
				facts.DarkvisionFeet = max(facts.DarkvisionFeet, effect.Potency)
			}
		}
		if view, err := r.View.Space.Sight(facts); err == nil && view.Seen {
			p.Options = []string{r.View.Visual}
			p.SourceIDs = append([]string{srd521.GazeTwoMindsSource}, view.SourceIDs...)
			if view.Darkvision {
				p.Options = append(p.Options, "Seen through the linked creature's Darkvision.")
			}
			p.Reason = "Read-only perception through the linked creature."
		} else {
			p.Reason = "The linked creature cannot see an authorized observation here."
		}
		return res, nil
	}
	if enc.Active().ID != pc.ID || !enc.Budget.BonusAction || enc.AlertSwap || enc.Active().IsIncapacitated() {
		p.Reason = "Gaze of Two Minds needs the caster's own unspent Bonus Action."
		return res, nil
	}
	if !*r.SamePlane {
		p.Reason = "Gaze of Two Minds needs a trusted same-plane connection."
		return res, nil
	}
	switch intent.EntryID {
	case GazeConnect:
		if !*r.Willing || !*r.Touch {
			p.Reason = "Connect only by touching the willing authorized creature."
			return res, nil
		}
	case GazeMaintain:
		if !live || enc.Round != l.EndRound || enc.Turn != l.EndTurn {
			p.Reason = "Maintain the connection on its next own turn before it ends."
			return res, nil
		}
	default:
		return res, nil
	}
	res.Encounter = enc
	res.Gaze = &GazePlan{Ruling: r, Link: l, RecipientRevision: subject.UpdatedAt.String(), Mode: intent.EntryID}
	payload, err := json.Marshal([]any{p.ExpectedRevision, res.Gaze, enc.TurnIdentity(), enc.Budget})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("gaze-v1:%x", sha256.Sum256(payload))
	p.Available = true
	p.Reason = ""
	p.Options = []string{"Perceive through the authorized creature until the end of your next turn. Borrowed casting origin is unavailable."}
	p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}}
	p.SourceIDs = []string{srd521.GazeTwoMindsSource}
	return res, nil
}

func verifiedGaze(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, l GazeLink) bool {
	var input string
	var raw []byte
	if db.QueryRow(ctx, `SELECT player_input,final_result#>'{AppliedToolCalls,0,Result,receipt}' FROM turn_attempts WHERE campaign_id=$1 AND id=$2 AND status='completed'`, campaign, l.Latest).Scan(&input, &raw) != nil {
		return false
	}
	var req struct {
		ActionID uuid.UUID    `json:"action_id"`
		Intent   ActionIntent `json:"intent"`
	}
	var receipt GazeReceipt
	code, ok := strings.CutPrefix(input, "Prepared action: ")
	return ok && json.Unmarshal([]byte(code), &req) == nil && json.Unmarshal(raw, &receipt) == nil && req.ActionID == l.Latest && req.Intent.ActorID == l.Caster && req.Intent.Kind == srd521.FeatureGazeTwoMinds && (req.Intent.EntryID == GazeConnect || req.Intent.EntryID == GazeMaintain) && receipt.Link == l
}
