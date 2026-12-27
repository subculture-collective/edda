# Danger Sense, Feral Instinct and Evasion fixtures (#440, #448, #804)

Edda plays three class features on isolated test characters: a level 2, 7 or
18 Barbarian and a level 7 Monk. Rage, Reckless Attack, Primal Knowledge,
Instinctive Pounce, Brutal Strike, Indomitable Might, Frenzy and the rests on
the same fixtures are in [Barbarian Rage, rests and Indomitable
Might](barbarian-rage-and-rest.md). This adds no class creation, advancement or
production eligibility, and no other Barbarian or Monk feature. The same
fixture also holds a Fighter, Bard, Cleric or Druid of any level; see [class
resources](class-resources.md); a Wizard or Sorcerer is in [Wizard and Sorcerer](wizard-and-sorcerer.md); a Ranger is in [Ranger](ranger.md); a Paladin is in [Paladin features](paladin-features.md); the Cleric's and Paladin's Channel Divinity is in [Channel Divinity](channel-divinity.md); a Druid's casting is in [Druid features](druid-features.md); a Cleric's casting is in [Cleric features](cleric-features.md); a Bard's casting is in [Bard features](bard-features.md); a Rogue is in [Rogue](rogue.md); a Warlock is in [Warlock features](warlock-features.md).

The [Barbarian level fixtures](character-advancement.md)
also carry `features.barbarian_choices`. The rules below describe the older
fixtures without those choices.

## Entry and authority

These characters are stored test builds. Characters [made in
play](class-creation.md) use the same rules and the same `features` object, and
both clients list what the features can do as [class actions](class-actions.md).
Catalogue records grant nothing. `stats.srd521` is a `barbarian` or `monk`
build with a `features` object:

| Field | Meaning |
|---|---|
| `profile` | `class-features-isolated-v1` |
| `isolated_entitlement` | must be `true` |
| `armor_class` | optional. Without it Armor Class is derived from `armor` and `shield` ([armor and Shields](action-previews.md#armor-and-shields)). A bound value, 10 through 30, is used as it stands, with `armor: "none"` and no Shield. A Barbarian always derives it (Unarmored Defense is 10 + Dexterity + Constitution, 2 more with a Shield; #438) |
| `subclass` | optional; `berserker` on a level 7 or 18 Barbarian only |

| Fixture | Features | File |
|---|---|---|
| Barbarian 2 | Danger Sense, Reckless Attack | [`barbarian2_features.json`](../internal/rules/srd521/testdata/barbarian2_features.json) |
| Barbarian 7 | Danger Sense, Reckless Attack, Primal Knowledge, Extra Attack, Feral Instinct, Instinctive Pounce | [`barbarian7_features.json`](../internal/rules/srd521/testdata/barbarian7_features.json) |
| Barbarian 18 | Danger Sense, Reckless Attack, Primal Knowledge, Extra Attack, Feral Instinct, Instinctive Pounce, Brutal Strike, Indomitable Might | [`barbarian18_features.json`](../internal/rules/srd521/testdata/barbarian18_features.json) |
| Monk 7 | Evasion | [`monk7_features.json`](../internal/rules/srd521/testdata/monk7_features.json) |

The sheet derives ability modifiers, proficiency, saving throws, skills and
maximum HP. It lists Hit Dice and, for a Barbarian, Rage uses and, from level 5,
Extra Attack (two attacks with the Attack action; #446). Focus, Fast Movement
and Unarmored Movement are absent. Their only attack is
the ordinary Unarmed Strike, and they have no equipment or advancement action.
An encounter starts without a weapon.

## Danger Sense

A Dexterity saving throw has Advantage unless the Barbarian is Incapacitated.
Sight and Rage don't matter. The shared save roll (`srd521.ResolveCheck`) adds
it, so it joins any other Advantage without a third die, and Disadvantage
cancels it. The caller must supply the roller's saved conditions; without them
the feature gives nothing.

It applies to the sheet's Dexterity saving throw and to a
[declared saving throw](declared-saving-throw.md). A saving throw is not an
action, so both stay open to an Incapacitated character, who rolls one d20
without this Advantage. An Unconscious, Paralyzed or Stunned character fails a
Dexterity save without a die.

## Feral Instinct

At level 7 the Barbarian's Initiative roll has Advantage. `combat.NewEncounter`
rolls the player's d20s once, when the encounter starts. With Disadvantage from
Incapacitated the two cancel and one d20 is rolled. The encounter saves the
mode, every die and the sources as `initiative_roll` on the player actor. That
record also appears for an Incapacitated actor without Feral Instinct.

The combat-start action is closed to an Incapacitated character, so the
cancellation is covered by rules and encounter tests, not by a player journey.
Feral Instinct adds no modifier, gives no protection from surprise and
duplicates no Alert benefit.

## Evasion

When a Dexterity saving throw halves damage, a level 7 Monk takes no damage on a
success and half, rounded down, on a failure. Evasion is unavailable while
Incapacitated, and it changes no other saving throw. It is applied by
`srd521.SaveForHalfDamage`, the same step Spirit Guardians uses for its Wisdom
save, before any [Resistance](damage-resistance.md).

The only effect that asks for a Dexterity save today is the
[declared saving throw](declared-saving-throw.md).

## Controls

- **Web.** The Character tab shows the fixture and its features. The sheet's
  Dexterity save preview names Danger Sense, the combat-start preview names
  Feral Instinct, and the initiative order shows the saved dice. The declared
  saving throw has its own menu entry.
- **TUI.** The Character tab lists each feature and where to use it.
  `/saving-throw` plays Danger Sense and Evasion. The TUI starts no encounter
  and rolls no ordinary sheet save, so those stay in the web client.

## Verification

- `internal/rules/srd521/class_features_test.go` and `save_damage_test.go`:
  projection, forged builds and levels, every Advantage and Disadvantage case,
  and Evasion with its negative cases.
- `internal/combat/initiative_advantage_test.go`: initiative dice and order.
- `internal/handlers/class_features_integration_test.go` (PostgreSQL): inert and
  stale previews, rollback after each write, racing and replayed confirmations,
  reload and the TUI preview.
- `tui/save_damage_test.go`, `tui/character/class_features_test.go` and
  `frontend/tests/browser/class-features.spec.ts` (1440 and 390 pixels, API
  doubles).

The browser fixtures do not establish database atomicity, and the phone width is
not a physical phone.

## Source

This adapts the pinned SRD 5.2.1 (PDF pp. 7, 13, 28-29, 51 and 184; SHA-256
`8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87`). The
isolated entitlement, the bound Armor Class and the weaponless encounter start
are Edda adaptations. See [the source pin, attribution and
exclusions](srd-5.2.1-conformance.md).
