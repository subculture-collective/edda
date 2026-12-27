# Warlock fixture, Pact Magic, invocations, Mystic Arcanum and the Fiend Patron (#1502, #1503, #1554, #1555, #1556, #1557, #1497, #1499, #1490, #1593, #1738, #1486, #1488, #1498, #1530, #1538, #1507, #1509, #1510, #1525, #1531, #1532, #1533, #1539, #1516, #1526, #1608, #1609, #1610, #1624, #1478, #1479, #1482, #1485, #1491, #1500, #1496, #1506, #1508, #1529, #1551, #1552, #1553, #1520, #1537, #1542, #1543, #1544, #1545)

Part of #2154. These run on the isolated [class feature fixtures](class-features.md):
an entitled Warlock of any level from 1 to 20, built as in [class
resources](class-resources.md). Characters [made in play](class-creation.md) use the same rules;
multiclassing isn't open to them.
Source facts are adapted from SRD 5.2.1 PDF pp. 71-76, 97 and 104-106.

## Entry

`stats.srd521` is a `warlock` build with the usual `features` object
(`profile: "class-features-isolated-v1"`, `isolated_entitlement: true`). The
Warlock uses a d8 and fixed 5 Hit Points, Wisdom and Charisma saving throws, and
the shared [advancement](character-advancement.md) moves it up one level once.
Its Armor Class is the unarmored 10 plus Dexterity, which Mage Armor replaces,
or the Light armor it wears ([armor and
Shields](action-previews.md#armor-and-shields)); a stated `armor_class` is never
used. A missing field means
none chosen or none spent:

| Field | Meaning |
|---|---|
| `pact_slots_spent` | spent Pact Magic slots |
| `magical_cunning_spent` | 1 once Magical Cunning's rite was performed since the last Long Rest |
| `invocations` | chosen Eldritch Invocations: `armor-of-shadows`, `agonizing-blast:<cantrip>`, `eldritch-mind`, `eldritch-spear:<cantrip>`, `repelling-blast:<cantrip>`, `fiendish-vigor`, `devils-sight`, `pact-of-the-blade`, `thirsting-blade`, `lifedrinker:<necrotic, psychic or radiant>`, `devouring-blade`, `eldritch-smite`, `ascendant-step`, `lessons-of-the-first-ones:<feat>`, `witch-sight`, `one-with-shadows`, `gift-of-the-depths`, `gift-of-the-protectors`, `pact-of-the-tome:<c1>,<c2>,<c3>+<r1>,<r2>` |
| `invocation_replaced_at`, `cantrip_replaced_at`, `spell_replaced_at` | the Warlock level at which it last replaced an invocation, a cantrip and a prepared spell |
| `pact_weapon` | the weapon Pact of the Blade bonds |
| `pact_magic` | that weapon is a magic weapon, not a conjured one |
| `mystic_arcanum` | the Mystic Arcanum spells of levels 6, 7, 8 and 9, in that order |
| `arcanum_6_spent` … `arcanum_9_spent` | 1 once that level's Mystic Arcanum spell was cast since the last Long Rest |
| `subclass` | `fiend-patron`, from level 3 |
| `own_luck_spent` | spent Dark One's Own Luck uses |
| `hurl_spent` | 1 once Hurl Through Hell was used since the last Long Rest or the Pact Magic slot that restored it |
| `depths_spent` | 1 once Gift of the Depths cast Water Breathing without a slot since the last Long Rest |
| `protectors_spent` | 1 once Gift of the Protectors rescued a creature since the last Long Rest |
| `book_names` | the characters whose names stand on the page of the Book of Shadows (Gift of the Protectors), by ID |
| `book_gone` | 1 once the Book of Shadows disappeared when its Warlock died, and no other was conjured since |

A counter above its capacity, an invocation the Warlock can't hold, a Mystic
Arcanum spell of the wrong level or any of these fields on another class makes
the build unreadable. Nothing is repaired.

## Pact Magic

The Warlock table gives the slots and their one level:

| Warlock level | 1 | 2 | 3-4 | 5-6 | 7-8 | 9-10 | 11-16 | 17-20 |
|---|---|---|---|---|---|---|---|---|
| Slots | 1 | 2 | 2 | 2 | 2 | 2 | 3 | 4 |
| Slot level | 1 | 1 | 2 | 3 | 4 | 5 | 5 | 5 |

The sheet lists them as that level's spell slots (`spell-slot-3` at Warlock
5). The ledger counts slots, not levels, so a spent slot stays spent when the
Warlock advances and its slot level rises. A Short Rest and a Long Rest each
restore every slot. Pact Magic never joins the multiclass slot table.

With the cast entitlement (`casting.spell_cohort`, profile
`warlock-cast-isolated-v1`, `isolated_entitlement`, the prepared `spells`) the
Warlock casts through the same [spell cohort](spell-cohort.md) preview and
confirmation as the Druid, Sorcerer and Wizard. Its ability is Charisma: spell
attack bonus Proficiency Bonus plus Charisma, save DC 8 plus both. Every leveled
spell is cast at the Pact Magic slot level and spends one Pact Magic slot; a
slot of another level doesn't exist. The prepared spells are distinct cohort
spells on the printed Warlock list (72 entries, `testdata/warlock_spell_list.json`,
built from the spell records) within the table's Cantrips (2, 3 from level 4,
4 from 10) and Prepared Spells (2 at level 1 to 15 at 19) counts, a leveled one
no higher than the slot level.

## Magical Cunning (#1490)

From Warlock level 2, `magical-cunning` performs a 1-minute rite. At its end the
Warlock regains expended Pact Magic slots, but no more than half its maximum,
rounded up: a Warlock 11 with all three slots spent regains two, a Warlock 1
would regain its one. The rite is listed as the `magical-cunning` resource, once
until a Long Rest; a Short Rest restores the slots but not the rite. It is
refused with no slot expended, after it was used, and during an active
encounter, whose 6-second turns can't hold a 1-minute rite. It is not casting.
From Warlock level 20, Eldritch Master (#1496) makes the rite restore every
expended slot: a Warlock 20 with four spent regains four. It is still a
1-minute rite once per Long Rest. Both clients list it as a [class
action](class-actions.md).

## Eldritch Blast (#1593)

Eldritch Blast is a cohort cantrip on the Warlock list. It makes one beam, two
at character level 5, three at 11 and four at 17. Each beam is a separate
ranged spell attack within 120 feet that deals 1d10 Force damage on a hit, so
a higher level adds beams, never dice. The cast names one creature for every
beam or one entry for each beam, as Scorching Ray does; any other number of
entries is refused. See [the spell cohort](spell-cohort.md#darts-and-rays).

## Warlock spells

Hex (#1608, #1609, #1610), Mind Spike (#1624, #1625), [Befuddlement](befuddlement.md), Bane (#1581), Ray of
Enfeeblement (#1631, #1632), Hideous Laughter (#1611, #1612), Hellish Rebuke
(#1607) and Darkness are cohort spells on the Warlock list. See [the spell cohort](spell-cohort.md#warlock-spells).

## Eldritch Invocations

The table's count is 1 at level 1, then 3, 5, 6, 7, 8, 9 and 10 at levels 2, 5,
7, 9, 12, 15 and 18. Each saved invocation is listed as a capability row.

- **Agonizing Blast** (#1502), from Warlock level 2: `agonizing-blast:<cantrip>`
  names a Warlock cantrip the Warlock knows that makes a damaging spell attack
  Edda plays (Chill Touch, Eldritch Blast, Poison Spray). With Eldritch Blast
  it adds to each beam. The Charisma modifier is added once to
  that cantrip's damage roll on a hit; a Critical Hit doesn't double it, a
  negative modifier lowers the damage to at least 0, and other cantrips get
  nothing. It may be taken again for a different cantrip.
- **Armor of Shadows** (#1503): `mage-armor:shadows` casts Mage Armor on the
  Warlock itself at level 1 without a slot. Mage Armor has no other casting for
  the Warlock, and another character is never offered.
- **Eldritch Mind** (#1507): Advantage on a Constitution saving throw made to
  maintain Concentration after damage, and on no other roll. The receipt lists
  `Eldritch Mind` under `advantage_from`.
- **Eldritch Spear** (#1509), from Warlock level 2: `eldritch-spear:<cantrip>`
  names a damaging Warlock cantrip the Warlock knows. Its range, when it is 10
  feet or more, grows by 30 feet for each Warlock level (Eldritch Blast at
  Warlock 5: 120 + 150 feet), never by total level; another cantrip and a
  leveled spell keep their range. It may be taken again for a different cantrip.
- **Repelling Blast** (#1525), from Warlock level 2: `repelling-blast:<cantrip>`
  names a damaging Warlock cantrip the Warlock knows. A hit with it pushes a
  Large or smaller creature up to 10 feet straight away from the Warlock in an
  encounter, stopping where the declared path is blocked; a Huge creature, a
  miss and another cantrip push nothing, and a creature of unknown size is not
  pushed. Outside an encounter no positions exist, so the receipt only says it.
  Each Eldritch Blast beam that hits pushes in turn.
- **Fiendish Vigor** (#1510), from Warlock level 2, needs Pact Magic:
  `false-life:vigor` casts False Life on the Warlock at level 1 without a slot,
  each die at its maximum (2d4 + 4 is 12 Temporary Hit Points). False Life has
  no other casting for a Warlock that doesn't prepare it.
- **Thirsting Blade** (#1526), from Warlock level 5, needs Pact of the Blade and
  a bond: the Attack action makes two attacks, both with the bonded pact weapon.
  A first attack with another weapon or an Unarmed Strike leaves no second
  attack, and a second attack with anything but the pact weapon is refused. It
  does not stack with another feature's Extra Attack.
- **Lifedrinker** (#1516), from Warlock level 9, needs Pact of the Blade:
  `lifedrinker:<type>` names Necrotic, Psychic or Radiant. A pact weapon hit
  that adds `+lifedrinker` to its attack entry deals an extra 1d6 of that type
  (two dice on a Critical Hit) as its own damage part, once per turn on the
  Warlock's own turn in an encounter. `+lifedrinker-heal` also spends one Hit
  Die: the Warlock regains its roll plus Constitution modifier, at least 1. With
  no Hit Die left nothing is spent and nothing heals.
- **Devouring Blade** (#1506), from Warlock level 12, needs Thirsting Blade:
  Thirsting Blade's one extra attack becomes two, so the Attack action makes
  three attacks; the second and third must use the bonded pact weapon. A
  fourth attack is refused, and another feature's Extra Attack doesn't add to
  it.
- **Eldritch Smite** (#1508), from Warlock level 5, needs Pact of the Blade: a
  pact weapon hit that adds `+eldritch-smite` to its attack entry expends one
  Pact Magic slot and deals an extra 1d8 Force damage plus 1d8 per slot level
  (4d8 with a level 3 slot), doubled on a Critical Hit, as its own damage part.
  `+eldritch-smite-prone` also gives a Huge or smaller creature the Prone
  condition; a Gargantuan one is not knocked down. It works once per turn on
  the Warlock's own turn in an encounter. A miss, another weapon, a second
  smite that turn and no slot left expend nothing and say why. The slot is
  spent as a resource, not to cast a spell.
- **Witch Sight** (#1529), from Warlock level 15: the sheet lists Truesight 30
  feet. The encounter's light ruling reads it as it reads True Seeing: within
  30 feet the Warlock sees Invisible creatures and sees in Darkness, magical
  Darkness included.
- **Devil's Sight** (#1505): in an encounter with a light ruling, the
  Warlock sees normally in Dim Light and Darkness, magical Darkness included,
  within 120 feet. See [light and sight](spell-cohort.md#light-and-sight).
- **Pact of the Tome** (#1538): `pact-of-the-tome:<c1>,<c2>,<c3>+<r1>,<r2>`
  names the Book of Shadows: three distinct cantrips of any class list (the
  27 in `testdata/tome_spells.json`) and two distinct level 1 Ritual spells
  (the 11 there), none already prepared. They are prepared Warlock spells
  outside the Cantrips and Prepared Spells counts. The grant record lists the
  book as a Spellcasting Focus, but Material components still read the
  fixture's `focus` flag. The cohort ones cast like the Warlock's other spells:
  a leveled one spends a Pact Magic slot, or casts as a Ritual. See [the Book of
  Shadows](#the-book-of-shadows-1537-1544-1545) for conjuring a new book.
- **One with Shadows** (#1520), from Warlock level 5, needs Pact Magic:
  `invisibility:one-with-shadows` casts Invisibility on the Warlock at level 2
  without a slot, only while the trusted [light ruling](spell-cohort.md#light-and-sight)
  names Dim Light or Darkness at the Warlock's own space. Bright Light, a space
  the ruling doesn't name, another level and another target refuse it. The
  Invisibility is the spell's own: concentration, 1 hour, and it ends when the
  Warlock attacks, deals damage or casts a spell. A Warlock that also prepared
  Invisibility casts it with a Pact Magic slot as usual. The confirmation
  revalidates the light, so a ruling that changes after the preview refuses it.
- **Gift of the Depths** (#1542, #1543), from Warlock level 5. The sheet lists
  that the Warlock breathes underwater and gives it a Swim Speed equal to its
  Speed (30 feet on the fixture, 0 at 0 Hit Points). Water is not simulated, and
  no aquatic stat block or immunity is inferred. `water-breathing:depths` also
  casts Water Breathing at level 3 without a slot, once until a Long Rest: it
  spends the `gift-of-the-depths` use, a Short Rest doesn't restore it and a
  Long Rest does. It is the spell's own effect on the chosen willing characters.
- **Pact of the Blade** (#1530): see [below](#pact-of-the-blade-1530).
- Every other invocation is refused for now.

## Choosing and replacing (#1486, #1488)

The `warlock-choice` action changes the saved choices one at a time, through
the same preview, confirmation and receipt as [creation
choices](creation-choices.md). Its entry is one of:

| Entry | Effect |
|---|---|
| `invocation/<invocation>` | learn an invocation while fewer than the table's count are held |
| `replace-invocation/<old>/<new>` | replace one invocation |
| `cantrip/<spell>`, `spell/<spell>` | prepare a cohort Warlock cantrip or spell while fewer than the table's counts are held |
| `replace-cantrip/<old>/<new>`, `replace-spell/<old>/<new>` | replace one class cantrip or prepared spell |

Each kind of replacement happens once per Warlock level: the level is saved in
`invocation_replaced_at`, `cantrip_replaced_at` or `spell_replaced_at`, and
the next one waits for the next level. The new choice must be one the Warlock
qualifies for. An invocation is not repeated, except Agonizing Blast with
another cantrip; an invocation another one needs can't be replaced, and
Agonizing Blast's cantrip can't be replaced while it names it. A spell another
source prepared (the Book of Shadows, Fiend Spells) is never replaced or
prepared twice. The sheet lists what may be learned now as open choices; the
web client offers them, and in the TUI `/choose` takes any entry, replacements
and the Book of Shadows included. Replacing Pact of the Blade ends the bond and
the weapon disappears.

## Source grants (#1738)

`srd521.WarlockGrants` is the Warlock's grant record. Each grant names the one
source instance that gave it:

| Instance | Grants |
|---|---|
| `level-1` … `level-20` | that level's features, the table's new counts, and its Mystic Arcanum spell (levels 11, 13, 15, 17) |
| `pact-magic` | the prepared cantrips and spells |
| `invocation/<entry>` | the invocation and what it gives: Agonizing Blast's cantrip, Armor of Shadows' Mage Armor, the Book of Shadows' spells and focus, the pact weapon's bond, proficiency and focus |
| `fiend-patron` | the subclass, its features at the level and the Fiend Spells |

`WarlockCreationGrants` previews a first-class Warlock through the shared
[creation provenance](creation-choices.md#barbarian-skill-provenance-430): the
Warlock's skills (two of Arcana, Deception, History, Intimidation,
Investigation, Nature and Religion), Wisdom and Charisma saves, Simple weapons
and Light armor name `creation`; the background's and species' grants keep
their own. `WarlockEntryGrants` previews a later entry: Charisma 13 and every
other class's primary ability, then the d8 and Light armor, under
`later-entry`. Neither creates a Warlock. The isolated [multiclass
fixture](character-advancement.md) enters the Warlock through the shared
`advance-level` transaction (#1485): Fighter 4 to Warlock 1 is character level
5 at 6,500 XP with Proficiency Bonus 3, the d8 (or 5) plus Constitution, Light
armor and the Warlock's level 1 features listed, and no saves, weapons, skills
or equipment. Charisma 12 is refused.

Tests pin the first-class traits (#1478) and skills (#1479): the d8, Wisdom
and Charisma saves, Simple weapons and Light armor and nothing more; two
different Warlock skills, so three, one, a repeat, Perception or a skill the
background already gives are refused. Arcana and Religion with Intelligence 14
are +4 each at level 1, the Proficiency Bonus added once.

Every grant is derived from choices saved under their own source, so removing
one source's choice removes exactly its grants: `WithoutWarlockSource` of the
record before a replacement equals the record after it without the new
source. A confirmed choice's receipt lists the grants it added and removed. A
replayed confirmation returns that receipt and grants nothing again.

## Fiend Spells (#1498)

From Warlock level 3 the Fiend Patron always has Burning Hands, Command,
Scorching Ray and Suggestion prepared; Fireball and Stinking Cloud join at 5,
Fire Shield and Wall of Fire at 7, Geas and Insect Plague at 9. They don't
count against Prepared Spells. Burning Hands, Command, Scorching Ray,
Fireball, Stinking Cloud and Insect Plague are cohort spells and cast with
Pact Magic slots; the others are listed only.

## Pact of the Blade (#1530)

With the `pact-of-the-blade` invocation, the `pact-of-the-blade` action with a
Simple or Martial Melee weapon's ID conjures that weapon in hand: an equipped
item marked `srd521_pact_weapon`. While bonded the Warlock is proficient with
it and its attack and damage rolls use Charisma
when that modifier is higher than the weapon's own ability. Bonding again
ends the first bond and a conjured weapon disappears; `end` dismisses the bond.
Each takes a Bonus Action, which a turn of an encounter spends. There a conjured
weapon needs a free hand. The web client offers them in the character's actions; in
the TUI they are `/pact-blade`.

The entry `magic/ITEM-ID` bonds with a magic weapon that the Warlock carries. It
keeps its own bonus and properties, is also marked `srd521_pact_magic`, and stays
when the bond ends. Attuned means attuned to its carrier in Edda, so nobody else can
be attuned to it, and only its carrier's Warlock can be bonded with it. True Strike
accepts a bonded magic weapon without other proficiency. It refuses a conjured one,
which Edda counts as worth nothing.

- **Damage type** (#1531): each attack with the bonded weapon may add
  `+pact-necrotic`, `+pact-psychic` or `+pact-radiant` to its attack entry to
  deal that type instead of the weapon's own, chosen for that attack alone.
  Force is not offered, and no other weapon takes the option.
- **Focus** (#1532, #1539): the bonded weapon, while the bond lasts, and the
  Book of Shadows are Spellcasting Foci. For a Warlock whose fixture has no
  `focus` flag they cover a Material component with no price that the spell
  doesn't consume, and nothing else does; once the bond ends the weapon's focus
  goes with it.
- **Ending** (#1533): the bond also ends, and the weapon disappears, when the
  Warlock dies (the third failed Death Saving Throw, a massive damage death or
  an Exhaustion death) and when the weapon has been more than 5 feet away for a
  minute. Edda keeps no positions over time, so a trusted ruling on the
  weapon's item says it: `srd521_pact_away` with `profile` `pact-away-v1`,
  `feet` and `since` (a campaign second). 6 feet for 60 seconds ends the bond;
  5 feet for any time and 6 feet for 59 seconds do not, and a ruling with any
  other field or profile is not read. The ending takes effect when the Warlock
  next attacks with the weapon (the attack is refused) or conjures or dismisses
  (the saved bond is cleared first), so a new bond replaces the vanished weapon
  in one step. A magic weapon is still there: it attacks without the bond.

## Lessons of the First Ones (#1515)

From Warlock level 2 the invocation gives one Origin feat (PDF p. 73), and
each time it is taken again it gives a different one. The choice names the
feat:

- `invocation/lessons-of-the-first-ones:alert` adds the Proficiency Bonus to
  Initiative and opens the Alert Initiative Swap in an encounter.
- `invocation/lessons-of-the-first-ones:savage-attacker` offers Savage
  Attacker on weapon hits.
- `invocation/lessons-of-the-first-ones:skilled:insight,stealth,perception`
  adds three skills or tools the Warlock is not already proficient in. The menu
  and the level choices list it once, without the three names; the web form asks
  for them, and in the terminal they are typed after `/choose` or `/advance`.

- `invocation/lessons-of-the-first-ones:magic-initiate` opens a feat choice named
  `lessons`, as a Sage's or an Acolyte's background does. The spells are chosen with
  `lessons/magic-initiate/list=cleric+ability=charisma+cantrips=sacred-flame,guidance+spell=cure-wounds`
  and then cast [as any other Magic Initiate](feat-selection.md). The list must be one
  that no other Magic Initiate of the character has. Replacing the invocation takes the
  feat and its spells away. A Wish can't replace this feat.

A General feat and a feat the Warlock already has are refused. A feat already held may
come from another lesson, from a level or from the background.

## Ascendant Step (#1504)

From Warlock level 5 the invocation casts Levitate on the Warlock without a slot, as often
as they like: the entry is `levitate:ascendant-step`. The casting time, components,
Concentration and the spell's level 2 effect stay the same. Another target needs a slot.

## Pact of the Chain and its Investment

The special forms, the orders to a familiar, the attack it makes in place of one of yours
(#1535, #1536) and [Investment of the Chain Master](summons.md#investment-of-the-chain-master-15461550)
(#1546 to #1550) are in the [summon notes](summons.md#pact-of-the-chain-special-forms-1535-1536).

## Mystic Arcanum (#1554, #1555, #1556, #1557)

From Warlock level 11 the Warlock holds one Warlock spell of level 6, then
level 7 at 13, 8 at 15 and 9 at 17. Each has its own use, listed as
`mystic-arcanum-N`: `<spell>:arcanum` casts it at its own level with no slot,
and only a Long Rest restores the use. A Pact Magic slot can't cast it, a
higher level is refused, and spending one level's use leaves the others. Only
cohort spells cast: Circle of Death, Finger of Death and Power Word Stun today.
An arcanum spell
is replaced on a [level gain](character-advancement.md) or from the sheet's
menu, once per Warlock level.

## Warlock subclass (#1491)

The isolated [creation choice fixture](creation-choices.md) offers the Fiend
Patron as the Warlock's subclass at Warlock level 3, through the same
`choose-subclass` flow as the other classes; its receipt grants Dark One's
Blessing and Fiend Spells. Warlock 1 and 2 have no such choice, a second
subclass is refused, and the catalogue's identity predicate reads the Warlock
level alone.

## Fiend Patron: Fiendish Resilience (#1500)

From Warlock level 10 the Fiend Patron saves `resilience`: one damage type
other than Force. The sheet then has Resistance to that type until another is
chosen. The type is chosen as a Short or Long Rest finishes: the rest's entry
ends with `+resilience=<type>` (`hit-dice-2+resilience=fire`). The new type
replaces the earlier one, and the rest receipt records both under
`fiendish_resilience` and `fiendish_resilience_before`. Force, an unknown type
or a list of types refuses the whole rest before anything changes. A rest
without a choice keeps the old type. A Long Rest stopped early gives a Short
Rest's benefits, so it may choose too. The web client's Short and Long Rest
forms offer the twelve types; the terminal takes `resilience=DAMAGE-TYPE` after
`/rest short` or `/rest long`.

## Fiend Patron: Dark One's Blessing (#1497)

A Warlock of level 3 or more may save `subclass: "fiend-patron"`. Its features
are listed at their levels; Dark One's Blessing is playable. When one of the
Warlock's confirmed actions reduces an enemy (a creature of the encounter that
is not an ally) to 0 Hit Points, the Warlock gains Temporary Hit Points equal to
its Charisma modifier plus its Warlock level, at least 1, through the shared
keep-or-replace rule: pools never add together. A blow that ends the encounter
still counts. An enemy that somebody else drops, such as a companion, a familiar or a
summoned creature, counts when it is within 10 feet of the Warlock. One confirmed action
grants the pool once, however many enemies drop. The turn receipt lists it under
`dark_ones_blessing`.

## Fiend Patron: Dark One's Own Luck (#1499)

From Warlock level 6 the Fiend Patron has uses equal to its Charisma modifier,
at least one; a Long Rest restores them all and a Short Rest none. Edda plays it
in the [failed save window](failed-save-window.md) and the [failed roll
window](failed-roll-window.md): after the Warlock fails a saving throw or an ability
check, `dark-ones-own-luck` rolls 1d10 and adds it, which may turn the failure into a success, and spends one use. The
window closes on that one choice, so a roll gets the die at most once. With no
use left the option isn't offered. The receipt records the roll under
`dark_ones_own_luck`. In the TUI, `/answer` offers it.

## Fiend Patron: Hurl Through Hell (#1551, #1552, #1553)

From Warlock level 14 the Fiend Patron has one use of Hurl Through Hell,
listed as the `hurl-through-hell` resource; a Long Rest restores it and a
Short Rest doesn't. In an encounter, a weapon attack entry may add
`+hurl-through-hell`. Once per turn, a hit spends the use and the target makes
a Charisma saving throw, from its stat block, against the Warlock's spell save
DC (8 plus Proficiency Bonus plus Charisma: 16 at Charisma 16). A miss, a
second use in the same turn, a target already down or one whose Charisma save
or creature type is unknown spends nothing and says why. With the use spent,
`+hurl-through-hell-slot` first expends one Pact Magic slot, with no action, to
restore it and then uses it; with the use unspent or no slot left the option is
refused. The slot is spent as a resource, not to cast a spell.

On a failed save the target disappears through the Lower Planes. It takes 8d10
Psychic damage, through its own Resistances and Immunities, unless it is a
Fiend; a Fiend takes none but is still transported. It has the Incapacitated
condition until the end of the Warlock's next turn and is away until then: no
weapon attack, Unarmed Strike or spell can target it, and its turn passes. At the end
of the Warlock's next turn the condition ends and it returns to the space it
left. Edda tracks how far each creature is from the player and who stands beside whom, not
squares, and nobody ends a move less than 5 feet from the player. So the space it left is
never taken, and it is always the nearest one. The attack roll that hurls it is made in a
fight, so there is no Hurl Through Hell outside one. A creature immune to Incapacitated is still away until then. On a
success nothing happens. The attack receipt records the save, the restoring
slot, the damage and the condition under `hurl_through_hell`.

The same option works on the other attack rolls: a cantrip or spell entry
such as `eldritch-blast+hurl-through-hell`, a True Strike attack, and an
Unarmed Strike's damage entry (`damage+hurl-through-hell`). A spell without an
attack roll, a Grapple and a Shove refuse it. With several beams or rays the
first hit on a creature uses it; later ones aimed at the away creature roll
nothing and hit nothing. A restoring entry on a spell that spends a Pact Magic
slot itself needs two slots.

The web client sends the option like Eldritch Smite's; it has no dedicated
control for it.

## The Book of Shadows (#1537, #1544, #1545)

A Warlock with the Pact of the Tome holds one Book of Shadows, whose cantrips and
Rituals are the saved `pact-of-the-tome:` entry.

- **Conjuring (#1537).** A Short or Long Rest entry may add
  `+book=<c1>,<c2>,<c3>:<r1>,<r2>` after the rest's own entry and before
  `+resilience=`. As the rest finishes, a new book appears in hand with those three
  cantrips and two level 1 Rituals, chosen by the Pact of the Tome's rules, and
  the old book disappears with its page: every name on it is gone. A refused
  choice refuses the whole rest. Nothing else conjures a book: a Magic action, a
  rest that doesn't finish, and a second book at once are not offered. The receipt
  lists `book_of_shadows`. The web rest forms don't offer it, so it is sent as a
  rest entry.
- **Death.** When the Warlock dies the book disappears with its names: it is
  neither a Spellcasting Focus nor does it prepare anything, and the sheet says so,
  until another is conjured as a rest finishes. A revived Warlock is the same.
- **Gift of the Protectors, the page (#1544)**, from Warlock level 9, needs the
  Pact of the Tome. The page holds the Charisma modifier in names, at least one (3 at
  Charisma 16). A name is written once, and a full page takes no more.
  - Your list of class actions offers to let someone write on the page while there is room,
    and to erase each name that is on it: in the web client's action menu and with `/feature`
    in the terminal.
  - Whoever writes is the target. You, your other characters and each creature within 5 feet
    of you can. The storyteller's question about who is here says who is that close and who is
    willing. A creature that has no language, or only understands one, can't write its name.
  - Writing is the creature's own action and erasing is your Magic action, both outside a
    fight. You can erase a name when its owner is far away or dead.
  - Through the API, the `warlock-book` action takes the entry `write` with a target,
    `write/<character>` for you or a character you own, or `erase/<id>`.
- **Gift of the Protectors, the rescue (#1545).** When a named character or creature is
  reduced to 0 Hit Points but not killed outright, it drops to 1 Hit Point
  instead and isn't Unconscious. The use is spent in the same transaction: the first named
  creature to drop uses it, and no creature benefits
  again until the Warlock finishes a Long Rest (`gift-of-the-protectors`, back on
  a Long Rest, not a Short Rest). Temporary Hit Points take the damage first, and a
  creature that isn't named gets nothing.
  - A companion is killed outright, as a character is, when the damage that is left over
    reaches its Hit Point maximum. Power Word Kill, a Hit Point maximum of 0 and the sixth
    Exhaustion level are deaths too, not drops.
  - Damage is the only thing in Edda that drops anyone to 0 Hit Points without killing it
    outright, so the page is checked where damage is applied: for a character beside Death
    Ward and Relentless Rage, and for a creature beside Undead Fortitude.
  - For a character the 0 HP receipt's event is `gift-of-the-protectors`; for a creature the
    turn receipt lists it under `protected`.

## Not covered

- Eldritch Smite on an attack outside the Warlock's own turn, such as an
  Opportunity Attack, and as a choice made after the hit is known: the
  option is part of the attack entry, and a miss expends nothing.
- Hurl Through Hell has no control of its own in the web client.
- Casting in the multiclass fixture: Pact Magic with Spellcasting is a rule only.

## Verification

- `internal/rules/srd521/warlock_test.go`: the list against the spell records,
  the table's columns, slots at every level, rests, casting, advancement,
  invocation prerequisites, Agonizing Blast, Armor of Shadows, Mystic Arcanum,
  the Blessing's amount, Dark One's Own Luck, Magical Cunning and Eldritch
  Blast's beams.
- `internal/rules/srd521/warlock_grants_test.go`: creation and later-entry
  grants, the grant record of every source, removal of one source, choices
  and replacements, Pact of the Tome, Fiend Spells and the blade bond.
- `internal/rules/srd521/warlock_core_test.go`: core traits, skills, later
  entry, the subclass level, Fiendish Resilience and Pact Magic with
  Spellcasting.
- `internal/handlers/warlock_grants_integration_test.go` (PostgreSQL): the
  choice and the bond under rollback, races, replays and stale revisions;
  the pact weapon's attack; replacing Pact of the Blade.
- `internal/handlers/warlock_integration_test.go` (PostgreSQL): inert previews,
  rollback at each write, racing and replayed confirmations, the Short Rest,
  Armor of Shadows' Armor Class, Mystic Arcanum's use, the Blessing on a kill,
  Dark One's Own Luck on a failed save, Magical Cunning's rite and Eldritch
  Blast's beams.
- `internal/rules/srd521/warlock_invocations_test.go` and
  `warlock_spells_test.go`: invocation prerequisites, Eldritch Spear's range,
  Eldritch Mind's Advantage, Fiendish Vigor's casting, the foci, the away
  ruling, Lifedrinker, Thirsting Blade, Hex's durations and concentration, and
  Mind Spike's contract.
- `internal/handlers/warlock_invocations_integration_test.go`,
  `warlock_spells_integration_test.go` and `warlock_grants_integration_test.go`
  (PostgreSQL): Fiendish Vigor, Eldritch Spear, Repelling Blast, Hex, Mind
  Spike, the pact weapon's damage type, ending and Lifedrinker, and Thirsting
  Blade.
- `internal/handlers/warlock_invocations_wave4_integration_test.go`
  (PostgreSQL): Fiendish Resilience on a Short and a Long Rest, Eldritch
  Master's rite, Devouring Blade's three attacks, Eldritch Smite's slot,
  damage, Prone and once-per-turn limit, and Witch Sight's Truesight.
- `internal/rules/srd521/warlock_hurl_test.go` and
  `internal/handlers/warlock_hurl_integration_test.go` (PostgreSQL): Hurl
  Through Hell's use, rests, save DC, 8d10 Psychic damage, the Fiend, the
  Pact Magic slot that restores it, rollback at each write, and the target
  being away and returning at the end of the Warlock's next turn.
- `internal/rules/srd521/warlock_book_test.go` and
  `internal/handlers/warlock_boons_integration_test.go` (PostgreSQL): the three
  invocations' prerequisites, One with Shadows in each light and its free cast,
  Gift of the Depths' Swim Speed and once-per-Long-Rest cast, the Book of
  Shadows conjured as a rest finishes and lost at death, the page's names and
  Gift of the Protectors' rescue, each under rollback, races and replays.
- `internal/handlers/warlock_allies_integration_test.go` (PostgreSQL): companions on the page,
  a companion that the page saves, damage that kills it outright, and Dark One's Blessing from
  a companion's blow.
- `internal/handlers/gaze_cast_integration_test.go` (PostgreSQL): Gaze of Two Minds.
- `tui/character/class_features_test.go`.

## Source

This adapts the pinned SRD 5.2.1 (PDF pp. 71-76; SHA-256
`8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87`). See
[the source pin, attribution and exclusions](srd-5.2.1-conformance.md).
