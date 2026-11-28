package llmaccess

import (
	"context"
	"log/slog"
	"strings"

	"github.com/google/uuid"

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

// EmailLookup returns the accounts whose email equals email, ignoring letter
// case. email is already trimmed and lower-cased.
type EmailLookup func(ctx context.Context, email string) ([]uuid.UUID, error)

// NormalizeEmail trims and case-folds an email for owner matching. Registration
// refuses owner emails the same way, so the two checks agree.
func NormalizeEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

// ResolveOwners builds the owner set from server.owneruserids and the accounts
// whose email matches server.owneremails, ignoring letter case and surrounding
// space. Emails are matched once, at startup; an email that matches no account,
// or several, is skipped with a warning.
//
// The bootstrap user is an owner only when JWT auth is off, where every request
// runs as it. With JWT auth on it cannot sign in, so it is never an owner: an
// account that took over its row could otherwise reach the server's providers.
func ResolveOwners(ctx context.Context, cfg config.ServerConfig, bootstrapUser uuid.UUID, lookup EmailLookup, logger *slog.Logger) (Owners, error) {
	jwtOn := cfg.JWTSecret != ""
	var ids []uuid.UUID
	if !jwtOn {
		ids = append(ids, bootstrapUser)
	}
	for _, raw := range cfg.OwnerUserIDs {
		id, err := uuid.Parse(strings.TrimSpace(raw))
		if err != nil {
			return Owners{}, err
		}
		ids = append(ids, id)
	}
	for _, email := range cfg.OwnerEmails {
		email = NormalizeEmail(email)
		if email == "" {
			continue
		}
		matches, err := lookup(ctx, email)
		if err != nil {
			return Owners{}, err
		}
		switch len(matches) {
		case 1:
			ids = append(ids, matches[0])
		case 0:
			logger.Warn("no account matches an owner email; it becomes an owner at the first server start after it registers",
				"hint", "prefer listing the owner account's ID in server.owneruserids (EDDA_SERVER_OWNERUSERIDS)")
		default:
			logger.Warn("an owner email matches several accounts that differ only in letter case; none of them is an owner",
				"accounts", len(matches), "hint", "list the owner account's ID in server.owneruserids (EDDA_SERVER_OWNERUSERIDS)")
		}
	}
	owners := NewOwners(ids...)
	if jwtOn && owners.Len() == 0 {
		logger.Error("JWT auth is on but no owner account resolved: no account can use the server's model providers",
			"fix", "set EDDA_SERVER_OWNERUSERIDS (preferred) or EDDA_SERVER_OWNEREMAILS to the owner account and restart")
	}
	return owners, nil
}
