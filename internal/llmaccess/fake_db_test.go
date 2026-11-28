package llmaccess

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// fakeDB is an in-memory user_llm_providers table for the statements Store
// sends, except Reencrypt's (covered by the integration test).
type fakeDB struct {
	mu   sync.Mutex
	rows map[uuid.UUID]record
	tick int64
}

func newFakeDB() *fakeDB { return &fakeDB{rows: map[uuid.UUID]record{}} }

type fakeRow struct {
	rec record
	err error
}

func (r fakeRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	*dest[0].(*uuid.UUID) = r.rec.userID
	*dest[1].(*string) = r.rec.Provider
	*dest[2].(*string) = r.rec.Model
	*dest[3].(*string) = r.rec.keyID
	*dest[4].(*[]byte) = append([]byte(nil), r.rec.secret...)
	*dest[5].(*string) = r.rec.KeyHint
	*dest[6].(*time.Time) = r.rec.UpdatedAt
	return nil
}

func (f *fakeDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	f.mu.Lock()
	defer f.mu.Unlock()
	sql = strings.TrimSpace(sql)
	switch {
	case strings.HasPrefix(sql, "SELECT"):
		rec, ok := f.rows[args[0].(uuid.UUID)]
		if !ok {
			return fakeRow{err: pgx.ErrNoRows}
		}
		return fakeRow{rec: rec}
	case strings.HasPrefix(sql, "INSERT"):
		f.tick++
		rec := record{
			Settings: Settings{Provider: args[1].(string), Model: args[2].(string), KeyHint: args[5].(string), UpdatedAt: time.Unix(0, f.tick)},
			userID:   args[0].(uuid.UUID), keyID: args[3].(string), secret: args[4].([]byte),
		}
		f.rows[rec.userID] = rec
		return fakeRow{rec: rec}
	}
	return fakeRow{err: errors.New("fakeDB: unexpected query " + sql)}
}

func (f *fakeDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if strings.HasPrefix(strings.TrimSpace(sql), "DELETE") {
		id := args[0].(uuid.UUID)
		if _, ok := f.rows[id]; !ok {
			return pgconn.NewCommandTag("DELETE 0"), nil
		}
		delete(f.rows, id)
		return pgconn.NewCommandTag("DELETE 1"), nil
	}
	return pgconn.CommandTag{}, errors.New("fakeDB: unexpected exec " + sql)
}

func (f *fakeDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("fakeDB: Query is not supported")
}
