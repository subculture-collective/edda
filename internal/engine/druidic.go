package engine

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type DruidicPreview struct {
	Revision string                     `json:"revision"`
	Known    bool                       `json:"knows_druidic"`
	Source   *srd521.LanguageProvenance `json:"language_source,omitempty"`
	Text     []string                   `json:"text,omitempty"`
}

type DruidicRequest struct {
	Actor    uuid.UUID `json:"actor_id"`
	ID       uuid.UUID `json:"action_id"`
	Revision string    `json:"expected_revision"`
	Kind     string    `json:"kind"`
	Text     string    `json:"text,omitempty"`
}

type DruidicReceipt struct {
	Kind           string                     `json:"kind"`
	Source         string                     `json:"source_id"`
	LanguageSource *srd521.LanguageProvenance `json:"language_source,omitempty"`
	ID             uuid.UUID                  `json:"action_id"`
	Presence       bool                       `json:"presence"`
	Written        bool                       `json:"written"`
	Text           []string                   `json:"text,omitempty"`
	Check          *srd521.CheckReceipt       `json:"check,omitempty"`
}

func druidicSnapshot(ctx context.Context, tx pgx.Tx, campaign, owner, actor uuid.UUID) (domain.PlayerCharacter, *srd521.CharacterSheet, DruidicPreview, error) {
	if owner == uuid.Nil || actor == uuid.Nil {
		return domain.PlayerCharacter{}, nil, DruidicPreview{}, ErrRulingNotFound
	}
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrRulingNotFound
	}
	if err != nil {
		return pc, nil, DruidicPreview{}, err
	}
	if c.Status != "active" || pc.Status != "active" || pc.CurrentLocationID == nil || pc.HP <= 0 {
		return pc, nil, DruidicPreview{}, ErrRulingNotFound
	}
	var knownLocation bool
	if err = tx.QueryRow(ctx, `SELECT player_known FROM locations WHERE campaign_id=$1 AND id=$2`, campaign, *pc.CurrentLocationID).Scan(&knownLocation); errors.Is(err, pgx.ErrNoRows) {
		err = ErrRulingNotFound
	}
	if err != nil {
		return pc, nil, DruidicPreview{}, err
	}
	if !knownLocation {
		return pc, nil, DruidicPreview{}, ErrRulingNotFound
	}
	encounter, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil {
		return pc, nil, DruidicPreview{}, err
	}
	if encounter != nil && encounter.Status == "active" {
		return pc, nil, DruidicPreview{}, ErrActionRefresh
	}
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err != nil || conditions.IsIncapacitated() || conditions.Has(srd521.ConditionBlinded) {
		return pc, nil, DruidicPreview{}, ErrActionRefresh
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return pc, nil, DruidicPreview{}, ErrRulingNotFound
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return pc, nil, DruidicPreview{}, err
	}
	if err := game.ApplyWards(ctx, tx, campaign, pc.ID, now, sheet); err != nil {
		return pc, nil, DruidicPreview{}, err
	}
	var stats struct {
		Build *srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(pc.Stats, &stats) != nil {
		return pc, nil, DruidicPreview{}, ErrRulingNotFound
	}
	var prior int
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM srd521_druidic_receipts WHERE campaign_id=$1 AND actor_id=$2`, campaign, actor).Scan(&prior); err != nil {
		return pc, nil, DruidicPreview{}, err
	}
	// The revision contains only the actor's own readable state and attempts.
	// In particular it does not change when another actor leaves an inscription.
	h := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%s|%d|%d", campaign, actor, *pc.CurrentLocationID, pc.UpdatedAt.UnixNano(), prior)))
	pre := DruidicPreview{Revision: fmt.Sprintf("druidic-v1:%x", h)}
	if src, ok := srd521.DruidicKnowledge(stats.Build, sheet); ok {
		pre.Known = true
		pre.Source = &src
	}
	return pc, sheet, pre, nil
}

func (e *Engine) PreviewDruidic(ctx context.Context, campaign, owner, actor uuid.UUID) (DruidicPreview, error) {
	if owner == uuid.Nil {
		return DruidicPreview{}, ErrRulingNotFound
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return DruidicPreview{}, err
	}
	defer done()
	pc, _, preview, err := druidicSnapshot(ctx, tx, campaign, owner, actor)
	if err == nil && preview.Known {
		preview.Text, err = druidicText(ctx, tx, campaign, *pc.CurrentLocationID)
	}
	return preview, err
}

func (e *Engine) ConfirmDruidic(ctx context.Context, campaign, owner uuid.UUID, req DruidicRequest) (DruidicReceipt, error) {
	empty := DruidicReceipt{}
	if owner == uuid.Nil || req.Actor == uuid.Nil || req.ID == uuid.Nil || req.Revision == "" {
		return empty, ErrRulingNotFound
	}
	if (req.Kind != "write" && req.Kind != "search") || (req.Kind == "search" && req.Text != "") || (req.Kind == "write" && (!utf8.ValidString(req.Text) || utf8.RuneCountInString(req.Text) > 600 || strings.TrimSpace(req.Text) == "" || strings.ContainsFunc(req.Text, func(r rune) bool { return unicode.IsControl(r) && r != '\n' }))) {
		return empty, RulingRefusal{Reason: "Choose search or write a nonempty Druidic message, up to 600 characters."}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return empty, err
	}
	defer done()
	// A replay still needs ownership before touching the private receipt, but
	// is independent of later locations, searches, or reconfiguration.
	_, actor, err := game.ReadActionSnapshot(ctx, tx, campaign, req.Actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return empty, ErrRulingNotFound
	}
	if err != nil {
		return empty, err
	}
	if actor.ID != req.Actor {
		return empty, ErrRulingNotFound
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return empty, err
	}
	hash := sha256.Sum256(raw)
	var oldHash, oldReceipt []byte
	err = tx.QueryRow(ctx, `SELECT request_hash,result FROM srd521_druidic_receipts WHERE campaign_id=$1 AND actor_id=$2 AND action_id=$3`, campaign, req.Actor, req.ID).Scan(&oldHash, &oldReceipt)
	if err == nil {
		if string(oldHash) != string(hash[:]) {
			return empty, ErrActionIDConflict
		}
		var saved DruidicReceipt
		err = json.Unmarshal(oldReceipt, &saved)
		return saved, err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return empty, err
	}
	pc, sheet, pre, err := druidicSnapshot(ctx, tx, campaign, owner, req.Actor)
	if err != nil {
		return empty, err
	}
	if req.Revision != pre.Revision {
		return empty, ErrActionRefresh
	}
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err != nil || conditions.IsIncapacitated() {
		return empty, ErrActionRefresh
	}
	out := DruidicReceipt{ID: req.ID, Kind: req.Kind, Source: srd521.DruidicSource, LanguageSource: pre.Source}
	if req.Kind == "write" {
		if !pre.Known {
			return empty, ErrActionRefresh
		}
		if _, err = tx.Exec(ctx, `INSERT INTO srd521_druidic_inscriptions (id,campaign_id,location_id,author_id,body) VALUES ($1,$2,$3,$4,$5)`, uuid.New(), campaign, *pc.CurrentLocationID, req.Actor, req.Text); err != nil {
			return empty, err
		}
		out.Written = true
	} else {
		detects := pre.Known
		if !detects {
			dice := e.actionDice
			if dice == nil {
				dice = actionDice{}
			}
			now, err := game.ReadSpellClock(ctx, tx, campaign)
			if err != nil {
				return empty, err
			}
			guidance, err := game.GuidanceCastID(ctx, tx, campaign, pc.ID, "investigation", now)
			if err != nil {
				return empty, err
			}
			enhanced, err := game.EnhanceAbilityCastID(ctx, tx, campaign, pc.ID, "intelligence", now)
			if err != nil {
				return empty, err
			}
			roll, err := srd521.ResolveCheck(sheet, srd521.Check{Kind: srd521.AbilityCheck, Ability: "intelligence", Skill: "investigation", Guidance: guidance, Enhanced: enhanced, Conditions: &conditions}, srd521.Difficulty{Value: 15, PlayerKnown: true, OutcomeKnown: true}, dice)
			if err != nil {
				return empty, err
			}
			check := roll.PlayerReceipt()
			out.Check = &check
			detects = roll.Success()
		}
		if detects && pre.Known {
			out.Text, err = druidicText(ctx, tx, campaign, *pc.CurrentLocationID)
			if err != nil {
				return empty, err
			}
			out.Presence = len(out.Text) > 0
		} else if detects {
			if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM srd521_druidic_inscriptions WHERE campaign_id=$1 AND location_id=$2)`, campaign, *pc.CurrentLocationID).Scan(&out.Presence); err != nil {
				return empty, err
			}
		}
	}
	raw, err = json.Marshal(out)
	if err != nil {
		return empty, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO srd521_druidic_receipts (campaign_id,actor_id,action_id,request_hash,result) VALUES ($1,$2,$3,$4,$5::jsonb)`, campaign, req.Actor, req.ID, hash[:], raw); err != nil {
		return empty, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response) SELECT $1,COALESCE(MAX(turn_number),0)+1,'Private action','meta','A private action was resolved.' FROM session_logs WHERE campaign_id=$1`, campaign); err != nil {
		return empty, err
	}
	return out, tx.Commit(ctx)
}

func druidicText(ctx context.Context, tx pgx.Tx, campaign, location uuid.UUID) ([]string, error) {
	rows, err := tx.Query(ctx, `SELECT body FROM srd521_druidic_inscriptions WHERE campaign_id=$1 AND location_id=$2 ORDER BY created_at,id`, campaign, location)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (e *Engine) DruidicResult(ctx context.Context, campaign, owner, actor, id uuid.UUID) (*DruidicReceipt, error) {
	if owner == uuid.Nil || actor == uuid.Nil || id == uuid.Nil {
		return nil, ErrRulingNotFound
	}
	var raw []byte
	err := e.baseDB.QueryRow(ctx, `SELECT d.result FROM srd521_druidic_receipts d JOIN campaigns c ON d.campaign_id=c.id JOIN player_characters p ON p.id=d.actor_id AND p.campaign_id=c.id WHERE c.id=$1 AND c.created_by=$2 AND p.user_id=$2 AND p.id=$3 AND d.action_id=$4`, campaign, owner, actor, id).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out DruidicReceipt
	if err = json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CurrentDruidicActor uses the same selected actor as other terminal controls.
func (e *Engine) CurrentDruidicActor(ctx context.Context, campaign uuid.UUID) (uuid.UUID, error) {
	_, pc, err := e.actingSnapshot(ctx, campaign)
	return pc.ID, err
}
