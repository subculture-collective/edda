# Turn effects

Part of #2156 and #2153. Some effects act when one creature's own turn starts
or ends: a repeated save, damage, Temporary Hit Points, or a turn the creature
must spend a certain way. The encounter keeps these as
`Encounter.TurnEffects` (`combat.TurnEffect`). Each record names the cast, the
spell, the caster, the creature it is on (the player, a foe or an ally), the
moment (`start` or `end`), any save ability and DC, damage dice, a fixed
amount, a choice, whether the caster's Concentration owns it, and the turn at
which its span runs out.

- At the start of a turn, records whose span has run out end, and so do the
  records on a fallen foe. Then each `start` record on the creature whose turn
  it is resolves. At the end of a turn each `end` record resolves. The engine
  does this in `areaTurnStart` and `areaTurnEnd` (`engine/turn_effects.go`),
  next to the zone, Hold, Sleep and affliction saves.
- A record bound to Concentration ends when the caster's Concentration on that
  cast ends or another Concentration replaces it (`syncAreas`).
- A newer record from the same cast on the same creature replaces the older.
- Older spells keep their own records (Hold, Sleep, afflictions, zones), so
  stored encounters load and play unchanged. An encounter without
  `turn_effects` saves none.

| Spell | Moment | What it does |
|---|---|---|
| Searing Smite (#916, #917) | target's turn start | The slot's d6 Fire first, then a Constitution save; a success ends it. 1 minute. |
| Command (#907) | target's next turn start | Sets `Budget.Commanded`; the NPC turn follows the word, and the record goes. |
| Heroism (#912) | creature's turn start | Temporary Hit Points equal to the caster's spellcasting modifier; pools keep the higher. Frightened immunity. Concentration. |
| Phantasmal Killer (#1928) | target's turn end | A Wisdom save first; a failure deals the Psychic dice again, a success ends it. Concentration. |
| Ensnaring Strike (#1055, #1056) | target's turn start | The slot's d6s of Piercing while the cast's Restrained instance is on it, then the foe's Strength (Athletics) check to break free as its action (see [Ranger spells](spell-cohort.md#ranger-spells)). Concentration. |
| Cunning Strike: Poison and Knock Out (#1112, #1120) | target's turn end | A Constitution save against the Rogue's DC (the foe's stat block modifier is kept in the record); a success ends the effect and its Poisoned or Unconscious instance, a failure keeps it. 1 minute. Knock Out also ends when the target takes any damage. |
| Cunning Strike: Daze (#1119) | target's next turn start | Sets `Budget.Dazed` and the record goes. See below. |
| Shining Smite (#928) | none | An [Advantage rider](#the-advantage-rider): attack rolls against the target have Advantage and it can't benefit from Invisible. Concentration. |
| Guiding Bolt | none | An Advantage rider for one attack roll: the next attack roll made against the target, until the end of the caster's next turn. |
| Faerie Fire | none | An Advantage rider for each creature that failed its save: attack rolls against it have Advantage if the attacker can see it, and it can't benefit from Invisible. Concentration. |
| Stunning Strike, successful save (#2292) | none | An Advantage rider for one attack roll: the next attack roll against the target, until the start of the Monk's next turn. |
| Fear | target's turn start and end | A Dash away from the caster at the start of its turn (`Budget.Commanded`); at the end of a turn without line of sight to the caster, a Wisdom save that ends the spell on a success. Its Frightened instance (`Choice`) goes with it. Concentration. |
| Slow | target's turn end | A Wisdom save that ends the spell on a success. Meanwhile its Speed is halved (`EncounterActor.SlowSpell`), it takes -2 to Armor Class and Dexterity saves, takes no Reactions and makes one attack with a Multiattack. Concentration. |
| Mirror Image (#1377, #1378) | none | `Amount` duplicates; a foe's hit on the player rolls a d6 for each and may hit one instead. No Concentration, 1 minute. See [spell cohort](spell-cohort.md#third-spell-coverage-wave). |
| Fire Shield (#1324, #1325) | none | `Choice` warm or chill: Resistance to Cold or Fire and a 2d8 eruption on a foe's melee hit from within 5 feet. No Concentration, 10 minutes. |
| Expeditious Retreat (#1313) | none | A Bonus Action Dash for the caster. Concentration, 10 minutes. |
| Haste (#1350) | none | Speed doubled (`HasteSpell`), +2 Armor Class, Advantage on Dexterity saves and an extra action. Concentration. |
| Bestow Curse (#1840 to #1843) | `dodge` curse: target's turn start | `Choice` is an ability, `attack`, `dodge` or `necrotic`. The Dodge curse saves at the start of each of its turns and, on a failure, sets `Budget.Commanded` to the Dodge action. Concentration. |
| Confusion (#1274 to #1276) | target's turn start and end | The d10 table at the start (`Budget.Commanded`, `Budget.Dazed`, `Budget.OneAttack`), a Wisdom save at the end that ends the spell on a success; no Reactions. Concentration. |
| Starry Wisp | none | `starry-wisp` (`TurnEffectOutlined`): the creature can't benefit from Invisible and sheds Dim Light until the end of the caster's next turn. It gives no Advantage. |
| Flame Blade (#1327, #1328) | none | `flame-blade`: the caster's blade; `Amount` is the slot, `Choice` is `released` while the caster has let go. Concentration, 10 minutes. See [spell cohort](spell-cohort.md#fourth-spell-coverage-wave). |
| Weird (#1646, #1647) | target's turn end | A Wisdom save; a failure deals 5d10 Psychic, a success ends the spell on it and removes its Frightened instance (`Choice`). Concentration. |
| Bane (#1581) | none | The target subtracts 1d4 from each attack roll and saving throw it makes (`bane` on the attack receipt). Ability checks are not affected. Concentration. |
| Ray of Enfeeblement, failed save (#1632) | target's turn end | A Constitution save; a success ends it. Meanwhile its Strength attack rolls and Strength saves have Disadvantage, and each damage roll of its hits loses 1d8 (`enfeebled` on the receipt). Concentration. |
| Ray of Enfeeblement, successful save (#1631) | none | Disadvantage on its next attack roll; the record runs out as the caster's next turn starts. |
| Hideous Laughter (#1611, #1612) | target's turn end | A Wisdom save; a success ends it with its Incapacitated instance and the Prone the spell gave. Damage marks the record (`damaged`), and the save it owes, with Advantage, resolves when the engine next settles the encounter, within the same confirmation. The target doesn't stand up while it lasts. Concentration. |

## The Advantage rider

Part of #2319 and #2292. One rule gives attack rolls against a creature Advantage
until a stated end, for a foe, an ally or the player. The rider is a turn effect
(`TurnEffectExposed`; Shining Smite keeps its own kind) with the spell or
feature in `Spell`, the label an attack receipt shows in `Choice`, `Amount` 1 for
a rider that lasts for one attack roll and 0 for one that lasts its span, `Sighted` for an
Advantage only for an attacker that can see the creature, and `Unmask` for a
creature that can't benefit from the Invisible condition. Its end is the caster's
Concentration (`Concentration`) or a turn: `UntilTurnStartOf` and `UntilTurnEndOf`
name the moment, which the engine's turn start expires.

`Encounter.AdvantageAgainst(target, attacker)` is the one reader. The player's
attack (`PlayerAttack`, so the preview shows the same Advantage), a foe's attack on the
player (`IncomingAttack`) and an NPC's attack on an NPC (`npcStrike`) all call it, and
`SpendAdvantageAgainst` spends a one-roll rider once a roll took it: the weapon attack,
the Unarmed Strike, a Wild Shape attack, a spell attack and a foe's or an ally's
attack. A stored encounter's older `stun_advantage_by` still reads as a rider that
lasts until the Monk's next turn; a new successful Stunning Strike save writes a
rider, which any attacker's next roll spends, not the Monk's alone.

## Command on an NPC turn

A foe that failed the Wisdom save follows the word at the start of its next
turn:

- **Grovel**: it has the Prone condition and its turn ends.
- **Halt** and **Drop**: its turn ends without moving or acting. Edda tracks
  no object an NPC holds, so Drop drops nothing.
- **Flee**: it moves straight away from the caster as far as its movement and
  the declared path allow, and its turn ends.
- **Approach**: it moves toward the caster; if it ends within 5 feet its turn
  ends, otherwise the rest of its turn plays as usual.

Command offers foes the caster can see within 60 feet, one for each slot
level, and only the five words.

**Limits.** Flee's first step out of the player's reach waits for the
player's Longsword Opportunity Attack decision, as a withdrawal does; after it
the creature keeps fleeing as far as its Speed allows. A Prone foe still
stands up as its turn starts before it follows Halt. Phantasmal Killer's
Disadvantage applies to the target's attack rolls (against the player and
allies), not to NPC ability checks, which Edda does not roll. Heroism touches
only the caster: no other character takes turns in the encounter, and an
NPC ally has no pool of Temporary Hit Points.

## Cunning Strike on an NPC turn

A foe that failed Daze's Constitution save has `Budget.Dazed` at the start of
its next turn, and can do only one of a move, an action or a Bonus Action:

- **In reach** (within 5 feet, in sight and not behind Total Cover) it attacks
  where it stands and makes no move, including the Withdraw tactic's step.
- **Out of reach** it moves toward the player with its Speed and takes no
  action that turn.

**Strength attacks.** A foe's attack is Strength-based when Strength explains
its bonus: the fixture's Unarmed Strike, the Wolf's Bite and the Brown Bear's
attacks are; the Bandit's Scimitar and Light Crossbow are not. Bane and Ray of
Enfeeblement change the saves Edda rolls through the shared spell, zone and
turn-effect saver and Sacred Flame; class feature saves (Stunning Strike,
Cunning Strike) don't read them yet. A spell that ends on a success ends on
that creature only, as Hold Person and Phantasmal Killer do.

**Limit.** A dazed Bandit out of reach of the player, even one with its Light
Crossbow in range, moves instead of shooting. Obscure's Blinded ends as the
creature's next turn ends, without a save. Poison and Knock Out save with the
Constitution modifier of the stat block (so a foe without one is not
affected, and the receipt says why), at the Rogue's save DC, which is never
shown.
