package engine

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type BeastSpeechChoice struct {
	Target    uuid.UUID         `json:"target_id"`
	Name      string            `json:"name"`
	Revision  string            `json:"expected_revision"`
	Influence map[string]string `json:"influence"`
}
type BeastSpeechRequest struct {
	Actor    uuid.UUID `json:"actor_id"`
	Target   uuid.UUID `json:"target_id"`
	ID       uuid.UUID `json:"action_id"`
	Revision string    `json:"expected_revision"`
	Skill    string    `json:"skill,omitempty"`
}
type BeastSpeechReceipt struct {
	ID          uuid.UUID            `json:"action_id"`
	Target      uuid.UUID            `json:"target_id"`
	Cast        string               `json:"cast_id"`
	At          int                  `json:"campaign_second"`
	Skill       string               `json:"skill,omitempty"`
	Response    string               `json:"response"`
	Perceptions []string             `json:"perceptions,omitempty"`
	Check       *srd521.CheckReceipt `json:"check,omitempty"`
	Source      string               `json:"source_id"`
}
type beastSpeechContext struct {
	campaign   domain.Campaign
	pc         domain.PlayerCharacter
	sheet      *srd521.CharacterSheet
	conditions srd521.Conditions
	now        int
	cast       srd521.RangerEffect
}
type beastSpeechOption struct {
	public       BeastSpeechChoice
	intelligence int
	ruling       srd521.BeastSpeechRuling
}

func (s beastSpeechContext) options(ctx context.Context, tx pgx.Tx) ([]beastSpeechOption, error) {
	beasts, err := game.ReadSpeechBeasts(ctx, tx, s.campaign, s.pc, true)
	if err != nil {
		return nil, err
	}
	var prior int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM srd521_beast_speech_receipts WHERE campaign_id=$1 AND actor_id=$2`, s.campaign.ID, s.pc.ID).Scan(&prior); err != nil {
		return nil, err
	}
	out := []beastSpeechOption{}
	for _, beast := range beasts {
		var raw []byte
		var revision uuid.UUID
		err = tx.QueryRow(ctx, `SELECT ruling,revision FROM srd521_beast_speech_rulings WHERE campaign_id=$1 AND actor_id=$2 AND beast_id=$3 AND location_id=$4`, s.campaign.ID, s.pc.ID, beast.ID, *s.pc.CurrentLocationID).Scan(&raw, &revision)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var r srd521.BeastSpeechRuling
		if json.Unmarshal(raw, &r) != nil || !r.Valid(s.now) || !*r.MutualSpeech {
			continue
		}
		labels := map[string]string{}
		for _, i := range r.Influence {
			labels[i.Skill] = i.Request
		}
		hash := sha256.Sum256([]byte(fmt.Sprintf("%s/%s/%s/%s/%s/%s/%s/%d/%d/%d", s.campaign.ID, s.pc.ID, *s.pc.CurrentLocationID, beast.ID, revision, beast.Revision, s.cast.CastID, s.pc.UpdatedAt.UnixNano(), s.now, prior)))
		out = append(out, beastSpeechOption{public: BeastSpeechChoice{beast.ID, beast.Name, fmt.Sprintf("beast-speech-v1:%x", hash), labels}, ruling: r, intelligence: beast.Intelligence})
	}
	return out, nil
}
func (e *Engine) beastSpeechContext(ctx context.Context, tx pgx.Tx, campaign, owner, actor uuid.UUID, requireSpell bool) (beastSpeechContext, error) {
	var s beastSpeechContext
	if owner == uuid.Nil || actor == uuid.Nil {
		return s, ErrRulingNotFound
	}
	var err error
	s.campaign, s.pc, err = game.ReadActionSnapshot(ctx, tx, campaign, actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, ErrRulingNotFound
	}
	if err != nil {
		return s, err
	}
	if s.campaign.Status != "active" || s.pc.Status != "active" || s.pc.CurrentLocationID == nil || s.pc.HP <= 0 {
		return s, ErrRulingNotFound
	}
	encounter, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil {
		return s, err
	}
	if encounter != nil && encounter.Status == "active" {
		return s, ErrActionRefresh
	}
	if s.now, err = game.ReadSpellClock(ctx, tx, campaign); err != nil {
		return s, err
	}
	if requireSpell {
		var ok bool
		s.cast, ok = game.LiveBeastSpeech(s.pc, s.now)
		if !ok {
			return s, ErrActionRefresh
		}
		if s.conditions, err = srd521.DecodeConditions(s.pc.Stats); err == nil {
			s.conditions, err = game.WithSilence(ctx, tx, campaign, s.pc.ID, s.conditions)
		}
		if err != nil || s.conditions.IsIncapacitated() || s.conditions.Has(srd521.ConditionBlinded) || s.conditions.Has(srd521.ConditionDeafened) {
			return s, ErrActionRefresh
		}
		if s.sheet, err = srd521.Project(s.pc.Stats, s.pc.Level, s.pc.HP, s.pc.MaxHP, s.pc.Experience); err != nil {
			return s, ErrActionRefresh
		}
		if err = game.ApplyWards(ctx, tx, campaign, s.pc.ID, s.now, s.sheet); err != nil {
			return s, err
		}
	}
	return s, nil
}

func (e *Engine) SetBeastSpeechRuling(ctx context.Context, campaign, owner, actor, beast uuid.UUID, r srd521.BeastSpeechRuling) error {
	if owner == uuid.Nil || actor == uuid.Nil || beast == uuid.Nil {
		return ErrRulingNotFound
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	s, err := e.beastSpeechContext(ctx, tx, campaign, owner, actor, false)
	if err != nil {
		return err
	}
	if !r.Valid(s.now) {
		return RulingRefusal{Reason: "Invalid Beast communication ruling."}
	}
	found, err := game.ReadSpeechBeasts(ctx, tx, s.campaign, s.pc, true)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(found, func(b game.SpeechBeast) bool { return b.ID == beast }) {
		return ErrRulingNotFound
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO srd521_beast_speech_rulings(campaign_id,actor_id,beast_id,location_id,revision,ruling) VALUES($1,$2,$3,$4,$5,$6::jsonb) ON CONFLICT(campaign_id,actor_id,beast_id) DO UPDATE SET location_id=EXCLUDED.location_id,revision=EXCLUDED.revision,ruling=EXCLUDED.ruling`, campaign, actor, beast, *s.pc.CurrentLocationID, uuid.New(), raw)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (e *Engine) PreviewBeastSpeech(ctx context.Context, campaign, owner, actor uuid.UUID) ([]BeastSpeechChoice, error) {
	if owner == uuid.Nil {
		return nil, ErrRulingNotFound
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return nil, err
	}
	defer done()
	s, err := e.beastSpeechContext(ctx, tx, campaign, owner, actor, true)
	if err != nil {
		return nil, err
	}
	options, err := s.options(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := []BeastSpeechChoice{}
	for _, o := range options {
		out = append(out, o.public)
	}
	return out, nil
}

func (e *Engine) ConfirmBeastSpeech(ctx context.Context, campaign, owner uuid.UUID, q BeastSpeechRequest) (BeastSpeechReceipt, error) {
	var empty BeastSpeechReceipt
	if owner == uuid.Nil || q.Actor == uuid.Nil || q.ID == uuid.Nil || q.Target == uuid.Nil || q.Revision == "" || (q.Skill != "" && srd521.BeastInfluenceAbility(q.Skill) == "") {
		return empty, ErrActionRefresh
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return empty, err
	}
	defer done()
	_, _, err = game.ReadActionSnapshot(ctx, tx, campaign, q.Actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return empty, ErrRulingNotFound
	}
	if err != nil {
		return empty, err
	}
	input, _ := json.Marshal(q)
	hash := sha256.Sum256(input)
	var savedHash, raw []byte
	err = tx.QueryRow(ctx, `SELECT request_hash,receipt FROM srd521_beast_speech_receipts WHERE campaign_id=$1 AND actor_id=$2 AND action_id=$3`, campaign, q.Actor, q.ID).Scan(&savedHash, &raw)
	if err == nil {
		if string(savedHash) != string(hash[:]) {
			return empty, ErrActionIDConflict
		}
		err = json.Unmarshal(raw, &empty)
		return empty, err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return empty, err
	}
	s, err := e.beastSpeechContext(ctx, tx, campaign, owner, q.Actor, true)
	if err != nil {
		return empty, err
	}
	options, err := s.options(ctx, tx)
	if err != nil {
		return empty, err
	}
	i := slices.IndexFunc(options, func(o beastSpeechOption) bool { return o.public.Target == q.Target && o.public.Revision == q.Revision })
	if i < 0 {
		return empty, ErrActionRefresh
	}
	option := options[i]
	out := BeastSpeechReceipt{ID: q.ID, Target: q.Target, Cast: s.cast.CastID, At: s.now, Skill: q.Skill, Source: srd521.SourceID(srd521.SpeakWithAnimalsSpell)}
	allow := *option.ruling.VoluntaryDisclosure
	out.Response = "speaks"
	if q.Skill != "" {
		idx := slices.IndexFunc(option.ruling.Influence, func(i srd521.BeastInfluenceRuling) bool { return i.Skill == q.Skill })
		if idx < 0 {
			return empty, ErrActionRefresh
		}
		posture := option.ruling.Influence[idx].Posture
		var blocked bool
		// Keep the exact same form of urging on cooldown after a failed roll.
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM srd521_beast_speech_receipts WHERE campaign_id=$1 AND actor_id=$2 AND receipt->>'target_id'=$3::text AND receipt->>'skill'=$4 AND receipt->>'response'='hesitant-failure' AND (receipt->>'campaign_second')::int>$5)`, campaign, q.Actor, q.Target.String(), q.Skill, s.now-srd521.BeastPerceptionWindow).Scan(&blocked); err != nil {
			return empty, err
		}
		if blocked {
			return empty, RulingRefusal{Reason: "Wait before trying the same approach again."}
		}
		allow = posture == "willing"
		out.Response = posture
		if posture == "hesitant" {
			dice := e.actionDice
			if dice == nil {
				dice = actionDice{}
			}
			ability := srd521.BeastInfluenceAbility(q.Skill)
			guidance, err := game.GuidanceCastID(ctx, tx, campaign, q.Actor, q.Skill, s.now)
			if err != nil {
				return empty, err
			}
			enhanced, err := game.EnhanceAbilityCastID(ctx, tx, campaign, q.Actor, ability, s.now)
			if err != nil {
				return empty, err
			}
			check, err := srd521.ResolveCheck(s.sheet, srd521.Check{Kind: srd521.AbilityCheck, Ability: ability, Skill: q.Skill, Advantage: option.ruling.Attitude == "friendly", Disadvantage: option.ruling.Attitude == "hostile", Conditions: &s.conditions, Guidance: guidance, Enhanced: enhanced}, srd521.Difficulty{Value: max(15, option.intelligence), OutcomeKnown: true}, dice)
			if err != nil {
				return empty, err
			}
			actual := check.PlayerReceipt()
			out.Check = &actual
			allow = check.Success()
			out.Response = "hesitant-failure"
			if allow {
				out.Response = "hesitant-success"
			}
		}
	}
	if allow {
		for _, p := range option.ruling.Perceptions {
			if s.now-*p.At <= srd521.BeastPerceptionWindow {
				out.Perceptions = append(out.Perceptions, p.Text)
			}
		}
	}
	raw, err = json.Marshal(out)
	if err != nil {
		return empty, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO srd521_beast_speech_receipts(campaign_id,actor_id,action_id,request_hash,receipt) VALUES($1,$2,$3,$4,$5::jsonb)`, campaign, q.Actor, q.ID, hash[:], raw); err != nil {
		return empty, err
	}
	if err = recordRuling(ctx, tx, campaign, "srd521_private_conversation", struct{}{}, "A private conversation was resolved."); err != nil {
		return empty, err
	}
	return out, nil
}

func (e *Engine) CurrentBeastSpeechActor(ctx context.Context, campaign uuid.UUID) (uuid.UUID, error) {
	_, pc, err := e.actingSnapshot(ctx, campaign)
	return pc.ID, err
}

func (e *Engine) BeastSpeechResult(ctx context.Context, campaign, owner, actor, id uuid.UUID) (*BeastSpeechReceipt, error) {
	if owner == uuid.Nil || actor == uuid.Nil || id == uuid.Nil {
		return nil, ErrRulingNotFound
	}
	var raw []byte
	err := e.baseDB.QueryRow(ctx, `SELECT r.receipt FROM srd521_beast_speech_receipts r JOIN campaigns c ON c.id=r.campaign_id JOIN player_characters p ON p.id=r.actor_id AND p.campaign_id=c.id WHERE c.id=$1 AND c.created_by=$2 AND p.user_id=$2 AND p.id=$3 AND r.action_id=$4`, campaign, owner, actor, id).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out BeastSpeechReceipt
	if err = json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
