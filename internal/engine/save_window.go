package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// errSaveWaits stops an action at a failed saving throw that its character can
// still answer. ConfirmAction rolls the transaction back and holds the action.
var errSaveWaits = errors.New("a failed saving throw waits for its choice")

// saveWindow is what one confirmed action knows about its character's failed
// saving throws. It keeps every face the action rolls, so an action that stops
// at a failed save goes on later with the same dice: the first run is undone,
// and the second one rolls the kept faces first and new ones after them.
type saveWindow struct {
	dice  srd521.Dice
	rolls []srd521.HeldFace
	next  int

	tx              pgx.Tx
	ctx             context.Context
	campaign, actor uuid.UUID
	// fight is the action's encounter as it stands now, or nil.
	fight func() *combat.Encounter

	// request is the action as it was first confirmed.
	request PreparedAction
	// answers are the choices made so far, in the order of the failed saves, and
	// told how many of them an earlier result already described.
	answers []string
	asked   int
	told    int
	resumed bool
	done    []srd521.AnsweredSave
	// spent are the counters the choices raised, by their path in the stats, and
	// fated says that one of them was Improve Fate.
	spent map[string]int
	fated bool
	// waits is the failed save that stopped this run.
	waits *srd521.HeldSave
}

// Intn implements srd521.Dice.
func (w *saveWindow) Intn(n int) int {
	if w.next < len(w.rolls) {
		if kept := w.rolls[w.next]; kept.Sides == n {
			w.next++
			return kept.Face
		}
		// The scene changed while the choice waited: the rest no longer fits.
		w.rolls = w.rolls[:w.next]
	}
	face := w.dice.Intn(n)
	w.rolls = append(w.rolls, srd521.HeldFace{Sides: n, Face: face})
	w.next++
	return face
}

// AnswerSave implements srd521.SaveWindow.
func (w *saveWindow) AnswerSave(f srd521.FailedSaveFacts) (*srd521.SaveChoice, error) {
	if w.tx == nil || f.Saver != w.actor.String() {
		return nil, nil
	}
	if err := w.keepSpent(); err != nil {
		return nil, err
	}
	var level, hp, maxHP, xp int
	var stats []byte
	if err := w.tx.QueryRow(w.ctx, `SELECT level,hp,max_hp,experience,stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, w.actor, w.campaign).Scan(&level, &hp, &maxHP, &xp, &stats); err != nil {
		return nil, fmt.Errorf("read the saving character: %w", err)
	}
	sheet, err := srd521.Project(stats, level, hp, maxHP, xp)
	if err != nil {
		// A character without a readable sheet has no feature to use.
		return nil, nil
	}
	fight := w.fight()
	now, err := damageClock(w.ctx, w.tx, w.campaign, fight)
	if err != nil {
		return nil, err
	}
	facts, err := game.SaveFacts(w.ctx, w.tx, w.campaign, w.actor, stats, f.Ability, now)
	if err != nil {
		return nil, err
	}
	facts.Single = f.Single
	if activeEncounter(fight) && (fight.Reaction == nil || !fight.Reaction.Available) {
		facts.Ring = nil
	}
	options := srd521.FailedSaveOptions(sheet, facts)
	if f.Fixed {
		options = srd521.WithoutAddedDice(options)
	}
	if len(options) < 2 {
		return nil, nil
	}
	w.asked++
	if w.asked > len(w.answers) {
		w.waits = &srd521.HeldSave{Ability: f.Ability, Total: f.Total, DC: f.DC, Against: f.Against, Options: options, Rolls: slices.Clone(w.rolls[:w.next]), Answers: w.answers}
		if facts.Ring != nil {
			w.waits.Ring = facts.Ring.Name
		}
		return nil, errSaveWaits
	}
	choice := w.answers[w.asked-1]
	if choice == srd521.FailedSaveAccept || !slices.Contains(options, choice) {
		return nil, nil
	}
	var ring *srd521.RingSave
	if choice == srd521.FailedSaveRing {
		spend, err := srd521.SpendCharges(sheet, 1, w)
		if err != nil {
			return nil, err
		}
		ring = &srd521.RingSave{Item: facts.Ring.Name, Charge: spend, Before: facts.Ring.Charges, After: facts.Ring.Charges - spend.Spent}
		if activeEncounter(fight) {
			fight.Reaction.Available = false
		}
	}
	if err := spendSaveChoice(w.ctx, w.tx, w.campaign, w.actor, choice, facts.Ring, ring); err != nil {
		return nil, err
	}
	if err := w.noteSpent(choice); err != nil {
		return nil, err
	}
	return &srd521.SaveChoice{Option: choice, Sheet: sheet, Held: facts.Held, Ring: ring, Record: func(a srd521.AnsweredSave) { w.done = append(w.done, a) }}, nil
}

// noteSpent remembers the counter that a choice raised.
func (w *saveWindow) noteSpent(choice string) error {
	w.fated = w.fated || choice == srd521.FailedSaveFate
	path := map[string]string{
		srd521.FailedSaveIndomitable: "{srd521,features,indomitable_spent}",
		srd521.FailedSaveOwnLuck:     "{srd521,features,own_luck_spent}",
		srd521.FailedSaveLuck:        "{srd521,features,luck_spent}",
		srd521.FailedSaveSurvivor:    "{srd521,monk,focus_spent}",
	}[choice]
	if path == "" {
		return nil
	}
	var after int
	if err := w.tx.QueryRow(w.ctx, `SELECT COALESCE((stats#>>$3::text[])::int,0) FROM player_characters WHERE id=$1 AND campaign_id=$2`, w.actor, w.campaign, path).Scan(&after); err != nil {
		return err
	}
	if w.spent == nil {
		w.spent = map[string]int{}
	}
	w.spent[path] = after
	return nil
}

// keepSpent keeps what the choices spent. A step of the action that read the
// character before the failed save, such as losing Concentration, saves its
// older counters afterwards.
func (w *saveWindow) keepSpent() error {
	for path, after := range w.spent {
		if _, err := w.tx.Exec(w.ctx, `UPDATE player_characters SET stats=jsonb_set(stats,$3::text[],to_jsonb($4::int)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND COALESCE((stats#>>$3::text[])::int,0)<$4::int`, w.actor, w.campaign, path, after); err != nil {
			return err
		}
	}
	if !w.fated {
		return nil
	}
	_, err := w.tx.Exec(w.ctx, `UPDATE player_characters SET stats=`+spendFate+` WHERE id=$1 AND campaign_id=$2`, w.actor, w.campaign)
	return err
}

// notes tell what the features did that no earlier result described.
func (w *saveWindow) notes() string {
	text := ""
	for _, a := range w.done[min(w.told, len(w.done)):] {
		text += a.Note()
	}
	return text
}

// spendSaveChoice saves what one choice on a failed save spends.
func spendSaveChoice(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, choice string, worn *srd521.EvasionRing, ring *srd521.RingSave) error {
	counted := func(key string) string {
		return `jsonb_set(stats,'{srd521,features,` + key + `}',to_jsonb(COALESCE((stats#>>'{srd521,features,` + key + `}')::int,0)+1))`
	}
	var update string
	switch choice {
	case srd521.FailedSaveAccept:
		return nil
	case srd521.FailedSaveIndomitable:
		update = counted("indomitable_spent")
	case srd521.FailedSaveOwnLuck:
		update = counted("own_luck_spent")
	case srd521.FailedSaveSurvivor:
		update = fmt.Sprintf(`jsonb_set(stats,'{srd521,monk,focus_spent}',to_jsonb(COALESCE((stats#>>'{srd521,monk,focus_spent}')::int,0)+%d))`, srd521.SurvivorFocus)
	case srd521.FailedSaveLuck:
		update = `jsonb_set(stats,'{srd521,features,luck_spent}','1'::jsonb)`
	case srd521.FailedSaveInspiration:
		update = `stats-'` + srd521.HeldInspirationKey + `'`
	case srd521.FailedSaveFate:
		update = spendFate
	case srd521.FailedSaveHeroic:
		update = `stats||jsonb_build_object('srd521_heroic_inspiration',false)`
	case srd521.FailedSaveRing:
		if worn == nil || ring == nil {
			return ErrActionRefresh
		}
		item, err := uuid.Parse(worn.ItemID)
		if err != nil {
			return ErrActionRefresh
		}
		return setItemProperties(ctx, tx, campaign, actor, item, map[string]any{srd521.ItemChargesKey: ring.After})
	default:
		return ErrActionRefresh
	}
	return guarded(ctx, tx, `UPDATE player_characters SET stats=`+update+`,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, actor, campaign)
}

// ConfirmAction revalidates, rolls and records a check and history in one short
// transaction, under the same campaign exclusion used by narrative turns.
// Replays consult the receipt before revision validation and never roll again.
//
// An action in which the character fails a saving throw that a feature may
// answer is held instead: nothing of it applies, and it goes on with the same
// dice once the player has chosen (docs/failed-save-window.md).
func (e *Engine) ConfirmAction(ctx context.Context, campaignID uuid.UUID, request PreparedAction) (*TurnResult, error) {
	if e.turnDB == nil || request.ActionID == uuid.Nil || request.ExpectedRevision == "" {
		return nil, ErrActionRefresh
	}
	release, err := e.acquireTurn(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	defer release()
	window := &saveWindow{request: request}
	result, err := e.confirmAction(ctx, campaignID, request, window)
	switch {
	case window.waits != nil:
		return e.holdAction(ctx, campaignID, request, window)
	case window.resumed && errors.Is(err, ErrActionRefresh):
		// What was held can't go on any more, so nothing of it happens.
		window.waits, window.done = nil, nil
		return e.holdAction(ctx, campaignID, request, window)
	}
	return result, err
}

// resume reads the held action a failed-save choice answers and makes it the
// action to confirm, under the choice's own ID.
func (w *saveWindow) resume(held *srd521.HeldSave, choice PreparedAction) error {
	var action PreparedAction
	if err := json.Unmarshal(held.Request, &action); err != nil || action.Intent.ActorID != choice.Intent.ActorID {
		return fmt.Errorf("unsupported failed saving throw state")
	}
	w.request, w.rolls, w.resumed = action, held.Rolls, true
	w.answers, w.told = append(slices.Clone(held.Answers), choice.Intent.EntryID), len(held.Answers)
	return nil
}

// holdAction records that the action waits for the player's choice, or, without
// a failed save to wait for, that a held action is dropped.
func (e *Engine) holdAction(ctx context.Context, campaignID uuid.UUID, request PreparedAction, w *saveWindow) (*TurnResult, error) {
	tx, err := e.turnDB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer rollbackTurnTx(tx)
	_, pc, err := game.ReadActionSnapshot(ctx, tx, campaignID, request.Intent.ActorID, uuid.Nil, true)
	if err != nil {
		return nil, err
	}
	identity, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	payload := map[string]any{}
	narrative := "What was happening can't go on any more, so nothing of it happens and nothing is spent."
	update, args := `stats-'`+srd521.HeldSaveKey+`'`, []any{pc.ID, campaignID}
	if w.waits != nil {
		if w.waits.Request, err = json.Marshal(w.request); err != nil {
			return nil, err
		}
		state, err := json.Marshal(w.waits)
		if err != nil {
			return nil, err
		}
		args = append(args, state)
		update = `jsonb_set(stats,'{` + srd521.HeldSaveKey + `}',$3::jsonb)`
		narrative = w.notes() + " " + w.waits.Failed() + " Choose what you do about it. Everything else that is happening waits for that."
		narrative = narrative[1:]
		payload["waiting"] = w.waits.Waiting()
		if told := w.done[min(w.told, len(w.done)):]; len(told) > 0 {
			payload["answered_saves"] = told
		}
	}
	if err := guarded(ctx, tx, `UPDATE player_characters SET stats=`+update+`,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, args...); err != nil {
		return nil, err
	}
	var turn int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(turn_number),0)+1 FROM session_logs WHERE campaign_id=$1`, campaignID).Scan(&turn); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	result := &TurnResult{ActionID: request.ActionID, TurnNumber: turn, Narrative: narrative, AppliedToolCalls: []AppliedToolCall{{Tool: "srd_failed_save", Result: encoded}}}
	data, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	calls, err := marshalAppliedToolCalls(result.AppliedToolCalls)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO turn_attempts(id,campaign_id,turn_number,player_input,status,calls,final_narrative,final_result) VALUES($1,$2,$3,$4,'completed',$5,$6,$7)`, db.ToPgUUID(request.ActionID), campaignID, turn, game.PreparedInputPrefix+string(identity), calls, narrative, data); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,tool_calls) VALUES($1,$2,$3,'game_action',$4,$5)`, campaignID, turn, "Wait for a failed saving throw", narrative, calls); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE campaigns SET updated_at=clock_timestamp() WHERE id=$1`, campaignID); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return result, nil
}
