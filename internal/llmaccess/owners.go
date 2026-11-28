package llmaccess

import (
	"context"
	"errors"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.subcult.tv/subculture-collective/edda/internal/config"
)

// Owners is the fixed set of accounts that may use the server's providers.
type Owners struct {
	ids map[uuid.UUID]bool
}

// NewOwners returns an owner set of exactly ids.
func NewOwners(ids ...uuid.UUID) Owners {
	o := Owners{ids: map[uuid.UUID]bool{}}
	for _, id := range ids {
		if id != uuid.Nil {
			o.ids[id] = true
		}
	}
	return o
}

// Contains reports whether id is an owner.
func (o Owners) Contains(id uuid.UUID) bool { return o.ids[id] }

// Len returns the number of owners.
func (o Owners) Len() int { return len(o.ids) }

// EmailLookup finds the account with exactly this email.
type EmailLookup func(ctx context.Context, email string) (uuid.UUID, error)

// ResolveOwners builds the owner set from server.owneruserids, the accounts
// whose email exactly matches server.owneremails, and the bootstrap user.
// Emails are matched once, at startup, and case-sensitively, as login does: an
// email with no account is skipped with a warning.
func ResolveOwners(ctx context.Context, cfg config.ServerConfig, bootstrapUser uuid.UUID, lookup EmailLookup, logger *slog.Logger) (Owners, error) {
	ids := []uuid.UUID{bootstrapUser}
	for _, raw := range cfg.OwnerUserIDs {
		id, err := uuid.Parse(raw)
		if err != nil {
			return Owners{}, err
		}
		ids = append(ids, id)
	}
	for _, email := range cfg.OwnerEmails {
		id, err := lookup(ctx, email)
		if errors.Is(err, pgx.ErrNoRows) {
			logger.Warn("owner email has no account; it is not an owner until the server restarts after that account exists",
				"hint", "register the owner account first, or list its ID in server.owneruserids")
			continue
		}
		if err != nil {
			return Owners{}, err
		}
		ids = append(ids, id)
	}
	return NewOwners(ids...), nil
}
