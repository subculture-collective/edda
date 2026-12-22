# Eyebite in an encounter (#1314–#1317)

An entitled caster in the isolated spell fixture can cast Eyebite on
themselves as a Magic action with verbal and somatic components and a
level 6 or higher slot. Concentration lasts up to one minute. Pick one
visible hostile creature within 60 feet from the active encounter. The
fixture needs a ruled target, position and defenses for that foe.

A Warlock that chose Eyebite as its level 6 Mystic Arcanum names the effect in the
same way, at level 6. The cast spends no Pact Magic slot and works once per Long
Rest.

Choose an effect in the web spell picker or use a command such as
`/spell eyebite:asleep slot=6 1` for the first offered target. Review the
target and cost before confirming. In the TUI use `/confirm-spell` or
`/cancel-spell`. The server rolls the creature’s Wisdom save on confirmation.

| Choice | What happens on a failed save |
| --- | --- |
| `asleep` | The creature falls Prone and Unconscious. Any damage wakes it. Another creature within 5 feet can spend an action to wake it with `/spell eyebite:shake 1`. Waking leaves it Prone. |
| `panicked` | The creature becomes Frightened and Dashes away on each turn. The effect ends immediately if it moves to a space at least 60 feet away where it cannot see the caster. |
| `sickened` | The creature becomes Poisoned for the spell’s duration. It takes no poison damage and makes no automatic repeat save. |

On a later turn, spend another Magic action to choose a target and effect,
for example `/spell eyebite:retarget-sickened 1`. This costs no slot and
keeps the original deadline. A creature that saved successfully cannot
be targeted again during this casting. A creature that failed stays
eligible. Ending Concentration clears the conditions from that casting.

## Rule the escape route

In the NPC’s private `srd521_target.eyebite_flight_route`, record the safest
and shortest route in five-foot steps away from the caster. For a foe
starting at 55 feet, this single step ends its flight.

```json
{
  "safest": true,
  "shortest": true,
  "steps": [{"distance_feet": 60, "line_of_sight": false, "cover": "none"}]
}
```

The encounter pauses for an eligible Opportunity Attack. When the caster
moves, the old route no longer applies. Without a valid route the foe
spends its action on Dash and stays in place.

Adapted from SRD 5.2.1 p. 129 under CC BY 4.0. See the
[attribution and adaptation notice](../srd-5.2.1-conformance.md).
