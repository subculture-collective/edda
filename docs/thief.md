# Thief (#1108, #1126–#1136, #1138–#1148)

Part of #2158. SRD 5.2.1 PDF pp. 64, 94, 98-99, 102-106, 143-144, 206, 216, 223, 238, 244 and 251
(adapted, see [the source pin and attribution](srd-5.2.1-conformance.md)). The
Thief is the Rogue's one subclass, chosen at Rogue level 3. It runs on the
isolated [Rogue fixture](rogue.md) (`features.subclass: "thief"`) and, as a
choice, in the [creation choice fixture](creation-choices.md). No player can
reach either.

**What this is.** These are rules: functions in `internal/rules/srd521` that
take the sheet, trusted facts the caller states from durable server state, and
an injectable `Dice`, and return a receipt-shaped value. Nothing here is an
action, except Supreme Sneak's Stealth Attack and the
[item actions](item-activation.md), which use, attune to and recharge items
stored on real item rows.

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
- **Jumper.** `JumpDistance` gives Long Jump (the ability score) and High Jump
  (3 + the modifier), halved without a running start, from Strength or, for a
  Thief, Dexterity. They are never added. Edda has no movement or map model, so
  the distance, run-up and path are for the caller (or a ruling) to check.

## Fast Hands (#1126, #1127, #1138, #1139, #1140)

`FastHandsReason` needs the feature and an unspent Bonus Action. Two options:

- **Sleight of Hand.** `ResolveObjectCheck` rolls Dexterity (Sleight of Hand)
  against the trusted fixture's DC (15 for the fixtures here: 14 fails, 15
  succeeds) for a lock, a mechanical trap or a pocket. A lock or a trap needs
  Thieves' Tools; a pocket does not. An unknown DC, a fixture the server does
  not own in the actor's campaign, a spell (Knock) and a missing tool are
  refused before any die is rolled. Expertise and Reliable Talent apply as to
  any skill check. Without Fast Hands the same lock or trap check is a
  Dexterity check with Thieves' Tools, adding the Proficiency Bonus for a Rogue.
- **Use an Object.** `FastHandsObjectReason` accepts only the Utilize action for
  a Signal Whistle and the Magic action for a Wand of Magic Detection
  (`ItemActivation`); a wrong action, an unsupported item and a spent Bonus
  Action are refused. It is not any spell's Magic action.
- **Signal Whistle** (`UseSignalWhistle`): the actor's own whistle, with the
  Utilize action and a trusted distance, is heard up to 600 feet (601 is not). It
  is not consumed.
- **Wand of Magic Detection** (`UseWand`): held, with a known charge, the Magic
  action spends 1 of 3 charges and casts Detect Magic with no slot, no
  component, no attunement; the last charge does not destroy it. `RechargeWand`
  regains 1d3 at an authoritative dawn, never above 3. A rest, a client clock, an
  event already applied and a plane with no dawn are refused; a plane without a
  dawn takes only a trusted GM recharge event.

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
  offers it with Supreme Sneak. The terminal has no encounter command.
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
  The item action saves the spell effect and consumes the scroll together.
- **Aid scroll** (`ScrollAid`): DC 12, up to three creatures within 30 feet, +5 to
  Hit Point maximum and current Hit Points for 8 hours through the Aid spell's
  own stacking. Four targets or 31 feet are refused before any roll.
- **Detect Magic scroll** (`ScrollDetectMagic`, `StudyScrollDetectMagic`):
  Intelligence, a concentration of up to 10 minutes, no slot, no Ritual; the study
  discloses only visible sensed subjects.
- **Light scroll (#1134)**. A level 13 or higher Thief chooses a color and
  touches one eligible object. The scroll supplies the cantrip. The Thief
  spends no slot, gains no Spellcasting feature and makes no Arcana check.
  Casting again replaces the previous Light. Incapacitation blocks voluntary
  dismissal and leaves the light shining until it expires or is covered.

## Items worn while attuned (#1144–#1147)

- `WithProtectionItems` adds +1 to Armor Class and every saving throw for each
  distinct owned, attuned, worn Cloak of Protection and Ring of Protection. A
  held, unattuned, foreign or second item of a kind adds nothing. It changes no
  attack roll or check and writes no base stat.
- `WithGauntlets` makes Strength 19 (modifier +4) when it is lower, with the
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

`ReflexTurns` gives the turns of a round: in round 1 of a combat, the Thief's
Initiative and that minus 10 (15 and 5), once per combat (`granted`); round 2
and a reload give no third. `OrderTurns` sorts by Initiative and puts a player
first on a tie. **Not done:** the encounter keeps one player turn, so the extra
turn is not played.

## Controls and verification

The web weapon attack menu offers Stealth Attack. The [item controls](item-activation.md)
handle the ring and scroll. With Jump active, choose a distance in the web
action menu or use `/jump FEET` in the terminal. Review the cost before
confirming. The other features are read only on the sheet.

Tests: `thief_test.go`, `thief_items_test.go`, `use_magic_device_test.go`,
`rogue_progression_test.go`, `combat/hide_test.go`, `frontend/tests/ActionPreview.test.tsx`;
PostgreSQL `TestIntegrationSubclassChoice` (Thief), the class and multiclass
advancement tables (Rogue), `TestIntegrationThiefScrollLight`,
`TestIntegrationRingJumpMovement` and `TestIntegrationThiefStealthAttackHoldsHideThroughTheTurn`.
