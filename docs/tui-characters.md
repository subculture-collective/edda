# Which character a TUI command acts as

Every TUI action command acts as your **current character**: the campaign's
newest one. The web character sheet and the turn loader use the same one, and so
do the Character, Inventory and Quests tabs.

To act as another of your characters for one command, put `/as` and its name in
front:

```text
/as Mira /light red 2
/as Iona Stone /coins
```

- Names match without regard to case or extra spaces. A character ID also works,
  and is the way to pick one of several characters with the same name.
- The name runs to the first word that starts with `/`.
- `/as` on its own, or with a name and no command, lists your active characters
  and marks the current one. Only active characters can be named.
- The choice lasts for that command. The next command without `/as` acts as the
  current character again. This includes a follow-up such as picking a number
  from a list: after `/as Mira /light red`, type `/as Mira /light red 2`. The
  list's own hint leaves `/as` out, so the TUI reminds you each time.
- A preview remembers its character. `/confirm-…` and `/cancel-…` take no `/as`.
- `/faith` and `/end-concentration` name their caster by ID, so they take no
  `/as`.
- Free text takes no `/as`. A turn is always played by the current character.
- `/roll` prepares the [check the story asks for](srd-5.2.1-story-turns.md), as
  the character it was asked of, so it takes no `/as`.

The commands that take `/as` are `/light`, `/cover-light`, `/uncover-light`,
`/dismiss-light`, `/detect-magic`, `/study-detect-magic`, `/bless`,
`/acid-arrow`, `/spirit-guardians`, `/guardians`, `/counterspell`, `/fall`, `/saving-throw`, `/stand`, `/death-save`, `/door`,
`/travel`, `/coins`, `/pay`, `/lifestyle`, `/provision`, `/buy`, `/sell`,
`/mounts`, `/load`, `/hitch`, `/repair`, `/craft`, `/make`, `/workday`, `/choices`, `/choose`, `/easy-athletics`, `/tactical-mind`, `/decline-tactical-mind` and
`/action-surge`.

Some commands need something that only one character has: a pending casting
attempt, an open Tactical Mind choice, the encounter turn, Bless, Spirit
Guardians or the Wizard fixture. If your chosen character lacks it and another
has it, the refusal from `/counterspell`, `/tactical-mind`, `/action-surge`,
`/bless`, `/spirit-guardians`, `/guardians` or `/acid-arrow` says which `/as`
command to type. The TUI never switches characters for you.

`internal/engine/actor.go` holds the rule. `tui/actor_test.go` covers the
prefix, and `internal/handlers/tui_actor_integration_test.go` (PostgreSQL)
covers which character each preview selects.

## Reading campaign records

Inventory shows the current character’s player-visible item properties.
To copy an item ID for another active character you own, use
`/as ACTOR-UUID /inventory`. Use the UUID, not the character name. This private,
read-only list shows names, quantities, and item IDs; it does not switch
characters or confirm that an item is accessible for a particular action.
In Quests, press `t` to cycle through quest types and `s` to cycle through
statuses. Both filters apply together. Press `c` to clear them or `d` to
show or hide notes and history for matching quests. Times are in UTC.

After a web change, press `r` in Inventory or Quests to reload all three
data tabs for this campaign. While Character, Inventory or Quests
is open, the CLI also refreshes every 30 seconds. After failures it waits
up to four minutes between attempts. Manual refresh skips the wait.
If the read fails,
the previous data stays visible with a warning. Press `r` to retry.
