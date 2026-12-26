# Mounts in a fight (#2076, #1931)

Uses SRD 5.2.1 pages 15–16, 100, 131, 152 and 360. See
[attribution and adaptations](srd-5.2.1-conformance.md).

## What can be ridden

Three creatures can be mounted, each at the character's side in the fight:

- the character's own [Find Steed](summons.md#find-steed-918-921-and-faithful-steed-869) steed;
- the character's own [Phantom Steed](summons.md#phantom-steed-1931), as long as it isn't
  fading;
- a Riding Horse that the GM declares. It is a visible NPC of the encounter group. Its
  actor-bound `srd521_target` ruling holds the distance, sight and cover, `side: ally`
  and a `riding_horse` object with the complete pinned Large Riding Horse snapshot
  (`form`), `willing` and `appropriate_anatomy`. Both of these must be true. See
  `horseTable` in the integration tests for an example. Nothing in play makes this ruling
  yet, so in a campaign only the two spells bring a mount.

The rider's size comes from the character's `srd521_size`, and the mount must be at least
one size larger. The mount must be within 5 feet. When several can be mounted, the
character mounts the nearest.

## On the rider's turn

Use the **Mount** group of the character action menu, or one of these in the terminal:

- `/mount ride` takes control of the mount: it acts on the rider's turn, and can only move,
  Dash, Disengage or Dodge.
- `/mount independent` leaves the mount its own initiative and turn. It then moves only on
  its own turn, and takes the rider along nowhere on the rider's.
- `/mount dash`, `/mount disengage` and `/mount dodge` use the mount's action.
- `/mount move` spends 5 feet of the mount's movement without changing any distance.
- `/mount dismount` leaves the mount.

Mounting and dismounting each cost half the rider's walking Speed, rounded down.

While a character controls its mount, the character's own steps in the fight are the
mount's: approaching, retreating and moving spend the mount's movement and leave the
rider's alone, and they change the distance to a foe as on foot. The preview says how many
feet the mount has left. Opportunity Attacks follow the mount: its Disengage prevents
them, the rider's own doesn't. A foe that makes one attacks the rider.

When the mount drops to 0 Hit Points or disappears, the rider is on foot again beside
where it stood.

After a preview use `/confirm-mount` or `/cancel-mount`. If delivery is uncertain, retry
the same confirmation. Reloading the encounter restores who rides what and what each has
left this turn.

## Not played

- Falling off: no Dexterity save when something moves the mount against its will, or when
  rider or mount is knocked Prone.
- Saddles, and choosing that an attack hits the rider instead of the mount.
- Other creatures as riders. Allies and foes don't mount anything.
