# Fighter, Bard, Cleric, Druid and Paladin class resources (#859; #510, #514, #558, #643, #662, #736, #737, #741, #742, #743)

These run on the isolated [class feature fixtures](class-features.md): an
entitled Fighter, Bard, Cleric or Druid of any level from 1 to 20. No player can
reach them, and nothing here adds class creation or production eligibility.
The shared [advancement](character-advancement.md) moves one up a level once.

## Entry

`stats.srd521` is a `fighter`, `bard`, `cleric` or `druid` build with the same
`features` object the Barbarian and Monk fixtures use
(`profile: "class-features-isolated-v1"`, `isolated_entitlement: true`,
`armor_class`). It needs `armor: "none"`, no `casting`, and none of the older
Fighter fields (`second_wind`, `action_surge_spent`, `last_fighter_long_rest`).
Proficiency Bonus, maximum HP (first-level die plus Constitution, then the fixed
value plus Constitution per level) and Experience Points must match the level.
The Fighter uses a d10 and fixed 6; the others a d8 and fixed 5.

Spent counters live under `features`, and a missing counter means none spent:

| Field | Resource |
|---|---|
| `second_wind_spent`, `action_surge_spent`, `indomitable_spent` | Fighter |
| `inspiration_spent` | Bard's Bardic Inspiration |
| `wild_shape_spent` | Druid's Wild Shape |
| `slots_spent` | spent slots of levels 1 to 9, Bard and Cleric |
| `last_long_rest` | campaign second the last Long Rest finished |

A counter above the class table's capacity, below 0, or set for a resource the
class and level lack makes the build unreadable. Nothing is repaired.

## Capacity

| Resource | Capacity |
|---|---|
| Second Wind | 2; 3 from level 4; 4 from level 10 |
| Action Surge | 1 from level 2; 2 from level 17 |
| Indomitable | 1 from level 9; 2 from 13; 3 from 17 |
| Bardic Inspiration | Charisma modifier, at least 1; die d6, d8 from level 5, d10 from 10, d12 from 15 |
| Wild Shape | 2 from level 2; 3 from 6; 4 from 17 |
| Spell slots (Bard, Cleric) | the full caster table, nine columns at all 20 levels, absent columns 0 |

The sheet lists each as a resource with its current and maximum. The Bard's die
shows in the label. Capacity is derived on every read, never saved, so a level
change invents no recovery.

## Recovery

A completed rest emits one recharge event (see [rests](barbarian-rage-and-rest.md)).
Only that event recovers anything: a preview, a refused or replayed
confirmation and an unknown event recover nothing.

| Resource | Short Rest (`short-rest-completed`) | Long Rest (`long-rest-completed`) |
|---|---|---|
| Second Wind, Wild Shape | one use | all |
| Action Surge | all | all |
| Indomitable | none | all |
| Bardic Inspiration | all from Bard level 5 (Font of Inspiration), else none | all |
| Spell slots | none | all |

A Long Rest stopped after at least an hour gives a Short Rest's benefits, so it
recovers no slot. The rest receipt lists each change under `recovered`, and the
preview names them before confirmation.

## Second Wind (#736)

On the player's encounter turn, `combat-second-wind` spends the Bonus Action and
one use and heals 1d10 plus the Fighter level, up to maximum HP. It needs at
least 1 HP and is refused while Incapacitated, with no use left, outside the
player's turn or after the Bonus Action is spent. The healing, the spent use and
the encounter actor's HP save together. It offers no Heroic Inspiration reroll:
that window covers only ability checks and saving throws.

## Tactical Shift (#742)

From Fighter level 5, the Second Wind entry `shift-toward-N` or `shift-away-N`
also moves N feet toward or away from the foe, up to half the Fighter's Speed,
without provoking Opportunity Attacks and without spending the turn's movement.
The move needs a clear declared path, cannot close past 5 feet and moves all
the way or not at all; an unavailable move refuses the whole Second Wind. No
entry declines the move. The receipt records `shift_feet` and
`shift_direction`.

## Archdruid's Wild Shape recovery (#662)

A level 20 Druid that starts an encounter with no Wild Shape use left regains
one as Initiative is rolled. With a use left it regains nothing. The encounter
start receipt records the change under `wild_shape`, and the preview says so
before confirmation.

## Wild Shape forms (#644, #645, #649, part of #646, #647, #648 and #635)

`features.known_forms` lists the Druid's known Beast forms. Only stat blocks
Edda already runs qualify: `wolf` and `riding-horse` (Challenge Rating 1/4)
and `brown-bear` (Challenge Rating 1, so from level 8). A level 2 Druid knows
up to four forms of Challenge Rating 1/4 or lower, a level 4 Druid six of 1/2
and a level 8 Druid eight of 1, Fly Speed allowed. A Druid with no saved form
keeps the capacity-only row; one with a form gets a playable Wild Shape row.

In an encounter the `combat-wild-shape` intent takes these entries:

| Entry | Cost | Effect |
| --- | --- | --- |
| `<form>` | Bonus Action, one use | Take the form; equipment merges and has no effect |
| `<form>:fall` | Bonus Action, one use | Take the form; every equipped item is unequipped and stays the Druid's |
| `end` | Bonus Action | Leave the form; no healing, no refund |
| `attack:<action>` | Attack action | The form's action against a target: Wolf `bite`, Brown Bear `multiattack` (Bite then Claw), Riding Horse `hooves` |

Taking a form grants Temporary Hit Points equal to the Druid level through the
shared keep-or-replace rule, and lasts half the Druid level in hours
(`features.wild_shape.until`, campaign seconds). Taking another form replaces
the current one. The form's Armor Class and Speeds replace the Druid's on the
sheet, against foe attacks and in the encounter; Hit Points stay. Attacks use
the stat block's printed bonus and damage, and the size-gated Prone rider
applies to a declared size. `wear` is refused because the GM's practicality
ruling is not recorded. While shaped, spellcasting, weapon attacks and the
Druid's own Unarmed Strike are refused. A trusted Incapacitated condition
change (including dropping to 0 Hit Points) ends the form, and the condition
receipt names it in `wild_shape_ended`.

## Action Surge (#737)

The fixture reads its uses from the sheet: one at levels 2 to 16 and two from 17.
Confirmation spends one use and grants one extra Action that Magic cannot fund.
The encounter allows it once per turn, so a Fighter with two uses still surges
once a turn. The extra Action starts a new Attack action with its own attack
count. The level-two Human Soldier Fighter keeps its [own path](action-surge.md).

## Extra Attack (#741)

An Attack action on the player's own turn makes 2 attacks from Fighter level 5, 3
from 11 and 4 from 20. `AttacksPerAction` takes the largest total, never the
sum, so the Monk's, the Barbarian's (two attacks from level 5; #446) and the
Fighter's do not stack. The isolated
[multiclass fixture](character-advancement.md#multiclass-entry-431-509-555-636-822-1219)
lists Extra Attack once but plays no attack. An Opportunity
Attack and a Reaction are single attacks. The fixtures can only Unarmed Strike,
so the count shows on that action.

## Indomitable (#743)

A failed saving throw can be rerolled with the Fighter level added, and the new
roll stands even when it is worse. Edda plays it on the
[declared saving throw](declared-saving-throw.md), the only saving throw whose
outcome the player is told.

- The player chooses after seeing the failure, in the
  [failed save window](failed-save-window.md): the damage waits until the
  player picks Indomitable, another feature, or accepting the failure. The
  old standing entry `<declaration id>:indomitable` is gone.
- It needs a known DC. With a hidden DC no window opens, because the outcome
  is unknown.
- A success spends nothing and opens no window. A save that fails without a
  roll (Unconscious, Paralyzed or Stunned on a Strength or Dexterity save)
  opens none either: a new roll could not change it. With no use left the
  damage applies at once.
- The receipt keeps the original roll under `indomitable.original`; the check on
  the receipt is the new roll with the level bonus. The spent use, the closed
  window and the damage save in one transaction.
- It never applies to an ability check, an attack roll or a death saving throw.
- **TUI.** `/saving-throw indomitable` previews it while the window is open.

## Wizard and Sorcerer

The same fixture also holds a Wizard or Sorcerer of any level, with the full
caster slot table recovered by a Long Rest. See [Wizard and
Sorcerer](wizard-and-sorcerer.md).

## Not covered

- Spending a held Bardic Inspiration die, which belongs to the recipient's own
  roll. Giving it, Font of Inspiration, Superior Inspiration and Cutting Words
  are in [Bardic Inspiration](bardic-inspiration.md).
- Wild Shape: replacing a known form after a Long Rest; the form's ability
  scores, saving throws and skills (#646 projects only Armor Class, Speed and
  attacks); Pack Tactics, which needs a declared ally next to the target;
  Incapacitated from condition instances that bypass the trusted condition
  adapter; Wild Companion, slot and use conversions, Beast Spells and Circle of
  the Land interactions.
- Casting, preparing spells or choosing spells for the Bard, and any Druid slot
  column.
- Divine Strike (#570), skipped: it needs a Cleric weapon attack, and no fixture
  can make one.
- Tactical Mind (#738), the other Fighter features, and Heroic Inspiration for
  Second Wind's die.

## Studied Attacks (#745)

From Fighter level 13, an attack roll that misses a creature gives Advantage on
the next attack roll against that same creature before the end of the Fighter's
next turn. The encounter saves one window on the player (`studied`: the target
and the round and turn it opened on). It is not an automatic miss and skips no
roll; it names one creature; the next attack roll against that creature, hit or
miss, spends it first, and a new miss opens a fresh one, so windows never stack.
It ends with the Fighter's next turn, whether the miss came on that turn or on
another creature's (a Reaction). The Longsword and Unarmed Strike attacks apply
it (a Flurry-style strike counts as its own roll). A hit, a Critical Hit and an
unknown outcome open nothing, and the preview names the Advantage from the
shared attack facts. The Fighter level 13 fixture lists `studied-attacks`.

## Controls

- **Web.** The "Class features" group lists Second Wind, each Tactical Shift, Action Surge, the Short
  Rest and the Long Rest entries. Rest receipts and previews list only what each
  rest recovers.
- **TUI.** The Character tab lists each resource and capability and says where it
  is played. The TUI has no rest or encounter command; `/saving-throw indomitable`
  settles a waiting failed save.

## Verification

- `internal/rules/srd521/class_resources_test.go`: capacity at every level, every
  slot row, the ledger limits, entitlement, and recovery by class and event.
- `internal/rules/srd521/fighter_features_test.go`: Second Wind, Action Surge,
  attack counts and the Indomitable cases, including a worse reroll.
- `internal/handlers/class_resources_integration_test.go` and
  `fighter_features_integration_test.go` (PostgreSQL): inert previews, rollback
  after each write, racing and replayed confirmations, saved ledgers and clock.
- `tui/character/class_features_test.go` and `frontend/tests/ActionPreview.test.tsx`.

## Source

This adapts the pinned SRD 5.2.1 (PDF pp. 25, 31-32, 36-37, 41-42 and 47-49;
SHA-256 `8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87`). See
[the source pin, attribution and exclusions](srd-5.2.1-conformance.md).

## Paladin Lay On Hands pool (#859)

An isolated Paladin of level 1 to 20 projects the Lay On Hands pool as one
resource, 5 points per level, saved as `features.lay_on_hands_spent`. A Long
Rest that finishes refills it; a Short Rest, a preview and a replayed event do
not. Details: [Paladin features](paladin-features.md).
