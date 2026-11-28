package llmaccess

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.subcult.tv/subculture-collective/edda/internal/db"
)

// ErrNoKeyring means the server has no server.secretkey, so it cannot store
// or read user secrets.
var ErrNoKeyring = errors.New("this server cannot store provider keys: server.secretkey is not set")

// Settings is the public part of a saved provider: never the secret.
type Settings struct {
	Provider  string    `json:"provider"`
	Model     string    `json:"model"`
	KeyHint   string    `json:"key_hint"`
	UpdatedAt time.Time `json:"updated_at"`
}

// record is a stored row; its secret is still encrypted.
type record struct {
	Settings
	userID uuid.UUID
	keyID  string
	secret []byte
}

// version changes whenever the row is saved again.
func (r record) version() string {
	return fmt.Sprintf("%s\x00%s\x00%d", r.Provider, r.Model, r.UpdatedAt.UnixNano())
}

// Store keeps each user's provider in user_llm_providers.
type Store struct {
	db   db.DBTX
	keys *Keyring
}

// NewStore returns a store. With a nil keyring, Save fails and saved secrets
// cannot be read.
func NewStore(pool db.DBTX, keys *Keyring) *Store {
	return &Store{db: pool, keys: keys}
}

// CanStoreSecrets reports whether the server has a secret key.
func (s *Store) CanStoreSecrets() bool { return s != nil && s.keys != nil }

func secretAAD(userID uuid.UUID, provider string) []byte {
	return []byte("edda/user_llm_providers/v1\x00" + userID.String() + "\x00" + provider)
}

const recordColumns = `user_id, provider, model, key_id, secret, key_hint, updated_at`

func scanRecord(row pgx.Row) (record, error) {
	var r record
	err := row.Scan(&r.userID, &r.Provider, &r.Model, &r.keyID, &r.secret, &r.KeyHint, &r.UpdatedAt)
	return r, err
}

// Get returns the user's saved provider without decrypting it.
func (s *Store) Get(ctx context.Context, userID uuid.UUID) (Settings, bool, error) {
	r, found, err := s.load(ctx, userID)
	return r.Settings, found, err
}

func (s *Store) load(ctx context.Context, userID uuid.UUID) (record, bool, error) {
	r, err := scanRecord(s.db.QueryRow(ctx, `SELECT `+recordColumns+` FROM user_llm_providers WHERE user_id = $1`, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return record{}, false, nil
	}
	if err != nil {
		return record{}, false, fmt.Errorf("load user llm provider: %w", err)
	}
	return r, true, nil
}

// open decrypts a record's secret.
func (s *Store) open(r record) ([]byte, error) {
	if s.keys == nil {
		return nil, ErrNoKeyring
	}
	return s.keys.Open(r.keyID, r.secret, secretAAD(r.userID, r.Provider))
}

// Save replaces the user's provider. secret is encrypted before it reaches
// the database.
func (s *Store) Save(ctx context.Context, userID uuid.UUID, provider, model string, secret []byte, hint string) (Settings, error) {
	if s.keys == nil {
		return Settings{}, ErrNoKeyring
	}
	keyID, ciphertext, err := s.keys.Seal(secret, secretAAD(userID, provider))
	if err != nil {
		return Settings{}, fmt.Errorf("encrypt provider secret: %w", err)
	}
	r, err := scanRecord(s.db.QueryRow(ctx, `
		INSERT INTO user_llm_providers (user_id, provider, model, key_id, secret, key_hint)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (user_id) DO UPDATE SET provider = EXCLUDED.provider, model = EXCLUDED.model,
			key_id = EXCLUDED.key_id, secret = EXCLUDED.secret, key_hint = EXCLUDED.key_hint, updated_at = now()
		RETURNING `+recordColumns, userID, provider, model, keyID, ciphertext, hint))
	if err != nil {
		return Settings{}, fmt.Errorf("save user llm provider: %w", err)
	}
	return r.Settings, nil
}

// Delete removes the user's provider and reports whether one existed.
func (s *Store) Delete(ctx context.Context, userID uuid.UUID) (bool, error) {
	tag, err := s.db.Exec(ctx, `DELETE FROM user_llm_providers WHERE user_id = $1`, userID)
	if err != nil {
		return false, fmt.Errorf("delete user llm provider: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// Reencrypt rewrites every secret not under the current key, so a previous
// key can be removed afterwards. It returns how many rows it rewrote and how
// many it could not decrypt.
func (s *Store) Reencrypt(ctx context.Context) (rewritten, failed int, err error) {
	if s.keys == nil {
		return 0, 0, nil
	}
	rows, err := s.db.Query(ctx, `SELECT `+recordColumns+` FROM user_llm_providers WHERE key_id <> $1`, s.keys.CurrentID())
	if err != nil {
		return 0, 0, fmt.Errorf("list secrets to re-encrypt: %w", err)
	}
	var stale []record
	for rows.Next() {
		r, err := scanRecord(rows)
		if err != nil {
			rows.Close()
			return 0, 0, err
		}
		stale = append(stale, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}
	for _, r := range stale {
		plaintext, err := s.open(r)
		if err != nil {
			failed++
			continue
		}
		keyID, ciphertext, err := s.keys.Seal(plaintext, secretAAD(r.userID, r.Provider))
		if err != nil {
			return rewritten, failed, err
		}
		// The key_id condition skips a row the user saved again meanwhile.
		tag, err := s.db.Exec(ctx, `UPDATE user_llm_providers SET key_id = $3, secret = $4 WHERE user_id = $1 AND key_id = $2`,
			r.userID, r.keyID, keyID, ciphertext)
		if err != nil {
			return rewritten, failed, fmt.Errorf("re-encrypt secret: %w", err)
		}
		rewritten += int(tag.RowsAffected())
	}
	return rewritten, failed, nil
}
