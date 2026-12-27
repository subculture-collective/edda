# Failed roll window (#512, #525, #738)

SRD 5.2.1 PDF pp. 31-35, 48, 63, 87-88 and Rules Glossary p. 183; adapted, see
[SRD 5.2.1 conformance](srd-5.2.1-conformance.md).

Some features act on the character's own ability check or attack roll once it
is known to have failed. This window covers the player's own missed weapon attack
and failed Hide or Escape check, the rolls whose outcome the player is told. The
[failed save window](failed-save-window.md) covers saving throws and the attack rolls
this one doesn't reach.

## When it opens

On the player's own turn in an encounter, when:

- a weapon attack misses (the Attack action, or the Light or Nick extra
  attack), or a Hide or Escape check fails with a d20 roll (not a condition's
  automatic failure);
- the character has at least one feature that acts on it (below).

Then the roll is held and **nothing that follows the miss or failure happens
yet**: no Graze or other miss effect, no Studied Attacks window, no change to
the grapple. The player actor's `roll` in the encounter holds the window: the
action, the choices, and the rolled attack or check. It never holds the target's
Armor Class or an escape DC; the server reads them again when the choice is
made. Until the player chooses, every other action, ending the turn included,
is unavailable with the reason that the failed roll waits. A reload or
reconnect shows the window again.

Otherwise this window doesn't open. An Opportunity Attack, Retaliation, an Unarmed
Strike, a spell attack, an attack in another shape and a weapon attack outside an
encounter offer the same choices, but [hold the whole
action](failed-save-window.md#other-rolls-that-wait). So does every other ability check
whose outcome the player is told.

## Choices

Action `combat-roll-choice` with `entry_id`:

| Entry | Who | What happens |
| --- | --- | --- |
| `bardic-inspiration` | holds a live Bardic Inspiration die | Rolls the die and adds it. The die is expended when rolled. |
| `peerless-skill` | College of Lore Bard of level 14 with a use left | Rolls the Bard's own Bardic Inspiration die and adds it. A use is spent only if the roll then succeeds. |
| `tactical-mind` | Fighter of level 2 with a Second Wind use (checks only) | Adds 1d10 without rerolling. Second Wind is spent only if the check then succeeds. |
| `dark-ones-own-luck` | Fiend Patron Warlock of level 6 with a use left (checks only) | Adds 1d10. A use is spent when the die is rolled. |
| `boon-of-fate` | Boon of Fate with its use | Adds 2d4. Spends the use until Initiative or a finished rest. |
| `boon-of-combat-prowess` | Boon of Combat Prowess with Peerless Aim unspent (attacks only) | The attack hits, a natural 1 included. Spends Peerless Aim until the start of the player's next turn. |
| `stroke-of-luck` | Rogue of level 20 with its use | The d20 becomes a 20. On an attack roll that is a Critical Hit; on a check it only changes the total. Spends the use until a finished rest. |
| `heroic-inspiration` | holds Heroic Inspiration, one d20 rolled | Rerolls the d20; the new roll counts even if it is lower. Spends Heroic Inspiration. |
| `accept` | always | The failure stands. Nothing is rolled or spent. |

- A natural 1 on an attack roll misses whatever is added, so the features that
  add a number are not offered for it. Stroke of Luck, Heroic Inspiration and
  Peerless Aim still are.
- One choice closes the window. A die that leaves the roll failed does not then
  offer another feature.
- Reliable Talent still counts a d20 of 9 or lower as 10 after a reroll, and
  Indomitable Might still uses the Strength score when the new total is lower.
- A missed attack that becomes a hit rolls the weapon's damage dice (doubled on
  a Critical Hit) and then resolves as any hit: Great Weapon Fighting, Savage
  Attacker, Sneak Attack and the other riders, the damage and the mastery. A
  miss that stands resolves as a miss.
- A Hide check that succeeds gives the Invisible condition with the new total
  as the DC to find the character. An Escape check that succeeds ends the
  grapple or the webs.
- The receipt is the action's own (`srd_attack`, or the Hide or Escape
  receipt), with `roll_choice` recording the choice, the dice, the totals
  before and after, and whether anything was spent. The spent use or die, the
  closed window and the outcome save in one transaction, and a retry with the
  same action ID returns the saved receipt.

## Controls

- **Web.** While the window waits, the combat view shows the failed roll and
  one button per choice; each opens the ordinary preview and confirmation.
- **TUI.** The terminal lists the choices; `/answer NUMBER` takes one
  ([choices that wait](class-actions.md#choices-that-wait-in-the-terminal)).

## Not covered

- Edda plays no Bard weapon attack, so Peerless Skill on an attack roll is
  covered by the rules tests only.
- [Countercharm](countercharm.md) (#522) answers a failed save against Charmed or
  Frightened. It has its own pause, on the foe's turn.
- A level 2 Fighter without a class record keeps the [Tactical Mind
  window](tactical-mind.md) of the Easy Athletics fixture.
