package llmaccess

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/config"
)

func ownerLookup(accounts map[string][]uuid.UUID, asked *[]string) EmailLookup {
	return func(_ context.Context, email string) ([]uuid.UUID, error) {
		*asked = append(*asked, email)
		return accounts[email], nil
	}
}

func TestResolveOwnersLeavesOutTheBootstrapUserWhenJWTIsOn(t *testing.T) {
	boot, owner := uuid.New(), uuid.New()
	var asked []string
	cfg := config.ServerConfig{JWTSecret: "fixture-secret", OwnerUserIDs: []string{owner.String()}}
	owners, err := ResolveOwners(context.Background(), cfg, boot, ownerLookup(nil, &asked), slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if owners.Contains(boot) || !owners.Contains(owner) || owners.Len() != 1 {
		t.Fatalf("owners: bootstrap=%v owner=%v len=%d", owners.Contains(boot), owners.Contains(owner), owners.Len())
	}

	owners, err = ResolveOwners(context.Background(), config.ServerConfig{}, boot, ownerLookup(nil, &asked), slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	if err != nil || !owners.Contains(boot) {
		t.Fatalf("with JWT off the bootstrap user must be the owner: %v", err)
	}
}

func TestResolveOwnersNormalisesEmails(t *testing.T) {
	owner := uuid.New()
	var asked []string
	var logs bytes.Buffer
	cfg := config.ServerConfig{JWTSecret: "fixture-secret", OwnerEmails: []string{"  Owner@Example.TEST "}}
	owners, err := ResolveOwners(context.Background(), cfg, uuid.New(), ownerLookup(map[string][]uuid.UUID{"owner@example.test": {owner}}, &asked), slog.New(slog.NewTextHandler(&logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if !owners.Contains(owner) {
		t.Fatalf("owner not matched; looked up %q; logs %s", asked, logs.String())
	}
}

func TestResolveOwnersSkipsAnEmailThatMatchesSeveralAccounts(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	var asked []string
	var logs bytes.Buffer
	cfg := config.ServerConfig{OwnerEmails: []string{"owner@example.test"}}
	owners, err := ResolveOwners(context.Background(), cfg, uuid.Nil, ownerLookup(map[string][]uuid.UUID{"owner@example.test": {a, b}}, &asked), slog.New(slog.NewTextHandler(&logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if owners.Contains(a) || owners.Contains(b) {
		t.Fatal("an ambiguous owner email made an owner")
	}
	if !strings.Contains(logs.String(), "owneruserids") {
		t.Fatalf("the warning should recommend owner user IDs: %s", logs.String())
	}
}

func TestResolveOwnersWarnsWhenJWTIsOnAndNoOwnerResolves(t *testing.T) {
	var asked []string
	var logs bytes.Buffer
	cfg := config.ServerConfig{JWTSecret: "fixture-secret", OwnerEmails: []string{"nobody@example.test"}}
	owners, err := ResolveOwners(context.Background(), cfg, uuid.New(), ownerLookup(nil, &asked), slog.New(slog.NewTextHandler(&logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if owners.Len() != 0 {
		t.Fatalf("owners = %d", owners.Len())
	}
	out := logs.String()
	for _, want := range []string{"level=ERROR", "EDDA_SERVER_OWNEREMAILS", "EDDA_SERVER_OWNERUSERIDS"} {
		if !strings.Contains(out, want) {
			t.Fatalf("logs lack %q: %s", want, out)
		}
	}
	if strings.Contains(out, "nobody@example.test") {
		t.Fatal("the logs name the owner email")
	}
	if !strings.Contains(out, "no account matches an owner email") {
		t.Fatalf("missing no-account warning: %s", out)
	}
}
