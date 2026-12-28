package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// errSaveWaits stops an action at a failed saving throw, or another roll, that
// its character can still answer. ConfirmAction rolls the transaction back and
// holds the action.
var errSaveWaits = errors.New("a failed saving throw waits for its choice")

// saveWindow is what one confirmed action knows about its character's failed
// saving throws and the other rolls the character may answer. It keeps every
// face the action rolls, so an action that stops at one goes on later with the
// same dice: the first run is undone, and the second one rolls the kept faces
// first and new ones after them.
type saveWindow struct {
	dice  srd521.Dice
	rolls []srd521.HeldFace
	next  int

	tx              pgx.Tx
	ctx             context.Context
	campaign, actor uuid.UUID
	// fight is the action's encounter as it stands now, or nil. unseen is a
	// creature in it that the player knows only by its sounds.
	fight  func() *combat.Encounter
	unseen uuid.UUID

	// request is the action as it was first confirmed.
	request PreparedAction
	// answers are the choices made so far, in the order of the rolls, and told
	// how many of them an earlier result already described.
	answers []string
	asked   int
	told    int
	resumed bool
	done    []answeredRoll
	// spent are the counters the choices raised, by their path in the stats, and
	// fated says that one of them was Improve Fate.
	spent map[string]int
	fated bool
	// waits is the roll that stopped this run.
	waits *srd521.HeldSave
}

// answeredRoll is what a feature did about one roll: at is the choice's place
// among the action's choices. test is a failed check or a missed attack; the
// attack's own receipt already tells of it.
type answeredRoll struct {
	at   int
	save srd521.AnsweredSave
	test *srd521.RollChoiceReceipt
}

// playerRoller names the character as the one who makes a roll.
func playerRoller(pc domain.PlayerCharacter) srd521.Roller {
	return srd521.Roller{ID: pc.ID.String(), Name: pc.Name}
}

// creatureRoller names a creature in the fight as the one who makes a roll.
func creatureRoller(a *combat.EncounterActor) srd521.Roller {
	return srd521.Roller{ID: a.ID.String(), Name: a.Name}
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
	sheet, stats, now, err := w.character()
	if sheet == nil || err != nil {
		return nil, err
	}
	fight := w.fight()
	facts, err := game.SaveFacts(w.ctx, w.tx, w.campaign, w.actor, stats, f.Ability, now)
	if err != nil {
		return nil, err
	}
	facts.Single = f.Single
	if activeEncounter(fight) && (fight.Reaction == nil || !fight.Reaction.Available) {
		facts.Ring, facts.Scarab = nil, nil
	}
	if !f.Deathly {
		facts.Scarab = nil
	}
	options := srd521.FailedSaveOptions(sheet, facts)
	if f.Fixed {
		options = srd521.WithoutAddedDice(options)
	}
	if len(options) < 2 {
		return nil, nil
	}
	held := srd521.HeldSave{Ability: f.Ability, Total: f.Total, DC: f.DC, Against: f.Against, Options: options}
	if facts.Ring != nil {
		held.Ring = facts.Ring.Name
	}
	choice, err := w.ask(held)
	if err != nil || choice == srd521.FailedSaveAccept {
		return nil, err
	}
	var ring *srd521.RingSave
	worn := facts.Ring
	if choice == srd521.FailedSaveScarab {
		worn = facts.Scarab
	}
	if choice == srd521.FailedSaveRing || choice == srd521.FailedSaveScarab {
		spend, err := srd521.SpendCharges(sheet, 1, w)
		if err != nil {
			return nil, err
		}
		ring = &srd521.RingSave{Item: worn.Name, Charge: spend, Before: worn.Charges, After: worn.Charges - spend.Spent}
		ring.Gone = choice == srd521.FailedSaveScarab && ring.After == 0
		if activeEncounter(fight) {
			fight.Reaction.Available = false
		}
	}
	if err := spendSaveChoice(w.ctx, w.tx, w.campaign, w.actor, choice, worn, ring); err != nil {
		return nil, err
	}
	if err := w.noteSpent(choice); err != nil {
		return nil, err
	}
	return &srd521.SaveChoice{Option: choice, Sheet: sheet, Held: facts.Held, Ring: ring, Record: w.record()}, nil
}

// AnswerTest implements srd521.SaveWindow for the character's own failed ability
// check or missed attack roll.
func (w *saveWindow) AnswerTest(t srd521.FailedTest) (*srd521.TestAnswer, error) {
	if w.tx == nil || t.By != w.actor.String() {
		return nil, nil
	}
	sheet, stats, now, err := w.character()
	if sheet == nil || err != nil {
		return nil, err
	}
	facts, err := game.RollFacts(stats, now, w.fight())
	if err != nil {
		return nil, ErrActionRefresh
	}
	options := srd521.RollOptions(sheet, t.Roll, facts)
	if options == nil {
		return nil, nil
	}
	choice, err := w.ask(srd521.HoldTest(t, options))
	if err != nil || choice == srd521.RollAccept {
		return nil, err
	}
	at := w.asked
	return &srd521.TestAnswer{Option: choice, Sheet: sheet, Facts: facts, Spend: func(r *srd521.RollChoiceReceipt) error {
		w.done = append(w.done, answeredRoll{at: at, test: r})
		if !r.Spent {
			return nil
		}
		if err := spendRollChoice(w.ctx, w.tx, w.campaign, w.actor, w.fight(), r); err != nil {
			return err
		}
		return w.noteSpent(choice)
	}}, nil
}

// AnswerNearby implements srd521.SaveWindow for another creature's roll in the
// fight, within 60 feet: an ally's failure or a foe's success for a character
// whose Improve Fate is unspent, and a foe's success for a Bard that can take its
// Reaction to use Cutting Words.
func (w *saveWindow) AnswerNearby(t srd521.NearbyTest) (*srd521.SaveChoice, error) {
	if w.tx == nil || slices.Contains(w.answers[:min(w.asked, len(w.answers))], srd521.FateIgnore) {
		return nil, nil
	}
	fight := w.fight()
	id, err := uuid.Parse(t.ID)
	if err != nil || id == w.unseen {
		return nil, nil
	}
	roller := encounterActor(fight, id)
	if roller == nil || roller.Player || roller.Ally == t.Success {
		return nil, nil
	}
	if away := fight.DistanceTo(id); away < 0 || away > srd521.FateRange {
		return nil, nil
	}
	sheet, _, _, err := w.character()
	if sheet == nil || err != nil {
		return nil, err
	}
	options := srd521.NearbyOptions(t, srd521.FateReason(sheet) == "", cuttingWordsDie(fight, sheet, id))
	if options == nil {
		return nil, nil
	}
	choice, err := w.ask(srd521.HoldNearby(t, options))
	if err != nil || choice == srd521.FailedSaveAccept || choice == srd521.FateIgnore {
		return nil, err
	}
	if choice != srd521.FailedSaveFate {
		fight.Reaction.Available = false
	}
	if err := spendSaveChoice(w.ctx, w.tx, w.campaign, w.actor, choice, nil, nil); err != nil {
		return nil, err
	}
	if err := w.noteSpent(choice); err != nil {
		return nil, err
	}
	return &srd521.SaveChoice{Option: choice, Sheet: sheet, Record: w.record()}, nil
}

// cuttingWordsDie is the die that the player's character can subtract with Cutting
// Words from a roll that the foe just made, or 0: it takes a Reaction, a voice and
// sight of the foe within 60 feet.
func cuttingWordsDie(fight *combat.Encounter, sheet *srd521.CharacterSheet, foe uuid.UUID) int {
	player := encounterPlayer(fight)
	if player == nil || fight.Reaction == nil || !fight.Reaction.Available || player.IsIncapacitated() || player.Wards.Cloud != "" || player.Wards.Mist != "" ||
		!fight.SpaceOf(foe).SeenWithin(srd521.CuttingWordsRangeFeet) || !fight.PlayerSees(foe) {
		return 0
	}
	return srd521.CuttingWordsDie(sheet)
}

// character reads the acting character as it stands at this roll, its stats and
// the clock. The sheet is nil when it can't be read: that character has no
// feature to use.
func (w *saveWindow) character() (*srd521.CharacterSheet, []byte, int, error) {
	if err := w.keepSpent(); err != nil {
		return nil, nil, 0, err
	}
	var level, hp, maxHP, xp int
	var stats []byte
	if err := w.tx.QueryRow(w.ctx, `SELECT level,hp,max_hp,experience,stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, w.actor, w.campaign).Scan(&level, &hp, &maxHP, &xp, &stats); err != nil {
		return nil, nil, 0, fmt.Errorf("read the rolling character: %w", err)
	}
	sheet, err := srd521.Project(stats, level, hp, maxHP, xp)
	if err != nil {
		return nil, nil, 0, nil
	}
	now, err := damageClock(w.ctx, w.tx, w.campaign, w.fight())
	return sheet, stats, now, err
}

// ask returns the player's choice on the next roll, or stops this run to wait for
// it. A choice the roll no longer offers counts as accepting.
func (w *saveWindow) ask(held srd521.HeldSave) (string, error) {
	w.asked++
	if w.asked > len(w.answers) {
		held.Rolls, held.Answers = slices.Clone(w.rolls[:w.next]), w.answers
		w.waits = &held
		return "", errSaveWaits
	}
	if choice := w.answers[w.asked-1]; slices.Contains(held.Options, choice) {
		return choice, nil
	}
	return srd521.FailedSaveAccept, nil
}

// record keeps what the choice just asked for did.
func (w *saveWindow) record() func(srd521.AnsweredSave) {
	at := w.asked
	return func(a srd521.AnsweredSave) { w.done = append(w.done, answeredRoll{at: at, save: a}) }
}

// noteSpent remembers the counter that a choice raised.
func (w *saveWindow) noteSpent(choice string) error {
	w.fated = w.fated || choice == srd521.FailedSaveFate
	path := map[string]string{
		srd521.FailedSaveIndomitable: "{srd521,features,indomitable_spent}",
		srd521.FailedSaveOwnLuck:     "{srd521,features,own_luck_spent}",
		srd521.FailedSaveLuck:        "{srd521,features,luck_spent}",
		srd521.FailedSaveSurvivor:    "{srd521,monk,focus_spent}",
		srd521.RollPeerless:          "{srd521,features,inspiration_spent}",
		srd521.NearbyCut:             "{srd521,features,inspiration_spent}",
		srd521.NearbyCutDamage:       "{srd521,features,inspiration_spent}",
		srd521.RollTactical:          "{srd521,features,second_wind_spent}",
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

// notes tell what the features did that no earlier result described. While the
// action waits they tell of its attacks too, whose receipts nobody has seen yet.
func (w *saveWindow) notes() string {
	text := ""
	for _, a := range w.done {
		switch {
		case a.at <= w.told:
		case a.test == nil:
			text += a.save.Note()
		case w.waits != nil || a.test.Roll == srd521.RollCheck:
			text += " " + a.test.Note()
		}
	}
	return text
}

// saves are the accounts of the choices from the one after told on, without the
// character's checks and attacks, whose receipts hold their own.
func (w *saveWindow) saves(told int) []srd521.AnsweredSave {
	var out []srd521.AnsweredSave
	for _, a := range w.done {
		if a.at > told && a.test == nil {
			out = append(out, a.save)
		}
	}
	return out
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
	case srd521.NearbyCut, srd521.NearbyCutDamage:
		update = counted("inspiration_spent")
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
	case srd521.FailedSaveRing, srd521.FailedSaveScarab:
		if worn == nil || ring == nil {
			return ErrActionRefresh
		}
		item, err := uuid.Parse(worn.ItemID)
		if err != nil {
			return ErrActionRefresh
		}
		if ring.Gone {
			return destroyItem(ctx, tx, campaign, actor, item)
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
		if told := w.saves(w.told); len(told) > 0 {
			payload["answered_saves"] = told
		}
	}
	// The wait changes nothing about the character: an owner's ruling on the creatures of
	// a starting fight, which lapses with the character's next change, still stands.
	if err := guarded(ctx, tx, `UPDATE player_characters SET stats=`+update+` WHERE id=$1 AND campaign_id=$2`, args...); err != nil {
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
	if _, err := tx.Exec(ctx, `INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,tool_calls) VALUES($1,$2,$3,'game_action',$4,$5)`, campaignID, turn, "Wait for a choice about a roll", narrative, calls); err != nil {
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
