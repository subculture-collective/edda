# Befuddlement (#1582, #1583)

Adapted from SRD 5.2.1, p. 112; see [conformance and
attribution](srd-5.2.1-conformance.md).

## The cast

Befuddlement is a level 8 spell: a Magic action with Verbal, Somatic and Material
components, on one creature that the caster can see within 150 feet, in or outside a
fight. Every caster entitled to it can cast it, a Warlock through Mystic Arcanum too. The
creature needs a known Intelligence saving throw: from its stat block, or from what the
storyteller said of it. A player's character can't be the target.

The creature takes 10d12 Psychic damage and makes an Intelligence save. A success halves
the damage and prevents the rest. A creature that fails and is still alive can't cast
spells or take the Magic action.

## While it lasts

- The record is on the creature (`srd521_befuddlement`: the cast, the caster, the target
  and when it ends). It goes with the creature from one scene and fight to the next.
- In a fight a befuddled foe casts nothing: neither Hold Person and Healing Word, nor
  Magic Missile, nor Invisibility on itself. It still attacks and moves. If casting is
  what it would have done, the preview says that Befuddlement prevents it.
- The storyteller is told at each turn which creature here the character has befuddled.
- In the preview and the shared state of a fight nothing discloses a hidden creature that
  is befuddled.

## How it ends

- **The creature's own save.** It repeats the save at the end of every 30 days. These
  saves are rolled with the casting, up to 120 of them (about ten years), and the record
  keeps only when one succeeds. The player isn't told. A creature whose modifier can't
  reach the DC, or that fails them all, stays befuddled until a spell frees it.
- **Greater Restoration** on a creature the caster touches, outside fights only: with the
  choice **A Befuddlement**, and also when it is cast to end something else on the
  creature, such as a Geas.
- **Heal** on the creature, along with the Hit Points it restores. Outside fights only,
  because in a fight Heal reaches only its caster.
- **Instant Health** from a [Wish](spell-cohort.md#wish).

Befuddlement leaves no ongoing spell, so Dispel Magic doesn't end it.

Tests: `internal/rules/srd521/befuddlement_test.go` and
`internal/handlers/befuddlement_integration_test.go`.
