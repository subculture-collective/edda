# Rogue fixture (#1099, #1101, #1104, #1109, #1115, #1116, #1117, #1122, #1123, #1125)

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
| Cunning Strike (#1111) | 5 | `+cunning-trip` or `+cunning-withdraw` on a weapon attack: forgo one Sneak Attack d6 for Trip or Withdraw |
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

**Cunning Strike.** The player chooses the effect before the roll. When Sneak
Attack applies, one of its d6s is removed before rolling, and the effect
resolves after the attack's damage against DC 8 + Dexterity modifier +
Proficiency Bonus. Trip: a Large or smaller target makes a Dexterity saving
throw or has the Prone condition. Withdraw: the Rogue moves up to half its
Speed straight away from the target without provoking Opportunity Attacks;
after Steady Aim its Speed is 0, so it does not move. Without Sneak Attack
nothing is forgone and nothing happens. Poison is refused: it needs a
Poisoner's Kit, which the Rogue fixture does not carry.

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
- Object checks (#1138) and Utilize (#1139), and every other Rogue feature.

## Controls

- **Web.** The action menu lists the Dagger attack, Steady Aim, the Uncanny
  Dodge reaction and the Stroke of Luck saving throw entry.
- **TUI.** The Character tab lists each feature and where it is played.

## Verification

- `internal/rules/srd521/rogue_test.go`, `internal/combat/rogue_test.go`.
- `internal/handlers/rogue_integration_test.go` (PostgreSQL): inert previews,
  rollback, racing and replayed confirmations for Steady Aim, the Dagger attack
  with Sneak Attack, Uncanny Dodge and Stroke of Luck.
- `tui/character/class_features_test.go`, `frontend/tests/ActionPreview.test.tsx`.

## Source

This adapts the pinned SRD 5.2.1 (PDF pp. 61-63 and 90; SHA-256
`8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87`). See
[the source pin, attribution and exclusions](srd-5.2.1-conformance.md).
