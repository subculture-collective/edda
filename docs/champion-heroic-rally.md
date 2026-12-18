# Heroic Rally

Heroic Rally is the healing part of the Champion's Survivor feature (SRD
5.2.1, p. 49). Only the already selected, isolated Fighter Champion at
Fighter level 18 or higher projects this behavior. It does not admit the
subclass publicly, spend an action, grant Heroic Inspiration, or implement
Defy Death.

Confirming an ordinary encounter start or advancing the encounter to a
Champion's own turn triggers it automatically. An unresolved Alert Initiative
Swap is still before the first turn. Prior turn effects and the engine's
automatic start-area work settle first. Then, if positive HP is at or below
half the live maximum, recover 5 plus the current Constitution modifier,
capped by maximum HP. If still at zero, the normal Death Saving Throw is
processed instead; its natural-20 revival doesn't retroactively trigger Rally.
No optional start effect or new ordering choice is added.

The action receipt records the exact encounter turn identity and before/after
HP; retrying the same action retrieves that receipt without rerolling or
healing again. The terminal's existing Champion Initiative command enters
the encounter; use `/champion-end-turn` to preview a subsequent turn advance,
then `/confirm-champion-end-turn` or `/cancel-champion-end-turn`.
