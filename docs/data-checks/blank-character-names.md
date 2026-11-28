# Characters and campaigns saved by the broken creation forms

Until PR #2242 (merged 2026-11-28 13:46 UTC), both TUI creation forms ignored
the player's choices. A TUI binary built before that change still does.

- The **guided character form** saved an empty name, race Human, class
  Barbarian, background Acolyte and alignment Lawful Good.
- The **campaign attributes form** always requested Fantasy, Open Wilderness and
  Gritty and Dark.

## Find affected rows

[blank-character-names.sql](blank-character-names.sql) holds two `SELECT`
statements and changes nothing. To run it in a read-only session, with
`DATABASE_URL` pointing at the database:

```sh
PGOPTIONS='-c default_transaction_read_only=on' \
  psql "$DATABASE_URL" -f docs/data-checks/blank-character-names.sql
```

Save the output before players rename their characters. The queries find the
guided form's rows by the blank name, so a renamed character drops out. The web
rename prompt turns on when an API with the rename route is deployed, so run the
audit before that deploy.

1. **Characters.** Every row has a blank name. `guided_form_defaults = true`
   means the description, concept and alignment also match what the broken form
   saved. A blank-named row without that match came from another path, such as
   an API request for a legacy campaign.
2. **Campaigns.** These are candidates only. A campaign row does not record
   whether the attributes form made it or what the form requested. The model
   chose the saved genre and tone, and setting style is not saved. A player who
   chose the defaults looks the same as one whose choice was dropped, and a
   world whose genre or tone the model worded differently is missed.

## Repair

Rows are flagged, not rewritten. Nothing in the database holds what the player
chose, so a bulk update could only guess.

- **Name:** the rename prompts only matter on a database that does not have the
  constraint yet. When the TUI loads a campaign whose current (newest)
  character has a blank name, it asks the player to name it before play. Escape
  returns to the campaign list.
  The web app asks the campaign's owner when the play page loads, for the
  character that page shows. "Not now" or Escape skips it until the next load.
  It asks only when `GET /campaigns/{id}/character` returns `needs_name`, and
  saves through `PUT /campaigns/{id}/character/name`.
- **Race, class, background and alignment:** these cannot be recovered. The
  prompt says that the guided form replaced them. A player who wants other
  choices has to start a new campaign. These are legacy-rules characters, so the
  choices are in the description, stats and abilities text.
- **Campaign settings:** leave them. The world was already generated from the
  request. Tell the owner if the output shows a campaign they ask about.

## Database constraint

Migration `00052_player_character_name_not_blank.sql` adds the
`player_characters_name_not_blank` `CHECK` on `player_characters.name`. It
refuses every name the server calls blank (`domain.CharacterNameBlank`): empty,
or made only of white space, control characters, format characters such as
U+200B, variation selectors and other code points that are not drawn. A name
that shows something may still hold such characters, such as a joiner inside it.
The 64-character limit on new names stays in the server only, because longer
names saved earlier remain valid.

The pattern lists the code points instead of using `[[:space:]]`, whose meaning
depends on the database's locale. Query 1 and the constraint use the same
pattern, and an integration test compares it with the server's rule on every
code point. If a newer Go version changes that rule, the test fails: change the
pattern in the query and add a migration that replaces the constraint.

### If the migration refuses

On a database that still has a blank name, the migration stops with
`cannot add player_characters_name_not_blank: N player character(s) have a blank
name` and changes nothing. With `db.automigrate` on, the default, the API then
does not start, so its web rename prompt cannot be reached. Run query 1, ask
each owner for a name, save it, and migrate again:

```sql
UPDATE player_characters SET name = 'The chosen name', updated_at = now()
WHERE id = 'character_id from query 1';
```

A validated constraint was chosen over `NOT VALID` for this reason: PostgreSQL
checks a `NOT VALID` constraint on every later `UPDATE` of a blank-named row, so
hit point and stat writes for that character would fail during play.

### Run the check before deploying

Run query 1 read-only, as above, against each database before it gets this
version. No rows means the migration will apply.
