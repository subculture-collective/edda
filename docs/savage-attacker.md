# Savage Attacker and Great Weapon Fighting (#387, #393)

SRD 5.2.1 PDF pp. 87-88; adapted, see [SRD 5.2.1 conformance](srd-5.2.1-conformance.md).
Both feats change the damage dice of the shared weapon attack on the
[feat selection](feat-selection.md) fixture, before any other damage is added.

## Great Weapon Fighting

When the attacker rolls damage for an attack with a Melee weapon held in two
hands, each 1 or 2 on a damage die counts as a 3.

- Edda holds a weapon in two hands only when it has the Two-Handed property
  (Greatsword, Greataxe, Maul, Pike and so on). The shared weapon attack plays a
  Versatile weapon in one hand, so a Versatile weapon, a Ranged weapon and a
  sheet without the feat are left alone.
- The treatment is automatic and happens once. It never lowers a die, so Edda
  does not ask. Nothing is rerolled and a 3 or higher stays as rolled. The
  modifier and every separate damage source are unchanged.
- The receipt's `great_weapon_fighting` holds the faces used (`dice`) and what
  was rolled (`raw`), only when a die changed; the source is listed in
  `source_ids`.

## Savage Attacker

Once per turn, when the attacker hits with a weapon, it rolls the weapon's damage
dice twice and uses either roll. Only the weapon's dice are rolled twice, and
doubled on a Critical Hit as usual; the modifier, Rage Damage, Sneak Attack and
every other damage part are rolled or added once, after the choice.

- **When it opens.** A weapon hit on the player's own turn in an encounter, once
  per turn (`budget.savage_used`). A miss, a reaction attack such as an
  Opportunity Attack, an attack outside an encounter and a second hit in the same
  turn open nothing. The attack resolves as before.
- **The window.** Confirming the attack rolls the attack, the first roll and the
  second roll (Great Weapon Fighting treats both), spends the attack, and holds
  the hit: **no damage applies yet**. The player actor's `savage` holds the
  rolled attack, the weapon entry, the creature hit and the weapon facts. The
  receipt (`savage_attacker`) lists both rolls with `chosen` 0.
- **While it waits,** every other action of the player is unavailable with the
  reason that the Savage Attacker roll waits, including ending the turn. It is
  stored with the encounter, so a reload or reconnect shows it again.
- **The choice.** Action `combat-damage-choice` with entry `first` or `second`.
  The preview rolls and writes nothing. Confirming uses the chosen dice and
  resolves the rest of the attack in the same transaction: rider damage (Rage
  Damage, Sneak Attack, Radiant Strikes, Divine Strike), the damage and
  Resistance, Hunter's Mark, the weapon's mastery and any Cunning Strike. A
  retry with the same action ID returns the saved receipt and rolls nothing.
- **The receipt** of the choice is the attack's own (`srd_attack`), with
  `savage_attacker.chosen` 1 or 2.

## Controls

- **Web.** While the window waits, the combat view shows the two rolls and two
  buttons that preview a roll; the ordinary confirmation then commits it.
  `savage` on the player actor of the encounter holds the window.
- **TUI.** The terminal lists the two rolls; `/answer 1` or `/answer 2` takes one
  ([choices that wait](class-actions.md#choices-that-wait-in-the-terminal)).

## Not covered

- Great Weapon Fighting with a Versatile weapon held in two hands needs a
  hand choice on the attack, which the shared weapon attack does not have.
- Savage Attacker for an attack that is not a weapon attack (a spell attack, an
  Unarmed Strike) is not offered: the feat names weapons.

## Tests

Rules tests cover the treatment on each weapon kind, a miss and a Critical Hit,
the two rolls, the choice and its refusals, and eligibility. Encounter tests
cover the hold on every other action and the saved window. Isolated PostgreSQL
tests cover preview without writes, rollback at every write of both steps,
replay and conflict, the held hit, the choice of either roll, a miss and Great
Weapon Fighting alone. Frontend tests cover the receipt and the choice panel.
