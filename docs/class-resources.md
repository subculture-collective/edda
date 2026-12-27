# Fighter, Bard, Cleric, Druid and Paladin class resources (#859; #510, #514, #558, #639, #643, #644, #646, #653, #654, #662, #663, #665 to #669, #736, #737, #741, #742, #743)

These run on the isolated [class feature fixtures](class-features.md): an
entitled Fighter, Bard, Cleric or Druid of any level from 1 to 20.
Characters [made in play](class-creation.md) use the same rules.
The shared [advancement](character-advancement.md) moves one up a level once.

## Entry

`stats.srd521` is a `fighter`, `bard`, `cleric` or `druid` build with the same
`features` object the Barbarian and Monk fixtures use
(`profile: "class-features-isolated-v1"`, `isolated_entitlement: true`,
`armor_class`, optional: see [armor and
Shields](action-previews.md#armor-and-shields)). It needs no `casting` and none
of the older Fighter fields (`second_wind`, `action_surge_spent`, `last_fighter_long_rest`).
Proficiency Bonus, maximum HP (first-level die plus Constitution, then the fixed
value plus Constitution per level) and Experience Points must match the level.
The Fighter uses a d10 and fixed 6. The others use a d8 and fixed 5.

The [Fighter progression fixture](character-advancement.md) with
`features.fighter_choices` derives AC from `armor`, `shield` and the active
styles. Omit the fixed `armor_class` on that fixture. Defense adds 1 only
when armor is worn.

Spent counters live under `features`, and a missing counter means none spent:

| Field | Resource |
|---|---|
| `second_wind_spent`, `action_surge_spent`, `indomitable_spent` | Fighter |
| `inspiration_spent` | Bard's Bardic Inspiration |
| `wild_shape_spent` | Druid's Wild Shape |
| `slots_spent` | spent slots of levels 1 to 9, Bard, Cleric and Druid |
| `wild_resurgence_spent`, `nature_magician_spent` | Druid's once-per-Long-Rest conversions (below) |
| `created_slots` | Druid's slots gained by those conversions, as the Sorcerer's Flexible Casting ledger |
| `subclass`, `land` | Druid's Circle of the Land and its chosen land (below) |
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
| Spell slots (Bard, Cleric, Druid) | the full caster table, nine columns at all 20 levels, absent columns 0 (#639) |
| Channel Divinity (Cleric) | 2 from level 2; 3 from 6; 4 from 18 (#561); see [Channel Divinity](channel-divinity.md) |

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
| Channel Divinity (Cleric, Paladin) | one use | all |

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

## Wild Shape forms (#644, #645, #649, #646, #647, #648 and #635)

`features.known_forms` lists the Druid's known Beast forms. Every Beast of the SRD whose
Challenge Rating the level allows is eligible: up to four forms of 1/4 or lower at level 2,
six of 1/2 at level 4 and eight of 1 at level 8. Forms with a Fly Speed wait for level 8.
`wild_shape_options` on the sheet lists the Beasts the Druid could learn next, with their
Challenge Ratings. A Druid with no saved form keeps the capacity-only row; one with a form
gets a playable Wild Shape row.

The `combat-wild-shape` intent takes these entries. Outside a fight there is no Bonus Action
to spend, so taking a form costs only the use, and leaving one costs nothing.

| Entry | Cost in a fight | Effect |
| --- | --- | --- |
| `<form>` | Bonus Action, one use | Take the form; equipment merges and has no effect |
| `<form>:fall` | Bonus Action, one use | Take the form; every equipped item is unequipped and stays the Druid's |
| `<form>:wear` | Bonus Action, one use | Take the form and keep on the magic items [it can wear](#what-a-form-wears-647); the rest merges |
| `end` | Bonus Action | Leave the form; no healing, no refund |
| `form-attack:<action>` | Attack action | The form's action against a target, such as `form-attack:bite`. `+primal-<type>` adds [Primal Strike](druid-features.md#elemental-fury-656-657-658-659) and `+knock-out` spares the creature |

The form's actions are the ones [Polymorph](spell-cohort.md) uses, with the same rules for
Multiattack, Prone, Grappled, charges, Pack Tactics and Opportunity Attacks, and the same
[limits](foe-roster.md#every-other-stat-block). The attack rolls use the stat block's printed
bonus, lowered by the Druid's Exhaustion.

Taking a form grants Temporary Hit Points equal to the Druid level through the shared
keep-or-replace rule, and lasts half the Druid level in hours (`features.wild_shape.until`,
campaign seconds). Taking another form, or the same one again, replaces the current one. While shaped,
spellcasting, weapon attacks and the Druid's own Unarmed Strike are refused. A trusted
Incapacitated condition change (including dropping to 0 Hit Points) ends the form, and the
condition receipt names it in `wild_shape_ended`. `SettlePolymorphs` removes a form whose
time is up; an action after which it is over says so.

### The form's statistics (#646)

`srd521.Project` puts the form on the sheet, so everything that reads the sheet sees the
Beast: ability checks, saving throws, Initiative, and the size, Speeds and Armor Class in a
fight. The storyteller reads which Beast the Druid is, how it moves and how long the form
lasts.

The Beast's Strength, Dexterity and Constitution scores replace the Druid's; its
Intelligence, Wisdom and Charisma scores stay. The Dexterity change moves Initiative. The
Druid keeps its saving throw and skill proficiencies at its own Proficiency Bonus on the
Beast's modifiers, and gains the Beast's printed proficiencies (the Wolf's Perception and
Stealth, the Brown Bear's Perception). Where the Beast's printed modifier is higher than the
Druid's own, the Beast's is used; the two are never added. The Beast's senses and
Resistances are the Druid's while the form lasts. Hit Points, Hit Dice, class features,
languages and feats are not replaced.

### What a form wears (#647)

The SRD lets the GM decide which equipment a Beast's shape and size can wear. The question is
asked once for each form, when the Druid wears magic items such as rings, a cloak or boots. The
storyteller or the owner answers it with the scene form `wild-shape-wear`, whose `choice` is the
form (`/gm scene wild-shape-wear:cat` in the terminal). The answer is saved on the Druid as
`stats.srd521_form_wear`, holds in every location, and is asked again after the Druid puts on
another item.

`<form>:wear` keeps on the items that fit. They have all their effects and can be used in the
form, and `features.wild_shape.worn` lists them. Everything else merges. The entry is refused while the question is
open and when nothing fits. In Edda no form wears armor or a Shield, or holds a weapon, staff,
wand or rod, so those always merge.

### Replacing a known form (#644)

A completed Long Rest entry may add `+form=old>new` (after `+mastery=` and
before `+land=`): `+form=wolf>brown-bear`. The Druid must know `old`, must not
know `new`, and `new` must be a Beast its level allows (Brown Bear needs
level 8). One form is replaced per rest. A refused choice refuses the
whole rest. A replaced form that is in force ends. A rest stopped early carries
no choice.

## Wild Resurgence and Nature Magician (#653, #654, #663)

A level 5 Druid's `wild-resurgence-use` (with `slot_level`) expends one spell
slot of that level, a created slot first, to regain one Wild Shape use. It
needs no Wild Shape use left and takes no action. In an active encounter it
needs the Druid's own turn and is once on each turn: the turn budget keeps a
`resurgence_used` marker. `wild-resurgence-slot` expends one Wild Shape use
(no action) for one level 1 slot (`slot_level` 0 or 1; a higher slot is
refused), once until a Long Rest. A level 20 Druid's `nature-magician` (with an
even `slot_level` from 2 to 8) converts `slot_level / 2` unexpended Wild Shape
uses into one slot of that level, once until a Long Rest, with a lock apart from
Wild Resurgence's. None of these casts, so none counts the turn's one slot
cast.

The gained slot is a created slot (`created_slots`): spent before an ordinary
slot, listed as `created-slot-N` on the sheet and taken away by a Long Rest if
unspent. The locks are the resources `wild-resurgence-slot` and
`nature-magician`; a Short Rest does not recover them and a Long Rest does.

## Circle of the Land (#665, #666, #667, #668, #669)

A Druid fixture of level 3 or more may save `subclass: "circle-of-the-land"`.
A completed Long Rest entry may add `+land=arid`, `polar`, `temperate` or
`tropical` (last in the entry); it replaces any earlier land. The sheet lists
the land and, as read-only `circle-spell:<id>` entries, the table's spells at
the Druid level and below, cumulative within that table only:

| Land | Level 3 | Level 5 | Level 7 | Level 9 |
| --- | --- | --- | --- | --- |
| Arid | Blur, Burning Hands, Fire Bolt | Fireball | Blight | Wall of Stone |
| Polar | Fog Cloud, Hold Person, Ray of Frost | Sleet Storm | Ice Storm | Cone of Cold |
| Temperate | Misty Step, Shocking Grasp, Sleep | Lightning Bolt | Freedom of Movement | Tree Stride |
| Tropical | Acid Splash, Ray of Sickness, Web | Stinking Cloud | Polymorph | Insect Plague |

The land is the player's choice, not the map's biome. With the Druid [cast
entitlement](druid-features.md#spellcasting-637) the land's spells are always
prepared and outside the prepared count. Natural Recovery's free cast and
Nature's Ward are in [Druid features](druid-features.md#circle-of-the-land-671-673),
with Land's Aid and Nature's Sanctuary.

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
- Wild Shape: Incapacitated from condition instances that bypass the trusted
  condition adapter. Casting, Beast Spells, Elemental Fury, Wild
  Companion and the Circle of the Land are in [Druid
  features](druid-features.md).
- Peerless Skill. [Countercharm](countercharm.md) has its own page. A Bard's, Cleric's and Druid's casting are in [Bard features](bard-features.md), [Cleric features](cleric-features.md) and [Druid features](druid-features.md).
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
  is played. `/feature` uses the [class actions](class-actions.md), `/rest` rests,
  and `/saving-throw indomitable` settles a waiting failed save.

## Verification

- `internal/rules/srd521/class_resources_test.go`: capacity at every level, every
  slot row, the ledger limits, entitlement, and recovery by class and event.
- `internal/rules/srd521/fighter_features_test.go`: Second Wind, Action Surge,
  attack counts and the Indomitable cases, including a worse reroll.
- `internal/rules/srd521/wild_resurgence_test.go`, `druid_circle_test.go` and
  `wild_shape_test.go`: the conversions and their locks, the four land tables,
  Long Rest form and land choices, and the form's statistics.
- `internal/handlers/wild_resurgence_integration_test.go`: the conversions and
  the Long Rest choices through preview and confirmation.
- `internal/handlers/class_resources_integration_test.go` and
  `fighter_features_integration_test.go` (PostgreSQL): inert previews, rollback
  after each write, racing and replayed confirmations, saved ledgers and clock.
- `tui/character/class_features_test.go` and `frontend/tests/ActionPreview.test.tsx`.

## Source

This adapts the pinned SRD 5.2.1 (PDF pp. 25, 31-32, 36-37, 41-43, 46 and 47-49;
SHA-256 `8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87`). See
[the source pin, attribution and exclusions](srd-5.2.1-conformance.md).

## Paladin Lay On Hands pool (#859)

An isolated Paladin of level 1 to 20 projects the Lay On Hands pool as one
resource, 5 points per level, saved as `features.lay_on_hands_spent`. A Long
Rest that finishes refills it; a Short Rest, a preview and a replayed event do
not. Details: [Paladin features](paladin-features.md).

## Paladin Channel Divinity pool (#864)

From level 3 the Paladin has one Channel Divinity pool, saved as
`features.channel_divinity_spent`: two uses at levels 3 to 10, three from 11. A
completed Short Rest regains one expended use and a completed Long Rest all of
them. No effect spends a use yet. Details: [Paladin features](paladin-features.md#channel-divinity-864).
