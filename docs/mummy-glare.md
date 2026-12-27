# Mummy

Items #1708 (Rotting Fist and Multiattack) and Dreadful Glare. Source: the pinned
SRD 5.2.1 Mummy, PDF p. 309, adapted; see
[attribution](srd-5.2.1-conformance.md).

The Mummy is a [roster foe](foe-roster.md), slug `mummy`. Its profile must name the
current revision and one printed `size`, `medium` or `small`. Its statistics, Fire
vulnerability, immunities and Darkvision are not shared with the Mummy Lord or
other Undead.

## Its turn

Edda plays the Mummy's actions against one character alone.

| Where the character is, after the Mummy walks up to 20 feet | Action |
|---|---|
| Within 5 feet | Multiattack: two Rotting Fists, then Dreadful Glare |
| Farther, but visible within 60 feet | Dreadful Glare alone |
| Farther than 60 feet, or not visible | None |

- Dreadful Glare never replaces a Fist. When its target is immune or can't be seen,
  the Mummy still makes both Fist attacks.
- Slow and Confusion can leave a creature one attack. That is one Fist, not a
  Multiattack, so there is no Glare.
- A Dazed Mummy out of reach uses the Glare and does not move.
- An Opportunity Attack is one Fist.
- Among several creatures a hostile Mummy takes no action on its turn, because the
  Glare's target is not supported there. It never strikes another creature.
- A Mummy that a character raised with [Create Undead](summons.md#create-undead-1586-1589)
  goes to the nearest foe and takes its Multiattack against it, on its master's command.

## Rotting Fist

The attack has +5 to hit, 5 feet of reach, 1d10 + 3 Bludgeoning damage and 3d6
Necrotic damage. Both damage types are one hit.

- **Curse.** A hit places a [curse record](curses.md) on the living character it
  hits, even when Resistance or a Reaction takes the damage away. A character that
  already has the curse gets no second one. Remove Curse and Greater Restoration
  end it.
- **Dust.** A character this attack reduces to 0 Hit Points dies and turns to dust.
  It makes no Death Saving Throws, and Relentless Rage and Gift of the Protectors
  don't help it. Death Ward does: the character has 1 Hit Point, and the curse.
  The death's recorded cause is `dust`. Revivify, Raise Dead and Speak with Dead
  refuse it, because no body is left.
- **Foes.** A raised Mummy's Fist turns a foe it kills to dust. One that lives can't regain
  Hit Points until the fight ends; its curse isn't saved.
- A Fist that hits a character already at 0 Hit Points did not reduce it to 0. It
  causes failed Death Saving Throws as usual.

**Not played yet:** what the curse does while it lasts (#1709). A cursed character
can still regain Hit Points, a Long Rest still restores its Hit Point maximum, and
the maximum does not drop by 3d6 every 24 hours. The previews say so.

## Dreadful Glare

The Glare needs actual sight: line of sight, obstruction, conditions, light and
senses are checked, and range alone is not enough.

The target makes a Wisdom saving throw against DC 11. On a failure the Frightened
condition lasts until the end of **this Mummy's next turn**, not the target's. On a
success the saved campaign clock starts 24 hours of immunity to this Mummy's Glare.
Another Mummy is another source, and other characters don't share the immunity. A foe
that a raised Mummy glares at saves and gains the immunity in the same way.

When the player is a Bard who can use [Countercharm](countercharm.md), a failed save waits
for that choice before the condition or the immunity is given.

The web and terminal results show the rolls and outcomes, not the private immunity
records.

Tests: `internal/rules/srd521/mummy_test.go`, `internal/combat/mummy_test.go`,
`internal/handlers/mummy_glare_integration_test.go` and
`internal/handlers/rotting_fist_integration_test.go`.
