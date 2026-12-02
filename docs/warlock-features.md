# Warlock fixture, Pact Magic, invocations, Mystic Arcanum and the Fiend Patron (#1502, #1503, #1554, #1555, #1556, #1557, #1497, #1499, #1490, #1593)

Part of #2154. These run on the isolated [class feature fixtures](class-features.md):
an entitled Warlock of any level from 1 to 20, built as in [class
resources](class-resources.md). No player can reach one, and nothing here adds
class creation, production multiclass entry or other production eligibility.
Source facts are adapted from SRD 5.2.1 PDF pp. 71-76, 97 and 104-106.

## Entry

`stats.srd521` is a `warlock` build with the usual `features` object
(`profile: "class-features-isolated-v1"`, `isolated_entitlement: true`). The
Warlock uses a d8 and fixed 5 Hit Points, Wisdom and Charisma saving throws, and
the shared [advancement](character-advancement.md) moves it up one level once.
It wears no armor, so its Armor Class is the unarmored 10 plus Dexterity, which
Mage Armor replaces; a stated `armor_class` is never used. A missing field means
none chosen or none spent:

| Field | Meaning |
|---|---|
| `pact_slots_spent` | spent Pact Magic slots |
| `magical_cunning_spent` | 1 once Magical Cunning's rite was performed since the last Long Rest |
| `invocations` | chosen Eldritch Invocations: `armor-of-shadows`, `agonizing-blast:<cantrip>` |
| `mystic_arcanum` | the Mystic Arcanum spells of levels 6, 7, 8 and 9, in that order |
| `arcanum_6_spent` … `arcanum_9_spent` | 1 once that level's Mystic Arcanum spell was cast since the last Long Rest |
| `subclass` | `fiend-patron`, from level 3 |
| `own_luck_spent` | spent Dark One's Own Luck uses |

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
The web client offers it with the other class features; the TUI lists it but
has no command.

## Eldritch Blast (#1593)

Eldritch Blast is a cohort cantrip on the Warlock list. It makes one beam, two
at character level 5, three at 11 and four at 17. Each beam is a separate
ranged spell attack within 120 feet that deals 1d10 Force damage on a hit, so
a higher level adds beams, never dice. The cast names one creature for every
beam or one entry for each beam, as Scorching Ray does; any other number of
entries is refused. See [the spell cohort](spell-cohort.md#darts-and-rays).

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
- Every other invocation, Pact of the Blade included, is refused for now.

## Mystic Arcanum (#1554, #1555, #1556, #1557)

From Warlock level 11 the Warlock holds one Warlock spell of level 6, then
level 7 at 13, 8 at 15 and 9 at 17. Each has its own use, listed as
`mystic-arcanum-N`: `<spell>:arcanum` casts it at its own level with no slot,
and only a Long Rest restores the use. A Pact Magic slot can't cast it, a
higher level is refused, and spending one level's use leaves the others. Only
cohort spells cast: Circle of Death, Finger of Death and Power Word Stun today.
Replacing an arcanum spell on a level gain is not played.

## Fiend Patron: Dark One's Blessing (#1497)

A Warlock of level 3 or more may save `subclass: "fiend-patron"`. Its features
are listed at their levels; Dark One's Blessing is playable. When one of the
Warlock's confirmed actions reduces an enemy (a creature of the encounter that
is not an ally) to 0 Hit Points, the Warlock gains Temporary Hit Points equal to
its Charisma modifier plus its Warlock level, at least 1, through the shared
keep-or-replace rule: pools never add together. A blow that ends the encounter
still counts; an ally's or a summoned creature's blow does not. The turn receipt lists it under `dark_ones_blessing`.

## Fiend Patron: Dark One's Own Luck (#1499)

From Warlock level 6 the Fiend Patron has uses equal to its Charisma modifier,
at least one; a Long Rest restores them all and a Short Rest none. Edda plays it
in the [failed save window](failed-save-window.md): after the Warlock sees a
declared saving throw fail against a known DC, `dark-ones-own-luck` rolls 1d10
and adds it, which may turn the failure into a success, and spends one use. The
window closes on that one choice, so a roll gets the die at most once. With no
use left the option isn't offered. The receipt records the roll under
`dark_ones_own_luck`. In the TUI, `/saving-throw dark-ones-own-luck` previews it.

## Not covered

- Eldritch Blast against an object, and the invocations that change its
  range or push its target.
- Pact of the Blade (#1530, #1531, #1533): conjuring a weapon needs an
  inventory item the bond creates and removes, and its five-foot, one-minute
  ending needs tracked positions.
- Dark One's Blessing when someone else reduces an enemy within 10 feet of the
  Warlock; Dark One's Own Luck on an ability check or a save that isn't a
  declared one; Contact Patron; Fiend Spells; the other invocations and Fiend
  Patron features.
- Replacing cantrips, prepared spells, invocations and Mystic Arcanum spells on
  a level gain.

## Verification

- `internal/rules/srd521/warlock_test.go`: the list against the spell records,
  the table's columns, slots at every level, rests, casting, advancement,
  invocation prerequisites, Agonizing Blast, Armor of Shadows, Mystic Arcanum,
  the Blessing's amount, Dark One's Own Luck, Magical Cunning and Eldritch
  Blast's beams.
- `internal/handlers/warlock_integration_test.go` (PostgreSQL): inert previews,
  rollback at each write, racing and replayed confirmations, the Short Rest,
  Armor of Shadows' Armor Class, Mystic Arcanum's use, the Blessing on a kill,
  Dark One's Own Luck on a failed save, Magical Cunning's rite and Eldritch
  Blast's beams.
- `tui/character/class_features_test.go`.

## Source

This adapts the pinned SRD 5.2.1 (PDF pp. 71-76; SHA-256
`8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87`). See
[the source pin, attribution and exclusions](srd-5.2.1-conformance.md).
