# Countercharm (#522)

A Bard of level 7 or higher can spend a Reaction after the Bard or another
creature within 30 feet fails a saving throw against an effect that applies
Charmed or Frightened. The creature rerolls with Advantage and keeps the
higher of two new d20s. The Bard keeps all Bardic Inspiration uses. These
rules are adapted from SRD 5.2.1 PDF p. 33. See [attribution](srd-5.2.1-conformance.md).

In Edda's isolated fixture, the server records the failed save in
`srd521_countercharm` on the Bard. The record identifies the active encounter,
the target, the original die and modifier, the DC, the effect and its creator.
The web action and terminal command request the pending save without naming
any of those facts. They cannot create a trigger.

Select Countercharm in the character action menu or enter `/countercharm`.
Review the creature and effect, then confirm or cancel. The terminal uses
`/confirm-saving-throw` and `/cancel-saving-throw`. Only confirmation rolls
the dice. The public receipt shows the creature, condition, both new dice,
the kept die, the total and the outcome. It omits the private trigger and DC.

Edda rechecks the active Bard, the Reaction, the original failure, target
membership and distance before rolling. The Bard is at distance zero from
themselves. For another creature Edda uses the saved encounter distance.
Missing distance or an undisclosed target makes the reaction unavailable.
The feature has no sight or hearing requirement.

A failed reroll sends the original effect to the shared condition rules,
including any immunity. The game saves the resulting encounter, spends the
Reaction and consumes the trigger in the same transaction. Reconnecting
returns the saved receipt. This fixture handles a declared failure on the
Bard's active turn. It provides no general trigger for unrelated saves.
