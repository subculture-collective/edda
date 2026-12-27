package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// PreparedInputPrefix starts the recorded input of every confirmed sheet
// action. The rest of the input is the prepared request as JSON.
const PreparedInputPrefix = "Prepared action: "

// AskedCheck is the ability check or saving throw the storyteller asked for
// and the story has not taken up yet.
type AskedCheck struct {
	Turn    int
	ActorID uuid.UUID
	Kind    string
	Ability string
	Skill   string
	DC      int
	Reason  string
	// Circumstances are what else the storyteller said about it.
	Circumstances srd521.Circumstances

	// The rest is known once the player has rolled.
	Rolled  bool
	Total   int
	Success bool
	// Note says why the check failed without a roll.
	Note string
}

// Label names the check for the player. It never holds the DC.
func (c AskedCheck) Label() string { return srd521.CheckLabel(c.Kind, c.Ability, c.Skill) }

// AnsweredBy reports whether a plain roll of this kind by actor is the one the
// storyteller asked for. A skill matches whatever ability it is rolled with,
// because some class features change it.
func (c *AskedCheck) AnsweredBy(actor uuid.UUID, kind, ability, skill string) bool {
	return c != nil && !c.Rolled && c.ActorID == actor && c.Kind == kind && c.Skill == skill && (skill != "" || c.Ability == ability)
}

// loggedCall is what the reader needs of one recorded tool call.
type loggedCall struct {
	Tool   string          `json:"Tool"`
	Result json.RawMessage `json:"Result"`
}

// checkRequest is the recorded result of request_check.
type checkRequest struct {
	ActorID uuid.UUID `json:"actor_id"`
	Kind    string    `json:"kind"`
	Ability string    `json:"ability"`
	Skill   string    `json:"skill"`
	DC      int       `json:"dc"`
	Reason  string    `json:"reason"`
	srd521.Circumstances
}

// ReadAskedCheck returns the storyteller's newest request for a check while no
// story turn has answered it, with the sheet's first matching roll after it.
// It returns nil when nothing was asked.
func ReadAskedCheck(ctx context.Context, database statedb.DBTX, campaign uuid.UUID) (*AskedCheck, error) {
	var turn int
	var raw []byte
	err := database.QueryRow(ctx, `SELECT turn_number,tool_calls FROM session_logs
 WHERE campaign_id=$1 AND (tool_calls @> $2::jsonb OR tool_calls @> $3::jsonb)
 ORDER BY turn_number DESC,created_at DESC LIMIT 1`, dbutil.ToPgtype(campaign),
		`[{"Tool":"`+domain.RequestCheckTool+`"}]`, `[{"Tool":"`+domain.AskedCheckTool+`"}]`).Scan(&turn, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the asked check: %w", err)
	}
	var calls []loggedCall
	if err := json.Unmarshal(raw, &calls); err != nil {
		return nil, fmt.Errorf("decode the asked check: %w", err)
	}
	// A turn can answer one request and make the next: the request wins.
	at := slices.IndexFunc(calls, func(call loggedCall) bool { return call.Tool == domain.RequestCheckTool })
	if at < 0 {
		return nil, nil
	}
	var asked checkRequest
	if err := json.Unmarshal(calls[at].Result, &asked); err != nil {
		return nil, fmt.Errorf("decode the asked check: %w", err)
	}
	check := &AskedCheck{Turn: turn, ActorID: asked.ActorID, Kind: asked.Kind, Ability: asked.Ability, Skill: asked.Skill, DC: asked.DC, Reason: asked.Reason, Circumstances: asked.Circumstances}
	if err := check.readRoll(ctx, database, campaign); err != nil {
		return nil, err
	}
	return check, nil
}

// readRoll finds the first roll made for the check and what became of it.
func (c *AskedCheck) readRoll(ctx context.Context, database statedb.DBTX, campaign uuid.UUID) error {
	rows, err := database.Query(ctx, `SELECT a.id,a.player_input,l.tool_calls FROM session_logs l
 JOIN turn_attempts a ON a.campaign_id=l.campaign_id AND a.turn_number=l.turn_number AND a.status='completed'
 WHERE l.campaign_id=$1 AND l.turn_number>$2 AND l.input_type='game_action' AND starts_with(a.player_input,$3)
 ORDER BY l.turn_number,l.created_at`, dbutil.ToPgtype(campaign), c.Turn, PreparedInputPrefix)
	if err != nil {
		return fmt.Errorf("read rolls: %w", err)
	}
	defer rows.Close()
	var rolled uuid.UUID
	for rows.Next() {
		var action uuid.UUID
		var input string
		var raw []byte
		if err := rows.Scan(&action, &input, &raw); err != nil {
			return fmt.Errorf("read rolls: %w", err)
		}
		var calls []loggedCall
		if err := json.Unmarshal(raw, &calls); err != nil || len(calls) == 0 {
			continue
		}
		var final *srd521.CheckReceipt
		if rolled == uuid.Nil {
			if final = c.matchingRoll(calls[0], input); final == nil {
				continue
			}
			rolled = action
		} else if final = rerolled(calls[0], rolled); final == nil {
			// Heroic Inspiration and Glibness change a roll right after it is
			// made. Any other action leaves the roll as it is.
			break
		}
		c.Rolled, c.Total = true, final.Total
		// A Ring of Evasion turns a failure into a success whatever the total.
		c.Success = final.AutomaticFailure == "" && (final.Total >= c.DC || final.Answered != nil && final.Answered.Success)
		c.Note = final.AutomaticFailure
	}
	return rows.Err()
}

// matchingRoll returns the receipt when call is a plain roll that answers the
// check.
func (c *AskedCheck) matchingRoll(call loggedCall, input string) *srd521.CheckReceipt {
	if call.Tool != "srd_check" {
		return nil
	}
	var request struct {
		Intent struct {
			ActorID uuid.UUID `json:"actor_id"`
		} `json:"intent"`
	}
	if json.Unmarshal([]byte(strings.TrimPrefix(input, PreparedInputPrefix)), &request) != nil {
		return nil
	}
	var result struct {
		Receipt *srd521.CheckReceipt `json:"receipt"`
	}
	if json.Unmarshal(call.Result, &result) != nil || result.Receipt == nil {
		return nil
	}
	// A roll with a known DC belongs to its own declared scene.
	if r := result.Receipt; r.DC == nil && c.AnsweredBy(request.Intent.ActorID, r.Kind, r.Ability, r.Skill) {
		return r
	}
	return nil
}

// rerolled returns the check a follow-up choice left standing for the roll.
func rerolled(call loggedCall, roll uuid.UUID) *srd521.CheckReceipt {
	type choice struct {
		CheckID string               `json:"check_id"`
		Final   *srd521.CheckReceipt `json:"final"`
	}
	var result struct {
		Receipt struct {
			choice
			Glibness *choice `json:"glibness"`
		} `json:"receipt"`
	}
	if json.Unmarshal(call.Result, &result) != nil {
		return nil
	}
	made := result.Receipt.choice
	if result.Receipt.Glibness != nil {
		made = *result.Receipt.Glibness
	}
	if made.CheckID != roll.String() {
		return nil
	}
	return made.Final
}
