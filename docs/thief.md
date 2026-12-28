# Thief (#1108, #1126–#1136, #1138–#1148)

Part of #2158. SRD 5.2.1 PDF pp. 64, 94, 98-99, 102-106, 143-144, 206, 216, 223, 238, 244 and 251
(adapted, see [the source pin and attribution](srd-5.2.1-conformance.md)). The
Thief is the Rogue's one subclass, chosen at Rogue level 3. It runs on the
isolated [Rogue fixture](rogue.md) (`features.subclass: "thief"`) and, as a
choice, in the [creation choice fixture](creation-choices.md). Rogues
[made in play](class-creation.md) use the same rules.

**What this is.** These are rules: functions in `internal/rules/srd521` that
take the sheet, trusted facts the caller states from durable server state, and
an injectable `Dice`, and return a receipt-shaped value. The actions that use
them are Stealth Attack, [Fast Hands](jumps-and-sleight-of-hand.md), the Long
Jump, the second turn of the first round and the [item actions](item-activation.md),
which use and attune to items stored on real item rows.

## Subclass (#1108)

`ChooseSubclass` offers the Thief to a Rogue of level 3 in the creation choice
fixture, once; level 2, a second choice and another class's subclass are refused.
The sheet lists the Thief and, by running the catalogue's class-level predicates
(`ThiefGrants`), the features of Rogue levels 3 (Fast Hands, Second-Story
Work), 9 (Supreme Sneak), 13 (Use Magic Device) and 17 (Thief's Reflexes). The
level is the Rogue level in that class alone. The features are read-only on the
sheet; the rules below read them from it.

## Second-Story Work (#1128, #1129)

- **Climber.** The sheet's Climb Speed equals its Speed: 30 gives 30, 0 gives 0
  (at 0 Hit Points). `ClimbSpeedFeet` follows a later change to Speed. The
  Thief's Speed is the 30-foot fixture Speed; no Swim Speed is granted.
- **Jumper.** A Thief jumps by Dexterity when that score is higher than
  Strength; the two are never added. The sheet shows both jumps, and
  [a Long Jump in a fight](jumps-and-sleight-of-hand.md#jumps) uses them.

## Fast Hands (#1126, #1127, #1138, #1139, #1140)

`FastHandsReason` needs the feature and an unspent Bonus Action. Two options:

- **Sleight of Hand.** Pick a lock, disarm a trap or pick a pocket in a fight, with
  the Bonus Action in place of the Utilize action everybody else spends. The check,
  the tools and the storyteller's ruling are the same for both; see
  [locks, traps and pockets](jumps-and-sleight-of-hand.md#locks-traps-and-pockets).
  Expertise and Reliable Talent apply as to any skill check.
- **Use an Object.** `FastHandsObjectReason` accepts the Utilize action for an item and
  the Magic action that using a magic item takes, also for a Spell Scroll or a spell
  [cast from an item](item-activation.md#casting-from-an-item)
  (`ItemCasting.FastHands`). A Reaction, a casting time other than the Magic action and a
  spent Bonus Action are refused. It is not the Magic action of a spell of your own.
- **Signal Whistle** (`UseSignalWhistle`): the actor's own whistle, with the
  Utilize action and a trusted distance, is heard up to 600 feet (601 is not). It
  is not consumed.
- **Wand of Magic Detection**: held, 1 of its 3 charges casts Detect Magic with no slot, no
  component and no attunement; the last charge does not destroy it. The spell is the
  ordinary [Detect Magic](detect-magic.md), with Concentration and the later study of what
  you sense. It regains 1d3 at dawn, never above 3, [as every item
  does](item-activation.md#dawn).

## Supreme Sneak (#1130)

Stealth Attack is a 1d6 Cunning Strike option for a Thief of level 9: the
entry `<weapon>+cunning-stealth-attack`, with the other effects' limits (one
effect, two with Improved Cunning Strike; each is paid before the roll, so 5d6
becomes 4d6). It needs a hidden Rogue to mean anything:

- An attack roll normally ends Hide. A Stealth Attack instead holds Hide, and
  its Invisible condition, in place. If the attack deals no Sneak Attack damage
  (a miss, no Advantage) the hold is released and Hide ends with the roll.
- When the turn ends, `StealthAttackKeepsHide` decides: Hide stays only if the
  Invisible is Hide's own and the declared cover is Three-Quarters or Total.
  Half cover, no cover, an unknown scene and another source's Invisible keep
  nothing. Hide still ends for its other reasons first (a later attack roll, a
  Verbal spell, a noise, being found).
- With no Hide the option costs its die and keeps nothing; the receipt says so.
- The attack's receipt and the web preview name the effect. The web action menu
  offers it with Supreme Sneak. In the terminal it is the `/weapon-attack` option
  `cunning-stealth-attack`.
- Limit: the cover is the one scene fact between the player and the foe at the
  end of the turn; the encounter has no map to move to cover.

## Use Magic Device (#1131, #1132, #1133, #1135, #1141, #1143)

- **Attunement** (`AttuneReason`, `Attune`, `AttunementEnds`): the protocol for
  the Cloak of Protection, Gauntlets of Ogre Power, Ring of Jumping and Ring of
  Protection only. A Short Rest spent focusing (not interrupted, not the rest
  that identified it) on an item the actor owns; three items, four for the
  Thief; a second item of a kind is refused. It ends when prerequisites cease,
  the item is more than 100 feet away for 24 hours, the creature dies, another
  creature attunes, or its own Short Rest ends it (not a cursed item's). It
  records nothing and runs no item effect.
- **Charges** (`SpendCharges`): a Thief rolls 1d6 when a property expends
  charges; 6 spends none, 1 to 5 spend the cost. It is generic over any charged
  property, and the item needs the charges first. `UseWand` is its witness.
- **Scrolls** (`UseScroll`): a cantrip or level 1 Spell Scroll casts reliably
  with Intelligence; level 2 to 9 need Intelligence (Arcana) against 10 + the
  level (12 to 19): a success casts, a failure disintegrates the scroll with no
  effect. An interrupted casting consumes nothing and rolls nothing. The scroll's
  save DC and attack bonus come from the printed table (13/+5 up to level 2,
  15/+7, 17/+9, 18/+10, 19/+11), never from Intelligence. Anyone else needs the
  spell on their class list and, above the level they can normally cast, a check
  with their spellcasting ability, whose failure removes the spell. A spell whose
  effect Edda does not play (`EffectQualified` false) is refused before any roll.
  The cast saves the spell's effect and consumes the scroll together.
- **What a scroll casts.** The Thief casts the scroll's spell the way any
  [scroll is cast](item-activation.md#casting-from-a-spell-scroll), with
  Intelligence and without needing a spell of their own. A spell that lasts saves
  its cast entitlement on the character; the sheet shows spellcasting only while
  the spell is live.

## Items worn while attuned (#1144–#1147)

- The Cloak and the Ring of Protection: `applyWornItems` adds +1 to Armor Class and every saving throw for each
  distinct owned, attuned, worn Cloak of Protection and Ring of Protection. A
  held, unattuned, foreign or second item of a kind adds nothing. It changes no
  attack roll or check and writes no base stat.
- The Gauntlets of Ogre Power make Strength 19 (modifier +4) when it is lower, with the
  Strength save and Strength skills following, for an owned, attuned, worn pair.
  19 and 20 are kept; the base score is never written.
- **Ring of Jumping** (#1146): `CastRingOfJumping` casts the Jump spell's own
  1-minute effect on the wearer only, with the Bonus Action, from an owned, worn,
  attuned ring, with no slot, charge or component. Taking the ring off prevents
  new casts and leaves the current effect in place. On each of the wearer's
  turns, one jump of 1 to 30 feet costs 10 feet of movement. A 20-foot jump
  counts as 20 feet moved for Steady Aim. This movement leaves the range to
  the opponent unchanged.

## Thief's Reflexes (#1136)

A Thief of level 17 takes two turns in the first round of every fight: the first
at their Initiative, the second at that minus 10 (`internal/combat/reflexes.go`).

- The encounter remembers the turn it owes and gives it at the player's Initiative
  at that moment, so an Alert swap moves both turns. On a tie the player goes
  first. When everybody else is faster, the second turn closes the round.
- It is a whole turn with its own action, Bonus Action, movement and Reaction.
  What lasts until the start or the end of the next turn ends with it.
- Later rounds give no second turn, and a reload doesn't give it again.

## Controls and verification

The web weapon attack menu offers Stealth Attack. The [item controls](item-activation.md)
handle the ring and scroll. With Jump active, choose a distance in the web
action menu or use `/jump FEET` in the terminal. Review the cost before
confirming. The other features are read only on the sheet.

Tests: `thief_test.go`, `thief_items_test.go`, `use_magic_device_test.go`,
`rogue_progression_test.go`, `combat/hide_test.go`, `combat/reflexes_test.go`, `frontend/tests/ActionPreview.test.tsx`;
PostgreSQL `TestIntegrationSubclassChoice` (Thief), the class and multiclass
advancement tables (Rogue), `TestIntegrationSpellScrollsForAThief`, `TestIntegrationLastingScrollsForAThief`,
`TestIntegrationRingJumpMovement`, `TestIntegrationThiefStealthAttackHoldsHideThroughTheTurn`,
`TestIntegrationThiefsReflexes`, `TestIntegrationThiefClimbs` and
`TestIntegrationThiefReadsDetectMagicAndAid`.
