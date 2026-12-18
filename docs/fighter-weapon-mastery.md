# Fighter Weapon Mastery

The isolated Fighter class-feature fixture authorizes three distinct Simple
or Martial weapon kinds at Fighter level 1, four at level 4, five at level
10, and six at level 16 (SRD 5.2.1 pp. 47–48, 89–91). The count follows Fighter class level.
[Advancing Fighters](character-advancement.md) save the active selection in
`srd521.features.fighter_choices.masteries`. A Long Rest changes that record
and leaves the original admission record intact. Older fixtures keep using
`srd521_creation.weapon_mastery`.

The Fighter Weapon Mastery section lists eligible weapon kinds and the
saved selection. A qualifying Long Rest can replace exactly one kind with
a different, unmastered kind. Short or stopped rests cannot replace one.
The selection grants no new properties: only the selected weapon kind's
already executable mastery can apply in the attack resolver.

In the terminal, use `/rest fighter-mastery list` or
`/rest fighter-mastery WEAPON WEAPON WEAPON [WEAPON ...]` with the exact
Fighter count, or `/rest long weapon-mastery=OLD>NEW` for a replacement.
Use underscores for spaces in a weapon name; then `/confirm-rest` or
`/cancel-rest`. These choices use the existing Long Rest timing and atomic
receipt.
