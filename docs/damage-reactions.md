# Reactions to a damaging hit

Part of #2154 and #2150. Source: SRD 5.2.1 PDF p. 140 (Hellish Rebuke) and
p. 30 (Retaliation), adapted under CC-BY-4.0; see
[the conformance notes](srd-5.2.1-conformance.md).

## The window

When a foe's attack on its own turn hits the player and the player takes
damage, the damage is applied first: Resistances, Concentration saves and the
0 Hit Point rules all run as before. Then, if the player has its Reaction, is
not Incapacitated, is above 0 Hit Points and one of the Reactions below
qualifies, the foe's action stops and waits. The encounter saves the hit as
`reaction.pending.damaged`: the attack, the damage taken, the attack its
action resumes from, and which Reactions qualified (`hellish_rebuke`,
`retaliation`, `hunters_defense`). Nothing is spent while it waits, and every other action is
refused until the player answers.

A miss, a hit that dealt no damage after Resistance and a hit nothing can
answer open no window, and the turn plays as before.

| Answer | Action | Cost |
|---|---|---|
| Hellish Rebuke | `combat-hellish-rebuke` with `slot_level` | Reaction and one spell slot |
| Retaliation | `combat-react` with an equipped melee weapon's item ID | Reaction |
| Superior Hunter's Defense | `combat-hunters-defense` | Reaction |
| Decline | `combat-decline-reaction` | none |

After any answer the foe's action resumes from its next attack; a Multiattack
can open the window again only if the Reaction is still unspent. The Reaction
returns at the start of the player's next turn.

## Hellish Rebuke (#1607)

A level 1 cohort spell with a Reaction casting time, Verbal and Somatic. It
qualifies when the caster has it prepared, has a slot it can spend, has its
components, sees the creature that damaged it within 60 feet (line of sight,
conditions and light, see [light](spell-cohort.md#light-and-sight)) and that
creature has its ruled Dexterity saving throw (`srd521_spell_target`). The
creature saves against the caster's spell save DC: 2d10 Fire on a failure, half
on a success, 1d10 more for each slot level above 1 (four d10s at level 3).
The slot is spent through the shared cohort cast, so Pact Magic slots work
as for any other Warlock spell. A Fire-immune creature can still be chosen;
its stat block decides the damage. `spell-cast` with `hellish-rebuke` is
refused: the spell is cast only from the window.

## Retaliation (#464)

A Path of the Berserker Barbarian of level 10 or more (the level 18 fixture)
has the Retaliation capability. It qualifies when the creature that damaged it
is within 5 feet on a clear melee path and the Barbarian has an equipped
melee weapon. The attack is the ordinary weapon attack the Opportunity Attack
uses, with the same conditions, and its receipt names
`srd-5.2.1:character/feature/barbarian/berserker/retaliation`. Rage is not
needed, and Retaliation does not need to see the attacker.

## Improve Fate first

A player with Boon of Fate is asked about a foe's hit before any of these
windows: Improve Fate is not a Reaction and can turn the hit into a miss. See
[Epic Boons](feat-selection.md#epic-boons-395-396-397-398-399-400).

## Not covered

- An Opportunity Attack a foe makes against the player's retreat opens no
  window, for these Reactions or for Deflect Attacks, Uncanny Dodge, Cutting
  Words and [Shield](spell-cohort.md#shield-1399). That hit resolves inside the player's own move, which can't wait.
- Retaliation with an Unarmed Strike is not offered.
- Damage that is not a foe's attack roll (a spell area, a turn effect) opens
  no window.
- The TUI has no command for any encounter Reaction.
