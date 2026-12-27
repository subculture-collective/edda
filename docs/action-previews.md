# Read-only action preparation (#63)

The Character sheet offers a preview selector for the supported SRD 5.2.1
ability checks, saving throws and skills. Previewing never performs an action.
The ordinary check modifier and source terms come from the same `CheckModifier`
validation used by `ResolveCheck`; no client or model computes them. Skills may
omit their ability in the request; the server returns the canonical pairing.

`GET /api/v1/campaigns/{id}/character/action-preview` accepts `actor_id`, `kind`
(`ability-check` or `saving-throw`), `ability`, `skill` and `entry_id`. It returns
the shared `game.ActionPreview` / `api.ActionPreview` with a typed intent,
`rules_version`, `expected_revision`, availability/reason, known targets,
options, direct resource costs and source identifiers. `target_choice`,
`max_targets`, `share_pool` and `choices` say [what the confirmation must
name](class-actions.md#what-a-preview-asks-for). Unknown or repeated query
parameters are rejected, including difficulty, disclosure flags and modifiers.
Responses use `Cache-Control: no-store`.

The endpoint sits inside the existing campaign ownership middleware and repeats
the owner/actor/campaign filter in a single SQL statement. That statement reads
only campaign metadata and the selected character. It never reads NPCs, private
world facts, enemy stats, dice or hidden DCs. A foreign or absent actor returns
the same 404. Unsupported builds, inactive characters, unavailable sheet entries
and invalid checks return player-safe reasons without a modifier or targets.
Legacy character reads and legacy gameplay keep their existing behavior.

The snapshot fingerprint is an opaque `actor-v1:` SHA-256 over the trusted
campaign/actor inputs consumed by `game.PrepareCharacterAction`. It covers rules
version, campaign status/update time, actor identity, stats, HP, XP, status,
location and update time. Repeating a preview of the same snapshot returns the
same revision; a change to those inputs invalidates it. It is not an action ID,
reservation, whole-world revision, or authorization to commit. Confirmation
(#64) must reload and compare these same inputs in its protected action path,
and validate any additional scene/resource inputs it consumes. The fingerprint
must not be used alone to authorize an action.

Checks offer the ordinary roll option. Advantage/disadvantage circumstances,
DCs, scene targets, and contextual action/time costs require server adjudication
before a future confirmation; this slice does not let the player declare them.
An empty `costs` array means no direct resource cost for the check, not a promise
of free action economy or no elapsed time. Saving throws identify only the actor
as a known target. No scene target is inferred for an ability or skill check.
Attacks, Second Wind and other sheet entries return unavailable until their own
roadmap slices implement preparation/resolution. No catalogue coverage is raised.

Preparation has no dice, provider, persistence or time interface. The web caller
shows pending, ready, unavailable and retry states; changing selection clears
the previous result, and campaign/actor changes remount the preview. There is no
confirmation button. The pure Go boundary is available to TUI consumers without
an HTTP dependency. Integration fixtures compare the exact stored campaign,
character, time, history and turn-attempt snapshots before and after repeated
preparation; frontend tests inspect the selected request, terms, safe failures
and lack of a confirmation path.

## Armor and Shields

`equipment-equip` and `equipment-remove` take the ID of an owned item: any suit
in the pinned SRD 5.2.1 Armor table, or a Shield. The item's `equipped` flag and
the build's `armor` and `shield` change in one transaction, and the campaign
clock advances by the printed time (PDF p. 92):

| Armor | Put on | Take off |
|---|---|---|
| Light | 1 minute | 1 minute |
| Medium | 5 minutes | 1 minute |
| Heavy | 10 minutes | 5 minutes |
| Shield | one Utilize action, counted as 6 seconds outside combat | the same |

Anyone can put on any armor or Shield. What it costs is under "Armor penalties"
below, and the preview lists what changes. One suit is worn at a time, a caster keeps a hand free, an item
in cargo or a Backpack must be taken out first, and a Druid in Wild Shape can't
change armor.

#### Armor penalties

SRD 5.2.1 p. 92. The sheet lists the ones in force in `armor_penalties`, and the
Character tab and the terminal's character view show them.

| Worn | Costs |
|---|---|
| Chain Mail with Strength under 13, Splint or Plate with Strength under 15 | 10 feet of Speed, and of a Climb or Swim Speed equal to it |
| Armor with "Disadvantage" in the table's Stealth column | Disadvantage on Dexterity (Stealth) checks |
| Armor without training in its category | Disadvantage on every D20 Test with Strength or Dexterity, and no spellcasting |
| A Shield without training | It gives no Armor Class |

- Training comes from the class, plus Heavy armor for a Protector Cleric and
  Medium armor for a Warden Druid.
- The Strength is the one on the sheet, so a belt of giant strength or gauntlets
  of ogre power count while attuned.
- D20 Tests are ability checks, saving throws, Initiative and attack rolls. An
  attack that uses the spellcasting ability, such as Shillelagh, isn't one with
  Strength or Dexterity. The preview and the receipt name the armor.
- No spellcasting covers slots, cantrips, reactions such as Shield and
  Counterspell, and spells cast from a scroll or wand. A spell already cast goes
  on.
- In Wild Shape the armor merges into the form and costs nothing there.

A class feature record with no `armor_class` derives it: the worn armor with the
Dexterity its row allows, a Shield, and the Paladin's or Ranger's Defense style
while armor is worn (the Fighter's styles are applied the same way). Unarmored,
it is 10 plus Dexterity, or the Barbarian's or Monk's Unarmored Defense, or a
Draconic Sorcerer's Draconic Resilience. Newly admitted characters have no
bound value. A record that binds `armor_class` keeps it and can't change armor,
except the Barbarian, the Warlock and the chosen Fighter, who always derive it.

Not supported:

- The level 1 Fighter and Cleric records without `features` show only the
  armor their projection already knew: none, chain mail, a Cleric's chain shirt
  and a Shield. Other suits are refused.
- The isolated Fast Movement Barbarian can only take off its chain mail.
- Cursed armor, and magic armor that isn't in [the magic item
  list](item-activation.md).

