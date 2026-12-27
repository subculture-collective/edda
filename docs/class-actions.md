# Using class features

The server makes one list of what a character's class features can do. The web
app and the terminal both show that list, so a feature added to it appears in
both.

## The list

`class_actions` on the character sheet (`srd521.CharacterSheet`) holds one entry
for each action the class and subclass features give:

| Field | Meaning |
|---|---|
| `kind`, `entry_id`, `slot_level` | What to send as the intent of an [action preview](action-previews.md) |
| `label` | What the action does and what it costs |

`game.ClassActions` builds it from the sheet and, for Sacred Weapon, from the
Melee weapons in the character's hands. While a Sacred Weapon or a Divine Sense
lasts, the list also has the entry that ends the one or looks again with the other. An entry with a spell slot is listed only
for the levels that still have one. The list doesn't say whether an action can be
taken now: its preview does, with the reason when it can't.

The actions of the Boon of the Night Spirit and the Boon of Dimensional Travel
are in the list too. Spells, weapon attacks, rests, Reactions and Pact of the
Blade have controls of their own and are not.

## What a preview asks for

`game.PreviewStoredAction` adds these fields to an available preview. A client
needs no list of its own of which actions take a target:

| Field | Meaning |
|---|---|
| `target_choice` | `required`: the confirmation must name one of `targets`. `optional`: it may. Absent: the action takes no target |
| `max_targets` | More than one target may be named, up to this many, in `target_ids` |
| `share_pool` | Hit Points to divide among `targets` (Preserve Life). The shares go into the entry |
| `choices` | Other forms of the same action. Each has an entry ID to preview instead |

A saving throw lists the character itself, and a Reaction's attack the creature
that provoked it. Neither is a choice, so neither has a `target_choice`.

**Moving among several foes.** Approach, Retreat and Dash list the living foes
when there are at least two, with `target_choice: "optional"`. Without a target
the step is measured from the foe the character faces.

A confirmation must match the preview it came from. After a change to the shares
or to an option of the entry, preview again; the web turns Confirm off until
then.

## Outside a fight

These features work outside a fight exactly as on the character's own turn in one:

| Feature | Whom it reaches |
|---|---|
| Second Wind (without Tactical Shift), Wholeness of Body, Innate Sorcery, Dragon Wings, Holy Nimbus | the character |
| Lay On Hands | the Paladin and companions within 5 feet |
| Divine Spark (healing), Preserve Life | companions within 30 feet that the Cleric sees |
| Land's Aid (healing) | the Druid and companions within 60 feet |
| Divine Sense, ending a Sacred Weapon | nobody is named |

- **Who is near** is the storyteller's answer to "Who is with you", which the
  preview asks for (`/gm scene company`). It is the same answer that spells use
  outside a fight. Companions are creatures and the owner's other characters. A
  character at 0 Hit Points can be healed and wakes.
- The same uses are spent. No campaign time passes, and the action or Bonus Action
  is shown as a cost and not counted.
- What needs a foe is refused with "… works only in a fight.": Rage, Intimidating
  Presence, Nature's Veil, Nature's Sanctuary, Divine Spark's damage, Turn Undead,
  Abjure Foes and imbuing a Sacred Weapon.

`StoredAction.Gathering` holds this as a `combat.Encounter` that is never saved, so one
preparation and one resolution serve both (`internal/combat/gathering.go`,
`internal/game/gathering.go`, `internal/engine/gathering.go`).

## Web

The Character tab's action menu shows the list under "Class features". The
preview shows a target list, a list with several choices, or number fields for a
shared pool, as the fields above ask. Rests are under "Rests".

## Terminal

- `/feature` lists the actions with numbers; the Character tab shows the same
  numbers. `/feature NUMBER` previews one.
- When it asks for creatures, add their numbers: `/feature 4 1 2`. One required
  target with only one creature to choose is filled in.
- Preserve Life takes shares: `/feature 6 1=10 2=5`.
- `option=NUMBER` takes another form of the action.
- `/confirm-feature` or `/cancel-feature` ends it.
- `/weapon-attack WEAPON-ID TARGET-ID OPTIONS` takes every option of a weapon
  attack, joined with `+`, such as `cunning-trip` or `divine-radiant`.
- `/fight approach TARGET-ID` and `/fight retreat TARGET-ID` aim a move.
  `/fight escape athletics`, `escape acrobatics` and, with Freedom of Movement,
  `escape free` leave a grapple or a restraint.

## Rests in the terminal

`/rest short` and `/rest long` take options in any order;
`srd521.RestEntry` writes the rest's entry from them. An option the rest doesn't
have, or one given twice, is refused before the preview. Whether a choice is
allowed is the rest's own check.

| Option | Rest | Meaning |
|---|---|---|
| `dice=N` | Short | Hit Dice to spend |
| `dice-d6=N`, `dice-d8=N`, `dice-d10=N`, `dice-d12=N` | Short | Hit Dice of another size, with [several classes](multiclassing.md) |
| `arcane-recovery=1,2`, `natural-recovery=1,2` | Short | Levels of the spell slots to regain |
| `restore=N` | Short | Sorcery Points (Sorcerous Restoration) |
| `memorize=OLD>NEW` | Short | Memorize Spell |
| `prepare=SPELL,SPELL` | Long | Prepared spells |
| `cantrip=OLD>NEW`, `mastery=OLD>NEW` | Long | Replace a cantrip or a Spell Mastery spell |
| `form=OLD>NEW`, `land=LAND` | Long | Wild Shape form, Circle of the Land |
| `weapon-mastery=OLD>NEW` | Long | Replace a mastered weapon |
| `lineage-cantrip=CANTRIP` | Long | A species' cantrip |
| `resumed=N`, `stopped-after=HOURS` | Long | Interruptions, or a rest stopped early |
| `hunter=OPTION`, `resilience=DAMAGE-TYPE`, `book=…` | Either | Hunter's options, Fiendish Resilience, Book of Shadows |

Write `_` for a space in a weapon's name.

## Mastered weapons

Barbarians, Fighters, Paladins, Rangers and Rogues may replace one mastered
weapon when they finish a Long Rest. The web offers it on the character sheet,
the terminal as `/rest long weapon-mastery=OLD>NEW`; `/rest barbarian-mastery
list` (or `mastery`, `fighter-mastery`, `paladin-mastery`, `rogue-mastery`) shows
the weapons. A Barbarian's masteries are kept in
`features.barbarian_choices.masteries`, where level 4 and level 10 add one.

## Attack options

Class features that change one attack are options of that attack, not class
actions. A weapon attack takes `+reckless`, `+brutal-EFFECT` (two from level 17),
`+follow-FEET` and `+stun`; the web lists them under "Class feature on this
attack". In the terminal, `/weapon-attack ITEM-ID TARGET-ID reckless+brutal-forceful-blow`
and `/unarmed TARGET-ID martial-arts+dex+bonus` take them as typed: `/unarmed`
accepts every entry of the web app's Unarmed Strikes, Grapple and Shove included.
See the [Barbarian](barbarian-rage-and-rest.md) and [Monk](monk-and-unarmed-strike.md)
pages.

## Choices that wait, in the terminal

Some rolls stop until the player chooses. `game.ReadWaitingChoice` reads the one
that waits, with its answers; each answer is the kind and entry of an action to
preview, like the entries of `class_actions`.

| What waits | Page |
|---|---|
| Alert's Initiative Swap | [Feats](feat-selection.md#alerts-initiative-swap-385) |
| A missed attack or a failed ability check that a feature can still change | [Failed roll window](failed-roll-window.md) |
| Damage dice that Empowered Spell can reroll, or a missed spell attack that Seeking Spell can | [Empowered Spell](empowered-spell.md), [Seeking Spell](seeking-spell.md) |
| A failed saving throw, another missed attack, or another creature's roll that a feature can still change | [Failed save window](failed-save-window.md) |
| Savage Attacker's two damage rolls | [Savage Attacker](savage-attacker.md) |
| Heroic Inspiration on the d20 just rolled | [Heroic Inspiration](heroic-inspiration.md) |
| New Temporary Hit Points while the character still has some | [Temporary Hit Points](spell-cohort.md#temporary-hit-points) |

- The terminal tells the player as soon as one appears, also after a restart.
- `/answer` lists it again. `/answer NUMBER` previews an answer; several numbers
  reroll several damage dice, such as `/answer 1 3`. `/confirm-answer` or
  `/cancel-answer` ends it.
- A creature's attack or spell that waits for a Reaction is answered with
  `/fight`, Improve Fate against a hit with `/fight improve-fate`.

## Verification

- `internal/game/class_actions_test.go`: how the list follows what is spent,
  running or created.
- `internal/game/gathering_test.go` and
  `internal/handlers/features_outside_fight_integration_test.go` (PostgreSQL): each
  feature outside a fight, and that no fight is saved.
- `internal/rules/srd521/rest_options_test.go`: the options of each rest.
- `internal/handlers/class_actions_integration_test.go` (PostgreSQL): every
  action listed for each class has a preview and the target fields above, and the
  terminal gets the same list.
- `internal/handlers/mastery_swap_integration_test.go` (PostgreSQL): a Barbarian
  and a Rogue replace a mastered weapon.
- `internal/game/waiting_choice_test.go` and
  `internal/handlers/waiting_choice_integration_test.go` (PostgreSQL): what waits
  after each kind of roll, and that every listed answer can be given.
- `tui/features_test.go`, `tui/answer_test.go`, `tui/exploration_test.go`: the
  commands.
- `frontend/tests/browser/class-actions.spec.ts` and `mastery-swap.spec.ts`.
