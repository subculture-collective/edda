# Story turns in an SRD 5.2.1 campaign

In an SRD 5.2.1 campaign you write what your character does, as in a legacy
campaign, and the storyteller (the model) answers. The rules engine keeps the
character: every number, roll, spell, item, rest and fight is resolved on the
character sheet and never by the storyteller.

## What the storyteller can change

| It can | It can't |
|---|---|
| Create and move people, places, peoples and quests | Hit Points, conditions, experience or levels |
| Record facts and lore, search past events | Items, coins or spells |
| Move the party between places, with its travel time | Start or play a fight, or decide that someone dies |
| Advance the clock | Finish a rest |
| Ask for one ability check or saving throw | Roll a die or tell you the DC |

`internal/tools/rules_guard.go` lists the tools it may call. The registry
refuses every other tool, whatever the model asks for, and the storyteller's
own instructions are in `internal/prompt/gamemaster_srd.txt`. When you write
something that belongs on the sheet, such as casting a spell, the storyteller
ends with a short note that says so.

When the story moves the party to another place, everyone travelling with the
character moves too, and what depended on the old place ends as it does for
travel on the sheet (`internal/game/story_move.go`). A creature that the
narration names at the scene counts as met, so the sheet can then target it.

## Checks the story asks for

The storyteller calls `request_check` with an ability check or saving throw, a
DC and a reason.

1. The web app shows a card with the check and the reason. The TUI prints them.
2. Select **Roll for it** (TUI: `/roll`) to prepare the roll, then confirm it
   (TUI: `/confirm-roll`). It is an ordinary sheet roll, so features such as
   Heroic Inspiration still apply. You can also make the same roll from the
   sheet yourself. The first matching roll counts.
3. The card shows success or failure with your total. Select **Continue**, or
   write your next move, and the storyteller takes the outcome up.

You don't have to roll. If you write something else instead, the story goes on
without the roll.

You never see the DC. The character response carries the open check as
`asked_check`, and the turn that asked for it and the turn that used it have
`request_check` and `asked_check` resolution events
([API](ios-api-handoff.md#checks-the-story-asks-for)).

## When a story turn is refused

A refused turn never reaches the model and saves nothing. The reason is shown
in the story. A turn is refused while:

- a [Counterspell decision](counterspell-window.md) is pending;
- the character is [dead, at 0 HP or Unconscious](zero-hp.md#free-text-turns);
- a fight is active, because the rules engine runs it turn by turn;
- the campaign has no character yet.

## If the model fails

Until a turn is narrated it holds every action on the sheet. After the last
narration attempt fails, the turn ends with a plain line about what its tools
already did, so the sheet never stays locked.

## One phrase that prepares a roll

The exact text **Make an Athletics check** opens a prepared Athletics check
instead of a story turn. See [that request](srd-5.2.1-text-actions.md).

## Not yet

The storyteller can't start a fight, answer the sheet's questions about a scene
(who is near, what a spell reaches) or award experience and treasure. You still
do that on the sheet.
