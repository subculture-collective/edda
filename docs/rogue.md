# Rogue fixture (#1099, #1101, #1104, #1109, #1111, #1112, #1113, #1114, #1115, #1116, #1117, #1118, #1119, #1120, #1121, #1122, #1123, #1125)

Part of #2158. The Rogue runs on the isolated
[class feature fixtures](class-features.md): an entitled Rogue of any level
from 1 to 20. No player can reach it, and nothing here adds class creation,
advancement or production eligibility.

## Entry

`stats.srd521` is a `rogue` build with the usual `features` object
(`profile: "class-features-isolated-v1"`, `isolated_entitlement: true`,
`armor_class`), `armor: "none"`, no `casting` and no `expertise`. Hit Die d8,
fixed 5 per level after the first. Saving throws are Dexterity and
Intelligence. The one saved counter is `luck_spent` (Stroke of Luck, level 20).

## Traits and equipment

- **Traits (#1099).** `PreviewClassOrigin` with `class: "rogue"` previews a
  first Rogue: Dexterity and Intelligence saves, Simple weapons, Martial weapons
  with Finesse or Light, Light armor, Thieves' Tools, and exactly four of the ten
  class skills. `RogueWeaponProficient` answers whether a weapon row is covered:
  a Rapier or Hand Crossbow is, a Longsword or Greatsword is not.
- **Starting equipment (#1101).** Package A is Leather Armor, 2 Daggers, a
  Shortsword, a Shortbow, 20 Arrows, a Quiver, Thieves' Tools, a Burglar's Pack
  and 8 GP; package B is 100 GP. The level 1 Rogue
  [creation choice fixture](creation-choices.md) takes one once. It grants items
  only.

## Features

| Feature | Level | What Edda plays |
|---|---|---|
| Sneak Attack (#1104) | 1 | An encounter hit with an equipped Finesse or Ranged weapon adds half the Rogue level, rounded up, in d6s of the weapon's damage type, doubled on a Critical Hit, once per turn |
| Cunning Action (#1107) | 2 | Dash, Disengage or Hide with the Bonus Action on your turn: the entry `cunning-action` on `combat-dash`, `combat-disengage` or `combat-hide` |
| Cunning Strike (#1111, #1112, #1113, #1114) | 5 | `+cunning-trip`, `+cunning-withdraw` or `+cunning-poison` on a weapon attack: forgo one Sneak Attack d6 for the effect |
| Improved Cunning Strike (#1118) | 11 | A second, different effect on the same attack: `+cunning-trip+cunning-poison`; each effect's cost is paid |
| Devious Strikes (#1119, #1120, #1121) | 14 | `+cunning-daze` (2d6), `+cunning-knock-out` (6d6) and `+cunning-obscure` (3d6) join the options |
| Steady Aim (#1109) | 3 | `combat-steady-aim`: a Bonus Action before any movement; the next attack roll this turn has Advantage and Speed is 0 for the turn |
| Uncanny Dodge (#1115) | 5 | A Reaction to an NPC hit the Rogue can see: `combat-uncanny-dodge` halves the damage, rounded down, before Resistance |
| Evasion (#1116) | 7 | The shared Evasion on a Dexterity save for half |
| Reliable Talent (#1117) | 7 | A skill check with a proficient skill treats a kept d20 of 9 or lower as 10 |
| Slippery Mind (#1122) | 15 | Wisdom and Charisma save proficiency at the current Proficiency Bonus |
| Elusive (#1123) | 18 | No attack roll against the Rogue has Advantage unless it is Incapacitated |
| Stroke of Luck (#1125) | 20 | On a declared saving throw, `<id>:stroke-of-luck`: a failure's d20 counts as 20 |

**Weapon attacks.** The Rogue attacks with any equipped weapon through the
shared weapon attack ([weapon attacks](weapon-mastery-and-dodge.md)). Its
training covers Simple weapons and Martial weapons with Finesse or Light; with
any other weapon it attacks without its Proficiency Bonus.

**Sneak Attack.** It needs a hit with a Finesse or Ranged weapon against a
creature, and either Advantage (not cancelled by Disadvantage) or an ally that
is not Incapacitated within 5 feet of the target and no Disadvantage. The
encounter has only the player and one foe, so in play Advantage is the only
route; the ally case is covered by rule tests. It applies automatically to the
first eligible hit of a turn and is not used outside an encounter, where no
turn exists. The encounter budget records the use, which resets with each turn.

**Cunning Strike.** The player chooses the effects before the roll. When Sneak
Attack applies, the effects' dice are removed before rolling, and each effect
resolves in order after the attack's damage against DC 8 + Dexterity modifier +
Proficiency Bonus. Without Sneak Attack nothing is forgone and nothing happens.
The effects and what they cost:

| Effect | Dice | Save | What a failure does |
|---|---|---|---|
| Trip | 1d6 | Dexterity | A Large or smaller target has the Prone condition |
| Withdraw | 1d6 | none | The Rogue moves up to half its Speed straight away from the target without provoking Opportunity Attacks; after Steady Aim its Speed is 0, so it does not move |
| Poison | 1d6 | Constitution | Poisoned for 1 minute, with a Constitution save at the end of each of its turns that ends it. Needs a Poisoner's Kit (`srd521_id` `poisoners-kit`) among the Rogue's items, equipped or not |
| Daze | 2d6 | Constitution | On its next turn it can do only one of a move, an action or a Bonus Action ([turn effects](turn-effects.md#cunning-strike-on-an-npc-turn)) |
| Knock Out | 6d6 | Constitution | Unconscious (and Prone) for 1 minute or until it takes any damage, with a Constitution save at the end of each of its turns that ends it |
| Obscure | 3d6 | Dexterity | Blinded until the end of its next turn |

One effect is allowed before level 11 and two different ones from it (Improved
Cunning Strike); Daze, Knock Out and Obscure need level 14 (Devious Strikes).
The effects together must leave at least one Sneak Attack die: with 7d6 Knock
Out (6d6) is allowed, Knock Out with Trip is not. The foe's saving throw
modifiers come from its stat block (or, for Trip and Obscure, the reserved
`srd521_physical_saves` ruling); one that isn't known, or a creature immune to
the condition, takes no effect and the note says so, with no save rolled. Poison
and Knock Out each give the foe a source-bound instance of their own, so ending
one never clears another source's Poisoned or Unconscious, and their record is a
[turn effect](turn-effects.md) that ends the instance with it.

**Uncanny Dodge.** The hit waits in the same window as Deflect Attacks, before
any damage. Declining takes the hit and spends no Reaction.

**Stroke of Luck.** The player chooses it before the roll (Indomitable is now
chosen after a known failure; Stroke of Luck is not yet).
It needs a known DC. A success or a save that fails without a roll spends
nothing. A 20 is not an automatic success: the save succeeds only if 20 plus
the modifiers meets the DC. A Short or Long Rest gives the use back.

## Not covered

- The Opportunity Attack still needs the Longsword, so off-turn Sneak Attack
  is shown only in rule tests.
- Standing up from Prone spends movement but does not count as moving for Steady
  Aim.
- Reliable Talent applies to skill checks only; Edda rolls no tool checks.
- Stroke of Luck applies only to the declared saving throw, not to ability
  checks or attack rolls.
- Object checks (#1138), Utilize (#1139), magic items and attunement
  (#1140–#1148), Weapon Mastery, Expertise, the Thief and every
  other Rogue feature.
- A dazed Bandit out of reach moves rather than shoots (see [turn
  effects](turn-effects.md#cunning-strike-on-an-npc-turn)).

## Controls

- **Web.** The action menu lists each equipped weapon, with the Cunning Strike
  effects (and pairs, from level 11) its features allow, Cunning Action's Dash, Disengage and Hide, Steady Aim, the Uncanny
  Dodge reaction and the Stroke of Luck saving throw entry.
- **TUI.** The Character tab lists each feature and where it is played.

## Verification

- `internal/rules/srd521/rogue_test.go`, `internal/rules/srd521/weapon_attack_test.go`, `internal/combat/rogue_test.go`.
- `internal/handlers/rogue_integration_test.go` (PostgreSQL): inert previews,
  rollback, racing and replayed confirmations for Steady Aim, the Dagger attack
  with Sneak Attack, Uncanny Dodge and Stroke of Luck.
- `tui/character/class_features_test.go`, `frontend/tests/ActionPreview.test.tsx`.

## Source

This adapts the pinned SRD 5.2.1 (PDF pp. 61-63 and 90; SHA-256
`8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87`). See
[the source pin, attribution and exclusions](srd-5.2.1-conformance.md).
