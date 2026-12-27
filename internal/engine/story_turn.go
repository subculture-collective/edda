package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// srdStoryTurn reports whether tc is a story turn in an SRD 5.2.1 campaign,
// where the rules engine owns the characters.
func srdStoryTurn(tc *TurnContext) bool {
	return tc != nil && tc.State != nil && tc.State.Campaign.RulesVersion == domain.RulesVersionSRD521
}

func hasApplied(applied []AppliedToolCall, tool string) bool {
	return slices.ContainsFunc(applied, func(call AppliedToolCall) bool { return call.Tool == tool })
}

// awaitsPlayer reports whether the turn left the player a check to roll, a
// fight to start or a price to pay on the sheet.
func awaitsPlayer(applied []AppliedToolCall) bool {
	return hasApplied(applied, domain.RequestCheckTool) || hasApplied(applied, domain.StageFightTool) || hasApplied(applied, domain.AskPaymentTool)
}

// maxItemCalls is how often one turn may give items, take them, end a spell, set off
// a ward, change a wall and place things, each.
const maxItemCalls = 5

// storyToolRefusal refuses a story tool that the turn has no room for after
// calls.
func storyToolRefusal(name string, args map[string]any, calls []AppliedToolCall) error {
	switch name {
	case domain.RequestCheckTool, domain.StageFightTool, domain.AskPaymentTool:
		if awaitsPlayer(calls) {
			return errors.New("the player already has a check to roll, a fight to start or a price to pay this turn; end your reply there")
		}
	case domain.GiveItemTool, domain.TakeItemTool, domain.EndMagicTool, domain.SpringWardTool, domain.HarmWallTool, domain.PlaceObjectTool:
		made := 0
		for _, call := range calls {
			if call.Tool == name {
				made++
			}
		}
		if made >= maxItemCalls {
			return fmt.Errorf("%s was already called %d times this turn", name, made)
		}
	case domain.AwardExperienceTool, domain.GiveCoinsTool:
		if hasApplied(calls, name) {
			return fmt.Errorf("%s was already called this turn", name)
		}
		if name == domain.AwardExperienceTool && args["npc_ids"] != nil && hasApplied(calls, domain.StageFightTool) {
			return errors.New("the fight you staged this turn is still ahead; its creatures give no experience yet")
		}
	}
	return nil
}

// settleStagedFight ends a staged fight that the turn left behind. Otherwise it
// adds the waiting creatures to the ones the player has met.
func settleStagedFight(ctx context.Context, tx pgx.Tx, tc *TurnContext, met []uuid.UUID) ([]uuid.UUID, error) {
	if !hasApplied(tc.Applied, domain.StageFightTool) {
		return met, game.ClearStagedFight(ctx, tx, tc.CampaignID)
	}
	fight, err := game.ReadStagedFight(ctx, tx, tc.CampaignID, tc.State.Player.ID)
	if err != nil || fight == nil {
		return met, err
	}
	for _, creature := range slices.Concat(fight.Foes, fight.Allies) {
		if !slices.Contains(met, creature.ID) {
			met = append(met, creature.ID)
		}
	}
	return met, nil
}

// settleAskedPayment withdraws the price that an earlier turn named, unless
// this one named it again.
func settleAskedPayment(ctx context.Context, tx pgx.Tx, tc *TurnContext) error {
	if hasApplied(tc.Applied, domain.AskPaymentTool) {
		return nil
	}
	return game.ClearAskedPayment(ctx, tx, tc.CampaignID)
}

// settleStoryTool finishes what one story tool did in the tool's own
// transaction, where the characters' rules state has to follow.
func (e *Engine) settleStoryTool(ctx context.Context, tx pgx.Tx, j *turnJournal, call AppliedToolCall) error {
	// The clock guards refuse some advances. A move that keeps going without
	// its travel time would leave the transaction broken.
	if stringFieldFromJSON(call.Result, "time_warning") != "" {
		return errors.New("the clock can't move that far: settle the tracked day on the character sheet first")
	}
	from := finalLocationIDFromApplied(j.tc.State.Player.CurrentLocationID, j.calls)
	to := finalLocationIDFromApplied(from, []AppliedToolCall{call})
	if to == nil || from != nil && *from == *to {
		return nil
	}
	if hasApplied(j.calls, domain.StageFightTool) {
		return errors.New("the fight you staged is where the character is now; move first and stage the fight there")
	}
	now, err := game.ReadSpellClock(ctx, tx, j.tc.CampaignID)
	if err != nil {
		return err
	}
	if held, err := game.EnclosedRefusal(ctx, tx, j.tc.CampaignID, j.tc.State.Player.ID, now); err != nil || held != "" {
		if held != "" {
			err = errors.New("the character can't go there: " + held)
		}
		return err
	}
	return game.SettleStoryMove(ctx, tx, j.tc.CampaignID, j.tc.State.Player.ID, from, *to)
}

// closeAskedCheck adds the record that this turn took up the check the
// storyteller had asked for. It is written with the turn's history, so a turn
// that fails leaves the request open.
func closeAskedCheck(tc *TurnContext) ([]AppliedToolCall, error) {
	asked := tc.State.AskedCheck
	if asked == nil || hasApplied(tc.Applied, domain.AskedCheckTool) {
		return tc.Applied, nil
	}
	record := map[string]any{"turn": asked.Turn, "kind": asked.Kind, "ability": asked.Ability, "skill": asked.Skill, "rolled": asked.Rolled}
	if asked.Rolled {
		record["success"] = asked.Success
		if asked.Note == "" {
			record["total"] = asked.Total
		}
	}
	result, err := json.Marshal(record)
	if err != nil {
		return nil, err
	}
	return append(slices.Clone(tc.Applied), AppliedToolCall{Tool: domain.AskedCheckTool, Arguments: json.RawMessage(`{}`), Result: result}), nil
}

// peopleInNarrative returns the creatures at the scene that the narrative
// names. The sheet offers only creatures the player has met, and a story turn
// is where they meet.
func peopleInNarrative(ctx context.Context, tx pgx.Tx, tc *TurnContext, narrative string) ([]uuid.UUID, error) {
	location := finalLocationIDFromApplied(tc.State.Player.CurrentLocationID, tc.Applied)
	if location == nil {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `SELECT id,name FROM npcs WHERE campaign_id=$1 AND location_id=$2 ORDER BY id`, db.ToPgUUID(tc.CampaignID), *location)
	if err != nil {
		return nil, fmt.Errorf("read who is here: %w", err)
	}
	defer rows.Close()
	var met []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("read who is here: %w", err)
		}
		if namesCreature(narrative, name) {
			met = append(met, id)
		}
	}
	return met, rows.Err()
}

// nameWordLetters is the shortest part of a name that counts by itself.
const nameWordLetters = 4

// namesCreature reports whether text uses the creature's full name in any
// case, or one longer word of it exactly as written ("Mirela" for "Mirela
// Voss"). Titles and other lower-case words don't count by themselves.
func namesCreature(text, name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	if containsWord(strings.ToLower(text), strings.ToLower(name)) {
		return true
	}
	for _, word := range strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && r != '\'' && r != '’' && r != '-' }) {
		first, _ := utf8.DecodeRuneInString(word)
		if utf8.RuneCountInString(word) >= nameWordLetters && unicode.IsUpper(first) && containsWord(text, word) {
			return true
		}
	}
	return false
}

// containsWord reports whether text holds word with no letter or digit on
// either side.
func containsWord(text, word string) bool {
	for start := 0; ; {
		at := strings.Index(text[start:], word)
		if at < 0 {
			return false
		}
		at += start
		before, _ := utf8.DecodeLastRuneInString(text[:at])
		after, _ := utf8.DecodeRuneInString(text[at+len(word):])
		if !wordRune(before) && !wordRune(after) {
			return true
		}
		start = at + len(word)
	}
}

func wordRune(r rune) bool {
	return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r))
}

// PreviewAskedCheck prepares the roll the storyteller waits for, as the
// character it was asked of. An unavailable preview says why.
func (e *Engine) PreviewAskedCheck(ctx context.Context, campaignID uuid.UUID) (*game.ActionPreview, error) {
	if e.baseDB == nil {
		return nil, ErrActionRefresh
	}
	asked, err := game.ReadAskedCheck(ctx, e.baseDB, campaignID)
	switch {
	case err != nil:
		return nil, err
	case asked == nil:
		return &game.ActionPreview{Reason: "The story isn't waiting for a roll."}, nil
	case asked.Rolled:
		return &game.ActionPreview{Reason: "You already rolled the " + asked.Label() + ". Write what you do next to continue the story."}, nil
	}
	prepared, err := e.previewActorAction(WithActor(ctx, asked.ActorID), campaignID, game.ActionIntent{Kind: asked.Kind, Ability: asked.Ability, Skill: asked.Skill})
	if err != nil {
		return nil, err
	}
	return prepared.Preview, nil
}
