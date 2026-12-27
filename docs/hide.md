# Hide (#1137)

SRD 5.2.1 PDF p. 183 (adapted, see [the source pin and
attribution](srd-5.2.1-conformance.md)). Hide is an encounter action,
`combat-hide`, that costs the Action. It is open to any character the encounter
projects, and adds no class eligibility. The Thief's Stealth Attack holds it
through an attack ([Thief](thief.md#supreme-sneak-1130)).

## Rule

- The player must be Heavily Obscured (a live area such as Fog Cloud) or behind
  Three-Quarters or Total Cover, and out of the enemy's sight: Heavy
  Obscurement, Total Cover or a blocked line of sight, or a Blinded enemy. Half
  Cover alone is refused, and so is an enemy that can see you.
- Unknown scene facts (no line-of-sight ruling or an unrecognised cover ruling)
  make it unavailable with a reason.
- The check is Dexterity (Stealth) against DC 15. 15 or more succeeds and
  gives the Invisible condition from Hide (`srd-5.2.1:content/rules-glossary/hide`),
  an ordinary source-bound instance, so the existing Advantage and Disadvantage
  rules apply to attacks by and against the hider. The check total is the DC
  to find the player (`hidden.discovery_dc` on the encounter actor). 14 or less
  changes nothing and still spends the Action. Hiding again while hidden is
  refused.

## Ends when

The condition and the saved state end on any of four reasons, each after the
event (`srd521.HideEndReasons`):

- an attack roll, from the Longsword, an Unarmed Strike or a spell attack, which
  rolls with Advantage as an unseen attacker first;
- casting a spell with a Verbal component (a spell the sheet does not describe
  counts as Verbal);
- a sound louder than a whisper: blowing a Signal Whistle, or a Bard's
  Countercharm. Nothing else that a player does in a fight is described as a
  sound;
- an enemy finding the player, on its own turn (`Encounter.SeeksPlayer`).

**How a foe looks for the player.** A foe with a stat block that can't see the
hidden player:

- attacks a companion in its reach, if there is one;
- finds the player at once when it has them in plain sight (a clear line of sight,
  no more than Half Cover, no Heavy Obscurement, and nothing else that makes them
  Invisible) or senses them with Blindsight. The source leaves this to the GM;
- otherwise takes the Search action: Wisdom (Perception) against the total of the
  Hide check. On a success Hide ends and the foe comes closer with the movement it
  has. On a failure it does nothing else that turn.

A foe that can't act, or that a spell holds, turns away or charms, doesn't
search. An NPC without a stat block has no Perception and never searches. The
end-turn preview names the check and its DC, which is the player's own total.

A turn passing ends nothing. Another source's Invisible stays.

## Controls

- **Web.** The action menu lists "Hide (action)". The preview shows the Stealth
  modifier, the cost and the end conditions, or why it is unavailable.
- **TUI.** `/fight hide`. The preview, confirmation and receipt are the shared
  engine's.

## Verification

`hide_test.go` in `srd521` and `combat`, and `TestIntegrationHide`
(PostgreSQL): the refusals, 14 and 15, rollback after each write, a racing and a
replayed confirmation, and the attack that ends it.
`TestIntegrationFoesSearchForAHiddenCharacter` and `TestIntegrationNoiseEndsHide`
cover the other two endings.
