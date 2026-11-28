package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// A TUI action preview acts as one character: the one WithActor names,
// otherwise the current character, which is the campaign's newest, as for
// turns and the web character sheet. Confirmation takes the actor from the
// prepared request.

// Actor is one of the campaign owner's characters that a TUI command can act as.
type Actor struct {
	ID   uuid.UUID
	Name string
}

// ActorError says why no character was chosen. Its text is safe to show.
type ActorError struct{ Reason string }

func (e ActorError) Error() string { return e.Reason }

type actorKey struct{}

// WithActor makes the TUI previews prepare for this character instead of the
// current one.
func WithActor(ctx context.Context, characterID uuid.UUID) context.Context {
	return context.WithValue(ctx, actorKey{}, characterID)
}

// ActorFromContext returns the character WithActor chose, if any.
func ActorFromContext(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(actorKey{}).(uuid.UUID)
	return id, ok
}

// FindActor returns the campaign owner's active character with this ID or
// name. Names match without case or extra spacing. A name that matches none or
// several returns an ActorError listing the choices, as an empty name does.
func (e *Engine) FindActor(ctx context.Context, campaignID uuid.UUID, name string) (Actor, error) {
	if e.baseDB == nil {
		return Actor{}, ErrActionRefresh
	}
	actors, current, err := e.ownerActors(ctx, campaignID, "true")
	if err != nil {
		return Actor{}, err
	}
	if len(actors) == 0 {
		return Actor{}, ActorError{Reason: "This campaign has no active character of yours."}
	}
	wanted := foldName(name)
	id, idErr := uuid.Parse(wanted)
	var matches []Actor
	for _, actor := range actors {
		if (idErr == nil && actor.ID == id) || (wanted != "" && strings.EqualFold(foldName(actor.Name), wanted)) {
			matches = append(matches, actor)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	reason, listed := "No active character of yours has that name.", actors
	byID := false
	switch {
	case wanted == "":
		reason = "Name one of your characters."
	case len(matches) > 1:
		reason, listed, byID = "Several characters have that name; use an ID.", matches, true
	}
	choices := make([]string, len(listed))
	for i, actor := range listed {
		choices[i] = actorRef(actor, actors)
		if byID {
			choices[i] = actor.ID.String()
		}
		if actor.ID == current {
			choices[i] += " (current)"
		}
	}
	return Actor{}, ActorError{Reason: reason + " Characters: " + strings.Join(choices, ", ") + "."}
}

// ownerActors lists the campaign owner's active characters for which holds, a
// constant SQL condition on p and c, is true, newest first. current is the
// campaign's current character, which need not be among them.
func (e *Engine) ownerActors(ctx context.Context, campaignID uuid.UUID, holds string) (actors []Actor, current uuid.UUID, err error) {
	if current, err = e.currentCharacterID(ctx, campaignID); err != nil {
		return nil, uuid.Nil, err
	}
	rows, err := e.baseDB.Query(ctx, `SELECT p.id,p.name FROM player_characters p JOIN campaigns c ON c.id=p.campaign_id WHERE c.id=$1 AND p.user_id=c.created_by AND p.status='active' AND (`+holds+`) ORDER BY p.created_at DESC,p.id DESC`, campaignID)
	if err != nil {
		return nil, uuid.Nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var actor Actor
		if err := rows.Scan(&actor.ID, &actor.Name); err != nil {
			return nil, uuid.Nil, err
		}
		actors = append(actors, actor)
	}
	return actors, current, rows.Err()
}

// currentCharacterID is the newest character, by the turn loader's own query.
// It returns uuid.Nil for a campaign without one.
func (e *Engine) currentCharacterID(ctx context.Context, campaignID uuid.UUID) (uuid.UUID, error) {
	characters, err := statedb.New(e.baseDB).GetPlayerCharacterByCampaign(ctx, dbutil.ToPgtype(campaignID))
	if err != nil || len(characters) == 0 {
		return uuid.Nil, err
	}
	return dbutil.FromPgtype(characters[len(characters)-1].ID), nil
}

// actingSnapshot reads the character a TUI preview acts as. It refuses one
// that is not the campaign owner's.
func (e *Engine) actingSnapshot(ctx context.Context, campaignID uuid.UUID) (domain.Campaign, domain.PlayerCharacter, error) {
	actorID, named := ActorFromContext(ctx)
	if !named {
		var err error
		if actorID, err = e.currentCharacterID(ctx, campaignID); err != nil {
			return domain.Campaign{}, domain.PlayerCharacter{}, err
		}
	}
	campaign, pc, err := game.ReadActionSnapshot(ctx, e.baseDB, campaignID, actorID, uuid.Nil, false)
	if err != nil {
		return domain.Campaign{}, domain.PlayerCharacter{}, err
	}
	if campaign.CreatedBy == uuid.Nil || pc.UserID != campaign.CreatedBy {
		return domain.Campaign{}, domain.PlayerCharacter{}, ErrActionRefresh
	}
	return campaign, pc, nil
}

// otherActorHint says how to run command as another of the owner's characters
// when that one, not actorID, holds what the command needs. holds is a constant
// SQL condition on p and c. It returns "" when actorID holds it or nobody does.
func (e *Engine) otherActorHint(ctx context.Context, campaignID, actorID uuid.UUID, holds, command string) (string, error) {
	holders, _, err := e.ownerActors(ctx, campaignID, holds)
	if err != nil || len(holders) == 0 || slices.ContainsFunc(holders, func(a Actor) bool { return a.ID == actorID }) {
		return "", err
	}
	all, _, err := e.ownerActors(ctx, campaignID, "true")
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(" To act as another character: /as %s %s", actorRef(holders[0], all), command), nil
}

func foldName(name string) string { return strings.Join(strings.Fields(name), " ") }

// actorRef is what to type after /as for actor: the name, or the ID when the
// name cannot pick exactly this character out of all.
func actorRef(actor Actor, all []Actor) string {
	name := foldName(actor.Name)
	// A word starting with "/" would be read as the command.
	unusable := domain.CharacterNameBlank(name) || strings.HasPrefix(name, "/") || strings.Contains(name, " /") ||
		strings.ContainsFunc(name, unicode.IsControl)
	for _, other := range all {
		unusable = unusable || (other.ID != actor.ID && strings.EqualFold(foldName(other.Name), name))
	}
	if unusable {
		return actor.ID.String()
	}
	return name
}
