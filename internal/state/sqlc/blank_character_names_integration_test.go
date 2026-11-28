//go:build integration

package statedb_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/internal/world"
)

const (
	blankNameAudit      = "../../../docs/data-checks/blank-character-names.sql"
	blankNameMigration  = migrationsDir + "/00052_player_character_name_not_blank.sql"
	blankNameConstraint = "player_characters_name_not_blank"
)

// The audit must run read-only on the current schema, find what the broken
// guided form saved, and stop listing a character once it is renamed.
func TestIntegrationBlankCharacterNameAudit(t *testing.T) {
	ctx := context.Background()
	audit, err := os.ReadFile(blankNameAudit)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := testPool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	q := statedb.New(tx)
	// The audit is for databases from before the constraint, so this test's
	// rows need it gone. The rollback restores it.
	if _, err := tx.Exec(ctx, "ALTER TABLE player_characters DROP CONSTRAINT "+blankNameConstraint); err != nil {
		t.Fatal(err)
	}

	user := createUser(t, q, "Player")
	campaign := func(genre, tone string) statedb.Campaign {
		c, err := q.CreateCampaign(ctx, statedb.CreateCampaignParams{
			Name: genre + " " + tone, Genre: txt(genre), Tone: txt(tone), Status: "active", CreatedBy: user.ID,
		})
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	// save persists a character as creation did before the name was checked.
	save := func(c statedb.Campaign, attrs world.CharacterAttributes) statedb.PlayerCharacter {
		pc, err := world.PersistCharacterProfile(ctx, q, dbutil.FromPgtype(c.ID), dbutil.FromPgtype(user.ID),
			world.BuildCharacterFromAttributes(attrs), nil)
		if err != nil {
			t.Fatal(err)
		}
		return pc
	}
	defaults := world.CharacterAttributes{
		Race: world.D5ERaces[0], Class: world.D5EClasses[0],
		Background: world.D5EBackgrounds[0], Alignment: world.D5EAlignments[0],
	}
	named := defaults
	named.Name = "Mara"
	other := defaults
	other.Name, other.Class = " \t\n", "Wizard"

	broken, kept := campaign("Dark Fantasy", "Gritty"), campaign("Science fiction", "Hopeful")
	guided := save(broken, defaults)
	blank := save(kept, other)
	unseen := defaults
	unseen.Name, unseen.Class = "\u200b\u2060\u3164 \ufeff", "Wizard"
	invisible := save(broken, unseen)
	save(kept, named)

	// run returns each statement's rows as column name to value.
	run := func() [][]map[string]string {
		results, err := tx.Conn().PgConn().Exec(ctx, string(audit)).ReadAll()
		if err != nil {
			t.Fatalf("run audit: %v", err)
		}
		return rowsByColumn(results)
	}
	// flags maps each row's id to its true-or-false column.
	flags := func(rows []map[string]string, id, flag string) map[string]string {
		out := map[string]string{}
		for _, row := range rows {
			out[row[id]] = row[flag]
		}
		return out
	}
	uuidText := func(id pgtype.UUID) string { return dbutil.FromPgtype(id).String() }

	if _, err := tx.Exec(ctx, "SAVEPOINT writable"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SET TRANSACTION READ ONLY"); err != nil {
		t.Fatal(err)
	}
	results := run()
	if len(results) != 2 {
		t.Fatalf("audit has %d statements, want 2", len(results))
	}
	// Other tests roll back or delete their rows, so only these are listed.
	characters := flags(results[0], "character_id", "guided_form_defaults")
	if len(characters) != 3 || characters[uuidText(guided.ID)] != "t" || characters[uuidText(blank.ID)] != "f" || characters[uuidText(invisible.ID)] != "f" {
		t.Errorf("blank-named characters = %v", characters)
	}
	campaigns := flags(results[1], "campaign_id", "has_guided_form_character")
	if len(campaigns) != 1 || campaigns[uuidText(broken.ID)] != "t" {
		t.Errorf("candidate campaigns = %v", campaigns)
	}
	if _, err := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT writable"); err != nil {
		t.Fatal(err)
	}

	// The TUI's repair looks only at the current character: the newest, as for
	// turns and the web sheet. One transaction gives every row the same
	// created_at, so set the order.
	age := func(hours int) {
		if _, err := tx.Exec(ctx, "UPDATE player_characters SET created_at = now() - make_interval(hours => $2) WHERE id = $1", blank.ID, hours); err != nil {
			t.Fatal(err)
		}
	}
	age(1)
	unnamed, err := world.UnnamedCharacter(ctx, q, kept.ID)
	if err != nil || unnamed != nil {
		t.Fatalf("with a newer named character: unnamed = %+v, error = %v", unnamed, err)
	}

	// With the blank one current, the repair finds it, refuses another
	// campaign's ID and saves the trimmed name.
	age(-1)
	unnamed, err = world.UnnamedCharacter(ctx, q, kept.ID)
	if err != nil || unnamed == nil || unnamed.ID != blank.ID {
		t.Fatalf("unnamed character = %+v, error = %v", unnamed, err)
	}
	if err := world.RenameCharacter(ctx, q, broken.ID, blank.ID, "Iona"); err == nil {
		t.Error("renamed a character through another campaign")
	}
	if err := world.RenameCharacter(ctx, q, kept.ID, blank.ID, " Iona "); err != nil {
		t.Fatal(err)
	}
	renamed, err := q.GetPlayerCharacterByID(ctx, blank.ID)
	if err != nil || renamed.Name != "Iona" {
		t.Fatalf("renamed character = %q, error = %v", renamed.Name, err)
	}
	if unnamed, err = world.UnnamedCharacter(ctx, q, kept.ID); err != nil || unnamed != nil {
		t.Errorf("unnamed character after rename = %+v, error = %v", unnamed, err)
	}
	if characters := flags(run()[0], "character_id", "guided_form_defaults"); len(characters) != 2 {
		t.Errorf("blank-named characters after rename = %v", characters)
	}
}

// blankNamePattern returns the one pattern that the audit and the migration's
// check and constraint share.
func blankNamePattern(t *testing.T) string {
	t.Helper()
	var patterns []string
	for file, uses := range map[string]int{blankNameAudit: 1, blankNameMigration: 2} {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		found := regexp.MustCompile(`name !?~ '(\[\^\\u[^']*\])'`).FindAllStringSubmatch(string(text), -1)
		if len(found) != uses {
			t.Fatalf("%s uses the pattern %d times, want %d", file, len(found), uses)
		}
		for _, match := range found {
			patterns = append(patterns, match[1])
		}
	}
	if len(slices.Compact(patterns)) != 1 {
		t.Fatalf("the audit and the migration use different patterns: %q", patterns)
	}
	return patterns[0]
}

// The database must call blank exactly what the server does. Both rules judge
// one code point at a time, so comparing every code point covers every name.
func TestIntegrationBlankCharacterNamePatternMatchesServerRule(t *testing.T) {
	// PostgreSQL text cannot hold U+0000, and surrogates are not characters.
	rows, err := testPool.Query(context.Background(),
		`SELECT i FROM generate_series(1, 1114111) AS i WHERE CASE WHEN i BETWEEN 55296 AND 57343 THEN false ELSE chr(i) !~ $1 END ORDER BY i`,
		blankNamePattern(t))
	if err != nil {
		t.Fatal(err)
	}
	inDatabase, err := pgx.CollectRows(rows, pgx.RowTo[int32])
	if err != nil {
		t.Fatal(err)
	}
	var inServer []int32
	for r := rune(1); r <= unicode.MaxRune; r++ {
		if utf8.ValidRune(r) && domain.CharacterNameBlank(string(r)) {
			inServer = append(inServer, r)
		}
	}
	differ := func(a, b []int32) (only []string) {
		for _, r := range a {
			if _, found := slices.BinarySearch(b, r); !found {
				only = append(only, fmt.Sprintf("U+%04X", r))
			}
		}
		return only
	}
	if len(inServer) == 0 || !slices.Equal(inDatabase, inServer) {
		t.Errorf("blank only in the database: %v; only in the server: %v", differ(inDatabase, inServer), differ(inServer, inDatabase))
	}
}

func TestIntegrationBlankCharacterNameConstraint(t *testing.T) {
	ctx := context.Background()
	tx, err := testPool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	q := statedb.New(tx)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	user := createUser(t, q, "Name constraint")
	campaign := createCampaign(t, q, user.ID)
	insert := func(name string) (id pgtype.UUID, err error) {
		t.Helper()
		exec("SAVEPOINT attempt")
		err = tx.QueryRow(ctx, `INSERT INTO player_characters (campaign_id, user_id, name) VALUES ($1, $2, $3) RETURNING id`, campaign.ID, user.ID, name).Scan(&id)
		if err != nil {
			exec("ROLLBACK TO SAVEPOINT attempt")
		}
		return id, err
	}
	refused := func(err error) bool {
		var pgErr *pgconn.PgError
		return errors.As(err, &pgErr) && pgErr.Code == "23514" && pgErr.ConstraintName == blankNameConstraint
	}

	blanks := []string{"", " \t\r\n", "\u00a0\u3000", "\u200b", " \u200b\u200c\u200d\u2060\u00ad\ufeff ", "\u0007\u009f", "\u034f\u3164\ufe0f\U000e0100"}
	for _, name := range blanks {
		if _, err := insert(name); !refused(err) {
			t.Errorf("insert %q = %v, want a constraint refusal", name, err)
		}
	}
	var mara pgtype.UUID
	// A joiner or a line break beside something visible stays allowed.
	for _, name := range []string{"Ø", "李", "🜂", "می\u200cرا", "\u200bMara\n", "Mara"} {
		if mara, err = insert(name); err != nil {
			t.Errorf("insert %q: %v", name, err)
		}
	}
	exec("SAVEPOINT rename")
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET name = U&'\200B' WHERE id = $1`, mara); !refused(err) {
		t.Errorf("rename to a blank name = %v, want a constraint refusal", err)
	}
	exec("ROLLBACK TO SAVEPOINT rename")

	// On a database that still has a blank name, the migration says why it
	// stops and changes nothing. After a rename it applies.
	migration, err := os.ReadFile(blankNameMigration)
	if err != nil {
		t.Fatal(err)
	}
	up, _, found := strings.Cut(string(migration), "-- +goose Down")
	if !found {
		t.Fatal("migration has no down section")
	}
	migrate := func() error {
		_, err := tx.Conn().PgConn().Exec(ctx, up).ReadAll()
		return err
	}
	// The inserts left deferred checks pending, which ALTER TABLE refuses.
	exec("SET CONSTRAINTS ALL IMMEDIATE")
	exec("ALTER TABLE player_characters DROP CONSTRAINT " + blankNameConstraint)
	old, err := insert("\u200b")
	if err != nil {
		t.Fatal(err)
	}
	exec("SAVEPOINT migration")
	if err := migrate(); err == nil || !strings.Contains(err.Error(), "cannot add "+blankNameConstraint+": 1 player character(s) have a blank name. Nothing was changed.") {
		t.Fatalf("migration over a blank name = %v", err)
	}
	exec("ROLLBACK TO SAVEPOINT migration")
	var kept string
	if err := tx.QueryRow(ctx, `SELECT name FROM player_characters WHERE id = $1`, old).Scan(&kept); err != nil || kept != "\u200b" {
		t.Fatalf("blank name after the refusal = %q, error = %v", kept, err)
	}
	exec(`UPDATE player_characters SET name = 'Iona' WHERE id = $1`, old)
	exec("SET CONSTRAINTS ALL IMMEDIATE")
	if err := migrate(); err != nil {
		t.Fatalf("migration after the rename: %v", err)
	}
	if _, err := insert(""); !refused(err) {
		t.Errorf("insert after the migration = %v, want a constraint refusal", err)
	}
}

func rowsByColumn(results []*pgconn.Result) [][]map[string]string {
	out := make([][]map[string]string, len(results))
	for i, result := range results {
		for _, values := range result.Rows {
			row := map[string]string{}
			for column, field := range result.FieldDescriptions {
				row[field.Name] = string(values[column])
			}
			out[i] = append(out[i], row)
		}
	}
	return out
}
